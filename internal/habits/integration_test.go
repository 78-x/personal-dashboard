package habits

import (
	"dashboard/internal/testdb"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"dashboard/internal/config"
	"dashboard/internal/database"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestPostgresHabits(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL unset")
	}
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	c := config.Config{URL: url, DB: 5 * time.Second, Location: loc, Max: 5}
	ctx := t.Context()
	p, err := database.Open(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	testdb.Require(t, p, false)
	var empty bool
	if err := p.QueryRow(ctx, "SELECT NOT EXISTS(SELECT FROM dashboard.habits)").Scan(&empty); err != nil || !empty {
		t.Fatal("requires empty disposable test database")
	}

	now := time.Date(2025, 3, 9, 4, 59, 0, 0, time.UTC) // March 8, 23:59 local
	mux := http.NewServeMux()
	Register(mux, p, c, func() time.Time { return now })
	call := func(method, path, body string, status int) string {
		t.Helper()
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(method, base+path, strings.NewReader(body)))
		if w.Code != status {
			t.Errorf("%s %s expected %d got %d %s", method, path, status, w.Code, w.Body)
		}
		return w.Body.String()
	}
	expect := func(s, part string) {
		t.Helper()
		if !strings.Contains(s, part) {
			t.Fatalf("missing %s in %s", part, s)
		}
	}
	call("POST", "", `{"name":" "}`, 422)
	var resp struct{ Data habit }
	if err := json.Unmarshal([]byte(call("POST", "", `{"name":" Walk ","description":"Park"}`, 201)), &resp); err != nil || resp.Data.ID == 0 {
		t.Fatal("creation failed")
	}
	id := resp.Data.ID
	defer func() {
		cleanup, stop := testdb.CleanupContext()
		defer stop()
		if _, err := p.Exec(cleanup, "DELETE FROM dashboard.habit_completions WHERE habit_id=$1", id); err != nil {
			t.Error(err)
		}
		if _, err := p.Exec(cleanup, "DELETE FROM dashboard.habits WHERE id=$1", id); err != nil {
			t.Error(err)
		}
	}()
	path := "/" + strconv.FormatInt(id, 10)
	a := path + "/completions/2025-03-08"
	b := path + "/completions/2025-03-09"
	on, off := `{"completed":true}`, `{"completed":false}`
	expect(call("GET", "", "", 200), `"date":"2025-03-08"`)
	expect(call("GET", "?date=2025-03-07", "", 200), `"data":[]`)
	call("PUT", b, on, 422)
	call("PUT", path+"/completions/2025-03-07", on, 422)
	call("PUT", path+"/completions/2025-02-29", on, 422)
	call("PUT", "/9223372036854775807/completions/2025-03-08", on, 404)
	call("PUT", a, "{}", 422)
	call("GET", "?date=bad", "", 422)
	call("GET", "/history?from=2025-01-01", "", 422)
	call("PATCH", path, `{"name":""}`, 422)
	expect(call("PATCH", path, `{"name":"Run"}`, 200), `"description":"Park"`)
	done := make(chan bool, 12)
	for range 12 {
		go func() { call("PUT", a, on, 200); done <- true }()
	}
	for range 12 {
		<-done
	}
	_, err = p.Exec(ctx, "INSERT INTO dashboard.habit_completions VALUES ($1,'2025-03-08',now())", id)
	var pgerr *pgconn.PgError
	if !errors.As(err, &pgerr) || pgerr.Code != "23505" {
		t.Fatal("missing unique constraint", err)
	}
	now = now.Add(time.Minute)
	// A zone switch must not move the creation boundary to March 9 UTC.
	c.Location = time.UTC
	mux = http.NewServeMux()
	Register(mux, p, c, func() time.Time { return now })
	expect(call("GET", "?date=2025-03-08", "", 200), `"completed":true`)
	call("PUT", a, on, 200)
	c.Location = loc
	mux = http.NewServeMux()
	Register(mux, p, c, func() time.Time { return now })
	expect(call("GET", "", "", 200), `"completed":false`)
	expect(call("GET", "?date=2025-03-08", "", 200), `"completed":true`)
	call("PUT", b, on, 200)
	call("PUT", a, off, 200)
	call("PUT", a, off, 200)
	expect(call("GET", "?date=2025-03-08", "", 200), `"completed":false`)
	expect(call("GET", "", "", 200), `"completed":true`)
	now = now.Add(23 * time.Hour)
	expect(call("GET", "", "", 200), `"date":"2025-03-10"`)
	call("PUT", a, on, 200)
	call("DELETE", path, "", 204)
	call("PUT", a, off, 409)
	call("PUT", path+"/completions/2025-03-10", on, 409)
	call("PATCH", path, `{"name":"Other"}`, 409)
	expect(call("GET", "", "", 200), `"data":[]`)
	expect(call("GET", "/history?from=2025-03-09&to=2025-03-09", "", 200), `"completedDates":["2025-03-09"]`)
	second, err := database.Open(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	rows, err := report(ctx, second, "2025-03-08", "2025-03-10")
	if err != nil || len(rows) != 1 || rows[0].ID != id || rows[0].Name != "Run" || !rows[0].Archived || strings.Join(rows[0].Dates, ",") != "2025-03-08,2025-03-09" {
		t.Fatal("history mismatch", rows, err)
	}
}
