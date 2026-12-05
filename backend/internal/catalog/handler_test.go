package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
)

type testRepository struct {
	listFunc    func(context.Context, listOptions) (productPage, error)
	getFunc     func(context.Context, string) (productDetail, error)
	filtersFunc func(context.Context) (productFilters, error)
}

func (repo testRepository) list(ctx context.Context, options listOptions) (productPage, error) {
	return repo.listFunc(ctx, options)
}

func (repo testRepository) get(ctx context.Context, slug string) (productDetail, error) {
	return repo.getFunc(ctx, slug)
}

func (repo testRepository) filters(ctx context.Context) (productFilters, error) {
	return repo.filtersFunc(ctx)
}

func (repo testRepository) popularSearches(context.Context) ([]string, error) {
	return []string{"Neon Harbor"}, nil
}

func TestListParameters(t *testing.T) {
	router := chi.NewRouter()
	mount(router, testRepository{listFunc: func(ctx context.Context, options listOptions) (productPage, error) {
		if _, ok := ctx.Deadline(); !ok {
			t.Error("catalog query has no deadline")
		}
		if options.query != "Neon" || options.sort != "relevance" || !options.defaultSort {
			t.Errorf("unexpected search options: %+v", options)
		}
		if !reflect.DeepEqual(options.platforms, []string{"steam", "gog"}) ||
			!reflect.DeepEqual(options.regions, []string{"EU", "GLOBAL"}) {
			t.Errorf("unexpected platform or region filters: %+v", options)
		}
		if options.page != 2 || options.limit != 5 || options.minPrice == nil || *options.minPrice != 100 ||
			options.maxPrice == nil || *options.maxPrice != 2500 {
			t.Errorf("unexpected numeric options: %+v", options)
		}
		return productPage{Products: []ProductSummary{}, Page: options.page, Limit: options.limit, Total: 8}, nil
	}})

	response := request(t, router, "/products?q=+Neon+&platform=Steam&platform=gog&region=eu&region=GLOBAL&page=2&limit=5&min_price=100&max_price=2500", http.StatusOK)
	if got := response.Body.String(); got != "{\"products\":[],\"page\":2,\"limit\":5,\"total\":8}\n" {
		t.Errorf("unexpected page JSON: %s", got)
	}
}

func TestInvalidCatalogRequests(t *testing.T) {
	router := chi.NewRouter()
	// A validation failure must never reach the repository.
	mount(router, testRepository{})
	for _, target := range []string{
		"/products?page=0", "/products?page=2147483648", "/products?limit=101",
		"/products?limit=2&limit=3", "/products?min_price=-1", "/products?max_price=1.99",
		"/products?min_price=900&max_price=100", "/products?sort=random",
		"/products?platform=", "/products?region=long-region", "/products?region=%00",
		"/products?q=%FF", "/products?q=%00", "/products?q=%zz", "/products?q=" + strings.Repeat("a", 201),
		"/products?unsupported=1", "/products/Invalid_Slug",
	} {
		t.Run(target, func(t *testing.T) {
			response := request(t, router, target, http.StatusBadRequest)
			if !strings.Contains(response.Body.String(), "\"error\":") {
				t.Errorf("expected a JSON error: %s", response.Body)
			}
		})
	}
}

func TestCatalogDetailsAndFiltersRouting(t *testing.T) {
	router := chi.NewRouter()
	mount(router, testRepository{
		getFunc: func(_ context.Context, slug string) (productDetail, error) {
			if slug != "missing" {
				t.Errorf("unexpected slug %q", slug)
			}
			return productDetail{}, pgx.ErrNoRows
		},
		filtersFunc: func(context.Context) (productFilters, error) {
			return productFilters{Platforms: []string{}, Regions: []string{}}, nil
		},
	})
	request(t, router, "/products/missing", http.StatusNotFound)
	if got := getJSON[[]string](t, router, "/products/popular-searches"); !reflect.DeepEqual(got, []string{"Neon Harbor"}) {
		t.Fatal(got)
	}
	response := request(t, router, "/products/filters", http.StatusOK)
	if got := response.Body.String(); got != "{\"platforms\":[],\"regions\":[]}\n" {
		t.Errorf("unexpected filter JSON: %s", got)
	}
}

func TestCatalogStoreErrors(t *testing.T) {
	for _, test := range []struct {
		err    error
		status int
	}{
		{errors.New("private database error"), http.StatusInternalServerError},
		{context.DeadlineExceeded, http.StatusGatewayTimeout},
	} {
		t.Run(http.StatusText(test.status), func(t *testing.T) {
			router := chi.NewRouter()
			mount(router, testRepository{listFunc: func(context.Context, listOptions) (productPage, error) {
				return productPage{}, test.err
			}})
			response := request(t, router, "/products", test.status)
			if strings.Contains(response.Body.String(), test.err.Error()) {
				t.Errorf("response leaked a database error: %s", response.Body)
			}
		})
	}
}

func request(t *testing.T, handler http.Handler, target string, status int) *httptest.ResponseRecorder {
	t.Helper()
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, target, nil))
	if response.Code != status || response.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("GET %s: got status %d and %s, expected JSON with status %d: %s",
			target, response.Code, response.Header().Get("Content-Type"), status, response.Body)
	}
	return response
}

func getJSON[T any](t *testing.T, handler http.Handler, target string) T {
	t.Helper()
	response := request(t, handler, target, http.StatusOK)
	var result T
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode %s: %v", target, err)
	}
	return result
}
