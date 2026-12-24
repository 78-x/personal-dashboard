package profile

import (
	"dashboard/internal/config"
	"dashboard/internal/database"
	"dashboard/internal/testdb"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestPostgresProfile(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL unset")
	}
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	c := config.Config{URL: url, DB: 3 * time.Second, Location: loc, Max: 3}
	ctx := t.Context()
	pool, err := database.Open(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	testdb.Require(t, pool, false)
	var empty bool
	if err := pool.QueryRow(ctx, "SELECT NOT EXISTS(SELECT FROM dashboard.profiles)").Scan(&empty); err != nil || !empty {
		t.Fatal("requires empty disposable test database")
	}
	clock := time.Date(2025, 1, 1, 2, 0, 0, 0, time.UTC)
	mux := http.NewServeMux()
	Register(mux, pool, c, func() time.Time { return clock })
	request := func(path, body string, want int) string {
		t.Helper()
		method := "GET"
		if body != "" {
			method = "PUT"
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(method, "/api/v1/"+path, strings.NewReader(body)))
		if w.Code != want {
			t.Fatalf("expected %d got %d %s", want, w.Code, w.Body)
		}
		return w.Body.String()
	}
	if !strings.Contains(request("categories", "", 200), `"slug":"science"`) {
		t.Fatal("missing category")
	}
	bad := `{"birthDate":"1990-06-01","interests":["sports","unknown"]}`
	request("profile", bad, 422)
	request("profile", "", 404)
	first := request("profile", `{"birthDate":"2000-01-01","interests":["world","science"]}`, 201)
	var created time.Time
	if err := pool.QueryRow(ctx, "SELECT created_at FROM dashboard.profiles WHERE id=1").Scan(&created); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cleanup, stop := testdb.CleanupContext()
		defer stop()
		_, err := pool.Exec(cleanup, `WITH removed AS (
DELETE FROM dashboard.profile_interests WHERE profile_id IN (SELECT id FROM dashboard.profiles WHERE created_at=$1)
) DELETE FROM dashboard.profiles WHERE id=1 AND created_at=$1`, created)
		if err != nil {
			t.Error(err)
		}
	}()
	if !strings.Contains(first, `"age":24`) {
		t.Fatal(first)
	}
	request("profile", bad, 422)
	if request("profile", "", 200) != first {
		t.Fatal("failed transaction changed profile")
	}
	clock = clock.Add(3 * time.Hour)
	if !strings.Contains(request("profile", "", 200), `"age":25`) {
		t.Fatal("local midnight did not advance age")
	}
	request("profile", `{"birthDate":"2000-02-29","interests":["technology"]}`, 200)
	second, err := database.Open(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	in, err := read(ctx, second)
	if err != nil || in.BirthDate != "2000-02-29" || !slices.Equal(in.Interests, []string{"technology"}) {
		t.Fatal("independent pool read failed", err)
	}
	request("profile", `{"birthDate":"2000-02-29","interests":[]}`, 200)
	var result struct{ Data View }
	if err := json.Unmarshal([]byte(request("profile", "", 200)), &result); err != nil || result.Data.Interests == nil || len(result.Data.Interests) != 0 || result.Data.Zodiac != "pisces" {
		t.Fatal("clear interests", err)
	}
}
