package cart

import (
	"context"

	"github.com/jackc/pgx/v5"
)

type Product struct {
	Slug     string `json:"slug"`
	Name     string `json:"name"`
	Platform string `json:"platform"`
	Region   string `json:"region"`
	CoverURL string `json:"coverUrl"`
}

type Seller struct {
	ID     int64   `json:"id"`
	Slug   string  `json:"slug"`
	Name   string  `json:"name"`
	Rating float64 `json:"rating"`
}

type Offer struct {
	Product           Product `json:"product"`
	Seller            Seller  `json:"seller"`
	PriceCents        int32   `json:"priceCents"`
	AvailableQuantity int64   `json:"availableQuantity"`
}

type QuoteItem struct {
	OfferID        int64  `json:"offerId"`
	Quantity       int    `json:"quantity"`
	Offer          *Offer `json:"offer"`
	Issue          string `json:"issue,omitempty"`
	LineTotalCents *int64 `json:"lineTotalCents"`
}

type Quote struct {
	Items       []QuoteItem `json:"items"`
	Currency    string      `json:"currency"`
	TotalCents  int64       `json:"totalCents"`
	CanCheckout bool        `json:"canCheckout"`
}

func MakeQuote(items []Selection, offers map[int64]Offer) Quote {
	result := Quote{Items: make([]QuoteItem, 0, len(items)), Currency: "EUR", CanCheckout: len(items) > 0}
	for _, item := range items {
		line := QuoteItem{OfferID: item.OfferID, Quantity: item.Quantity}
		current, found := offers[item.OfferID]
		switch {
		case !found:
			line.Issue = "offer_not_found"
		case current.AvailableQuantity < int64(item.Quantity):
			line.Offer = &current
			line.Issue = "insufficient_stock"
		default:
			line.Offer = &current
			total := int64(item.Quantity) * int64(current.PriceCents)
			line.LineTotalCents = &total
			result.TotalCents += total
		}
		if line.Issue != "" {
			result.CanCheckout = false
		}
		result.Items = append(result.Items, line)
	}
	return result
}

type querier interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

// LookupOffers reads current stock and offer data using a pool or a transaction.
func LookupOffers(ctx context.Context, db querier, ids []int64) (map[int64]Offer, error) {
	// Count only unallocated keys, using the existing partial offer index.
	rows, err := db.Query(ctx, `
SELECT o.id, p.slug, p.name, p.platform, p.region, p.cover_url,
       s.id, s.slug, s.name, s.rating::double precision, o.price_cents,
       (SELECT count(*) FROM digital_keys AS k WHERE k.offer_id = o.id AND k.allocated_at IS NULL)
FROM offers AS o
JOIN products AS p ON p.id = o.product_id
JOIN sellers AS s ON s.id = o.seller_id
WHERE o.id = ANY($1::bigint[])
`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make(map[int64]Offer, len(ids))
	for rows.Next() {
		var id int64
		var o Offer
		if err := rows.Scan(&id, &o.Product.Slug, &o.Product.Name, &o.Product.Platform, &o.Product.Region, &o.Product.CoverURL,
			&o.Seller.ID, &o.Seller.Slug, &o.Seller.Name, &o.Seller.Rating, &o.PriceCents, &o.AvailableQuantity); err != nil {
			return nil, err
		}
		result[id] = o
	}
	return result, rows.Err()
}
