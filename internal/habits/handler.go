package habits

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"dashboard/internal/config"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const base = "/api/v1/habits"

func decode(w http.ResponseWriter, r *http.Request, target any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384))
	dec.DisallowUnknownFields()
	return dec.Decode(target) == nil && dec.Decode(new(any)) == io.EOF
}

func Register(m *http.ServeMux, p *pgxpool.Pool, c config.Config, clock func() time.Time) {
	handle := func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), c.DB)
		defer cancel()
		now := clock().In(c.Location)
		today := now.Format(time.DateOnly)
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		reply := func(status int, v any) {
			w.WriteHeader(status)
			if status != 204 {
				_ = json.NewEncoder(w).Encode(v)
			}
		}
		fail := func(status int, code, msg string) {
			reply(status, map[string]any{"error": map[string]string{"code": code, "message": msg}})
		}
		invalid := func(field, msg string) {
			reply(422, map[string]any{"error": map[string]any{"code": "VALIDATION_ERROR", "message": "Request validation failed", "fields": map[string]string{field: msg}}})
		}
		var id int64
		var err error
		if raw := r.PathValue("id"); raw != "" {
			id, err = strconv.ParseInt(raw, 10, 64)
			if err != nil || id <= 0 {
				invalid("id", "Use a positive habit ID")
				return
			}
		}
		q := r.URL.Query()
		status := 200
		var data any
		out := map[string]any{}
		switch r.Pattern {
		case "GET " + base:
			date := today
			if q.Has("date") {
				date = q.Get("date")
			}
			_, ok := parseDate(date)
			if !ok || len(q["date"]) > 1 {
				invalid("date", "Use one valid YYYY-MM-DD date")
				return
			}
			data, err = list(ctx, p, date)
			out["meta"] = map[string]string{"date": date}
		case "GET " + base + "/history":
			from, to := q.Get("from"), q.Get("to")
			if !validRange(from, to) || len(q["from"]) != 1 || len(q["to"]) != 1 {
				invalid("range", "Provide from and to in YYYY-MM-DD order, up to 366 days inclusive")
				return
			}
			data, err = report(ctx, p, from, to)
			out["meta"] = map[string]string{"from": from, "to": to}
		case "POST " + base, "PATCH " + base + "/{id}":
			var in edit
			if !decode(w, r, &in) {
				fail(400, "INVALID_JSON", "Provide one habit object")
				return
			}
			if msg := in.validate(id == 0); msg != "" {
				invalid("habit", msg)
				return
			}
			if id == 0 {
				data, err = create(ctx, p, in, now)
				status = 201
			} else {
				data, err = update(ctx, p, id, in)
			}
		case "DELETE " + base + "/{id}":
			err = archive(ctx, p, id, now)
			status = 204
		case "PUT " + base + "/{id}/completions/{date}":
			date := r.PathValue("date")
			if _, ok := parseDate(date); !ok || date > today {
				invalid("date", "Use a valid YYYY-MM-DD date no later than today")
				return
			}
			var body struct {
				Completed *bool `json:"completed"`
			}
			if !decode(w, r, &body) {
				fail(400, "INVALID_JSON", "Provide one completion object")
				return
			}
			if body.Completed == nil {
				invalid("completed", "Provide true or false")
				return
			}
			err = complete(ctx, p, id, date, *body.Completed)
			data = map[string]any{"habitId": id, "date": date, "completed": *body.Completed}
		}
		switch {
		case err == nil:
			out["data"] = data
			reply(status, out)
		case errors.Is(err, pgx.ErrNoRows):
			fail(404, "HABIT_NOT_FOUND", "Habit does not exist")
		case errors.Is(err, archived):
			fail(409, "HABIT_ARCHIVED", "Archived habits cannot be changed")
		case errors.Is(err, tooEarly):
			invalid("date", "Date precedes habit creation")
		default:
			fail(503, "DATABASE_UNAVAILABLE", "Habit storage unavailable")
		}
	}
	for _, pattern := range []string{"GET " + base, "GET " + base + "/history", "POST " + base, "PATCH " + base + "/{id}", "DELETE " + base + "/{id}", "PUT " + base + "/{id}/completions/{date}"} {
		m.HandleFunc(pattern, handle)
	}
}
