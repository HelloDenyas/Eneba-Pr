package catalog

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestCatalogPostgres(t *testing.T) {
	dsn := os.Getenv("CATALOG_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set CATALOG_TEST_DATABASE_URL to a disposable database with the catalog migrations and seed applied")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal("invalid catalog test database configuration")
	}
	defer pool.Close()

	router := chi.NewRouter()
	router.Route("/api", func(api chi.Router) { Mount(api, pool) })
	const productsPath = "/api/products"

	t.Run("pagination and sorting", func(t *testing.T) {
		first := getJSON[productPage](t, router, productsPath)
		if first.Total != 40 || first.Page != 1 || first.Limit != 20 || len(first.Products) != 20 ||
			first.Products[0].Slug != "astral-cartographers-steam-global" {
			t.Fatalf("unexpected default page: %+v", first)
		}
		second := getJSON[productPage](t, router, productsPath+"?page=2")
		beyond := getJSON[productPage](t, router, productsPath+"?page=3")
		if second.Total != 40 || len(second.Products) != 20 || beyond.Total != 40 ||
			beyond.Products == nil || len(beyond.Products) != 0 {
			t.Fatalf("unexpected pagination: second=%+v beyond=%+v", second, beyond)
		}

		all := getJSON[productPage](t, router, productsPath+"?limit=100")
		if len(all.Products) != 40 {
			t.Fatalf("expected 40 products, got %d", len(all.Products))
		}
		got := append(append([]ProductSummary{}, first.Products...), second.Products...)
		for i, item := range all.Products {
			if got[i].ID != item.ID {
				t.Fatalf("unstable pagination at index %d", i)
			}
			if item.InStock != (i < 36) || item.InStock != (item.CheapestOffer != nil) {
				t.Fatalf("unexpected stock order at index %d: %+v", i, item)
			}
		}

		for _, order := range []string{"price_asc", "price_desc"} {
			page := getJSON[productPage](t, router, productsPath+"?limit=100&sort="+order)
			if page.Total != 40 || len(page.Products) != 40 {
				t.Fatalf("unexpected price page for %s", order)
			}
			for i, item := range page.Products {
				if item.InStock != (i < 36) || item.InStock != (item.CheapestOffer != nil) {
					t.Fatalf("%s: wrong stock order at index %d", order, i)
				}
				if i == 0 || !item.InStock {
					continue
				}
				previous := page.Products[i-1]
				price := item.CheapestOffer.PriceCents
				priorPrice := previous.CheapestOffer.PriceCents
				if (order == "price_asc" && price < priorPrice) || (order == "price_desc" && price > priorPrice) ||
					(price == priorPrice && item.ID < previous.ID) {
					t.Fatalf("%s: out of order at %s", order, item.Slug)
				}
			}
		}

		byName := getJSON[productPage](t, router, productsPath+"?sort=name_asc&limit=100")
		for i := 1; i < len(byName.Products); i++ {
			previous, next := byName.Products[i-1], byName.Products[i]
			if strings.ToLower(previous.Name) > strings.ToLower(next.Name) ||
				(previous.Name == next.Name && previous.ID > next.ID) {
				t.Fatalf("name sort: %q came before %q", previous.Name, next.Name)
			}
		}
	})

	t.Run("combined filters", func(t *testing.T) {
		all := getJSON[productPage](t, router, productsPath+"?limit=100")
		var want []int64
		for _, item := range all.Products {
			if item.InStock && (item.Platform == "steam" || item.Platform == "gog") &&
				(item.Region == "EU" || item.Region == "GLOBAL") &&
				item.CheapestOffer.PriceCents >= 500 && item.CheapestOffer.PriceCents <= 3000 {
				want = append(want, item.ID)
			}
		}
		page := getJSON[productPage](t, router, productsPath+"?platform=steam&platform=gog&region=EU&region=GLOBAL&min_price=500&max_price=3000")
		var got []int64
		for _, item := range page.Products {
			got = append(got, item.ID)
		}
		if len(want) < 2 || !slices.Equal(got, want) || page.Total != int64(len(want)) {
			t.Fatalf("combined filters: got %v (total %d), want %v", got, page.Total, want)
		}

		filters := getJSON[productFilters](t, router, productsPath+"/filters")
		if !slices.Equal(filters.Platforms, []string{"epic-games", "gog", "nintendo-switch", "playstation", "steam", "xbox"}) ||
			!slices.Equal(filters.Regions, []string{"EU", "GLOBAL", "LATAM", "NA", "UK"}) {
			t.Fatalf("unexpected filters: %+v", filters)
		}
	})

	t.Run("search tiers and literal partial matching", func(t *testing.T) {
		_, err := pool.Exec(ctx, `
INSERT INTO products (slug, name, platform, region, description, cover_url) VALUES
    ('catalog-api-test-fuzzy', 'Aurora Staton', 'catalog-api-test', 'QA', 'Test fixture', '/test.webp'),
    ('catalog-api-test-partial', 'Aurora Station Deluxe', 'catalog-api-test', 'QA', 'Test fixture', '/test.webp'),
    ('catalog-api-test-exact', 'Aurora Station', 'catalog-api-test', 'QA', 'Test fixture', '/test.webp')
`)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if _, err := pool.Exec(ctx, `DELETE FROM products WHERE slug = ANY($1)`,
				[]string{"catalog-api-test-exact", "catalog-api-test-partial", "catalog-api-test-fuzzy"}); err != nil {
				t.Error(err)
			}
		})

		page := getJSON[productPage](t, router, productsPath+"?platform=catalog-api-test&q=aUrOrA+sTaTiOn")
		var slugs []string
		for _, item := range page.Products {
			slugs = append(slugs, item.Slug)
		}
		if !slices.Equal(slugs, []string{"catalog-api-test-exact", "catalog-api-test-partial", "catalog-api-test-fuzzy"}) {
			t.Fatalf("expected exact, partial, fuzzy ordering, got %v", slugs)
		}
		defaultOrder := getJSON[productPage](t, router, productsPath+"?q=Mosslight+Valley")
		explicitOrder := getJSON[productPage](t, router, productsPath+"?q=Mosslight+Valley&sort=relevance")
		if len(defaultOrder.Products) != 3 || len(explicitOrder.Products) != 3 ||
			defaultOrder.Products[2].Slug != "mosslight-valley-switch-na" ||
			explicitOrder.Products[1].Slug != "mosslight-valley-switch-na" {
			t.Fatalf("unexpected default or explicit relevance order: default=%+v explicit=%+v", defaultOrder, explicitOrder)
		}
		partial := getJSON[productPage](t, router, productsPath+"?q=nEo&platform=steam")
		if len(partial.Products) == 0 || partial.Products[0].Name != "Neon Harbor" {
			t.Fatalf("case-insensitive partial match missing: %+v", partial)
		}
		short := getJSON[productPage](t, router, productsPath+"?platform=catalog-api-test&q=io")
		if short.Total != 2 || len(short.Products) != 2 {
			t.Fatalf("short search should only match literal substrings: %+v", short)
		}
		for _, item := range short.Products {
			if !strings.Contains(strings.ToLower(item.Name), "io") {
				t.Fatalf("short search returned a fuzzy match: %s", item.Name)
			}
		}
		wildcard := getJSON[productPage](t, router, productsPath+"?q=%25")
		if wildcard.Total != 0 || wildcard.Products == nil || len(wildcard.Products) != 0 {
			t.Fatalf("percent sign was not treated as a literal: %+v", wildcard)
		}
		empty := getJSON[productDetail](t, router, productsPath+"/catalog-api-test-exact")
		if empty.Offers == nil || len(empty.Offers) != 0 || empty.CheapestOffer != nil || empty.InStock {
			t.Fatalf("unexpected detail for product with no offers: %+v", empty)
		}
	})

	t.Run("multi-word and single-word search regressions", func(t *testing.T) {
		titles := []string{"Stardew Valley", "Elden Ring", "Cyberpunk 2077", "Red Dead Redemption 2", "The Witcher 3: Wild Hunt", "Stardew Valley Soundtrack", "Ring of Ruin"}
		for i, title := range titles {
			_, err := pool.Exec(ctx, "INSERT INTO products (slug, name, platform, region, description, cover_url) VALUES ($1, $2, 'catalog-typo-test', 'QA', '', '')", fmt.Sprintf("catalog-typo-%d", i), title)
			if err != nil {
				t.Fatal(err)
			}
		}
		t.Cleanup(func() {
			if _, err := pool.Exec(ctx, "DELETE FROM products WHERE platform='catalog-typo-test'"); err != nil {
				t.Error(err)
			}
		})
		cases := map[string]string{
			"strdew vlley": titles[0], "stardw valley": titles[0], "elden rng": titles[1],
			"cyberpnk": titles[2], "red ded redemtion": titles[3], "witcher": titles[4],
			"stard": titles[0], "xyzqwerty": "",
		}
		for _, name := range titles[:5] {
			cases[name] = name
		}
		for query, want := range cases {
			page := getJSON[productPage](t, router, productsPath+"?platform=catalog-typo-test&q="+url.QueryEscape(query))
			if want == "" {
				if page.Total != 0 {
					t.Errorf("%q matched %v", query, page.Products)
				}
			} else if len(page.Products) == 0 || page.Products[0].Name != want {
				t.Errorf("%q should rank %q first, got %v", query, want, page.Products)
			}
		}
	})
	t.Run("popular searches rank distinct games", func(t *testing.T) {
		titles := getJSON[[]string](t, router, productsPath+"/popular-searches")
		if len(titles) != 8 || titles[0] != "Astral Cartographers" {
			t.Fatalf("unexpected popular searches: %v", titles)
		}
		seen := map[string]bool{}
		for _, title := range titles {
			name := strings.ToLower(title)
			if seen[name] {
				t.Fatalf("duplicate popular title %q", title)
			}
			seen[name] = true
		}
	})

	t.Run("missing and invalid requests", func(t *testing.T) {
		request(t, router, productsPath+"/no-such-product", http.StatusNotFound)
		request(t, router, productsPath+"?min_price=1000&max_price=5", http.StatusBadRequest)
	})

	t.Run("dynamic prices and seller quantities", func(t *testing.T) {
		target := productsPath + "/astral-cartographers-steam-global"
		listTarget := productsPath + "?q=Astral+Cartographers&platform=steam&region=GLOBAL"
		before := getJSON[productDetail](t, router, target)
		if before.Description == "" || before.CoverURL == "" || !before.InStock || before.CheapestOffer == nil ||
			len(before.Offers) != 3 || before.CheapestOffer.ID != before.Offers[0].ID || before.Offers[1].AvailableQuantity == 0 {
			t.Fatalf("expected at least two available seller offers: %+v", before)
		}
		for _, offer := range before.Offers {
			if offer.Seller.Name == "" || offer.Seller.Rating <= 0 || offer.Seller.Rating > 5 {
				t.Fatalf("invalid seller data: %+v", offer.Seller)
			}
		}
		response := request(t, router, target, http.StatusOK)
		if strings.Contains(response.Body.String(), "DEV-FAKE-") || strings.Contains(response.Body.String(), "\"code\"") ||
			!strings.Contains(response.Body.String(), "\"availableQuantity\"") {
			t.Fatalf("unexpected offer JSON: %s", response.Body)
		}
		original := before.Offers[0]
		next := before.Offers[1]
		allocateTestKeys(t, ctx, pool, []int64{original.ID})

		after := getJSON[productDetail](t, router, target)
		if after.CheapestOffer == nil || after.CheapestOffer.ID != next.ID ||
			after.CheapestOffer.PriceCents != next.PriceCents ||
			next.OriginalPriceCents == nil || after.CheapestOffer.OriginalPriceCents == nil ||
			*after.CheapestOffer.OriginalPriceCents != *next.OriginalPriceCents || after.Offers[0].ID != next.ID ||
			after.Offers[len(after.Offers)-1].ID != original.ID ||
			after.Offers[len(after.Offers)-1].AvailableQuantity != 0 {
			t.Fatalf("expected price and availability to move to next offer: %+v", after)
		}
		list := getJSON[productPage](t, router, listTarget)
		if len(list.Products) != 1 || list.Products[0].CheapestOffer == nil ||
			list.Products[0].CheapestOffer.ID != next.ID {
			t.Fatalf("list did not reflect the new cheapest offer: %+v", list)
		}
		priceFiltered := getJSON[productPage](t, router, fmt.Sprintf("%s&max_price=%d", listTarget, original.PriceCents))
		if priceFiltered.Total != 0 {
			t.Fatalf("price filter matched an unavailable offer: %+v", priceFiltered)
		}

		allocateTestKeys(t, ctx, pool, []int64{before.Offers[1].ID, before.Offers[2].ID})
		soldOut := getJSON[productDetail](t, router, target)
		list = getJSON[productPage](t, router, listTarget)
		if soldOut.InStock || soldOut.CheapestOffer != nil || len(list.Products) != 1 ||
			list.Products[0].InStock || list.Products[0].CheapestOffer != nil {
			t.Fatalf("expected sold-out product in list and detail: %+v %+v", list, soldOut)
		}
		priceFiltered = getJSON[productPage](t, router, listTarget+"&min_price=0")
		if priceFiltered.Total != 0 {
			t.Fatalf("price filter included a sold-out product: %+v", priceFiltered)
		}
	})
}

func allocateTestKeys(t *testing.T, ctx context.Context, pool *pgxpool.Pool, offerIDs []int64) {
	t.Helper()
	rows, err := pool.Query(ctx, `
UPDATE digital_keys SET allocated_at = now()
WHERE offer_id = ANY($1) AND allocated_at IS NULL
RETURNING id
`, offerIDs)
	if err != nil {
		t.Fatal(err)
	}
	keyIDs, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		t.Fatal(err)
	}
	if len(keyIDs) == 0 {
		t.Fatal("fixture had no available keys to allocate")
	}
	t.Cleanup(func() {
		if _, err := pool.Exec(ctx, `UPDATE digital_keys SET allocated_at = NULL WHERE id = ANY($1)`, keyIDs); err != nil {
			t.Error(err)
		}
	})
}
