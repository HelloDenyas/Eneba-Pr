package homepage

import (
	"context"
	"net/http"
	"time"

	"github.com/HelloDenyas/Eneba-Pr/backend/internal/httpjson"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Mount registers the read-only homepage routes on the API router.
func Mount(router chi.Router, pool *pgxpool.Pool) {
	mount(router, store{db: pool})
}

func mount(router chi.Router, store store) {
	router.Route("/homepage", func(home chi.Router) {
		home.Get("/banners", collection(store.banners))
		home.Get("/best-sellers", collection(store.bestSellers))
		home.Get("/deals", collection(store.deals))
	})
}

func collection[T any](load func(context.Context) ([]T, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.RawQuery != "" {
			httpjson.Error(w, http.StatusBadRequest, "homepage endpoints do not accept query parameters")
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		items, err := load(ctx)
		if err != nil {
			httpjson.QueryError(w, err, "homepage")
			return
		}
		httpjson.Write(w, http.StatusOK, items)
	}
}
