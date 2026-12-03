package homepage

import (
	"context"

	"github.com/HelloDenyas/Eneba-Pr/backend/internal/catalog"
	"github.com/jackc/pgx/v5"
)

type queryer interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

type store struct {
	db queryer
}

type banner struct {
	ID                int64   `json:"id"`
	Slug              string  `json:"slug"`
	Title             string  `json:"title"`
	Subtitle          *string `json:"subtitle"`
	ImageURL          string  `json:"imageUrl"`
	TargetProductSlug string  `json:"targetProductSlug"`
	Position          int32   `json:"position"`
}

func (s store) banners(ctx context.Context) ([]banner, error) {
	rows, err := s.db.Query(ctx, `
SELECT b.id, b.slug, b.title, b.subtitle, b.image_url, p.slug, b.position
FROM banners AS b
JOIN products AS p ON p.id = b.target_product_id
WHERE (b.starts_at IS NULL OR b.starts_at <= CURRENT_TIMESTAMP)
  AND (b.ends_at IS NULL OR b.ends_at > CURRENT_TIMESTAMP)
ORDER BY b.position, b.id
`)
	if err != nil {
		return nil, err
	}
	return pgx.AppendRows([]banner{}, rows, func(row pgx.CollectableRow) (banner, error) {
		var item banner
		err := row.Scan(&item.ID, &item.Slug, &item.Title, &item.Subtitle, &item.ImageURL,
			&item.TargetProductSlug, &item.Position)
		return item, err
	})
}

func (s store) bestSellers(ctx context.Context) ([]catalog.ProductSummary, error) {
	rows, err := s.db.Query(ctx, `
WITH candidates AS (
`+catalog.ProductSummarySelect+`
    WHERE p.popularity_rank IS NOT NULL AND cheapest.id IS NOT NULL
)
SELECT * FROM (
    SELECT DISTINCT ON (lower(name)) *
    FROM candidates
    ORDER BY lower(name), popularity_rank, id
) AS winners
ORDER BY popularity_rank, id
LIMIT 8
`)
	if err != nil {
		return nil, err
	}
	return catalog.CollectProductSummaries(rows)
}

func (s store) deals(ctx context.Context) ([]catalog.ProductSummary, error) {
	// Keep savings ratios distinguishable across the full range of integer cents.
	const savings = "(original_price_cents - price_cents)::numeric(32,20) / original_price_cents"
	rows, err := s.db.Query(ctx, `
WITH candidates AS (
`+catalog.ProductSummarySelect+`
    WHERE cheapest.original_price_cents > cheapest.price_cents
)
SELECT * FROM (
    SELECT DISTINCT ON (lower(name)) *
    FROM candidates
    ORDER BY lower(name), `+savings+` DESC, id
) AS winners
ORDER BY `+savings+` DESC, id
LIMIT 8
`)
	if err != nil {
		return nil, err
	}
	return catalog.CollectProductSummaries(rows)
}
