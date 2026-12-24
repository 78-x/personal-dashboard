package entertainment

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"dashboard/internal/config"
	"dashboard/internal/profile"
	"github.com/jackc/pgx/v5/pgxpool"
)

const base = "/api/v1/entertainment"

func selectedDate(q url.Values, now time.Time) (string, bool) {
	if !q.Has("date") {
		return now.Format(time.DateOnly), true
	}
	date := q.Get("date")
	d, err := time.Parse(time.DateOnly, date)
	return date, len(q["date"]) == 1 && err == nil && d.Year() > 0
}

func Register(m *http.ServeMux, p *pgxpool.Pool, c config.Config, clock func() time.Time) {
	handle := func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), c.DB)
		defer cancel()
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		fail := func(status int, code, message string) {
			w.WriteHeader(status)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"code": code, "message": message}})
		}
		q, err := url.ParseQuery(r.URL.RawQuery)
		if err != nil {
			fail(400, "INVALID_QUERY", "Malformed query parameters")
			return
		}
		status := 200
		var data any
		switch r.Pattern {
		case "GET " + base + "/daily":
			date, ok := selectedDate(q, clock().In(c.Location))
			if !ok {
				fail(422, "VALIDATION_ERROR", "Use one valid date in YYYY-MM-DD format")
				return
			}
			sign, e := profile.CurrentSign(ctx, p)
			err = e
			data = content(date, sign)
		case "GET " + base + "/history":
			limit := 20
			var before int64
			if q.Has("limit") {
				limit, err = strconv.Atoi(q.Get("limit"))
				if err != nil || limit < 1 || limit > 100 || len(q["limit"]) != 1 {
					fail(422, "VALIDATION_ERROR", "Use one limit between 1 and 100")
					return
				}
			}
			if q.Has("before") {
				before, err = strconv.ParseInt(q.Get("before"), 10, 64)
				if err != nil || before < 1 || len(q["before"]) != 1 {
					fail(422, "VALIDATION_ERROR", "Use one positive before ID")
					return
				}
			}
			data, err = history(ctx, p, before, limit)
		case "POST " + base + "/dice", "POST " + base + "/tarot":
			kind := "dice"
			if r.Pattern == "POST "+base+"/tarot" {
				kind = "tarot"
			}
			result, e := draw(kind, rand.Reader)
			if e != nil {
				fail(500, "DRAW_FAILED", "Could not generate a result")
				return
			}
			data, err = record(ctx, p, kind, result)
			status = 201
		}
		if err != nil {
			fail(503, "DATABASE_UNAVAILABLE", "Entertainment storage is unavailable")
			return
		}
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(map[string]any{"data": data, "meta": map[string]string{"disclaimer": "For entertainment only. Not a factual prediction."}})
	}
	for _, pattern := range []string{"GET " + base + "/daily", "GET " + base + "/history", "POST " + base + "/tarot", "POST " + base + "/dice"} {
		m.HandleFunc(pattern, handle)
	}
}
