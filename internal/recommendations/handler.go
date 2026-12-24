package recommendations

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type event struct {
	ID       int64     `json:"id"`
	Article  *int64    `json:"articleId"`
	Title    *string   `json:"title"`
	Category *string   `json:"category"`
	Previous int       `json:"previousValue"`
	Value    int       `json:"newValue"`
	Created  time.Time `json:"createdAt"`
	Reset    bool      `json:"reset"`
}

func events(ctx context.Context, p *pgxpool.Pool, fixture bool, before int64, limit int) ([]event, error) {
	rows, err := p.Query(ctx, `SELECT e.id,e.article_id,a.title,c.slug,e.previous_value,e.new_value,e.created_at,e.article_id IS NULL
FROM dashboard.feedback_events e LEFT JOIN dashboard.articles a ON a.id=e.article_id
LEFT JOIN dashboard.categories c ON c.id=a.category_id
WHERE e.is_fixture=$1 AND ($2::bigint=0 OR e.id<$2) ORDER BY e.id DESC LIMIT $3`, fixture, before, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[event])
}

func parameters(ctx context.Context, p *pgxpool.Pool, fixture bool) (any, error) {
	var weights map[string]int
	var interests []string
	err := p.QueryRow(ctx, `SELECT jsonb_object_agg(c.slug,coalesce(w.weight,0)),
ARRAY(SELECT cat.slug FROM dashboard.profile_interests i JOIN dashboard.categories cat ON cat.id=i.category_id ORDER BY cat.slug)
FROM dashboard.categories c LEFT JOIN dashboard.category_weights w ON w.category_id=c.id AND w.is_fixture=$1`, fixture).Scan(&weights, &interests)
	return map[string]any{"interests": interests, "weights": weights, "weightBound": Bound, "initialWeight": 0, "interestBonus": Interest, "weightMultiplier": Multiplier, "positiveBonus": Positive, "negativePenalty": Negative, "freshnessMax": FreshMax, "hoursPerStep": Step.Hours()}, err
}

func Register(m *http.ServeMux, p *pgxpool.Pool, fixture bool, timeout time.Duration) {
	handle := func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), timeout)
		defer cancel()
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		fail := func(status int, code, msg string) {
			w.WriteHeader(status)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"code": code, "message": msg}})
		}
		var data any
		var err error
		switch r.Pattern {
		case "GET /api/v1/adaptation":
			data, err = parameters(ctx, p, fixture)
		case "GET /api/v1/adaptation/history":
			q := r.URL.Query()
			var before int64
			limit := 20
			if q.Has("before") {
				before, err = strconv.ParseInt(q.Get("before"), 10, 64)
				if err != nil || before <= 0 || len(q["before"]) != 1 {
					fail(422, "VALIDATION_ERROR", "Use a positive before ID")
					return
				}
			}
			if q.Has("limit") {
				limit, err = strconv.Atoi(q.Get("limit"))
				if err != nil || limit < 1 || limit > 100 || len(q["limit"]) != 1 {
					fail(422, "VALIDATION_ERROR", "Use a limit from 1 to 100")
					return
				}
			}
			data, err = events(ctx, p, fixture, before, limit)
		case "POST /api/v1/adaptation/reset":
			err = reset(ctx, p, fixture)
			data = map[string]bool{"reset": true}
		default:
			id, e := strconv.ParseInt(r.PathValue("id"), 10, 64)
			if e != nil || id < 1 {
				fail(422, "VALIDATION_ERROR", "Use a positive article ID")
				return
			}
			value := 0
			if r.Method == "PUT" {
				var in struct {
					Feedback string `json:"feedback"`
				}
				dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384))
				dec.DisallowUnknownFields()
				if dec.Decode(&in) != nil || dec.Decode(new(any)) != io.EOF {
					fail(400, "INVALID_JSON", "Provide one feedback object")
					return
				}
				switch in.Feedback {
				case "interesting":
					value = 1
				case "not_interesting":
					value = -1
				default:
					fail(422, "VALIDATION_ERROR", "Expected interesting or not_interesting")
					return
				}
			}
			data, err = set(ctx, p, fixture, id, value)
		}
		if errors.Is(err, pgx.ErrNoRows) {
			fail(404, "ARTICLE_NOT_FOUND", "Article not found")
			return
		}
		if err != nil {
			fail(503, "DATABASE_UNAVAILABLE", "Adaptation storage unavailable")
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": data, "meta": map[string]bool{"isFixture": fixture}})
	}
	for _, path := range []string{"GET /api/v1/adaptation", "GET /api/v1/adaptation/history", "POST /api/v1/adaptation/reset", "PUT /api/v1/news/{id}/feedback", "DELETE /api/v1/news/{id}/feedback"} {
		m.HandleFunc(path, handle)
	}
}
