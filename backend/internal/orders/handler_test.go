package orders

import (
	"strings"
	"testing"
)

func TestDecodePurchase(t *testing.T) {
	for _, body := range []string{
		`{}`, `{"items":[]}`, `{"items":null}`, `{"items":[null]}`, `{"items":[{"offerId":1,"quantity":1}]}`,
		`{"items":[{"offerId":0,"quantity":1,"acceptedPriceCents":5}]}`,
		`{"items":[{"offerId":9007199254740992,"quantity":1,"acceptedPriceCents":5}]}`,
		`{"items":[{"offerId":1,"quantity":11,"acceptedPriceCents":5}]}`,
		`{"items":[{"offerId":1,"quantity":1,"acceptedPriceCents":2147483648}]}`,
		`{"items":[{"offerId":1,"quantity":1,"acceptedPriceCents":0}]}`,
		`{"items":[{"offerId":1,"quantity":1,"acceptedPriceCents":null}]}`,
		`{"items":[{"offerId":1,"quantity":1,"acceptedPriceCents":1.5}]}`,
		`{"items":[{"offerId":1,"quantity":1,"acceptedPriceCents":5}],"payment":{}}`,
		`{"items":[{"offerId":1,"quantity":1,"quantity":2,"acceptedPriceCents":5}]}`,
		`{"items":[{"offerId":1,"quantity":1,"acceptedPriceCents":5},{"offerId":1,"quantity":1,"acceptedPriceCents":5}]}`,
		`{"items":[{"offerId":1,"quantity":1,"acceptedPriceCents":5}]} {}`,
	} {
		if _, err := decodePurchase(strings.NewReader(body)); err == nil {
			t.Errorf("accepted %s", body)
		}
	}
	items, err := decodePurchase(strings.NewReader(`{"items":[{"offerId":2,"quantity":1,"acceptedPriceCents":5},{"acceptedPriceCents":7,"offerId":1,"quantity":10}]}`))
	if err != nil || len(items) != 2 || items[0] != (purchaseItem{1, 10, 7}) || items[1] != (purchaseItem{2, 1, 5}) {
		t.Fatal("purchase was not normalized")
	}
}
