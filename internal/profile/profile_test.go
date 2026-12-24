package profile

import (
	"dashboard/internal/config"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestAge(t *testing.T) {
	for _, tc := range []struct {
		birth, today string
		want         int
	}{
		{"2000-05-15", "2026-05-14", 25}, {"2000-05-15", "2026-05-15", 26}, {"2000-05-15", "2026-05-16", 26},
		{"2000-02-29", "2023-02-28", 22}, {"2000-02-29", "2023-03-01", 23}, {"2000-02-29", "2024-02-28", 23}, {"2000-02-29", "2024-02-29", 24}, {"2024-01-01", "2024-01-01", 0},
	} {
		today, _ := time.Parse(time.DateOnly, tc.today)
		if got := (Input{BirthDate: tc.birth}).view(today).Age; got != tc.want {
			t.Errorf("%v got %d", tc, got)
		}
	}
}

func TestZodiacBoundaries(t *testing.T) {
	previous := "capricorn"
	for _, pair := range []string{"01-20 aquarius", "02-19 pisces", "03-21 aries", "04-20 taurus", "05-21 gemini", "06-21 cancer", "07-23 leo", "08-23 virgo", "09-23 libra", "10-23 scorpio", "11-22 sagittarius", "12-22 capricorn"} {
		date, next, _ := strings.Cut(pair, " ")
		d, _ := time.Parse(time.DateOnly, "2024-"+date)
		if zodiac(d) != next || zodiac(d.AddDate(0, 0, -1)) != previous {
			t.Error(pair)
		}
		previous = next
	}
}

func TestInvalidProfile(t *testing.T) {
	mux := http.NewServeMux()
	loc, _ := time.LoadLocation("America/New_York")
	Register(mux, nil, config.Config{DB: time.Second, Location: loc}, func() time.Time { return time.Date(2025, 1, 1, 2, 0, 0, 0, time.UTC) })
	for body, status := range map[string]int{
		`{"birthDate":"2025-01-01","interests":[]}`:                            422,
		`{"birthDate":"1900-02-29","interests":[]}`:                            422,
		`{"birthDate":"0000-01-01","interests":[]}`:                            422,
		`{"birthDate":"2000-01-01","interests":["science","world","science"]}`: 422,
		`{"birthDate":"2000-01-01"}`:                                           422,
		`{"birthDate":"2000-01-01","interests":null}`:                          422,
		`{"age":1}`: 400, `{} {}`: 400, `{`: 400,
	} {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("PUT", "/api/v1/profile", strings.NewReader(body)))
		if w.Code != status {
			t.Error(body, w.Code)
		}
	}
}
