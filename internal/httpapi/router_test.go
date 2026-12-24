package httpapi

import (
	"context"
	"dashboard/internal/config"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestHealth(t *testing.T) {
	const origin = "http://localhost:4200"
	for _, tc := range []struct {
		method, origin string
		status         int
	}{
		{"GET", origin, 200}, {"GET", "http://evil.example", 503}, {"OPTIONS", origin, 204}, {"POST", "", 405},
	} {
		called := false
		h := Router(config.Config{DB: time.Second, Origins: []string{origin}}, func(ctx context.Context) error {
			called = true
			if _, ok := ctx.Deadline(); !ok {
				t.Error("no deadline")
			}
			if tc.status == 503 {
				return errors.New("secret")
			}
			return nil
		})
		r := httptest.NewRequest(tc.method, "/health", nil)
		r.Header.Set("Origin", tc.origin)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.status || called != (tc.method == "GET") {
			t.Error(tc, w.Code)
		}
		if (w.Header().Get("Access-Control-Allow-Origin") == origin) != (tc.origin == origin) {
			t.Error("CORS", tc)
		}
		if called && (!json.Valid(w.Body.Bytes()) || strings.Contains(w.Body.String(), "secret")) {
			t.Error(w.Body)
		}
	}
}
