package auth

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
)

func TestEmailValidation(t *testing.T) {
	for _, test := range []struct {
		input string
		want  string
	}{
		{"  Alice+DEMO@Example.TEST  ", "alice+demo@example.test"},
		{"a@sub.example.test", "a@sub.example.test"},
		{"Alice <alice@example.test>", ""},
		{"alice@example", ""},
		{"alice@-example.test", ""},
		{"alice@example..test", ""},
		{"alice..test@example.test", ""},
		{"\"a@b\"@example.test", ""},
		{"álîce@example.test", ""},
		{strings.Repeat("a", 65) + "@example.test", ""},
	} {
		got, valid := normalizeEmail(test.input)
		if got != test.want || valid != (test.want != "") {
			t.Errorf("normalizeEmail(%q) = %q, %t", test.input, got, valid)
		}
	}
}

func TestPasswordValidationAndHashing(t *testing.T) {
	if validPassword(strings.Repeat("é", 11)) || !validPassword(strings.Repeat("é", 12)) ||
		!validPassword(strings.Repeat("a", 128)) || validPassword(strings.Repeat("é", 65)) {
		t.Fatal("password bounds do not respect characters and bytes")
	}

	const password = "test only password"
	first, err := hashPassword(password)
	if err != nil {
		t.Fatal("could not hash password")
	}
	second, err := hashPassword(password)
	if err != nil || first == second || !strings.HasPrefix(first, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Fatal("expected independent Argon2id hashes")
	}
	for _, encoded := range []string{first, second} {
		match, err := verifyPassword(password, encoded)
		if err != nil || !match {
			t.Fatal("correct password did not verify")
		}
		match, err = verifyPassword(password+"!", encoded)
		if err != nil || match {
			t.Fatal("incorrect password verified")
		}
	}
	corrupted := strings.Replace(first, "m=19456", "m=1000000000", 1)
	if match, err := verifyPassword(password, corrupted); err == nil || match {
		t.Fatal("invalid Argon2 parameters were accepted")
	}
}

func TestCookieAndOriginConfiguration(t *testing.T) {
	auth, err := New(nil, "https://KEYFRAME.example:443", "", false)
	if err != nil {
		t.Fatal(err)
	}
	if auth.origin != "https://keyframe.example" {
		t.Fatal("default HTTPS origin was not normalized")
	}

	issued, err := newSession()
	if err != nil {
		t.Fatal("could not issue session")
	}
	response := httptest.NewRecorder()
	auth.setCookie(response, issued.token, issued.expiresAt, int(sessionLifetime/time.Second))
	cookie := response.Result().Cookies()[0]
	if cookie.Name != "__Host-keyframe_session" || !cookie.Secure || !cookie.HttpOnly ||
		cookie.SameSite != http.SameSiteLaxMode || cookie.Path != "/" || cookie.Domain != "" ||
		cookie.MaxAge != 604800 {
		t.Fatal("unexpected HTTPS session cookie attributes")
	}
	for _, input := range []struct{ origin, secure string }{
		{"https://example.test", "false"},
		{"https://example.test/path", "true"},
		{"https://example.test:99999", "true"},
		{"http://127.0.0.1:5173", "maybe"},
	} {
		if _, err := New(nil, input.origin, input.secure, false); err == nil {
			t.Errorf("accepted invalid auth configuration for %s", input.origin)
		}
	}
}

func TestSameOrigin(t *testing.T) {
	auth := &Auth{origin: "https://keyframe.example"}
	handler := auth.SameOrigin(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	for _, test := range []struct {
		name, method string
		origins      []string
		status       int
	}{
		{"same origin", http.MethodPost, []string{auth.origin}, http.StatusNoContent},
		{"safe method", http.MethodGet, nil, http.StatusNoContent},
		{"missing origin", http.MethodPost, nil, http.StatusForbidden},
		{"opaque origin", http.MethodPost, []string{"null"}, http.StatusForbidden},
		{"sibling", http.MethodDelete, []string{"https://other.example"}, http.StatusForbidden},
		{"suffix", http.MethodPost, []string{auth.origin + ".evil.test"}, http.StatusForbidden},
		{"different scheme", http.MethodPost, []string{"http://keyframe.example"}, http.StatusForbidden},
		{"different port", http.MethodPatch, []string{auth.origin + ":8080"}, http.StatusForbidden},
		{"multiple headers", http.MethodPost, []string{auth.origin, auth.origin}, http.StatusForbidden},
	} {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(test.method, "/api/auth/login", nil)
			for _, origin := range test.origins {
				request.Header.Add("Origin", origin)
			}
			request.Host = "forged.example"
			request.Header.Set("X-Forwarded-Host", "forged.example")
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != test.status {
				t.Fatalf("got %d, want %d", response.Code, test.status)
			}
		})
	}
}

func TestAuthRequestLimits(t *testing.T) {
	auth, err := New(nil, "http://127.0.0.1:5173", "false", false)
	if err != nil {
		t.Fatal(err)
	}
	router := chi.NewRouter()
	auth.Mount(router)
	for _, test := range []struct {
		path, mediaType, body string
		status                int
	}{
		{"/auth/login", "text/plain", "{}", http.StatusUnsupportedMediaType},
		{"/auth/login", "application/json", strings.Repeat("x", maxBodyBytes+1), http.StatusRequestEntityTooLarge},
		{"/auth/login", "application/json", `{"email":"e@example.test"}{}`, http.StatusBadRequest},
		{"/auth/login", "application/json", `{"extra":true}`, http.StatusBadRequest},
		{"/auth/login", "application/json", "null", http.StatusBadRequest},
		{"/auth/logout", "", strings.Repeat("x", maxBodyBytes+1), http.StatusRequestEntityTooLarge},
	} {
		request := httptest.NewRequest(http.MethodPost, test.path, strings.NewReader(test.body))
		request.Header.Set("Content-Type", test.mediaType)
		request.Header.Set("Origin", auth.origin)
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		if response.Code != test.status {
			t.Fatalf("%s: got %d, want %d", test.path, response.Code, test.status)
		}
	}

	for i := 0; i < 6; i++ {
		request := httptest.NewRequest(http.MethodPost, "/auth/register", strings.NewReader("{}"))
		request.Header.Set("Origin", auth.origin)
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("X-Forwarded-For", "192.0.2."+strconv.Itoa(i+1))
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		if i < 5 && response.Code != http.StatusBadRequest {
			t.Fatalf("attempt %d should reach registration validation", i)
		}
		if i == 5 && (response.Code != http.StatusTooManyRequests || response.Header().Get("Retry-After") == "") {
			t.Fatal("registration rate limit was not enforced")
		}
	}
}

func TestRateLimiterBoundsAndExpiry(t *testing.T) {
	now := time.Now()
	limiter := newRateLimiter(2, 1)
	if limiter.take("first", now) != 0 || limiter.take("first", now) != 0 ||
		limiter.take("first", now) != limitWindow {
		t.Fatal("rate limit did not enforce the window")
	}
	if limiter.take("second", now) <= 0 || len(limiter.entries) != 1 {
		t.Fatal("rate limiter exceeded its peer capacity")
	}
	if limiter.take("second", now.Add(limitWindow)) != 0 || len(limiter.entries) != 1 {
		t.Fatal("rate limiter did not reclaim the expired peer")
	}
	if peerAddress("[2001:db8:0:1::1]:1000") != peerAddress("[2001:db8:0:1::2]:2000") {
		t.Fatal("IPv6 rotation within the same /64 should share one rate limit")
	}
}
