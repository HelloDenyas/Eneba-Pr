package auth

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/HelloDenyas/Eneba-Pr/backend/internal/httpjson"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Auth owns the session configuration and per-process authentication limits.
type Auth struct {
	pool          *pgxpool.Pool
	origin        string
	cookieName    string
	secure        bool
	renderIngress bool
	nextCleanup   atomic.Int64
	dummyHash     string
	hashSlots     chan struct{}
	registerLimit *rateLimiter
	loginLimit    *rateLimiter
}

// New configures auth for a single browser-facing origin.
func New(pool *pgxpool.Pool, origin, cookieSecure string, renderIngress bool) (*Auth, error) {
	if origin == "" {
		origin = "http://127.0.0.1:5173"
	}
	parsed, err := url.Parse(origin)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") ||
		parsed.Hostname() == "" || parsed.User != nil || origin != parsed.Scheme+"://"+parsed.Host ||
		strings.ContainsAny(parsed.Host, "%, ") || strings.HasSuffix(parsed.Host, ":") {
		return nil, errors.New("AUTH_ORIGIN must be an HTTP or HTTPS origin without a path")
	}
	if port := parsed.Port(); port != "" {
		number, err := strconv.ParseUint(port, 10, 16)
		if err != nil || number == 0 || strconv.FormatUint(number, 10) != port {
			return nil, errors.New("AUTH_ORIGIN has an invalid port")
		}
	}
	secure := parsed.Scheme == "https"
	if cookieSecure != "" {
		secure, err = strconv.ParseBool(cookieSecure)
		if err != nil {
			return nil, errors.New("AUTH_COOKIE_SECURE must be a boolean")
		}
	}
	if parsed.Scheme == "https" && !secure {
		return nil, errors.New("AUTH_COOKIE_SECURE must be enabled for an HTTPS AUTH_ORIGIN")
	}
	cookieName := "keyframe_session"
	if secure {
		cookieName = "__Host-" + cookieName
	}

	// Browsers serialize origins with lowercase hosts and omit default ports.
	host := strings.ToLower(parsed.Host)
	if (parsed.Scheme == "http" && parsed.Port() == "80") || (parsed.Scheme == "https" && parsed.Port() == "443") {
		host = host[:strings.LastIndex(host, ":")]
	}
	dummyHash, err := hashPassword("")
	if err != nil {
		return nil, errors.New("could not initialize authentication")
	}
	return &Auth{
		pool: pool, origin: parsed.Scheme + "://" + host, cookieName: cookieName, secure: secure,
		renderIngress: renderIngress, dummyHash: dummyHash, hashSlots: make(chan struct{}, 4),
		registerLimit: newRateLimiter(5, 4096), loginLimit: newRateLimiter(10, 4096),
	}, nil
}

// SameOrigin rejects mutations without the exact configured Origin.
func (a *Auth) SameOrigin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
		default:
			origins := r.Header.Values("Origin")
			if len(origins) != 1 || origins[0] != a.origin {
				httpjson.Error(w, http.StatusForbidden, "request origin is not allowed")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

type userContextKey struct{}

// UserFromContext returns the authenticated user set by RequireUser.
func UserFromContext(ctx context.Context) (User, bool) {
	user, ok := ctx.Value(userContextKey{}).(User)
	return user, ok
}

// RequireUser rejects requests without an active session and provides the user to the next handler.
func (a *Auth) RequireUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hash := a.sessionHash(r)
		if hash == nil {
			httpjson.Error(w, http.StatusUnauthorized, "authentication required")
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
		user, err := a.findSessionUser(ctx, *hash)
		cancel()
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			httpjson.Error(w, http.StatusUnauthorized, "authentication required")
		case err != nil:
			authFailure(w, err)
		default:
			w.Header().Set("Cache-Control", "no-store")
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), userContextKey{}, user)))
		}
	})
}
