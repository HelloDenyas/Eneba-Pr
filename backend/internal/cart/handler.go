package cart

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"time"

	"github.com/HelloDenyas/Eneba-Pr/backend/internal/httpjson"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	MaxLines     = 50
	MaxQuantity  = 10
	MaxOfferID   = 1<<53 - 1
	maxBodyBytes = 8 << 10
)

type Selection struct {
	OfferID  int64
	Quantity int
}

type lookupOffers func(context.Context, []int64) (map[int64]Offer, error)

// Mount registers the public, read-only quote endpoint.
func Mount(router chi.Router, pool *pgxpool.Pool) {
	router.Post("/cart/quote", quoteHandler(func(ctx context.Context, ids []int64) (map[int64]Offer, error) {
		return LookupOffers(ctx, pool, ids)
	}))
}

func quoteHandler(lookup lookupOffers) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || mediaType != "application/json" {
			httpjson.Error(w, http.StatusUnsupportedMediaType, "expected application/json")
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
		selections, err := decodeSelections(r.Body)
		if err != nil {
			var tooLarge *http.MaxBytesError
			if errors.As(err, &tooLarge) {
				httpjson.Error(w, http.StatusRequestEntityTooLarge, "cart quote request is too large")
			} else {
				httpjson.Error(w, http.StatusBadRequest, "expected up to 50 distinct offer IDs with quantities from 1 to 10")
			}
			return
		}

		ids := make([]int64, 0, len(selections))
		for _, item := range selections {
			ids = append(ids, item.OfferID)
		}
		var offers map[int64]Offer
		if len(ids) > 0 {
			ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
			defer cancel()
			offers, err = lookup(ctx, ids)
			if err != nil {
				httpjson.QueryError(w, err, "cart")
				return
			}
		}
		httpjson.Write(w, http.StatusOK, MakeQuote(selections, offers))
	}
}

var errInvalidQuote = errors.New("invalid cart quote")

func decodeSelections(body io.Reader) ([]Selection, error) {
	decoder := json.NewDecoder(body)
	var items []json.RawMessage
	if err := httpjson.DecodeObject(decoder, map[string]any{"items": &items}); err != nil {
		return nil, err
	}
	if _, err := decoder.Token(); err != io.EOF {
		if err != nil {
			return nil, err
		}
		return nil, errInvalidQuote
	}
	if items == nil || len(items) > MaxLines {
		return nil, errInvalidQuote
	}

	selections := make([]Selection, 0, len(items))
	seen := make(map[int64]bool, len(items))
	for _, raw := range items {
		var item Selection
		if err := httpjson.DecodeObject(json.NewDecoder(bytes.NewReader(raw)), map[string]any{
			"offerId": &item.OfferID, "quantity": &item.Quantity,
		}); err != nil {
			return nil, err
		}
		if item.OfferID < 1 || item.OfferID > MaxOfferID || item.Quantity < 1 || item.Quantity > MaxQuantity || seen[item.OfferID] {
			return nil, errInvalidQuote
		}
		seen[item.OfferID] = true
		selections = append(selections, item)
	}
	return selections, nil
}
