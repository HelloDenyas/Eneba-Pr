package homepage

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/HelloDenyas/Eneba-Pr/backend/internal/catalog"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestHomepagePostgres(t *testing.T) {
	dsn := os.Getenv("CATALOG_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set CATALOG_TEST_DATABASE_URL to a disposable database with the catalog migrations and seed applied")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal("invalid catalog test database configuration")
	}
	defer pool.Close()

	// Keep homepage fixtures private from the catalog tests, which use the same test database.
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	exec := func(t *testing.T, sql string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	router := chi.NewRouter()
	router.Route("/api", func(api chi.Router) { mount(api, store{db: tx}) })

	t.Run("banner schedule and order", func(t *testing.T) {
		exec(t, `
INSERT INTO banners (slug, title, image_url, target_product_id, position, starts_at, ends_at)
SELECT fixture.slug, fixture.slug, '/fixture.webp', p.id, fixture.position, fixture.starts_at, fixture.ends_at
FROM products AS p
CROSS JOIN (VALUES
    ('homepage-active-end-only', 101, NULL, CURRENT_TIMESTAMP + interval '1 day'),
    ('homepage-expired', 102, NULL, CURRENT_TIMESTAMP),
    ('homepage-active-start-only', 103, CURRENT_TIMESTAMP, NULL),
    ('homepage-future', 104, CURRENT_TIMESTAMP + interval '1 day', NULL),
    ('homepage-active-window', 105, CURRENT_TIMESTAMP - interval '1 day', CURRENT_TIMESTAMP + interval '1 day')
) AS fixture(slug, position, starts_at, ends_at)
WHERE p.slug = 'astral-cartographers-steam-global'
`)
		items := homepageJSON[banner](t, router, "banners")
		var slugs []string
		for i, item := range items {
			slugs = append(slugs, item.Slug)
			if item.ImageURL == "" || item.TargetProductSlug == "" ||
				(i > 0 && items[i-1].Position >= item.Position) {
				t.Fatalf("invalid banner order or fields: %+v", items)
			}
			if item.Position >= 101 && item.TargetProductSlug != "astral-cartographers-steam-global" {
				t.Fatalf("incorrect target slug: %+v", item)
			}
		}
		if !slices.Equal(slugs, []string{"chart-the-stars", "neon-nights", "find-your-quiet",
			"homepage-active-end-only", "homepage-active-start-only", "homepage-active-window"}) {
			t.Fatalf("unexpected active banners: %v", slugs)
		}
	})

	t.Run("best sellers ranking and stock", func(t *testing.T) {
		seeded := homepageJSON[catalog.ProductSummary](t, router, "best-sellers")
		if len(seeded) != 8 || seeded[7].Slug != "paper-comets-switch-eu" || !seeded[7].InStock {
			t.Fatalf("expected eight seeded games ending with Paper Comets, got %+v", seeded)
		}
		// Free the final collection position for the variant fallback fixtures.
		exec(t, "UPDATE products SET popularity_rank = NULL WHERE slug = 'paper-comets-switch-eu'")
		exec(t, `
INSERT INTO products (slug, name, platform, region, description, cover_url, popularity_rank)
VALUES
    ('homepage-ranked-first', 'Homepage Ranked Fixture', 'steam', 'GLOBAL', 'test', '/fixture.webp', 101),
    ('homepage-ranked-next', 'homepage ranked fixture', 'gog', 'GLOBAL', 'test', '/fixture.webp', 102),
    ('homepage-ranked-other', 'Homepage Other Fixture', 'steam', 'GLOBAL', 'test', '/fixture.webp', 103)
`)
		exec(t, `
INSERT INTO offers (product_id, seller_id, price_cents)
SELECT p.id, s.id, 100 FROM products AS p CROSS JOIN sellers AS s
WHERE p.slug IN ('homepage-ranked-first', 'homepage-ranked-next', 'homepage-ranked-other')
  AND s.slug = 'blue-orbit-keys'
`)
		exec(t, `
INSERT INTO digital_keys (offer_id, code)
SELECT o.id, 'DEV-FAKE-HOMEPAGE-RANK-' || o.id
FROM offers AS o JOIN products AS p ON p.id = o.product_id
WHERE p.slug IN ('homepage-ranked-first', 'homepage-ranked-next', 'homepage-ranked-other')
`)

		checkWinners := func(want string) {
			items := homepageJSON[catalog.ProductSummary](t, router, "best-sellers")
			if len(items) != 8 || items[7].Slug != want {
				t.Fatalf("expected 8 distinct best sellers ending with %s, got %+v", want, items)
			}
			names := make(map[string]bool)
			for i, item := range items {
				name := strings.ToLower(item.Name)
				if names[name] || item.PopularityRank == nil || !item.InStock || item.CheapestOffer == nil ||
					item.Slug == "mosslight-valley-switch-na" ||
					(i > 0 && *items[i-1].PopularityRank >= *item.PopularityRank) {
					t.Fatalf("unexpected best seller at index %d: %+v", i, item)
				}
				names[name] = true
			}
		}

		checkWinners("homepage-ranked-first")
		exec(t, `
UPDATE digital_keys AS k SET allocated_at = CURRENT_TIMESTAMP
FROM offers AS o JOIN products AS p ON p.id = o.product_id
WHERE k.offer_id = o.id AND p.slug = 'homepage-ranked-first'
`)
		checkWinners("homepage-ranked-next")
	})

	t.Run("deals ranking and live cheapest offer", func(t *testing.T) {
		baseline := homepageJSON[catalog.ProductSummary](t, router, "deals")
		if len(baseline) != 8 {
			t.Fatalf("expected 8 deals, got %d", len(baseline))
		}
		names := make(map[string]bool)
		for i, item := range baseline {
			name := strings.ToLower(item.Name)
			if names[name] || !item.InStock || item.CheapestOffer == nil || item.CheapestOffer.OriginalPriceCents == nil ||
				item.CheapestOffer.PriceCents >= *item.CheapestOffer.OriginalPriceCents ||
				item.Slug == "mosslight-valley-switch-na" {
				t.Fatalf("invalid deal: %+v", item)
			}
			names[name] = true
			if i > 0 {
				previous := baseline[i-1]
				a, b := previous.CheapestOffer, item.CheapestOffer
				left := int64(*a.OriginalPriceCents-a.PriceCents) * int64(*b.OriginalPriceCents)
				right := int64(*b.OriginalPriceCents-b.PriceCents) * int64(*a.OriginalPriceCents)
				if left < right || (left == right && previous.ID > item.ID) {
					t.Fatalf("deals out of order at %s", item.Slug)
				}
			}
		}

		exec(t, `
INSERT INTO products (slug, name, platform, region, description, cover_url)
VALUES
    ('homepage-deal-fixture', 'Homepage Deal Fixture', 'steam', 'GLOBAL', 'test', '/fixture.webp'),
    ('homepage-deal-alt', 'homepage deal fixture', 'gog', 'GLOBAL', 'test', '/fixture.webp')
`)
		exec(t, `
INSERT INTO offers (product_id, seller_id, price_cents, original_price_cents)
SELECT p.id, s.id, fixture.price, fixture.original
FROM products AS p
JOIN (VALUES
    ('homepage-deal-fixture', 'blue-orbit-keys', 100, 1000),
    ('homepage-deal-fixture', 'ember-arcade', 200, NULL),
    ('homepage-deal-fixture', 'pixel-ferry', 300, 1200),
    ('homepage-deal-alt', 'blue-orbit-keys', 50, 200)
) AS fixture(product_slug, seller_slug, price, original) ON p.slug = fixture.product_slug
JOIN sellers AS s ON s.slug = fixture.seller_slug
`)
		exec(t, `
INSERT INTO digital_keys (offer_id, code)
SELECT o.id, 'DEV-FAKE-HOMEPAGE-' || o.id
FROM offers AS o JOIN products AS p ON p.id = o.product_id
WHERE p.slug IN ('homepage-deal-fixture', 'homepage-deal-alt')
`)
		for _, stage := range []struct {
			deplete int
			want    int32
		}{{0, 100}, {100, 50}, {200, 300}, {300, 50}, {50, 0}} {
			if stage.deplete != 0 {
				exec(t, `
UPDATE digital_keys AS k SET allocated_at = CURRENT_TIMESTAMP
FROM offers AS o JOIN products AS p ON p.id = o.product_id
WHERE k.offer_id = o.id AND p.slug IN ('homepage-deal-fixture', 'homepage-deal-alt') AND o.price_cents = $1
`, stage.deplete)
			}
			items := homepageJSON[catalog.ProductSummary](t, router, "deals")
			got := int32(0)
			for i, item := range items {
				if strings.EqualFold(item.Name, "Homepage Deal Fixture") {
					if i != 0 || item.CheapestOffer == nil {
						t.Fatalf("fixture should be the top deal: %+v", item)
					}
					got = item.CheapestOffer.PriceCents
				}
			}
			if got != stage.want {
				t.Fatalf("after depleting price %d, got %d, want %d", stage.deplete, got, stage.want)
			}
		}
	})

	t.Run("empty collections and invalid parameters", func(t *testing.T) {
		exec(t, "DELETE FROM banners")
		exec(t, "UPDATE products SET popularity_rank = NULL WHERE popularity_rank IS NOT NULL")
		exec(t, "UPDATE offers SET original_price_cents = NULL WHERE original_price_cents IS NOT NULL")
		if len(homepageJSON[banner](t, router, "banners")) != 0 ||
			len(homepageJSON[catalog.ProductSummary](t, router, "best-sellers")) != 0 ||
			len(homepageJSON[catalog.ProductSummary](t, router, "deals")) != 0 {
			t.Fatal("expected empty homepage collections")
		}
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/homepage/deals?limit=1", nil))
		if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), "\"error\"") {
			t.Fatalf("expected a JSON bad request, got %d: %s", response.Code, response.Body)
		}
	})
}

func homepageJSON[T any](t *testing.T, router http.Handler, endpoint string) []T {
	t.Helper()
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/homepage/"+endpoint, nil))
	if response.Code != http.StatusOK || response.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("%s: unexpected response %d: %s", endpoint, response.Code, response.Body)
	}
	var items []T
	if err := json.Unmarshal(response.Body.Bytes(), &items); err != nil || items == nil {
		t.Fatalf("%s: expected JSON array, got %s (%v)", endpoint, response.Body, err)
	}
	return items
}
