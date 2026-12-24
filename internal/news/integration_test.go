package news

import (
	"context"
	"dashboard/internal/testdb"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"dashboard/internal/config"
	"dashboard/internal/database"
)

func TestPostgresNews(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL unset")
	}
	ctx := t.Context()
	c := config.Config{URL: url, DB: 4 * time.Second, Max: 4, NewsTimeout: time.Second, NewsInterval: time.Minute}
	p, err := database.Open(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	testdb.Require(t, p, false)
	var empty bool
	if err := p.QueryRow(ctx, "SELECT NOT EXISTS(SELECT FROM dashboard.news_source_state) AND NOT EXISTS(SELECT FROM dashboard.articles)").Scan(&empty); err != nil || !empty {
		t.Fatal("requires empty disposable news database")
	}
	defer func() {
		cleanup, stop := testdb.CleanupContext()
		defer stop()
		for _, table := range []string{"articles", "news_source_state"} {
			if _, err := p.Exec(cleanup, "DELETE FROM dashboard."+table+" WHERE source=ANY($1)", []string{"Test A", "Test B"}); err != nil {
				t.Error(err)
			}
		}
	}()

	var mode atomic.Int32
	date := time.Now().UTC().Add(-time.Hour).Format(time.RFC1123Z)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		m := mode.Load()
		if m == 0 || m == 3 {
			w.WriteHeader(503)
			return
		}
		if m == 1 && r.URL.Path == "/b" {
			fmt.Fprint(w, "<rss>")
			return
		}
		fmt.Fprintf(w, `<rss version="2.0"><channel><title>Test</title><item><title>Report %d</title><link>https://example.invalid/story?utm_medium=%d</link><pubDate>%s</pubDate></item></channel></rss>`, m, m, date)
	}))
	defer server.Close()
	s := Service{pool: p, sources: []source{{Name: "Test A", Category: "science", URL: server.URL + "/a"}, {Name: "Test B", Category: "world", URL: server.URL + "/b"}}, client: server.Client(), dbTimeout: c.DB, interval: c.NewsInterval}
	mux := http.NewServeMux()
	s.Register(mux)
	call := func(path string, want int, part string) string {
		t.Helper()
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", base+path, nil))
		if w.Code != want || !strings.Contains(w.Body.String(), part) {
			t.Fatalf("%s got %d %s", path, w.Code, w.Body)
		}
		return w.Body.String()
	}
	call("", 202, `"status":"loading"`)
	call("?source=https://example.org", 422, "VALIDATION_ERROR")
	call("?page=0", 422, "VALIDATION_ERROR")
	s.refresh(ctx)
	call("", 503, "NEWS_UNAVAILABLE")
	mode.Store(1)
	s.refresh(ctx)
	var page struct{ Data []Article }
	if err := json.Unmarshal([]byte(call("", 200, `"status":"partial"`)), &page); err != nil || len(page.Data) != 1 {
		t.Fatal(page, err)
	}
	id := page.Data[0].ID
	detail := "/" + strconv.FormatInt(id, 10)
	call("/sources", 200, "malformed_feed")
	call("?source=Test+B", 503, "NEWS_UNAVAILABLE")
	s.sources[0].Category = "technology"
	mode.Store(2)
	s.refresh(ctx)
	call("?category=health", 200, `"status":"empty"`)
	call(detail, 200, "Report 2")
	if err := json.Unmarshal([]byte(call("?limit=1", 200, `"hasMore":false`)), &page); err != nil || len(page.Data) != 1 || page.Data[0].ID != id || page.Data[0].Category != "science" || page.Data[0].Source != "Test A" {
		t.Fatal(page, err)
	}
	if _, err := p.Exec(ctx, "UPDATE dashboard.news_source_state SET last_success_at=now()-interval '1 hour' WHERE NOT is_fixture AND source IN ('Test A','Test B')"); err != nil {
		t.Fatal(err)
	}
	call("?source=Test+A", 200, `"status":"stale"`)
	call("?source=Test+B", 503, "NEWS_UNAVAILABLE")
	if _, err := p.Exec(ctx, "UPDATE dashboard.articles SET published_at=now()+interval '1 year' WHERE id=$1", id); err != nil {
		t.Fatal(err)
	}
	call("", 503, "NEWS_UNAVAILABLE")
	s.refresh(ctx)
	call("?source=Test+A", 200, "Report 2")
	call(detail, 200, "Report 2")
	mode.Store(3)
	s.refresh(ctx)
	call("", 200, `"status":"stale"`)

	// Use the identical canonical URL and source name in a different cache namespace.
	s.fixture = true
	s.sources = s.sources[:1]
	s.sources[0].sample = []byte(`<rss version="2.0"><channel><title>Fake</title><item><title>Fixture story</title><link>https://example.invalid/story</link><pubDate>{{DATE}}</pubDate></item></channel></rss>`)
	s.refresh(ctx)
	call(detail, 404, "ARTICLE_NOT_FOUND")
	call("", 200, `"isFixture":true`)
	call("", 200, "Fixture story")
	s.fixture = false
	call(detail, 200, "Report 2")
	now := time.Now().UTC()
	if _, err := p.Exec(ctx, "UPDATE dashboard.articles SET published_at=$1 WHERE id=$2", now.Add(-31*24*time.Hour), id); err != nil {
		t.Fatal(err)
	}
	// Hold the same lock taken by feedback and check that retention makes progress.
	tx, err := p.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		cleanup, stop := testdb.CleanupContext()
		defer stop()
		_ = tx.Rollback(cleanup)
	}()
	if _, err = tx.Exec(ctx, "SELECT id FROM dashboard.articles WHERE id=$1 FOR UPDATE", id); err != nil {
		t.Fatal(err)
	}
	bounded, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	if err = s.prune(bounded, now); err != nil {
		t.Fatal(err)
	}
	if err = tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	for _, keep := range []bool{true, false} {
		if _, err := p.Exec(ctx, "UPDATE dashboard.articles SET published_at=$1,preserve_history=$2 WHERE id=$3", now.Add(-31*24*time.Hour), keep, id); err != nil {
			t.Fatal(err)
		}
		if err := s.prune(ctx, now); err != nil {
			t.Fatal(err)
		}
		if keep {
			s.sources[0].Name = "Replacement"
			call(detail, 200, "Report 2")
			call("", 202, `"data":[]`)
			s.sources[0].Name = "Test A"
			call(detail, 200, "Report 2")
			call("", 503, "NEWS_UNAVAILABLE")
		} else {
			call(detail, 404, "ARTICLE_NOT_FOUND")
		}
	}
	s.fixture = true
	call("", 200, "Fixture story")
}
