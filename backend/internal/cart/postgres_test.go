package cart

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestQuotePostgres(t *testing.T) {
	dsn := os.Getenv("CART_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set CART_TEST_DATABASE_URL to a disposable database with migrations applied")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	slug := fmt.Sprintf("cart-test-%d", time.Now().UnixNano())
	var offerID int64
	if err := pool.QueryRow(ctx, `
WITH p AS (
 INSERT INTO products (slug, name, description, cover_url, platform, region) VALUES ($1, $1, '', '/cart-test.jpg', 'steam', 'EU') RETURNING id
), s AS (
 INSERT INTO sellers (slug, name, rating) VALUES ($1, 'Cart Test Seller', 4.7) RETURNING id
)
INSERT INTO offers (product_id, seller_id, price_cents) SELECT p.id, s.id, 1800 FROM p, s RETURNING id`, slug).Scan(&offerID); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cleanup, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		for _, sql := range []string{
			"DELETE FROM digital_keys WHERE offer_id IN (SELECT id FROM offers WHERE product_id IN (SELECT id FROM products WHERE slug = $1))",
			"DELETE FROM offers WHERE product_id IN (SELECT id FROM products WHERE slug = $1)",
			"DELETE FROM products WHERE slug = $1",
			"DELETE FROM sellers WHERE slug = $1",
		} {
			if _, err := pool.Exec(cleanup, sql, slug); err != nil {
				t.Errorf("cleanup: %v", err)
			}
		}
	}()
	if _, err := pool.Exec(ctx, "INSERT INTO digital_keys (offer_id, code) VALUES ($1, $2), ($1, $3)", offerID, "FAKE-KEY-"+slug, "FAKE-KEY-2-"+slug); err != nil {
		t.Fatal(err)
	}
	router := chi.NewRouter()
	Mount(router, pool)
	check := func(wantPrice int32, wantTotal int64, wantStock int64, wantIssue string) {
		t.Helper()
		result := postQuote(router, fmt.Sprintf(`{"items":[{"offerId":%d,"quantity":2}]}`, offerID))
		var q Quote
		if result.Code != http.StatusOK || strings.Contains(result.Body.String(), "FAKE-KEY") ||
			json.Unmarshal(result.Body.Bytes(), &q) != nil || len(q.Items) != 1 {
			t.Fatalf("quote status %d, response %s", result.Code, result.Body.String())
		}
		item := q.Items[0]
		if item.Offer == nil || item.Offer.Product.Slug != slug || item.Offer.Product.CoverURL != "/cart-test.jpg" ||
			item.Offer.Seller.Name != "Cart Test Seller" || item.Offer.Seller.Rating != 4.7 ||
			item.Offer.PriceCents != wantPrice || item.Offer.AvailableQuantity != wantStock ||
			item.Issue != wantIssue || q.TotalCents != wantTotal || q.CanCheckout != (wantIssue == "") {
			t.Fatalf("unexpected quote %s", result.Body.String())
		}
		if wantIssue == "" && (item.LineTotalCents == nil || *item.LineTotalCents != wantTotal) ||
			wantIssue != "" && item.LineTotalCents != nil {
			t.Fatalf("unexpected line total %s", result.Body.String())
		}
	}
	check(1800, 3600, 2, "")
	if _, err := pool.Exec(ctx, "UPDATE offers SET price_cents=2100 WHERE id=$1", offerID); err != nil {
		t.Fatal(err)
	}
	check(2100, 4200, 2, "")
	if _, err := pool.Exec(ctx, "UPDATE offers SET price_cents=1400 WHERE id=$1", offerID); err != nil {
		t.Fatal(err)
	}
	check(1400, 2800, 2, "")
	if _, err := pool.Exec(ctx, "UPDATE digital_keys SET allocated_at=now() WHERE offer_id=$1 AND code=$2", offerID, "FAKE-KEY-"+slug); err != nil {
		t.Fatal(err)
	}
	check(1400, 0, 1, "insufficient_stock")
}
