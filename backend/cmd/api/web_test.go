package main

import (
	"bytes"
	"io/fs"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/HelloDenyas/Eneba-Pr/backend/internal/httpjson"
	"github.com/go-chi/chi/v5"
)

func TestWebRoutesAndHeaders(t *testing.T) {
	api := chi.NewRouter()
	api.Get("/api/health", func(w http.ResponseWriter, _ *http.Request) {
		httpjson.Write(w, 200, map[string]string{"status": "ok"})
	})
	api.NotFound(func(w http.ResponseWriter, _ *http.Request) { httpjson.Error(w, 404, "endpoint not found") })
	api.Post("/api/check", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) })
	index := []byte("<html>storefront</html>")
	assets := fstest.MapFS{
		"index.html":         &fstest.MapFile{Data: index},
		"assets/main-123.js": &fstest.MapFile{Data: []byte("export {}")},
	}
	for _, tc := range []struct {
		method, path string
		status       int
		body         string
	}{
		{"GET", "/", 200, "storefront"}, {"GET", "/store?q=elden+rng", 200, "storefront"},
		{"GET", "/products/elden-ring-pc-global", 200, "storefront"},
		{"GET", "/checkout", 200, "storefront"}, {"HEAD", "/orders/42", 200, ""},
		{"GET", "/assets/main-123.js", 200, "export"}, {"GET", "/assets/missing.js", 404, "404"},
		{"GET", "/assets/missing", 404, "404"}, {"GET", "/unknown", 404, "404"},
		{"GET", "/products/not-an-asset.js", 404, "404"},
		{"GET", "/api/not-an-endpoint", 404, "endpoint not found"},
		{"GET", "/api/health", 200, `"status":"ok"`},
		{"POST", "/checkout", 404, "404"},
	} {
		result := httptest.NewRecorder()
		webHandler(api, assets, index, true).ServeHTTP(result, httptest.NewRequest(tc.method, tc.path, nil))
		if result.Code != tc.status || !strings.Contains(result.Body.String(), tc.body) {
			t.Errorf("%s %s: got %d %q", tc.method, tc.path, result.Code, result.Body.String())
		}
		if tc.status == 404 && strings.Contains(result.Body.String(), "storefront") {
			t.Error("404 served the SPA")
		}
		h := result.Header()
		if h.Get("Strict-Transport-Security") == "" || h.Get("X-Content-Type-Options") != "nosniff" ||
			!strings.Contains(h.Get("Content-Security-Policy"), "https://images.igdb.com") ||
			strings.Contains(h.Get("Content-Security-Policy"), "unsafe-inline") {
			t.Error("unexpected security headers")
		}
		if strings.HasPrefix(tc.path, "/api/") && h.Get("Cache-Control") != "no-store" {
			t.Error("API must be no-store")
		}
	}
	for _, mode := range []struct {
		assets     fs.FS
		production bool
	}{{nil, false}, {assets, false}} {
		result := httptest.NewRecorder()
		webHandler(api, mode.assets, index, mode.production).ServeHTTP(result, httptest.NewRequest("GET", "/api/health", nil))
		if result.Code != 200 || result.Header().Get("Strict-Transport-Security") != "" {
			t.Error("development API regressed")
		}
	}
	result := httptest.NewRecorder()
	webHandler(api, assets, index, true).ServeHTTP(result, httptest.NewRequest("POST", "/api/check", strings.NewReader(strings.Repeat("x", 8193))))
	if result.Code != 413 {
		t.Fatal("expected a bounded request body")
	}
}

func TestAPILogsDoNotExposeRequestOrPanicValues(t *testing.T) {
	var output bytes.Buffer
	before := log.Writer()
	log.SetOutput(&output)
	defer log.SetOutput(before)
	api := chi.NewRouter()
	api.Get("/api/orders/{id}", func(http.ResponseWriter, *http.Request) { panic("private-value") })
	result := httptest.NewRecorder()
	webHandler(api, nil, nil, true).ServeHTTP(result, httptest.NewRequest("GET", "/api/orders/sensitive-path?token=sensitive-query", nil))
	if result.Code != 500 || !strings.Contains(output.String(), "status=500") || !strings.Contains(output.String(), "/api/orders/{id}") {
		t.Fatalf("expected a sanitized 500 log")
	}
	for _, secret := range []string{"sensitive-path", "sensitive-query", "private-value"} {
		if strings.Contains(output.String(), secret) || strings.Contains(result.Body.String(), secret) {
			t.Fatal("private data leaked")
		}
	}
}
