package health

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

type pingFunc func(context.Context) error

func (ping pingFunc) Ping(ctx context.Context) error {
	return ping(ctx)
}

func TestCheck(t *testing.T) {
	tests := []struct {
		name string
		err  error
		code int
		want response
	}{
		{"connected", nil, http.StatusOK, response{Status: "ok", Database: "up"}},
		{"disconnected", errors.New("private connection details"), http.StatusServiceUnavailable, response{Status: "unavailable", Database: "down"}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			db := pingFunc(func(ctx context.Context) error {
				if _, ok := ctx.Deadline(); !ok {
					t.Fatal("expected a deadline for the database ping")
				}
				return test.err
			})
			recorder := httptest.NewRecorder()
			Check(db).ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/health", nil))

			if recorder.Code != test.code {
				t.Fatalf("status = %d, want %d", recorder.Code, test.code)
			}
			var got response
			if err := json.Unmarshal(recorder.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			if got != test.want {
				t.Errorf("body = %+v, want %+v", got, test.want)
			}
		})
	}
}
