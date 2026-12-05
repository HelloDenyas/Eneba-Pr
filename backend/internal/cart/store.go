package cart

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

type product struct {
	Slug     string `json:"slug"`
	Name     string `json:"name"`
	Platform string `json:"platform"`
	Region   string `json:"region"`
	CoverURL string `json:"coverUrl"`
}

type seller struct {
	ID     int64   `json:"id"`
	Slug   string  `json:"slug"`
	Name   string  `json:"name"`
	Rating float64 `json:"rating"`
}

type offer struct {
	Product           product `json:"product"`
	Seller            seller  `json:"seller"`
	PriceCents        int32   `json:"priceCents"`
	AvailableQuantity int64   `json:"availableQuantity"`
}

type quoteItem struct {
	OfferID        int64  `json:"offerId"`
	Quantity       int    `json:"quantity"`
	Offer          *offer `json:"offer"`
	Issue          string `json:"issue,omitempty"`
	LineTotalCents *int64 `json:"lineTotalCents"`
}

type quote struct {
	Items       []quoteItem `json:"items"`
	Currency    string      `json:"currency"`
	TotalCents  int64       `json:"totalCents"`
	CanCheckout bool        `json:"canCheckout"`
}

func makeQuote(items []selection, offers map[int64]offer) quote {
	result := quote{Items: make([]quoteItem, 0, len(items)), Currency: "EUR", CanCheckout: len(items) > 0}
	for _, item := range items {
		line := quoteItem{OfferID: item.OfferID, Quantity: item.Quantity}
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

type store struct{ pool *pgxpool.Pool }

func (s store) offers(ctx context.Context, ids []int64) (map[int64]offer, error) {
	// Count only unallocated keys, using the existing partial offer index.
	rows, err := s.pool.Query(ctx, `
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

	result := make(map[int64]offer, len(ids))
	for rows.Next() {
		var id int64
		var o offer
		if err := rows.Scan(&id, &o.Product.Slug, &o.Product.Name, &o.Product.Platform, &o.Product.Region, &o.Product.CoverURL,
			&o.Seller.ID, &o.Seller.Slug, &o.Seller.Name, &o.Seller.Rating, &o.PriceCents, &o.AvailableQuantity); err != nil {
			return nil, err
		}
		result[id] = o
	}
	return result, rows.Err()
}
