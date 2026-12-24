package news

import (
	"cmp"
	"context"
	"dashboard/internal/recommendations"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"
)

const base = "/api/v1/news"

func (s *Service) Register(mux *http.ServeMux) {
	recommendations.Register(mux, s.pool, s.fixture, s.dbTimeout)
	mux.HandleFunc("GET "+base, s.handle)
	mux.HandleFunc("GET "+base+"/sources", s.handle)
	mux.HandleFunc("GET "+base+"/{id}", s.handle)
}

func overall(states []state, only string) string {
	var ready, loading, stale, total int
	for _, st := range states {
		if only != "" && st.Name != only {
			continue
		}
		total++
		switch st.Status {
		case "ready":
			ready++
		case "loading":
			loading++
		case "stale":
			stale++
		}
	}
	switch {
	case ready == total:
		return "ready"
	case ready > 0:
		return "partial"
	case stale > 0:
		return "stale"
	case loading > 0:
		return "loading"
	default:
		return "unavailable"
	}
}

func number(q url.Values, key string, def, max int) (int, bool) {
	if !q.Has(key) {
		return def, true
	}
	n, err := strconv.Atoi(q.Get(key))
	return n, err == nil && n >= 1 && n <= max
}

func (s *Service) handle(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), s.dbTimeout)
	defer cancel()
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	reply := func(status int, v any) { w.WriteHeader(status); _ = json.NewEncoder(w).Encode(v) }
	fail := func(status int, code, msg string) {
		reply(status, map[string]any{"error": map[string]string{"code": code, "message": msg}})
	}
	dbFail := func() { fail(503, "DATABASE_UNAVAILABLE", "Cannot read news cache") }
	names := make([]string, len(s.sources))
	for i, src := range s.sources {
		names[i] = src.Name
	}
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		fail(400, "INVALID_QUERY", "Malformed query")
		return
	}
	for k, v := range q {
		if r.Pattern != "GET "+base || !slices.Contains([]string{"page", "limit", "category", "source", "sort"}, k) || len(v) != 1 || v[0] == "" {
			fail(422, "VALIDATION_ERROR", "Unexpected, repeated or empty news filter")
			return
		}
	}
	page, ok := number(q, "page", 1, 1000000)
	limit, valid := number(q, "limit", 20, 100)
	only := q.Get("source")
	order := q.Get("sort")
	if order == "" {
		order = "recommended"
	}
	if !ok || !valid || order != "recommended" && order != "latest" || only != "" && !slices.Contains(names, only) {
		fail(422, "VALIDATION_ERROR", "Use page 1–1000000, limit 1–100, latest or recommended sort and a configured source")
		return
	}
	var id int64
	if raw := r.PathValue("id"); raw != "" {
		id, err = strconv.ParseInt(raw, 10, 64)
		if err != nil || id < 1 {
			fail(422, "VALIDATION_ERROR", "Expected positive article ID")
			return
		}
	}
	now := time.Now().UTC()
	states, err := s.states(ctx, names, now)
	if err != nil {
		dbFail()
		return
	}
	status := overall(states, only)
	meta := map[string]any{"status": status, "isFixture": s.fixture}
	out := map[string]any{"meta": meta}
	if r.URL.Path == base+"/sources" {
		out["data"] = states
		reply(200, out)
		return
	}
	warnings := []state{}
	for _, st := range states {
		if st.Status != "ready" || st.Skipped > 0 {
			warnings = append(warnings, st)
		}
	}
	out["warnings"] = warnings
	items, err := s.articles(ctx, names, now, id, q.Get("category"), only)
	if err != nil {
		dbFail()
		return
	}
	if id > 0 {
		if len(items) == 0 {
			fail(404, "ARTICLE_NOT_FOUND", "Article not found")
			return
		}
		out["data"] = items[0]
		reply(200, out)
		return
	}
	meta["page"] = page
	meta["sort"] = order
	// Preserve the query's publication time and ID order on score ties.
	if order == "recommended" {
		slices.SortStableFunc(items, func(a, b Article) int { return cmp.Compare(b.Score, a.Score) })
	}
	items = items[min(len(items), (page-1)*limit):]
	meta["limit"] = limit
	meta["hasMore"] = len(items) > limit
	if len(items) > limit {
		items = items[:limit]
	}
	out["data"] = items
	if len(items) == 0 {
		switch status {
		case "loading":
			w.Header().Set("Retry-After", "2")
			reply(202, out)
			return
		case "unavailable":
			out["error"] = map[string]string{"code": "NEWS_UNAVAILABLE", "message": "No selected source is available and no cache exists"}
			reply(503, out)
			return
		case "ready":
			meta["status"] = "empty"
		}
	}
	reply(200, out)
}
