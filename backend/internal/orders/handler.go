package orders

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"time"

	"github.com/HelloDenyas/Eneba-Pr/backend/internal/auth"
	"github.com/HelloDenyas/Eneba-Pr/backend/internal/cart"
	"github.com/HelloDenyas/Eneba-Pr/backend/internal/httpjson"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	keyPattern      = regexp.MustCompile(`^[A-Za-z0-9._-]{1,128}$`)
	positiveInteger = regexp.MustCompile(`^[1-9][0-9]*$`)
	errInvalidItems = errors.New("invalid checkout items")
)

type purchaseItem struct {
	OfferID            int64 `json:"offerId"`
	Quantity           int   `json:"quantity"`
	AcceptedPriceCents int32 `json:"acceptedPriceCents"`
}

// Mount registers authenticated checkout and order history routes.
func Mount(router chi.Router, pool *pgxpool.Pool, service *auth.Auth) {
	s := store{pool: pool}
	router.With(service.RequireUser, service.SameOrigin, requireExpectedAccount).Post("/checkout", s.checkoutHTTP)
	router.With(service.RequireUser, requireExpectedAccount).Get("/orders", s.listHTTP)
	router.With(service.RequireUser, requireExpectedAccount).Get("/orders/{id}", s.detailHTTP)
}

// An optional account precondition prevents browser tabs with an older session
// snapshot from buying or reading orders under a newly signed-in account.
func requireExpectedAccount(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		values := r.Header.Values("X-Expected-Account-ID")
		user, _ := auth.UserFromContext(r.Context())
		if len(values) != 0 && (len(values) != 1 || values[0] != strconv.FormatInt(user.ID, 10)) {
			httpjson.Write(w, http.StatusForbidden, map[string]string{
				"error": "the current session belongs to a different account", "code": "account_changed",
			})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s store) checkoutHTTP(w http.ResponseWriter, r *http.Request) {
	keys := r.Header.Values("Idempotency-Key")
	if len(keys) != 1 || !keyPattern.MatchString(keys[0]) {
		httpjson.Error(w, http.StatusBadRequest, "a valid Idempotency-Key header is required")
		return
	}
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		httpjson.Error(w, http.StatusUnsupportedMediaType, "expected application/json")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	items, err := decodePurchase(r.Body)
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			httpjson.Error(w, http.StatusRequestEntityTooLarge, "checkout request is too large")
		} else {
			httpjson.Error(w, http.StatusBadRequest, "expected 1 to 50 distinct offers with quantities from 1 to 10 and positive accepted prices in cents")
		}
		return
	}
	user, _ := auth.UserFromContext(r.Context())
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	id, replay, err := s.purchase(ctx, user.ID, keys[0], items)
	var rejected *checkoutConflict
	switch {
	case errors.Is(err, errKeyReused):
		httpjson.Write(w, http.StatusConflict, map[string]string{
			"error": "idempotency key was already used with a different request", "code": "idempotency_key_reused",
		})
		return
	case errors.As(err, &rejected):
		httpjson.Write(w, http.StatusConflict, rejected)
		return
	case err != nil:
		queryFailure(w, err)
		return
	}

	// Read keys only after the purchase transaction has committed.
	order, err := s.detail(ctx, user.ID, id)
	if err != nil {
		queryFailure(w, err)
		return
	}
	status := http.StatusCreated
	if replay {
		status = http.StatusOK
	}
	httpjson.Write(w, status, order)
}

func decodePurchase(body io.Reader) ([]purchaseItem, error) {
	decoder := json.NewDecoder(body)
	var rawItems []json.RawMessage
	if err := httpjson.DecodeObject(decoder, map[string]any{"items": &rawItems}); err != nil {
		return nil, err
	}
	if _, err := decoder.Token(); err != io.EOF {
		if err != nil {
			return nil, err
		}
		return nil, errInvalidItems
	}
	if len(rawItems) == 0 || len(rawItems) > cart.MaxLines {
		return nil, errInvalidItems
	}
	items := make([]purchaseItem, 0, len(rawItems))
	seen := make(map[int64]bool, len(rawItems))
	for _, raw := range rawItems {
		var item purchaseItem
		if err := httpjson.DecodeObject(json.NewDecoder(bytes.NewReader(raw)), map[string]any{
			"offerId": &item.OfferID, "quantity": &item.Quantity, "acceptedPriceCents": &item.AcceptedPriceCents,
		}); err != nil {
			return nil, err
		}
		if item.OfferID < 1 || item.OfferID > cart.MaxOfferID || item.Quantity < 1 || item.Quantity > cart.MaxQuantity ||
			item.AcceptedPriceCents < 1 || seen[item.OfferID] {
			return nil, errInvalidItems
		}
		seen[item.OfferID] = true
		items = append(items, item)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].OfferID < items[j].OfferID })
	return items, nil
}

func (s store) listHTTP(w http.ResponseWriter, r *http.Request) {
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil || len(query) > 2 || hasUnknownPageParam(query) {
		httpjson.Error(w, http.StatusBadRequest, "invalid pagination parameters")
		return
	}
	page, validPage := pageParam(query, "page", 1, 10000)
	limit, validLimit := pageParam(query, "limit", 20, 100)
	if !validPage || !validLimit {
		httpjson.Error(w, http.StatusBadRequest, "page must be 1 to 10000 and limit 1 to 100")
		return
	}
	user, _ := auth.UserFromContext(r.Context())
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	result, err := s.list(ctx, user.ID, page, limit)
	if err != nil {
		queryFailure(w, err)
		return
	}
	httpjson.Write(w, http.StatusOK, result)
}

func hasUnknownPageParam(query url.Values) bool {
	for name := range query {
		if name != "page" && name != "limit" {
			return true
		}
	}
	return false
}

func pageParam(query url.Values, name string, fallback, max int) (int, bool) {
	values, exists := query[name]
	if !exists {
		return fallback, true
	}
	if len(values) != 1 || !positiveInteger.MatchString(values[0]) {
		return 0, false
	}
	value, err := strconv.Atoi(values[0])
	return value, err == nil && value <= max
}

func (s store) detailHTTP(w http.ResponseWriter, r *http.Request) {
	rawID := chi.URLParam(r, "id")
	id, err := strconv.ParseInt(rawID, 10, 64)
	if err != nil || !positiveInteger.MatchString(rawID) {
		httpjson.Error(w, http.StatusBadRequest, "invalid order ID")
		return
	}
	user, _ := auth.UserFromContext(r.Context())
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	result, err := s.detail(ctx, user.ID, id)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		httpjson.Error(w, http.StatusNotFound, "order not found")
	case err != nil:
		queryFailure(w, err)
	default:
		httpjson.Write(w, http.StatusOK, result)
	}
}

// Database errors can contain row values. Keep them out of order responses and logs.
func queryFailure(w http.ResponseWriter, err error) {
	if errors.Is(err, context.DeadlineExceeded) {
		httpjson.Error(w, http.StatusGatewayTimeout, "order request timed out")
		return
	}
	httpjson.Error(w, http.StatusInternalServerError, "order request failed")
}
