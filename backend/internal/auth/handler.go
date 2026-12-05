package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/HelloDenyas/Eneba-Pr/backend/internal/httpjson"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
)

const (
	requestTimeout = 5 * time.Second
	maxBodyBytes   = 4096
)

type credentials struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// Mount registers auth endpoints on the API router.
func (a *Auth) Mount(router chi.Router) {
	router.Route("/auth", func(router chi.Router) {
		router.Use(a.SameOrigin)
		router.Post("/register", a.register)
		router.Post("/login", a.login)
		router.Post("/logout", a.logout)
		router.With(a.RequireUser).Get("/me", func(w http.ResponseWriter, r *http.Request) {
			user, _ := UserFromContext(r.Context())
			httpjson.Write(w, http.StatusOK, user)
		})
	})
}

func (a *Auth) register(w http.ResponseWriter, r *http.Request) {
	if !a.allowAttempt(w, r, a.registerLimit) {
		return
	}
	input := readCredentials(w, r)
	if input == nil {
		return
	}
	email, ok := normalizeEmail(input.Email)
	if !ok {
		httpjson.Error(w, http.StatusBadRequest, "a valid email is required")
		return
	}
	if !validPassword(input.Password) {
		httpjson.Error(w, http.StatusBadRequest, "password must be at least 12 characters and at most 128 bytes")
		return
	}

	if !a.takeHashSlot(w) {
		return
	}
	passwordHash, err := hashPassword(input.Password)
	<-a.hashSlots
	if err != nil {
		authFailure(w, err)
		return
	}
	issued, err := newSession()
	if err != nil {
		authFailure(w, err)
		return
	}
	previous := a.sessionHash(r)
	ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	defer cancel()

	var user User
	err = pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
INSERT INTO users (email, password_hash) VALUES ($1, $2)
ON CONFLICT (email) DO NOTHING
RETURNING id, email
`, email, passwordHash).Scan(&user.ID, &user.Email)
		if err != nil {
			return err
		}
		return insertSession(ctx, tx, user.ID, issued, previous)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		httpjson.Error(w, http.StatusConflict, "email is already registered")
		return
	}
	if err != nil {
		authFailure(w, err)
		return
	}

	a.cleanExpiredSessions(r.Context())
	a.setCookie(w, issued.token, issued.expiresAt, int(sessionLifetime/time.Second))
	httpjson.Write(w, http.StatusCreated, user)
}

func (a *Auth) login(w http.ResponseWriter, r *http.Request) {
	if !a.allowAttempt(w, r, a.loginLimit) {
		return
	}
	input := readCredentials(w, r)
	if input == nil {
		return
	}
	email, ok := normalizeEmail(input.Email)
	if !ok || !validPassword(input.Password) {
		invalidCredentials(w)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	defer cancel()

	var user User
	var passwordHash string
	err := a.pool.QueryRow(ctx, "SELECT id, email, password_hash FROM users WHERE email = $1", email).
		Scan(&user.ID, &user.Email, &passwordHash)
	found := err == nil
	if errors.Is(err, pgx.ErrNoRows) {
		// Unknown accounts still incur an Argon2id verification.
		passwordHash = a.dummyHash
	} else if err != nil {
		authFailure(w, err)
		return
	}

	if !a.takeHashSlot(w) {
		return
	}
	match, err := verifyPassword(input.Password, passwordHash)
	<-a.hashSlots
	if err != nil {
		authFailure(w, err)
		return
	}
	if !found || !match {
		invalidCredentials(w)
		return
	}
	issued, err := newSession()
	if err != nil {
		authFailure(w, err)
		return
	}
	previous := a.sessionHash(r)
	if err := pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		return insertSession(ctx, tx, user.ID, issued, previous)
	}); err != nil {
		authFailure(w, err)
		return
	}

	a.cleanExpiredSessions(r.Context())
	a.setCookie(w, issued.token, issued.expiresAt, int(sessionLifetime/time.Second))
	httpjson.Write(w, http.StatusOK, user)
}

func (a *Auth) logout(w http.ResponseWriter, r *http.Request) {
	if _, ok := readBody(w, r); !ok {
		return
	}
	if hash := a.sessionHash(r); hash != nil {
		ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
		defer cancel()
		if _, err := a.pool.Exec(ctx, "DELETE FROM sessions WHERE token_hash = $1", hash[:]); err != nil {
			authFailure(w, err)
			return
		}
	}
	a.setCookie(w, "", time.Unix(1, 0).UTC(), -1)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}

func readCredentials(w http.ResponseWriter, r *http.Request) *credentials {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		httpjson.Error(w, http.StatusUnsupportedMediaType, "content type must be application/json")
		return nil
	}
	body, ok := readBody(w, r)
	if !ok {
		return nil
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	var input *credentials
	if !utf8.Valid(body) || decoder.Decode(&input) != nil || input == nil || decoder.Decode(new(json.RawMessage)) != io.EOF {
		httpjson.Error(w, http.StatusBadRequest, "invalid authentication request")
		return nil
	}
	return input
}

func readBody(w http.ResponseWriter, r *http.Request) ([]byte, bool) {
	controller := http.NewResponseController(w)
	if controller.SetReadDeadline(time.Now().Add(requestTimeout)) == nil {
		defer func() { _ = controller.SetReadDeadline(time.Time{}) }()
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	if err == nil {
		return body, true
	}

	var tooLarge *http.MaxBytesError
	var networkError net.Error
	switch {
	case errors.As(err, &tooLarge):
		httpjson.Error(w, http.StatusRequestEntityTooLarge, "request body is too large")
	case errors.As(err, &networkError) && networkError.Timeout():
		httpjson.Error(w, http.StatusRequestTimeout, "request body timed out")
	default:
		httpjson.Error(w, http.StatusBadRequest, "invalid authentication request")
	}
	return nil, false
}

func (a *Auth) allowAttempt(w http.ResponseWriter, r *http.Request, limiter *rateLimiter) bool {
	if delay := limiter.take(a.clientAddress(r), time.Now()); delay > 0 {
		seconds := int((delay + time.Second - 1) / time.Second)
		w.Header().Set("Retry-After", strconv.Itoa(seconds))
		httpjson.Error(w, http.StatusTooManyRequests, "too many authentication attempts")
		return false
	}
	return true
}

func (a *Auth) takeHashSlot(w http.ResponseWriter) bool {
	select {
	case a.hashSlots <- struct{}{}:
		return true
	default:
		w.Header().Set("Retry-After", "1")
		httpjson.Error(w, http.StatusTooManyRequests, "authentication is busy")
		return false
	}
}

func invalidCredentials(w http.ResponseWriter) {
	httpjson.Error(w, http.StatusUnauthorized, "invalid email or password")
}

func authFailure(w http.ResponseWriter, err error) {
	// Database and hashing errors may include sensitive inputs. Return a fixed message.
	if errors.Is(err, context.DeadlineExceeded) {
		httpjson.Error(w, http.StatusGatewayTimeout, "auth query timed out")
		return
	}
	httpjson.Error(w, http.StatusInternalServerError, "auth request failed")
}
