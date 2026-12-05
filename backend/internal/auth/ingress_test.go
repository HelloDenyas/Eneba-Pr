package auth

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRenderRateLimitTrust(t *testing.T) {
	service := &Auth{renderIngress: true, origin: "https://keyframe.onrender.com", loginLimit: newRateLimiter(2, 32)}
	router := http.HandlerFunc(service.login)
	send := func(remote, host, visitor, cloudflare, forwarded string, duplicate bool) int {
		r := httptest.NewRequest("POST", "https://"+host+"/api/auth/login", strings.NewReader(`{}`))
		r.RemoteAddr = remote
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Forwarded-For", forwarded)
		r.Header.Set("True-Client-IP", visitor)
		r.Header.Set("CF-Connecting-IP", cloudflare)
		if duplicate {
			r.Header.Add("True-Client-IP", visitor)
		}
		result := httptest.NewRecorder()
		router.ServeHTTP(result, r)
		return result.Code
	}
	code := func(got, want int) {
		t.Helper()
		if got != want {
			t.Fatalf("status %d, want %d", got, want)
		}
	}
	for i := 0; i < 3; i++ {
		expected := 401
		if i == 2 {
			expected = 429
		}
		code(send("10.4.0.12:1000", "keyframe.onrender.com", "198.51.100.1", "198.51.100.1", fmt.Sprintf("203.0.113.%d", i), false), expected)
	}
	code(send("10.4.0.12:1000", "keyframe.onrender.com", "198.51.100.2", "198.51.100.2", "", false), 401)
	code(send("10.4.0.12:1000", "keyframe.onrender.com", "198.51.100.3", "198.51.100.2", "", false), 401)
	code(send("10.4.0.12:1000", "keyframe.onrender.com", "198.51.100.4", "198.51.100.4", "", true), 401)
	code(send("203.0.113.8:1000", "keyframe.onrender.com", "198.51.100.7", "198.51.100.7", "", false), 429)
	code(send("10.4.0.12:1000", "other.example", "198.51.100.8", "198.51.100.8", "", false), 429)
	service.renderIngress = false
	for i := 0; i < 3; i++ {
		claimed := fmt.Sprintf("198.51.100.%d", 80+i)
		expected := 401
		if i == 2 {
			expected = 429
		}
		code(send("127.0.0.1:1000", "localhost", claimed, claimed, claimed, false), expected)
	}
}
