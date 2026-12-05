package catalog

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/HelloDenyas/Eneba-Pr/backend/internal/httpjson"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type repository interface {
	list(context.Context, listOptions) (productPage, error)
	get(context.Context, string) (productDetail, error)
	filters(context.Context) (productFilters, error)
	popularSearches(context.Context) ([]string, error)
}

// Mount registers the catalog routes on the API router.
func Mount(router chi.Router, pool *pgxpool.Pool) {
	mount(router, store{pool: pool})
}

func mount(router chi.Router, repo repository) {
	router.Get("/products", func(w http.ResponseWriter, r *http.Request) {
		options, err := parseListOptions(r.URL.RawQuery)
		if err != nil {
			httpjson.Error(w, http.StatusBadRequest, err.Error())
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		page, err := repo.list(ctx, options)
		if err != nil {
			httpjson.QueryError(w, err, "catalog")
			return
		}
		httpjson.Write(w, http.StatusOK, page)
	})

	router.Get("/products/filters", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		filters, err := repo.filters(ctx)
		if err != nil {
			httpjson.QueryError(w, err, "catalog")
			return
		}
		httpjson.Write(w, http.StatusOK, filters)
	})

	router.Get("/products/popular-searches", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		titles, err := repo.popularSearches(ctx)
		if err != nil {
			httpjson.QueryError(w, err, "catalog")
			return
		}
		httpjson.Write(w, http.StatusOK, titles)
	})

	router.Get("/products/{slug}", func(w http.ResponseWriter, r *http.Request) {
		slug := chi.URLParam(r, "slug")
		if !slugPattern.MatchString(slug) {
			httpjson.Error(w, http.StatusBadRequest, "invalid product slug")
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		detail, err := repo.get(ctx, slug)
		if errors.Is(err, pgx.ErrNoRows) {
			httpjson.Error(w, http.StatusNotFound, "product not found")
			return
		}
		if err != nil {
			httpjson.QueryError(w, err, "catalog")
			return
		}
		httpjson.Write(w, http.StatusOK, detail)
	})
}
