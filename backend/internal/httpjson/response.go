package httpjson

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
)

func QueryError(w http.ResponseWriter, err error, feature string) {
	if errors.Is(err, context.DeadlineExceeded) {
		Error(w, http.StatusGatewayTimeout, feature+" query timed out")
		return
	}
	log.Printf("database query failed feature=%s", feature)
	Error(w, http.StatusInternalServerError, feature+" request failed")
}

func Error(w http.ResponseWriter, status int, message string) {
	Write(w, status, struct {
		Error string `json:"error"`
	}{Error: message})
}

func Write(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
