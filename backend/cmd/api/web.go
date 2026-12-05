package main

import (
	"bytes"
	"context"
	"io/fs"
	"log"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/HelloDenyas/Eneba-Pr/backend/internal/httpjson"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

var spaRoute = regexp.MustCompile(`^/(?:store|login|register|account|cart|checkout|orders(?:/[1-9][0-9]*)?|products/[a-z0-9]+(?:-[a-z0-9]+)*)/?$`)

func webHandler(api http.Handler, assets fs.FS, index []byte, production bool) http.Handler {
	var static http.Handler
	if assets != nil {
		static = http.FileServer(http.FS(assets))
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=()")
		h.Set("Content-Security-Policy", "default-src 'self'; base-uri 'none'; script-src 'self'; style-src 'self'; img-src 'self' https://images.igdb.com; object-src 'none'; frame-ancestors 'none'; form-action 'self'; connect-src 'self'")
		if production {
			h.Set("Strict-Transport-Security", "max-age=31536000")
		}

		if r.URL.Path == "/api" || strings.HasPrefix(r.URL.Path, "/api/") {
			handleAPI(w, r, api)
			return
		}
		if assets == nil || (r.Method != http.MethodGet && r.Method != http.MethodHead) {
			http.NotFound(w, r)
			return
		}
		name := strings.TrimPrefix(r.URL.Path, "/")
		for _, segment := range strings.Split(name, "/") {
			if strings.HasPrefix(segment, ".") || strings.Contains(segment, "\\") {
				http.NotFound(w, r)
				return
			}
		}
		if name != "" && fs.ValidPath(name) {
			if info, err := fs.Stat(assets, name); err == nil && info.Mode().IsRegular() {
				if strings.HasPrefix(name, "assets/") {
					h.Set("Cache-Control", "public, max-age=31536000, immutable")
				} else {
					h.Set("Cache-Control", "no-cache")
				}
				static.ServeHTTP(w, r)
				return
			}
		}
		if r.URL.Path != "/" && !spaRoute.MatchString(r.URL.Path) {
			http.NotFound(w, r)
			return
		}
		h.Set("Content-Type", "text/html; charset=utf-8")
		h.Set("Cache-Control", "no-cache")
		http.ServeContent(w, r, "index.html", time.Time{}, bytes.NewReader(index))
	})
}

func handleAPI(w http.ResponseWriter, r *http.Request, api http.Handler) {
	const maxBody = 8 << 10
	rw := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
	start := time.Now()
	route := chi.NewRouteContext()
	r = r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, route))
	defer func() {
		if failure := recover(); failure != nil {
			// Panic values and stacks can include request or database data.
			log.Print("api handler panicked")
			if rw.Status() == 0 {
				httpjson.Error(rw, http.StatusInternalServerError, "internal server error")
			} else {
				panic(http.ErrAbortHandler)
			}
		}
		pattern := route.RoutePattern()
		if pattern == "" {
			pattern = "unmatched"
		}
		if rw.Status() >= 400 || pattern == "/api/checkout" {
			log.Printf("api route=%s status=%d duration_ms=%d", pattern, rw.Status(), time.Since(start).Milliseconds())
		}
	}()
	if r.ContentLength > maxBody {
		httpjson.Error(rw, http.StatusRequestEntityTooLarge, "request body is too large")
		return
	}
	r.Body = http.MaxBytesReader(rw, r.Body, maxBody)
	api.ServeHTTP(rw, r)
}
