package entertainment

import (
	"bytes"
	"net/url"
	"reflect"
	"strconv"
	"testing"
	"time"
)

func TestDate(t *testing.T) {
	now := time.Date(2025, 1, 1, 1, 0, 0, 0, time.UTC).In(time.FixedZone("west", -5*3600))
	for raw, want := range map[string]string{"": "2024-12-31", "date=2024-02-29": "2024-02-29", "date=2030-01-01": "2030-01-01", "date=2025-02-29": "", "date=0000-01-01": "", "date=2024-1-1": "", "date=": "", "date=2024-01-01&date=2024-01-01": ""} {
		q, _ := url.ParseQuery(raw)
		got, ok := selectedDate(q, now)
		if ok != (want != "") || ok && got != want {
			t.Error(raw, got, ok)
		}
	}
}

func TestDaily(t *testing.T) {
	date := "2024-02-29"
	anon := content(date, "")
	if anon.Horoscope != nil || !anon.ProfileRequired || anon.Affirmation == "" {
		t.Fatal(anon)
	}
	seen := map[string]bool{}
	for sign := range themes {
		d := content(date, sign)
		if d.Horoscope == nil || d.Sign != sign || d.Affirmation != anon.Affirmation || d.ProfileRequired || !reflect.DeepEqual(d, content(date, sign)) {
			t.Fatal(sign)
		}
		seen[*d.Horoscope] = true
	}
	if len(seen) != 12 {
		t.Fatal("expected 12 distinct sign readings")
	}
}

func TestDrawBoundaries(t *testing.T) {
	for i := range 6 {
		got, err := draw("dice", bytes.NewReader([]byte{byte(i)}))
		if err != nil || got != strconv.Itoa(i+1) {
			t.Fatal(i, got, err)
		}
	}
	seen := map[string]bool{}
	for i := range 22 {
		got, err := draw("tarot", bytes.NewReader([]byte{byte(i)}))
		if err != nil || got == "" || seen[got] || got != cards[i] {
			t.Fatal(i, got, err)
		}
		seen[got] = true
	}
	if _, err := draw("dice", bytes.NewReader(nil)); err == nil {
		t.Fatal("missing random source accepted")
	}
}
