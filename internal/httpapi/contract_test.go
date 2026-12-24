package httpapi

import (
	"context"
	"dashboard/internal/config"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHTTPContract(t *testing.T) {
	const origin = "http://localhost:4200"
	h := Router(config.Config{Origins: []string{origin}}, func(context.Context) error { return nil }, func(m *http.ServeMux) {
		for _, route := range []string{"PUT /news/{id}/feedback", "DELETE /news/{id}/feedback", "POST /reset"} {
			m.HandleFunc(route, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })
		}
	})
	for _, tc := range []struct {
		method, path, origin, body string
		want                       int
	}{
		{"OPTIONS", "/news/1/feedback", origin, "", 204},
		{"GET", "/news/1/feedback", origin, "", 405},
		{"GET", "/unknown", origin, "", 404},
		{"POST", "/reset", "https://untrusted.invalid", "", 403},
		{"POST", "/reset", origin, "{}", 400},
		{"POST", "/reset", origin, "", 204},
		{"GET", "/health?date=%zz", origin, "", 400},
	} {
		r := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
		r.Header.Set("Origin", tc.origin)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.want || tc.want >= 400 && !json.Valid(w.Body.Bytes()) {
			t.Error(tc, w.Code, w.Body)
		}
		if tc.method == "OPTIONS" && (w.Header().Get("Access-Control-Allow-Methods") != "PUT, DELETE" || w.Header().Get("Access-Control-Allow-Headers") != "Content-Type") {
			t.Error(w.Header())
		}
	}
}

func TestWriteGuard(t *testing.T) {
	const angular = "http://localhost:4200"
	calls := 0
	h := Router(config.Config{Origins: []string{angular}}, nil, func(m *http.ServeMux) {
		for _, method := range []string{"POST", "PUT", "PATCH", "DELETE"} {
			m.HandleFunc(method+" /action", func(w http.ResponseWriter, r *http.Request) { calls++; w.WriteHeader(204) })
		}
	})
	for _, method := range []string{"POST", "PUT", "PATCH", "DELETE"} {
		for _, tc := range []struct {
			origin, site string
			allow        bool
		}{
			{"https://other.invalid", "cross-site", false}, {"", "cross-site", false}, {"", "same-site", false},
			{"https://example.com", "", false}, {"null", "", false}, {"https://other.invalid", "same-origin", false},
			{angular, "same-site", true}, {angular, "cross-site", true}, {"http://example.com", "same-origin", true}, {"", "", true},
		} {
			r := httptest.NewRequest(method, "http://example.com/action", nil)
			if tc.origin != "" {
				r.Header.Set("Origin", tc.origin)
			}
			if tc.site != "" {
				r.Header.Set("Sec-Fetch-Site", tc.site)
			}
			w := httptest.NewRecorder()
			before := calls
			h.ServeHTTP(w, r)
			if tc.allow {
				if calls != before+1 || w.Code != 204 {
					t.Errorf("%s %+v rejected", method, tc)
				}
			} else if calls != before || w.Code != 403 || !json.Valid(w.Body.Bytes()) {
				t.Errorf("%s %+v reached handler or wrong denial", method, tc)
			}
		}
	}
}
