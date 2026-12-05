package orders

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/HelloDenyas/Eneba-Pr/backend/internal/auth"
	"github.com/HelloDenyas/Eneba-Pr/backend/internal/catalog"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

const testOrigin = "http://127.0.0.1:5173"

type fixture struct {
	ctx    context.Context
	pool   *pgxpool.Pool
	router *chi.Mux
	prefix string
}

func setup(t *testing.T) fixture {
	t.Helper()
	dsn := os.Getenv("ORDERS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set ORDERS_TEST_DATABASE_URL to a disposable database with migrations applied")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	t.Cleanup(cancel)
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal("invalid order test database configuration")
	}
	t.Cleanup(pool.Close)
	prefix := fmt.Sprintf("order-test-%d", time.Now().UnixNano())
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		for _, sql := range []string{
			"DELETE FROM digital_keys WHERE code LIKE $1",
			"DELETE FROM order_items WHERE order_id IN (SELECT id FROM orders WHERE user_id IN (SELECT id FROM users WHERE email LIKE $1))",
			"DELETE FROM orders WHERE user_id IN (SELECT id FROM users WHERE email LIKE $1)",
			"DELETE FROM offers WHERE seller_id IN (SELECT id FROM sellers WHERE slug LIKE $1)",
			"DELETE FROM sellers WHERE slug LIKE $1",
			"DELETE FROM products WHERE slug LIKE $1",
			"DELETE FROM users WHERE email LIKE $1",
		} {
			if _, err := pool.Exec(ctx, sql, prefix+"-%"); err != nil {
				t.Error("could not clean up order fixtures")
			}
		}
	})
	service, err := auth.New(pool, testOrigin, "false", false)
	if err != nil {
		t.Fatal(err)
	}
	router := chi.NewRouter()
	router.Route("/api", func(api chi.Router) {
		service.Mount(api)
		Mount(api, pool, service)
		catalog.Mount(api, pool)
	})
	return fixture{ctx: ctx, pool: pool, router: router, prefix: prefix}
}

func (f fixture) send(method, route, key, origin, body string, cookie *http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "/api"+route, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	result := httptest.NewRecorder()
	f.router.ServeHTTP(result, req)
	return result
}

func expectStatus(t *testing.T, result *httptest.ResponseRecorder, status int) {
	t.Helper()
	if result.Code != status || result.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("got status %d, want %d with no-store", result.Code, status)
	}
}

func decodeResponse[T any](t *testing.T, response *httptest.ResponseRecorder) T {
	t.Helper()
	var result T
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal("could not decode response")
	}
	return result
}

func (f fixture) buyer(t *testing.T, name string) (int64, *http.Cookie) {
	t.Helper()
	email := f.prefix + "-" + name + "@example.test"
	result := f.send("POST", "/auth/register", "", testOrigin, fmt.Sprintf(`{"email":%q,"password":"disposable checkout password"}`, email), nil)
	expectStatus(t, result, 201)
	return decodeResponse[auth.User](t, result).ID, result.Result().Cookies()[0]
}

func (f fixture) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := f.pool.Exec(f.ctx, sql, args...); err != nil {
		t.Fatal(err)
	}
}

func (f fixture) offer(t *testing.T, name string, productID int64, price, stock int) (int64, int64) {
	t.Helper()
	slug := f.prefix + "-" + name
	if productID == 0 {
		if err := f.pool.QueryRow(f.ctx, `
INSERT INTO products(slug,name,description,cover_url,platform,region)
VALUES($1,$1,'Description','/test.jpg','steam','EU') RETURNING id`, slug).Scan(&productID); err != nil {
			t.Fatal(err)
		}
	}
	var id int64
	if err := f.pool.QueryRow(f.ctx, `
WITH s AS (INSERT INTO sellers(slug,name,rating) VALUES($1,$1,4.7) RETURNING id)
INSERT INTO offers(product_id,seller_id,price_cents) SELECT $2,s.id,$3 FROM s RETURNING id
`, slug, productID, price).Scan(&id); err != nil {
		t.Fatal(err)
	}
	f.exec(t, `
INSERT INTO digital_keys(offer_id,code)
SELECT $1,$2::text || '-key-' || n::text FROM generate_series(1,$3) AS n
`, id, slug, stock)
	return id, productID
}

func item(id int64, count int, price int32) purchaseItem {
	return purchaseItem{OfferID: id, Quantity: count, AcceptedPriceCents: price}
}

func (f fixture) checkout(cookie *http.Cookie, key string, items ...purchaseItem) *httptest.ResponseRecorder {
	body, _ := json.Marshal(struct {
		Items []purchaseItem `json:"items"`
	}{items})
	return f.send("POST", "/checkout", key, testOrigin, string(body), cookie)
}

func (f fixture) count(t *testing.T, want int, sql string, args ...any) {
	t.Helper()
	var got int
	if err := f.pool.QueryRow(f.ctx, sql, args...).Scan(&got); err != nil || got != want {
		t.Fatalf("count = %d, want %d; query ok: %t", got, want, err == nil)
	}
}

func TestCheckoutPostgres(t *testing.T) {
	f := setup(t)
	user, owner := f.buyer(t, "owner")
	otherID, other := f.buyer(t, "other")

	t.Run("validation authorization and CSRF", func(t *testing.T) {
		req := httptest.NewRequest("POST", "/api/checkout", strings.NewReader(`{"items":[]}`))
		req.Header.Set("Origin", testOrigin)
		req.Header.Set("X-Expected-Account-ID", fmt.Sprint(otherID))
		req.AddCookie(owner)
		rejected := httptest.NewRecorder()
		f.router.ServeHTTP(rejected, req)
		expectStatus(t, rejected, 403)
		if decodeResponse[map[string]string](t, rejected)["code"] != "account_changed" {
			t.Fatal("expected account precondition failure")
		}
		expectStatus(t, f.checkout(nil, "anonymous", item(1, 1, 1)), 401)
		expectStatus(t, f.send("GET", "/orders", "", "", "", nil), 401)
		expectStatus(t, f.send("GET", "/orders/1", "", "", "", nil), 401)
		expectStatus(t, f.send("POST", "/checkout", "foreign", "https://example.test", `{"items":[]}`, owner), 403)
		expectStatus(t, f.send("POST", "/checkout", "missing-origin", "", `{"items":[]}`, owner), 403)
		expectStatus(t, f.send("POST", "/checkout", "invalid key", testOrigin, `{"items":[]}`, owner), 400)
		expectStatus(t, f.send("POST", "/checkout", "", testOrigin, `{"items":[]}`, owner), 400)
		expectStatus(t, f.send("POST", "/checkout", "body-limit", testOrigin, `{"items":[]}`+strings.Repeat(" ", 8192), owner), 413)
		for _, q := range []string{"?foo=1", "?page=0", "?limit=101", "?limit=2&limit=3", "?page=10001"} {
			expectStatus(t, f.send("GET", "/orders"+q, "", "", "", owner), 400)
		}
		expectStatus(t, f.send("GET", "/orders/invalid", "", "", "", owner), 400)
	})

	t.Run("multi-item purchase, snapshots, catalog stock and normalized replay", func(t *testing.T) {
		cheap, p := f.offer(t, "snapshot", 0, 1200, 1)
		expensive, _ := f.offer(t, "alternative", p, 1500, 3)
		legacy := f.prefix + "-legacy"
		f.exec(t, "INSERT INTO digital_keys (offer_id,code,allocated_at) VALUES ($1,$2,now())", cheap, legacy)
		compareCatalog := func(wantID int64, wantPrice int, stock int) {
			res := f.send("GET", "/products/"+f.prefix+"-snapshot", "", "", "", nil)
			expectStatus(t, res, 200)
			var detail struct {
				CheapestOffer struct {
					ID         int64
					PriceCents int
				}
				Offers []struct {
					ID                int64
					AvailableQuantity int
				}
			}
			if err := json.Unmarshal(res.Body.Bytes(), &detail); err != nil || detail.CheapestOffer.ID != wantID || detail.CheapestOffer.PriceCents != wantPrice {
				t.Fatal("unexpected catalog price")
			}
			for _, offer := range detail.Offers {
				if offer.ID == cheap {
					if offer.AvailableQuantity != stock {
						t.Fatal("unexpected catalog stock")
					}
					return
				}
			}
			t.Fatal("catalog offer missing")
		}
		compareCatalog(cheap, 1200, 1)
		request := []purchaseItem{item(expensive, 2, 1500), item(cheap, 1, 1200)}
		result := f.checkout(owner, "snapshot", request...)
		expectStatus(t, result, 201)
		order := decodeResponse[orderDetail](t, result)
		if order.TotalCents != 4200 || order.Currency != "EUR" || order.PaymentStatus != "simulated_paid" ||
			len(order.Items) != 2 || order.Items[0].OfferID != cheap || order.Items[0].Seller.Rating != 4.7 ||
			order.Items[1].LineTotalCents != 3000 || len(order.Items[0].Keys) != 1 || len(order.Items[1].Keys) != 2 ||
			strings.Contains(result.Body.String(), legacy) {
			t.Fatal("unexpected order snapshots or keys")
		}
		compareCatalog(expensive, 1500, 0)
		f.count(t, 1, "SELECT count(*) FROM digital_keys WHERE code=$1 AND order_item_id IS NULL AND allocated_at IS NOT NULL", legacy)
		f.exec(t, "UPDATE offers SET price_cents=1900 WHERE id=$1", expensive)
		f.exec(t, "UPDATE products SET name='Updated catalog title' WHERE id=$1", p)
		retry := f.checkout(owner, "snapshot", request[1], request[0])
		expectStatus(t, retry, 200)
		if retry.Body.String() != result.Body.String() {
			t.Fatal("retry changed the original order or keys")
		}

		rejected := f.checkout(owner, "snapshot", item(cheap, 1, 1100))
		expectStatus(t, rejected, 409)
		if decodeResponse[map[string]string](t, rejected)["code"] != "idempotency_key_reused" {
			t.Fatal("expected idempotency conflict")
		}

		route := fmt.Sprintf("/orders/%d", order.ID)
		expectStatus(t, f.send("GET", route, "", "", "", other), 404)
		expectStatus(t, f.send("GET", route, "", "", "", nil), 401)
		detail := f.send("GET", route, "", "", "", owner)
		expectStatus(t, detail, 200)
		if detail.Body.String() != result.Body.String() {
			t.Fatal("unexpected owner detail")
		}
		list := f.send("GET", "/orders?limit=1", "", "", "", owner)
		expectStatus(t, list, 200)
		page := decodeResponse[orderPage](t, list)
		if len(page.Orders) != 1 || page.Orders[0].ID != order.ID || strings.Contains(list.Body.String(), `"keys"`) || strings.Contains(list.Body.String(), order.Items[0].Keys[0]) {
			t.Fatal("order list has unexpected fields")
		}
		otherList := f.send("GET", "/orders", "", "", "", other)
		expectStatus(t, otherList, 200)
		if !strings.Contains(otherList.Body.String(), `"orders":[]`) {
			t.Fatal("order list leaked across owners")
		}

		for _, tc := range []struct {
			sql, state string
			args       []any
		}{
			{"UPDATE digital_keys SET order_item_id=$1 WHERE code=$2", "23503", []any{order.Items[1].ID, legacy}},
			{"UPDATE digital_keys SET allocated_at=NULL WHERE order_item_id=$1", "23514", []any{order.Items[0].ID}},
		} {
			_, err := f.pool.Exec(f.ctx, tc.sql, tc.args...)
			pgErr, ok := err.(*pgconn.PgError)
			if !ok || pgErr.Code != tc.state {
				t.Fatal("expected key assignment constraint to reject the update")
			}
		}
	})

	t.Run("price and stock conflicts have an updated quote without allocating", func(t *testing.T) {
		id, _ := f.offer(t, "conflict", 0, 900, 1)
		result := f.checkout(owner, "conflict", item(id, 2, 1000), item(9007199254740991, 1, 100))
		expectStatus(t, result, 409)
		reject := decodeResponse[checkoutConflict](t, result)
		if len(reject.Conflicts) != 3 || reject.Conflicts[0].Code != "price_changed" || *reject.Conflicts[0].CurrentPriceCents != 900 ||
			reject.Conflicts[1].Code != "insufficient_stock" || reject.Conflicts[2].Code != "offer_not_found" ||
			reject.Quote.CanCheckout || reject.Quote.Items[0].Offer.AvailableQuantity != 1 ||
			strings.Contains(result.Body.String(), "-key-") {
			t.Fatal("unexpected conflict details")
		}
		f.count(t, 1, "SELECT count(*) FROM digital_keys WHERE offer_id=$1 AND allocated_at IS NULL", id)
		f.count(t, 0, "SELECT count(*) FROM orders WHERE user_id=$1 AND idempotency_key='conflict'", user)
		priceOnly := f.checkout(owner, "new-price", item(id, 1, 800))
		expectStatus(t, priceOnly, 409)
		if reject := decodeResponse[checkoutConflict](t, priceOnly); reject.Quote.TotalCents != 900 || len(reject.Conflicts) != 1 {
			t.Fatal("price-only quote should include live total")
		}
	})

	t.Run("rollback on allocation count mismatch", func(t *testing.T) {
		first, _ := f.offer(t, "rollback-first", 0, 400, 1)
		second, _ := f.offer(t, "rollback-second", 0, 500, 1)
		// Suppress the second UPDATE without raising, exercising the affected row check.
		f.exec(t, `CREATE FUNCTION order_test_skip_key() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RETURN NULL; END $$`)
		t.Cleanup(func() { f.exec(t, "DROP FUNCTION order_test_skip_key() CASCADE") })
		f.exec(t, fmt.Sprintf(`
CREATE TRIGGER order_test_skip_key BEFORE UPDATE OF order_item_id ON digital_keys
FOR EACH ROW WHEN (NEW.offer_id = %d) EXECUTE FUNCTION order_test_skip_key()
`, second))
		response := f.checkout(owner, "rollback", item(first, 1, 400), item(second, 1, 500))
		expectStatus(t, response, 500)
		if strings.Contains(response.Body.String(), "key-") {
			t.Fatal("failure leaked keys")
		}
		f.count(t, 0, "SELECT count(*) FROM orders WHERE user_id=$1 AND idempotency_key='rollback'", user)
		f.count(t, 0, "SELECT count(*) FROM order_items WHERE offer_id IN ($1,$2)", first, second)
		f.count(t, 2, "SELECT count(*) FROM digital_keys WHERE offer_id IN ($1,$2) AND allocated_at IS NULL AND order_item_id IS NULL", first, second)
		f.exec(t, "DROP TRIGGER order_test_skip_key ON digital_keys")
		expectStatus(t, f.checkout(owner, "rollback", item(first, 1, 400), item(second, 1, 500)), 201)
	})

	pair := func(first, second func() *httptest.ResponseRecorder) [2]*httptest.ResponseRecorder {
		start := make(chan struct{})
		results := make(chan *httptest.ResponseRecorder, 2)
		for _, call := range []func() *httptest.ResponseRecorder{first, second} {
			go func() { <-start; results <- call() }()
		}
		close(start)
		return [2]*httptest.ResponseRecorder{<-results, <-results}
	}
	t.Run("customers competing for the last key", func(t *testing.T) {
		id, _ := f.offer(t, "last-key", 0, 150, 1)
		results := pair(func() *httptest.ResponseRecorder { return f.checkout(owner, "compete", item(id, 1, 150)) },
			func() *httptest.ResponseRecorder { return f.checkout(other, "compete", item(id, 1, 150)) })
		if results[0].Code == 409 {
			results[0], results[1] = results[1], results[0]
		}
		expectStatus(t, results[0], 201)
		expectStatus(t, results[1], 409)
		if reject := decodeResponse[checkoutConflict](t, results[1]); len(reject.Conflicts) != 1 || reject.Conflicts[0].Code != "insufficient_stock" {
			t.Fatal("unexpected last-key conflict")
		}
		f.count(t, 1, "SELECT count(*) FROM digital_keys WHERE offer_id=$1 AND order_item_id IS NOT NULL", id)
	})
	t.Run("concurrent duplicate requests return one order", func(t *testing.T) {
		id, _ := f.offer(t, "duplicate", 0, 250, 1)
		call := func() *httptest.ResponseRecorder { return f.checkout(owner, "duplicate", item(id, 1, 250)) }
		results := pair(call, call)
		if results[0].Code == 200 {
			results[0], results[1] = results[1], results[0]
		}
		expectStatus(t, results[0], 201)
		expectStatus(t, results[1], 200)
		if results[0].Body.String() != results[1].Body.String() {
			t.Fatal("concurrent retry had a different order")
		}
		f.count(t, 1, "SELECT count(*) FROM orders WHERE user_id=$1 AND idempotency_key='duplicate'", user)
	})
	t.Run("distinct purchases receive distinct keys and paginated order history", func(t *testing.T) {
		id, _ := f.offer(t, "two-keys", 0, 350, 2)
		results := pair(func() *httptest.ResponseRecorder { return f.checkout(owner, "same-key-other-user", item(id, 1, 350)) },
			func() *httptest.ResponseRecorder { return f.checkout(other, "same-key-other-user", item(id, 1, 350)) })
		expectStatus(t, results[0], 201)
		expectStatus(t, results[1], 201)
		a := decodeResponse[orderDetail](t, results[0])
		b := decodeResponse[orderDetail](t, results[1])
		if a.ID == b.ID || len(a.Items[0].Keys) != 1 || len(b.Items[0].Keys) != 1 || a.Items[0].Keys[0] == b.Items[0].Keys[0] {
			t.Fatal("distinct purchases shared an order or key")
		}
		first := f.send("GET", "/orders?limit=1&page=1", "", "", "", owner)
		second := f.send("GET", "/orders?limit=1&page=2", "", "", "", owner)
		expectStatus(t, first, 200)
		expectStatus(t, second, 200)
		p1, p2 := decodeResponse[orderPage](t, first), decodeResponse[orderPage](t, second)
		if !p1.HasMore || len(p1.Orders) != 1 || len(p2.Orders) != 1 || p1.Orders[0].ID == p2.Orders[0].ID {
			t.Fatal("invalid pagination")
		}
	})
}
