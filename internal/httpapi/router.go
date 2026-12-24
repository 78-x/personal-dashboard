package httpapi

import (
	"context"
	"dashboard/internal/config"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
)

func Router(c config.Config, ready func(context.Context) error, register ...func(*http.ServeMux)) http.Handler {
	protection := http.NewCrossOriginProtection()
	for _, origin := range c.Origins {
		if err := protection.AddTrustedOrigin(origin); err != nil {
			panic("invalid configured CORS origin")
		}
	}
	mux := http.NewServeMux()
	for _, routes := range register {
		routes(mux)
	}
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), c.DB)
		defer cancel()
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		if ready(ctx) != nil {
			w.WriteHeader(503)
			io.WriteString(w, `{"error":{"code":"DATABASE_UNAVAILABLE","message":"Database is not ready"}}`)
			return
		}
		io.WriteString(w, `{"data":{"status":"ok"}}`)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Add("Vary", "Origin")
		origin := r.Header.Get("Origin")
		allowed := origin != "" && slices.Contains(c.Origins, origin)
		if allowed {
			h.Set("Access-Control-Allow-Origin", origin)
			h.Set("Access-Control-Expose-Headers", "Retry-After, Allow")
		}
		fail := func(status int, code, msg string) {
			h.Set("Content-Type", "application/json")
			w.WriteHeader(status)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"code": code, "message": msg}})
		}
		if _, pattern := mux.Handler(r); pattern == "" {
			var methods []string
			for _, method := range []string{"GET", "HEAD", "POST", "PUT", "PATCH", "DELETE"} {
				probe := r.WithContext(r.Context())
				probe.Method = method
				if _, match := mux.Handler(probe); match != "" {
					methods = append(methods, method)
				}
			}
			if len(methods) == 0 {
				fail(404, "NOT_FOUND", "Unknown route")
				return
			}
			list := strings.Join(methods, ", ")
			h.Set("Allow", list)
			if r.Method == "OPTIONS" && allowed {
				h.Set("Access-Control-Allow-Methods", list)
				h.Set("Access-Control-Allow-Headers", "Content-Type")
				w.WriteHeader(204)
				return
			}
			fail(405, "METHOD_NOT_ALLOWED", "Unsupported method for this route")
			return
		}
		if _, err := url.ParseQuery(r.URL.RawQuery); err != nil {
			fail(400, "INVALID_QUERY", "Malformed query parameters")
			return
		}
		if r.Method != "GET" && r.Method != "HEAD" {
			// Fetch Metadata also covers browser writes with no Origin. Keep
			// an exact scheme check for older browsers that only send Origin.
			scheme := "http://"
			if r.TLS != nil {
				scheme = "https://"
			}
			if protection.Check(r) != nil || len(r.Header.Values("Origin")) > 1 ||
				(origin != "" && !allowed && origin != scheme+r.Host) {
				fail(403, "ORIGIN_DENIED", "Origin is not allowed")
				return
			}
			if r.Method == "DELETE" || r.Method == "POST" && r.URL.Path != "/api/v1/habits" {
				if r.ContentLength != 0 {
					fail(400, "UNEXPECTED_BODY", "Send an empty request body")
					return
				}
			}
		}
		mux.ServeHTTP(w, r)
	})
}
