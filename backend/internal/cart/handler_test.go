package cart

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func postQuote(handler http.Handler, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/cart/quote", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	result := httptest.NewRecorder()
	handler.ServeHTTP(result, req)
	return result
}

func TestQuoteValidation(t *testing.T) {
	var oversizedSelection []string
	for id := 1; id <= 51; id++ {
		oversizedSelection = append(oversizedSelection, fmt.Sprintf(`{"offerId":%d,"quantity":1}`, id))
	}
	for _, body := range []string{
		`{}`, `null`, `{"items":null}`, `{"items":[null]}`, `{"items":[{}]}`,
		`{"items":[]} {}`, `{"Items":[]}`, `{"items":[],"items":[]}`,
		`{"items":[{"offerId":1,"quantity":1,"acceptedPriceCents":1}]}`,
		`{"items":[{"offerId":1,"offerId":2,"quantity":1}]}`,
		`{"items":[{"offerId":1,"quantity":1},{"offerId":1,"quantity":2}]}`,
		`{"items":[{"offerId":9007199254740992,"quantity":1}]}`,
		`{"items":[{"offerId":0,"quantity":1}]}`, `{"items":[{"offerId":1,"quantity":0}]}`,
		`{"items":[{"offerId":1,"quantity":2.5}]}`, `{"items":[{"offerId":1,"quantity":11}]}`,
		`{"items":[{"offerId":1,"quantity":null}]}`, `{"items":[` + strings.Join(oversizedSelection, ",") + `]}`,
	} {
		result := postQuote(quoteHandler(nil), body)
		if result.Code != http.StatusBadRequest {
			t.Errorf("body %s: got %d", body, result.Code)
		}
	}
	if result := postQuote(quoteHandler(nil), `{"items":[]}`+strings.Repeat(" ", maxBodyBytes)); result.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("body limit: %d", result.Code)
	}
	req := httptest.NewRequest(http.MethodPost, "/cart/quote", strings.NewReader(`{"items":[]}`))
	result := httptest.NewRecorder()
	quoteHandler(nil).ServeHTTP(result, req)
	if result.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("content type: %d", result.Code)
	}
}

func TestQuoteGuestTotalsAndAvailability(t *testing.T) {
	handler := quoteHandler(func(_ context.Context, ids []int64) (map[int64]Offer, error) {
		if len(ids) != 3 || ids[0] != 3 || ids[1] != 2 || ids[2] != 4 {
			t.Fatalf("looked up %v", ids)
		}
		return map[int64]Offer{
			3: {Seller: Seller{ID: 8}, PriceCents: 1600, AvailableQuantity: 2},
			2: {Seller: Seller{ID: 9}, PriceCents: 800, AvailableQuantity: 1},
		}, nil
	})
	result := postQuote(handler, `{"items":[{"offerId":3,"quantity":2},{"offerId":2,"quantity":2},{"offerId":4,"quantity":1}]}`)
	var value Quote
	if result.Code != http.StatusOK || json.Unmarshal(result.Body.Bytes(), &value) != nil || len(value.Items) != 3 {
		t.Fatalf("unexpected response: %d %s", result.Code, result.Body.String())
	}
	if value.Currency != "EUR" || value.TotalCents != 3200 || value.CanCheckout ||
		value.Items[0].OfferID != 3 || value.Items[0].Offer.Seller.ID != 8 || *value.Items[0].LineTotalCents != 3200 ||
		value.Items[1].Issue != "insufficient_stock" || value.Items[1].LineTotalCents != nil ||
		value.Items[2].Issue != "offer_not_found" || value.Items[2].Offer != nil {
		t.Fatalf("unexpected quote: %+v", value)
	}
	empty := postQuote(quoteHandler(nil), `{"items":[]}`)
	if empty.Code != http.StatusOK || !strings.Contains(empty.Body.String(), `"items":[]`) {
		t.Fatalf("unexpected empty quote: %s", empty.Body.String())
	}
}
