package auth

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const renderTestHost = "keyframe.onrender.com"

func TestRenderClientAddress(t *testing.T) {
	service := &Auth{renderIngress: true, origin: "https://" + renderTestHost}
	tests := []struct {
		name      string
		identity  []string
		otherHost bool
		want      string
	}{
		{name: "IPv4", identity: []string{"198.51.100.1"}, want: "198.51.100.1"},
		{name: "mapped IPv4", identity: []string{"::ffff:198.51.100.1"}, want: "198.51.100.1"},
		{name: "IPv6", identity: []string{"2001:db8:1:2::1234"}, want: "2001:db8:1:2::/64"},
		{name: "same IPv6 subnet", identity: []string{"2001:db8:1:2::5678"}, want: "2001:db8:1:2::/64"},
		{name: "different IPv6 subnet", identity: []string{"2001:db8:1:3::1234"}, want: "2001:db8:1:3::/64"},
		{name: "missing", want: "render-unverified"},
		{name: "empty", identity: []string{""}, want: "render-unverified"},
		{name: "malformed", identity: []string{"unknown"}, want: "render-unverified"},
		{name: "duplicate", identity: []string{"198.51.100.1", "198.51.100.1"}, want: "render-unverified"},
		{name: "chain", identity: []string{"198.51.100.1, 198.51.100.2"}, want: "render-unverified"},
		{name: "port", identity: []string{"198.51.100.1:1234"}, want: "render-unverified"},
		{name: "zone", identity: []string{"2001:db8::1%test"}, want: "render-unverified"},
		{name: "private", identity: []string{"192.168.10.1"}, want: "render-unverified"},
		{name: "multicast", identity: []string{"ff02::1"}, want: "render-unverified"},
		{name: "foreign host", identity: []string{"198.51.100.1"}, otherHost: true, want: "render-unverified"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, "https://"+renderTestHost+"/api/auth/login", nil)
			r.RemoteAddr = "203.0.113.8:1234"
			if tc.otherHost {
				r.Host = "other.example"
			}
			for _, value := range tc.identity {
				r.Header.Add("CF-Connecting-IP", value)
			}
			r.Header.Set("X-Forwarded-For", "203.0.113.11")
			r.Header.Set("True-Client-IP", "203.0.113.12")
			r.Header.Set("Forwarded", "for=203.0.113.13")
			if got := service.clientAddress(r); got != tc.want {
				t.Fatalf("client bucket = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestRenderRateLimitSeparatesClients(t *testing.T) {
	service, err := New(nil, "https://"+renderTestHost, "true", true)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name    string
		handler http.HandlerFunc
		limit   int
		allowed int
	}{
		{name: "login", handler: service.login, limit: 10, allowed: http.StatusUnauthorized},
		{name: "register", handler: service.register, limit: 5, allowed: http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			send := func(ip string, attempt int, want int) {
				t.Helper()
				r := httptest.NewRequest(http.MethodPost, "https://"+renderTestHost+"/api/auth/"+tc.name, strings.NewReader("{}"))
				r.RemoteAddr = "203.0.113.8:1234"
				r.Header.Set("Content-Type", "application/json")
				r.Header.Set("CF-Connecting-IP", ip)
				r.Header.Set("X-Forwarded-For", fmt.Sprintf("203.0.113.%d", 100+attempt))
				result := httptest.NewRecorder()
				tc.handler.ServeHTTP(result, r)
				if result.Code != want {
					t.Fatalf("attempt %d: status %d, want %d", attempt, result.Code, want)
				}
			}
			for i := 0; i < tc.limit; i++ {
				send("198.51.100.1", i, tc.allowed)
			}
			send("198.51.100.1", tc.limit, http.StatusTooManyRequests)
			send("198.51.100.2", 0, tc.allowed)
		})
	}
}

func TestClientAddressOutsideRenderIgnoresForwardedHeaders(t *testing.T) {
	service := &Auth{origin: "https://" + renderTestHost}
	r := httptest.NewRequest(http.MethodPost, "https://"+renderTestHost+"/api/auth/login", nil)
	r.RemoteAddr = "[2001:db8:1:2::b]:1234"
	r.Header.Set("CF-Connecting-IP", "198.51.100.1")
	r.Header.Set("True-Client-IP", "198.51.100.2")
	r.Header.Set("X-Forwarded-For", "198.51.100.3")
	r.Header.Set("Forwarded", "for=198.51.100.4")
	if got := service.clientAddress(r); got != "2001:db8:1:2::/64" {
		t.Fatalf("client bucket = %q, want the TCP peer's /64", got)
	}
}
