package rss

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestNormalization(t *testing.T) {
	for raw, want := range map[string]string{
		"https://EXAMPLE.org:443/a?z=2&utm_medium=rss&x=1#head": "https://example.org/a?x=1&z=2",
		"https://example.org/?id=123&fbclid=abc":                "https://example.org/?id=123",
		"javascript:alert(1)":                                   "", "/relative": "", "https://user:password@example.org/": "",
	} {
		if got := Canonical(raw); got != want {
			t.Errorf("%q got %q", raw, got)
		}
	}
}

func TestFeeds(t *testing.T) {
	atom := `<feed xmlns="http://www.w3.org/2005/Atom"><title>Science</title><entry><title>  Test   story </title><updated>2026-05-02T10:00:00+02:00</updated><link href="https://example.org/story"/></entry></feed>`
	r := Parse([]byte(atom))
	if len(r.Items) != 1 || r.Items[0].Title != "Test story" || r.Items[0].Published.Hour() != 8 {
		t.Fatal(r)
	}
	item := `<item><title>Story</title><link>https://example.org/story</link><pubDate>Sat, 02 May 2026 08:00:00 GMT</pubDate></item>`
	body := `<rss version="2.0"><channel><title>Local</title>` + item + strings.Replace(item, "/story", "/story?utm_source=test", 1) + `<item><title>Incomplete</title></item></channel></rss>`
	r = Parse([]byte(body))
	if len(r.Items) != 1 || r.Skipped != 2 {
		t.Fatal(r)
	}
	for _, body := range []string{"<rss><channel>", "not xml", "<html>bad</html>", strings.Repeat("x", maxBytes+1)} {
		if Parse([]byte(body)).Problem == "" {
			t.Fatal("invalid body accepted")
		}
	}
}

func TestFutureFeed(t *testing.T) {
	body := `<rss version="2.0"><channel><title>Test</title><item><title>Invalid</title><link>https://example.org/a</link><pubDate>Fri, 01 Jan 2100 00:00:00 GMT</pubDate></item></channel></rss>`
	now := time.Date(2026, 5, 2, 8, 0, 0, 0, time.UTC)
	r := parseAt([]byte(body), now)
	if len(r.Items) != 0 || r.Skipped != 1 || r.Problem != "no_valid_items" {
		t.Fatal(r)
	}
	atom := `<feed xmlns="http://www.w3.org/2005/Atom"><title>Tests</title>
<entry><title>Future</title><updated>2026-05-02T08:15:01Z</updated><link href="https://example.org/story"/></entry>
<entry><title>Boundary</title><updated>2026-05-02T10:15:00+02:00</updated><link href="https://example.org/story"/></entry>
</feed>`
	r = parseAt([]byte(atom), now)
	if len(r.Items) != 1 || r.Items[0].Title != "Boundary" || r.Skipped != 1 || r.Problem != "" {
		t.Fatal(r)
	}
}

func TestLocalFailures(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/timeout":
			<-r.Context().Done()
		case "/error":
			w.WriteHeader(503)
		default:
			w.Write([]byte("<rss>"))
		}
	}))
	defer srv.Close()
	for path, want := range map[string]string{"/timeout": "timeout", "/error": "http_error", "/bad": "malformed_feed"} {
		client := srv.Client()
		client.Timeout = time.Second
		if path == "/timeout" {
			client.Timeout = 50 * time.Millisecond
		}
		if got := Fetch(t.Context(), client, srv.URL+path); got.Problem != want {
			t.Fatal(path, got)
		}
	}
}
