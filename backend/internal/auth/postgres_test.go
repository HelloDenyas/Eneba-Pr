package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestAuthPostgres(t *testing.T) {
	dsn := os.Getenv("AUTH_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set AUTH_TEST_DATABASE_URL to a disposable database with migrations applied")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal("invalid authentication test database configuration")
	}
	t.Cleanup(pool.Close)

	const origin = "http://127.0.0.1:5173"
	auth, err := New(pool, origin, "false", false)
	if err != nil {
		t.Fatal(err)
	}
	router := chi.NewRouter()
	router.Route("/api", auth.Mount)
	router.With(auth.RequireUser).Get("/protected", func(w http.ResponseWriter, r *http.Request) {
		user, ok := UserFromContext(r.Context())
		if !ok || user.ID <= 0 {
			t.Error("middleware did not attach the authenticated user")
		}
		w.WriteHeader(http.StatusNoContent)
	})

	prefix := "auth-test-" + strconv.FormatInt(time.Now().UnixNano(), 10)
	email := prefix + "@example.test"
	rollbackEmail := prefix + "-rollback@example.test"
	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := pool.Exec(cleanupCtx, "DELETE FROM users WHERE email = ANY($1)", []string{email, rollbackEmail}); err != nil {
			t.Error("could not clean up test users")
		}
	})
	const password = "only a test password"

	send := func(t *testing.T, method, path, source string, body []byte, cookie *http.Cookie, status int) *httptest.ResponseRecorder {
		t.Helper()
		request := httptest.NewRequest(method, path, strings.NewReader(string(body)))
		if source != "" {
			request.Header.Set("Origin", source)
		}
		if body != nil {
			request.Header.Set("Content-Type", "application/json")
		}
		if cookie != nil {
			request.AddCookie(cookie)
		}
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		if response.Code != status || response.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s %s: got status %d, want %d with no-store", method, path, response.Code, status)
		}
		return response
	}
	body := func(address, pass string) []byte {
		data, err := json.Marshal(credentials{Email: address, Password: pass})
		if err != nil {
			t.Fatal("could not encode fixture credentials")
		}
		return data
	}
	userResponse := func(t *testing.T, response *httptest.ResponseRecorder) User {
		t.Helper()
		var fields map[string]json.RawMessage
		var user User
		if err := json.Unmarshal(response.Body.Bytes(), &fields); err != nil || len(fields) != 2 ||
			fields["id"] == nil || fields["email"] == nil {
			t.Fatal("expected only the public id and email fields")
		}
		if err := json.Unmarshal(response.Body.Bytes(), &user); err != nil || user.ID <= 0 || user.Email != email {
			t.Fatal("unexpected authenticated user")
		}
		return user
	}
	sessionCookie := func(t *testing.T, response *httptest.ResponseRecorder) *http.Cookie {
		t.Helper()
		cookies := response.Result().Cookies()
		if len(cookies) != 1 {
			t.Fatal("expected exactly one session cookie")
		}
		cookie := cookies[0]
		raw, err := tokenEncoding.DecodeString(cookie.Value)
		if err != nil || len(raw) != 32 || cookie.MaxAge != 604800 || cookie.Name != "keyframe_session" ||
			cookie.SameSite != http.SameSiteLaxMode || !cookie.HttpOnly || cookie.Secure ||
			cookie.Domain != "" || cookie.Path != "/" ||
			time.Until(cookie.Expires) < sessionLifetime-time.Minute || time.Until(cookie.Expires) > sessionLifetime {
			t.Fatal("invalid generated session cookie")
		}
		if strings.Contains(response.Body.String(), cookie.Value) {
			t.Fatal("session token appeared in the response body")
		}
		return cookie
	}

	send(t, http.MethodGet, "/api/auth/me", "", nil, nil, http.StatusUnauthorized)
	send(t, http.MethodGet, "/protected", "", nil, nil, http.StatusUnauthorized)
	send(t, http.MethodPost, "/api/auth/register", "https://evil.example", body(email, password), nil, http.StatusForbidden)
	send(t, http.MethodPost, "/api/auth/login", "", body(email, password), nil, http.StatusForbidden)

	t.Run("rollback if the initial session cannot be stored", func(t *testing.T) {
		if _, err := pool.Exec(ctx, "ALTER TABLE sessions ADD CONSTRAINT auth_test_reject_session CHECK (false) NOT VALID"); err != nil {
			t.Fatal("could not install the test constraint")
		}
		t.Cleanup(func() {
			cleanupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if _, err := pool.Exec(cleanupCtx, "ALTER TABLE sessions DROP CONSTRAINT auth_test_reject_session"); err != nil {
				t.Error("could not remove the test constraint")
			}
		})
		failed := send(t, http.MethodPost, "/api/auth/register", origin, body(rollbackEmail, password), nil, http.StatusInternalServerError)
		var count int
		err := pool.QueryRow(ctx, "SELECT count(*) FROM users WHERE email = $1", rollbackEmail).Scan(&count)
		if err != nil || count != 0 || len(failed.Result().Cookies()) != 0 {
			t.Fatal("registration persisted a partial account or issued a cookie")
		}
	})

	register := send(t, http.MethodPost, "/api/auth/register", origin, body("  "+strings.ToUpper(email)+"  ", password), nil, http.StatusCreated)
	user := userResponse(t, register)
	initialCookie := sessionCookie(t, register)
	initialHash := auth.sessionHash(cookieRequest(initialCookie))
	if initialHash == nil {
		t.Fatal("new session cookie could not be decoded")
	}
	var storedPasswordHash string
	var storedTokenHash []byte
	err = pool.QueryRow(ctx, "SELECT u.password_hash, s.token_hash FROM users u JOIN sessions s ON s.user_id = u.id WHERE u.id = $1", user.ID).
		Scan(&storedPasswordHash, &storedTokenHash)
	if err != nil || !strings.HasPrefix(storedPasswordHash, "$argon2id$") || storedPasswordHash == password ||
		string(storedTokenHash) != string(initialHash[:]) {
		t.Fatal("credential storage did not use the expected hashes")
	}
	send(t, http.MethodPost, "/api/auth/register", origin, body(email, password), nil, http.StatusConflict)
	userResponse(t, send(t, http.MethodGet, "/api/auth/me", "", nil, initialCookie, http.StatusOK))
	protected := httptest.NewRecorder()
	router.ServeHTTP(protected, cookieRequest(initialCookie))
	if protected.Code != http.StatusNoContent {
		t.Fatal("reusable middleware rejected an active session")
	}

	wrong := send(t, http.MethodPost, "/api/auth/login", origin, body(email, "different test password"), nil, http.StatusUnauthorized)
	unknown := send(t, http.MethodPost, "/api/auth/login", origin, body(prefix+"-unknown@example.test", password), nil, http.StatusUnauthorized)
	if wrong.Body.String() != unknown.Body.String() || len(wrong.Result().Cookies()) != 0 ||
		len(unknown.Result().Cookies()) != 0 {
		t.Fatal("invalid credentials responses differ or issued a cookie")
	}

	login := send(t, http.MethodPost, "/api/auth/login", origin, body(email, password), initialCookie, http.StatusOK)
	userResponse(t, login)
	current := sessionCookie(t, login)
	if current.Value == initialCookie.Value {
		t.Fatal("login did not rotate the token")
	}
	send(t, http.MethodGet, "/api/auth/me", "", nil, initialCookie, http.StatusUnauthorized)
	userResponse(t, send(t, http.MethodGet, "/api/auth/me", "", nil, current, http.StatusOK))

	other := sessionCookie(t, send(t, http.MethodPost, "/api/auth/login", origin, body(email, password), nil, http.StatusOK))
	send(t, http.MethodPost, "/api/auth/logout", "https://evil.example", nil, current, http.StatusForbidden)
	userResponse(t, send(t, http.MethodGet, "/api/auth/me", "", nil, current, http.StatusOK))
	logout := send(t, http.MethodPost, "/api/auth/logout", origin, nil, current, http.StatusNoContent)
	cleared := logout.Result().Cookies()
	if len(cleared) != 1 || cleared[0].MaxAge != -1 || cleared[0].Value != "" || cleared[0].Name != current.Name {
		t.Fatal("logout did not expire the session cookie")
	}
	send(t, http.MethodGet, "/api/auth/me", "", nil, current, http.StatusUnauthorized)
	send(t, http.MethodPost, "/api/auth/logout", origin, nil, nil, http.StatusNoContent)
	userResponse(t, send(t, http.MethodGet, "/api/auth/me", "", nil, other, http.StatusOK))

	otherHash := auth.sessionHash(cookieRequest(other))
	if otherHash == nil {
		t.Fatal("second session could not be decoded")
	}
	tag, err := pool.Exec(ctx, `
UPDATE sessions
SET created_at = now() - INTERVAL '2 days', expires_at = now() - INTERVAL '1 day'
WHERE token_hash = $1
`, otherHash[:])
	if err != nil || tag.RowsAffected() != 1 {
		t.Fatal("could not expire the test session")
	}
	send(t, http.MethodGet, "/api/auth/me", "", nil, other, http.StatusUnauthorized)
}

func cookieRequest(cookie *http.Cookie) *http.Request {
	request := httptest.NewRequest(http.MethodGet, "/protected", nil)
	request.AddCookie(cookie)
	return request
}

func TestExpiredSessionCleanupPostgres(t *testing.T) {
	dsn := os.Getenv("AUTH_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set AUTH_TEST_DATABASE_URL to a disposable database with migrations applied")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal("invalid authentication test database configuration")
	}
	defer pool.Close()
	email := "cleanup-" + strconv.FormatInt(time.Now().UnixNano(), 10) + "@example.test"
	var userID int64
	if err := pool.QueryRow(ctx, "INSERT INTO users (email, password_hash) VALUES ($1,'unused') RETURNING id", email).Scan(&userID); err != nil {
		t.Fatal("could not create fixture user")
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if _, err := pool.Exec(cleanup, "DELETE FROM users WHERE id=$1", userID); err != nil {
			t.Error("could not clean up fixture user")
		}
	}()
	if _, err := pool.Exec(ctx, `
INSERT INTO sessions(token_hash,user_id,created_at,expires_at)
SELECT sha256(convert_to($1 || n::text,'UTF8')), $2,
       now()-interval '10 days',
       CASE WHEN n <= 501 THEN now()-interval '2 days' ELSE now()+interval '1 day' END
FROM generate_series(1,502) AS n
`, email, userID); err != nil {
		t.Fatal("could not create fixture sessions")
	}

	service := &Auth{pool: pool}
	check := func(wantExpired int) {
		t.Helper()
		var expired, active int
		if err := pool.QueryRow(ctx, "SELECT count(*) FILTER (WHERE expires_at <= now()), count(*) FILTER (WHERE expires_at > now()) FROM sessions WHERE user_id=$1", userID).Scan(&expired, &active); err != nil || expired != wantExpired || active != 1 {
			t.Fatalf("got %d expired and %d active sessions", expired, active)
		}
	}
	service.cleanExpiredSessions(ctx)
	check(1)
	service.cleanExpiredSessions(ctx)
	check(1)
	service.nextCleanup.Store(0)
	service.cleanExpiredSessions(ctx)
	check(0)
}
