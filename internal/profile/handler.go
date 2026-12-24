package profile

import (
	"context"
	"dashboard/internal/config"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"io"
	"net/http"
	"time"
)

func Register(mux *http.ServeMux, p *pgxpool.Pool, c config.Config, now func() time.Time) {
	handle := func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), c.DB)
		defer cancel()
		today := now().In(c.Location)
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		reply := func(status int, v any) {
			w.WriteHeader(status)
			_ = json.NewEncoder(w).Encode(v)
		}
		fail := func(status int, code, message string, fields map[string]string) {
			detail := map[string]any{"code": code, "message": message}
			if fields != nil {
				detail["fields"] = fields
			}
			reply(status, map[string]any{"error": detail})
		}
		status := http.StatusOK
		var data any
		var err error
		switch r.Pattern {
		case "GET /api/v1/categories":
			data, err = categories(ctx, p)
		case "GET /api/v1/profile":
			var in Input
			in, err = read(ctx, p)
			if errors.Is(err, pgx.ErrNoRows) {
				fail(404, "PROFILE_NOT_FOUND", "Create a profile first", nil)
				return
			}
			if err == nil {
				data = in.view(today)
			}
		case "PUT /api/v1/profile":
			var in Input
			dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384))
			dec.DisallowUnknownFields()
			if dec.Decode(&in) != nil || dec.Decode(new(any)) != io.EOF {
				fail(400, "INVALID_JSON", "Provide one profile object up to 16 KiB", nil)
				return
			}
			fields := in.validate(today)
			if len(fields) == 0 {
				var created bool
				created, err = save(ctx, p, in)
				if errors.Is(err, errUnknown) {
					fields["interests"] = "Unknown category. Use slugs from GET /api/v1/categories"
				}
				if created {
					status = 201
				}
			}
			if len(fields) > 0 {
				fail(422, "VALIDATION_ERROR", "Request validation failed", fields)
				return
			}
			data = in.view(today)
		}
		if err != nil {
			fail(503, "DATABASE_UNAVAILABLE", "Profile storage is unavailable", nil)
			return
		}
		reply(status, map[string]any{"data": data})
	}
	mux.HandleFunc("GET /api/v1/profile", handle)
	mux.HandleFunc("PUT /api/v1/profile", handle)
	mux.HandleFunc("GET /api/v1/categories", handle)
}
