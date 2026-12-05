package catalog

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type store struct {
	pool *pgxpool.Pool
}

const cheapestOfferJoin = `
LEFT JOIN LATERAL (
    SELECT o.id, o.price_cents, o.original_price_cents
    FROM offers AS o
    WHERE o.product_id = p.id
      AND EXISTS (
          SELECT 1
          FROM digital_keys AS k
          WHERE k.offer_id = o.id AND k.allocated_at IS NULL
      )
    ORDER BY o.price_cents, o.id
    LIMIT 1
) AS cheapest ON true
`

const productSummaryColumns = `p.id, p.slug, p.name, p.platform, p.region, p.cover_url, p.popularity_rank,
       cheapest.id AS cheapest_id, cheapest.price_cents, cheapest.original_price_cents`

// ProductSummarySelect selects a product and its cheapest available offer, if any.
const ProductSummarySelect = `SELECT ` + productSummaryColumns + ` FROM products AS p
` + cheapestOfferJoin

// CollectProductSummaries reads queries built from ProductSummarySelect.
func CollectProductSummaries(rows pgx.Rows) ([]ProductSummary, error) {
	return pgx.AppendRows([]ProductSummary{}, rows, func(row pgx.CollectableRow) (ProductSummary, error) {
		var item ProductSummary
		var cheapestID *int64
		var price, originalPrice *int32
		err := row.Scan(&item.ID, &item.Slug, &item.Name, &item.Platform, &item.Region, &item.CoverURL,
			&item.PopularityRank, &cheapestID, &price, &originalPrice)
		if err != nil {
			return ProductSummary{}, err
		}
		item.setCheapestOffer(cheapestID, price, originalPrice)
		return item, nil
	})
}

// Preserve the existing word match and only extend it when title and token scores agree.
const matchingProducts = `
WITH search AS (
    SELECT lower($1::text) AS query, regexp_split_to_array(lower($1::text), '[^[:alnum:]]+') AS tokens
), matching AS (
    SELECT ` + productSummaryColumns + `,
           CASE
               WHEN lower(p.name) = lower($1::text) THEN 0
               WHEN p.name ILIKE $9 THEN 1
               WHEN p.name ILIKE $2 THEN 2
               ELSE 3
           END AS match_rank,
           coalesce(fuzzy.score + coalesce(words.mean, 0), 0) AS similarity
    FROM products AS p CROSS JOIN search
` + cheapestOfferJoin + `
    LEFT JOIN LATERAL (
        SELECT CASE WHEN char_length(search.query) >= 3 AND p.name NOT ILIKE $2
                    THEN word_similarity(search.query, p.name) END AS word_score,
               CASE WHEN char_length(search.query) >= 3 AND p.name NOT ILIKE $2
                    THEN similarity(search.query, p.name) END AS score
    ) AS fuzzy ON true
    LEFT JOIN LATERAL (
        SELECT count(*) AS token_count, min(best.score) AS weakest, avg(best.score) AS mean
        FROM unnest(search.tokens) AS q(token)
        CROSS JOIN LATERAL (
            SELECT coalesce(max(similarity(q.token, title.token)), 0) AS score
            FROM regexp_split_to_table(lower(p.name), '[^[:alnum:]]+') AS title(token)
            WHERE title.token <> ''
        ) AS best
        WHERE q.token <> '' AND fuzzy.score >= 0.26 AND cardinality(search.tokens) > 1
    ) AS words ON true
    WHERE (search.query = '' OR p.name ILIKE $2 OR
           (fuzzy.word_score IS NOT NULL AND p.name %> $1) OR
           (cardinality(search.tokens) = 1 AND char_length(search.query) >= 5
            AND fuzzy.word_score >= 0.45 AND fuzzy.score >= 0.26) OR
           (words.token_count > 1 AND words.weakest >= 0.25 AND words.mean >= 0.36))
      AND (COALESCE(cardinality($3::text[]), 0) = 0 OR p.platform = ANY($3))
      AND (COALESCE(cardinality($4::text[]), 0) = 0 OR p.region = ANY($4))
      AND ($5::integer IS NULL OR cheapest.price_cents >= $5)
      AND ($6::integer IS NULL OR cheapest.price_cents <= $6)
)
SELECT totals.total, page.id, page.slug, page.name, page.platform, page.region, page.cover_url,
       page.popularity_rank, page.cheapest_id, page.price_cents, page.original_price_cents
FROM (SELECT count(*) AS total FROM matching) AS totals
LEFT JOIN (
    SELECT * FROM matching
`

const productDetailQuery = `
SELECT p.id, p.slug, p.name, p.platform, p.region, p.cover_url, p.popularity_rank,
       p.description, cheapest.id, cheapest.price_cents, cheapest.original_price_cents
FROM products AS p
` + cheapestOfferJoin + `
WHERE p.slug = $1
`

const productOffersQuery = `
SELECT o.id, o.price_cents, o.original_price_cents, s.id, s.slug, s.name,
       s.rating::double precision, stock.quantity
FROM offers AS o
JOIN sellers AS s ON s.id = o.seller_id
CROSS JOIN LATERAL (
    SELECT count(*) AS quantity
    FROM digital_keys AS k
    WHERE k.offer_id = o.id AND k.allocated_at IS NULL
) AS stock
WHERE o.product_id = $1
ORDER BY (stock.quantity = 0), o.price_cents, o.id
`

var likeEscaper = strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`)

func (s store) list(ctx context.Context, options listOptions) (productPage, error) {
	order := listOrder(options)
	// Only fixed ORDER BY clauses are interpolated. The total and the page share a snapshot,
	// and the left join retains the total for an empty or out-of-range page.
	query := matchingProducts + " ORDER BY " + order +
		" LIMIT $7::integer OFFSET $8::bigint) AS page ON true ORDER BY " + order

	offset := (int64(options.page) - 1) * int64(options.limit)
	prefix := likeEscaper.Replace(options.query) + "%"
	pattern := "%" + prefix
	rows, err := s.pool.Query(ctx, query, options.query, pattern, options.platforms,
		options.regions, options.minPrice, options.maxPrice, options.limit, offset, prefix)
	if err != nil {
		return productPage{}, err
	}
	defer rows.Close()

	result := productPage{Products: []ProductSummary{}, Page: options.page, Limit: options.limit}
	for rows.Next() {
		var id, cheapestID *int64
		var slug, name, platform, region, coverURL *string
		var rank, price, originalPrice *int32
		if err := rows.Scan(&result.Total, &id, &slug, &name, &platform, &region, &coverURL, &rank,
			&cheapestID, &price, &originalPrice); err != nil {
			return productPage{}, err
		}
		if id == nil {
			continue
		}
		item := ProductSummary{
			ID: *id, Slug: *slug, Name: *name, Platform: *platform,
			Region: *region, CoverURL: *coverURL, PopularityRank: rank,
		}
		item.setCheapestOffer(cheapestID, price, originalPrice)
		result.Products = append(result.Products, item)
	}
	return result, rows.Err()
}

func listOrder(options listOptions) string {
	switch options.sort {
	case "relevance":
		const relevance = "match_rank, similarity DESC, popularity_rank NULLS LAST, lower(name), id"
		if options.defaultSort {
			return "(cheapest_id IS NULL), " + relevance
		}
		return relevance
	case "price_asc":
		return "price_cents ASC NULLS LAST, id"
	case "price_desc":
		return "price_cents DESC NULLS LAST, id"
	case "name_asc":
		return "lower(name), id"
	default:
		return "(cheapest_id IS NULL), popularity_rank NULLS LAST, lower(name), id"
	}
}

func (s store) get(ctx context.Context, slug string) (productDetail, error) {
	result := productDetail{Offers: []sellerOffer{}}
	// The product summary and seller quantities must describe the same stock snapshot.
	err := pgx.BeginTxFunc(ctx, s.pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		var cheapestID *int64
		var price, originalPrice *int32
		if err := tx.QueryRow(ctx, productDetailQuery, slug).Scan(
			&result.ID, &result.Slug, &result.Name, &result.Platform, &result.Region,
			&result.CoverURL, &result.PopularityRank, &result.Description,
			&cheapestID, &price, &originalPrice,
		); err != nil {
			return err
		}
		result.setCheapestOffer(cheapestID, price, originalPrice)

		rows, err := tx.Query(ctx, productOffersQuery, result.ID)
		if err != nil {
			return err
		}
		defer rows.Close()

		for rows.Next() {
			var offer sellerOffer
			if err := rows.Scan(&offer.ID, &offer.PriceCents, &offer.OriginalPriceCents,
				&offer.Seller.ID, &offer.Seller.Slug, &offer.Seller.Name, &offer.Seller.Rating,
				&offer.AvailableQuantity); err != nil {
				return err
			}
			result.Offers = append(result.Offers, offer)
		}
		return rows.Err()
	})
	return result, err
}

func (s store) filters(ctx context.Context) (productFilters, error) {
	var filters productFilters
	err := s.pool.QueryRow(ctx, `
SELECT ARRAY(SELECT DISTINCT platform FROM products ORDER BY platform),
       ARRAY(SELECT DISTINCT region FROM products ORDER BY region)
`).Scan(&filters.Platforms, &filters.Regions)
	return filters, err
}

func (s store) popularSearches(ctx context.Context) ([]string, error) {
	rows, err := s.pool.Query(ctx, `
SELECT name
FROM (
    SELECT DISTINCT ON (lower(name)) name, popularity_rank, id
    FROM products
    WHERE popularity_rank IS NOT NULL
    ORDER BY lower(name), popularity_rank, id
) AS ranked
ORDER BY popularity_rank, id
LIMIT 8
`)
	if err != nil {
		return nil, err
	}
	return pgx.AppendRows([]string{}, rows, pgx.RowTo[string])
}
