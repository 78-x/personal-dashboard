package entertainment

import (
	"dashboard/internal/testdb"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"dashboard/internal/config"
	"dashboard/internal/database"
)

func TestPostgresEntertainment(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL unset")
	}
	ctx := t.Context()
	c := config.Config{URL: url, DB: 4 * time.Second, Max: 2, Location: time.UTC}
	p, err := database.Open(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	testdb.Require(t, p, false)
	rows, err := history(ctx, p, 0, 1)
	if err != nil || len(rows) != 0 {
		t.Fatal("requires empty test history")
	}
	var ids []int64
	defer func() {
		cleanup, stop := testdb.CleanupContext()
		defer stop()
		if _, err := p.Exec(cleanup, "DELETE FROM dashboard.entertainment_draws WHERE id=ANY($1::bigint[])", ids); err != nil {
			t.Error(err)
		}
	}()
	mux := http.NewServeMux()
	Register(mux, p, c, time.Now)
	call := func(method, path string, status int) string {
		t.Helper()
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(method, base+path, nil))
		if w.Code != status || status < 300 && !strings.Contains(w.Body.String(), "For entertainment only") {
			t.Fatal(path, w.Code, w.Body)
		}
		return w.Body.String()
	}
	call("GET", "/daily?date=2024-02-29", 200)
	call("GET", "/daily?date=2023-02-29", 422)
	call("GET", "/dice", 405)
	call("GET", "/tarot", 405)
	call("GET", "/history?limit=101", 422)
	if !strings.Contains(call("GET", "/history", 200), `"data":[]`) {
		t.Fatal("unexpected automatic draw")
	}
	var saved []event
	for _, kind := range []string{"dice", "dice", "tarot", "tarot"} {
		var response struct{ Data event }
		if err := json.Unmarshal([]byte(call("POST", "/"+kind, 201)), &response); err != nil {
			t.Fatal(err)
		}
		e := response.Data
		ids = append(ids, e.ID)
		if e.Kind != kind || e.ID < 1 || e.CreatedAt.IsZero() || kind == "dice" && !slices.Contains([]string{"1", "2", "3", "4", "5", "6"}, e.Result) || kind == "tarot" && !slices.Contains(cards, e.Result) {
			t.Fatal(e)
		}
		saved = append(saved, e)
	}
	other, err := database.Open(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	rows, err = history(ctx, other, 0, 10)
	if err != nil || len(rows) != 4 {
		t.Fatal(rows, err)
	}
	for i, e := range rows {
		want := saved[len(saved)-1-i]
		if e.ID != want.ID || e.Result != want.Result || e.Kind != want.Kind || !e.CreatedAt.Equal(want.CreatedAt) {
			t.Fatal(e, want)
		}
	}
	page, err := history(ctx, other, rows[1].ID, 1)
	if err != nil || len(page) != 1 || page[0].ID != rows[2].ID {
		t.Fatal(page, err)
	}
}
