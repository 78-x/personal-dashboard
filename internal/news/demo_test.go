package news

import (
	"context"
	"dashboard/internal/config"
	"dashboard/internal/database"
	"dashboard/internal/profile"
	"dashboard/internal/recommendations"
	"dashboard/internal/testdb"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

// TestOfflineDemo uses a dedicated, newly migrated database. Its results remain
// available for manual inspection, independent of the normal test database.
func TestOfflineDemo(t *testing.T) {
	url := os.Getenv("DEMO_DATABASE_URL")
	if url == "" {
		t.Skip("DEMO_DATABASE_URL unset")
	}
	t.Chdir("../..")
	ctx := t.Context()
	c := config.Config{URL: url, Max: 8, DB: 10 * time.Second, Location: time.UTC, NewsMode: "fixture", NewsInterval: 15 * time.Minute}
	p, err := database.Open(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	testdb.Require(t, p, true)
	var empty bool
	if err = p.QueryRow(ctx, `SELECT NOT EXISTS(SELECT FROM dashboard.articles) AND NOT EXISTS(SELECT FROM dashboard.profiles) AND NOT EXISTS(SELECT FROM dashboard.feedback_events) AND NOT EXISTS(SELECT FROM dashboard.news_source_state)`).Scan(&empty); err != nil || !empty {
		t.Fatal("use a freshly migrated disposable DEMO_DATABASE_URL")
	}
	s, err := New(ctx, p, c)
	if err != nil {
		t.Fatal(err)
	}
	s.refresh(ctx)
	m := http.NewServeMux()
	s.Register(m)
	profile.Register(m, p, c, time.Now)
	const adapt = "/api/v1/adaptation"
	call := func(method, path, body string) string {
		t.Helper()
		w := httptest.NewRecorder()
		m.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
		if w.Code != 200 && w.Code != 201 {
			t.Fatalf("%s %d %s", path, w.Code, w.Body)
		}
		return w.Body.String()
	}
	list := func(query string) []Article {
		t.Helper()
		var out struct{ Data []Article }
		if err := json.Unmarshal([]byte(call("GET", base+query, "")), &out); err != nil || len(out.Data) == 0 {
			t.Fatal(query, err)
		}
		return out.Data
	}
	show := func(step string, rows []Article) {
		t.Logf("%s", step)
		for i, a := range rows {
			if i < 5 || i == len(rows)-1 {
				t.Logf("%2d  %3d points  %-12s %s", i+1, a.Score, a.Category, a.Title)
			}
		}
	}
	initial := list("")
	if len(initial) != 18 || initial[0].Category != "world" {
		t.Fatal("unexpected fixture ordering")
	}
	for i, a := range initial {
		if !a.Fixture || a.Score != a.Explanation.Freshness || i > 0 && a.ID >= initial[i-1].ID {
			t.Fatal(a)
		}
	}
	show("1. Initial", initial)
	call("PUT", "/api/v1/profile", `{"birthDate":"2000-01-01","interests":["science"]}`)
	interests := list("")
	if interests[0].Category != "science" || interests[0].Explanation.Interest != 30 || list("?limit=1")[0].ID != interests[0].ID || list("?page=2&limit=1")[0].ID != interests[1].ID || list("?sort=latest")[0].ID != initial[0].ID {
		t.Fatal("rank before pagination")
	}
	show("2. Science selected", interests)
	tech := list("?category=technology")
	path := func(id int64) string { return fmt.Sprintf("%s/%d/feedback", base, id) }
	vote := func(id int64, v string) string { return call("PUT", path(id), `{"feedback":"`+v+`"}`) }
	like := tech[0].ID
	dislike := initial[0].ID
	vote(like, "interesting")
	vote(dislike, "not_interesting")
	if !strings.Contains(vote(like, "interesting"), `"changed":false`) {
		t.Fatal("duplicate counted")
	}
	ranked := list("")
	if ranked[0].ID != like || ranked[17].ID != dislike || ranked[0].Explanation.Direct != 40 || ranked[17].Explanation.Direct != -60 {
		t.Fatal("feedback ordering")
	}
	show("3. Technology like and world dislike", ranked)
	for _, a := range ranked {
		if a.Category == "technology" && a.Explanation.Learned != 2 || a.Category == "world" && a.Explanation.Learned != -2 {
			t.Fatal("missing category effect", a)
		}
	}
	if ranked[4].ID != tech[1].ID || ranked[4].Feedback != "none" {
		t.Fatal("peer order")
	}
	t.Log("4. Unrated peer", ranked[4].Title, ranked[4].Reasons)
	params := call("GET", adapt, "")
	t.Log("5. Parameters", params)
	if !strings.Contains(params, `"technology":1`) || !strings.Contains(params, `"world":-1`) {
		t.Fatal(params)
	}
	call("POST", adapt+"/reset", "")
	after := list("")
	show("6. Reset", after)
	for i, a := range after {
		if a.ID != interests[i].ID || a.Feedback != "none" || a.Explanation.Learned != 0 || a.Explanation.Interest != interests[i].Explanation.Interest {
			t.Fatal("reset", a)
		}
	}
	var history struct {
		Data []struct {
			Reset bool
			ID    int64
		}
	}
	if err := json.Unmarshal([]byte(call("GET", adapt+"/history", "")), &history); err != nil || len(history.Data) != 3 || !history.Data[0].Reset {
		t.Fatal("bad event count", history)
	}
}

func TestPostgresConcurrentFeedback(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL unset")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	p, err := database.Open(ctx, config.Config{URL: url, Max: 8, DB: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	testdb.Require(t, p, false)
	var empty bool
	if err = p.QueryRow(ctx, "SELECT NOT EXISTS(SELECT FROM dashboard.articles) AND NOT EXISTS(SELECT FROM dashboard.feedback_events)").Scan(&empty); err != nil || !empty {
		t.Fatal("requires empty disposable test database")
	}
	var ids []int64
	defer func() {
		cleanup, stop := testdb.CleanupContext()
		defer stop()
		for _, sql := range []string{
			"DELETE FROM dashboard.article_feedback WHERE article_id=ANY($1)",
			"DELETE FROM dashboard.feedback_events WHERE article_id=ANY($1) OR article_id IS NULL",
			"DELETE FROM dashboard.articles WHERE id=ANY($1)",
		} {
			if _, err := p.Exec(cleanup, sql, ids); err != nil {
				t.Error(err)
			}
		}
		if _, err := p.Exec(cleanup, "UPDATE dashboard.category_weights SET weight=0 WHERE weight<>0"); err != nil {
			t.Error(err)
		}
	}()
	for i := 0; i < 13; i++ {
		var id int64
		err = p.QueryRow(ctx, `INSERT INTO dashboard.articles(is_fixture,canonical_url,original_url,title,source,category_id,published_at,fetched_at)
VALUES($1,$2,$2,'Fixture: test','Test source',(SELECT id FROM dashboard.categories WHERE slug='science'),now(),now()) RETURNING id`, i < 12, fmt.Sprintf("https://example.invalid/%d", i)).Scan(&id)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	mux := func(fixture bool) *http.ServeMux {
		m := http.NewServeMux()
		recommendations.Register(m, p, fixture, 10*time.Second)
		return m
	}
	fake, live := mux(true), mux(false)
	request := func(m *http.ServeMux, i, v int) *httptest.ResponseRecorder {
		method, body, path := "POST", "", "/api/v1/adaptation/reset"
		if i >= 0 {
			path = fmt.Sprintf("%s/%d/feedback", base, ids[i])
			method = "DELETE"
			if v != 0 {
				method = "PUT"
				body = `{"feedback":"interesting"}`
				if v < 0 {
					body = `{"feedback":"not_interesting"}`
				}
			}
		}
		w := httptest.NewRecorder()
		m.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(ctx))
		return w
	}
	check := func(m *http.ServeMux, i, v, want int) {
		t.Helper()
		w := request(m, i, v)
		var response struct{ Data struct{ CategoryWeight *int } }
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &response) != nil || response.Data.CategoryWeight == nil || *response.Data.CategoryWeight != want {
			t.Fatal(i, v, w.Body)
		}
	}
	if request(fake, 12, 1).Code != 404 || request(live, 0, 1).Code != 404 {
		t.Fatal("cross-mode write")
	}
	check(live, 12, 1, 1)
	burst := func(reset bool) {
		done := make(chan int, 24)
		for i := range 24 {
			go func() {
				j := 0
				if reset {
					j = i % 12
					if i%5 == 0 {
						j = -1
					}
				}
				done <- request(fake, j, 1).Code
			}()
		}
		for range 24 {
			if <-done != 200 {
				t.Error("concurrent write failed")
			}
		}
	}
	burst(false)
	var n int
	if err := p.QueryRow(ctx, "SELECT count(*) FROM dashboard.feedback_events WHERE is_fixture").Scan(&n); err != nil || n != 1 {
		t.Fatal("duplicate events", n, err)
	}
	check(fake, 0, -1, -1)
	// Identical category, opposite preferences. Check the actual ranking join in both modes.
	for _, fixture := range []bool{false, true} {
		svc := Service{pool: p, fixture: fixture}
		now := time.Now()
		rows, err := svc.articles(ctx, []string{"Test source"}, now, 0, "", "")
		want := 2
		if fixture {
			want = -2
		}
		if err != nil || len(rows) == 0 {
			t.Fatal(err)
		}
		for _, a := range rows {
			if a.Fixture != fixture || a.Explanation.Learned != want {
				t.Fatal("mode leaked", a)
			}
		}
	}
	check(fake, 0, 0, 0)
	check(fake, 0, 0, 0)
	for i := range 12 {
		check(fake, i, 1, min(10, i+1))
	}
	for i := range 12 {
		check(fake, i, -1, max(-10, min(10, 12-2*(i+1))))
	}
	check(fake, 0, 0, -10)
	burst(true)
	var consistent bool
	err = p.QueryRow(ctx, `SELECT weight=(SELECT least(10,greatest(-10,coalesce(sum(value),0))) FROM dashboard.article_feedback f JOIN dashboard.articles a ON a.id=f.article_id WHERE a.is_fixture)
FROM dashboard.category_weights w JOIN dashboard.categories c ON c.id=w.category_id WHERE w.is_fixture AND c.slug='science'`).Scan(&consistent)
	if err != nil || !consistent {
		t.Fatal("concurrent reset mismatch", err)
	}
	if request(fake, -1, 0).Code != 200 {
		t.Fatal("reset")
	}
	check(live, 12, 1, 1)
	if _, err := p.Exec(ctx, "UPDATE dashboard.articles SET published_at=now()-interval '40 days' WHERE id=ANY($1)", ids); err != nil {
		t.Fatal(err)
	}
	s := Service{pool: p, fixture: true}
	if err := s.prune(ctx, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := p.QueryRow(ctx, "SELECT count(*) FROM dashboard.articles WHERE is_fixture AND preserve_history").Scan(&n); err != nil || n != 12 {
		t.Fatal("lost history", n, err)
	}
	// Simulate a spent work deadline before the deferred database cleanup.
	cancel()
}
