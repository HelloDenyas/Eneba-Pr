package health

import (
	"context"
	"encoding/json"
	"net/http"
	"time"
)

type pinger interface {
	Ping(context.Context) error
}

type response struct {
	Status   string `json:"status"`
	Database string `json:"database"`
}

// Check reports whether the API can reach PostgreSQL.
func Check(db pinger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()

		code := http.StatusOK
		body := response{Status: "ok", Database: "up"}
		if err := db.Ping(ctx); err != nil {
			code = http.StatusServiceUnavailable
			body = response{Status: "unavailable", Database: "down"}
		}

		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(body)
	}
}
