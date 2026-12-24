// Package rss normalizes publisher feeds without database or ranking dependencies.
package rss

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/mmcdole/gofeed"
)

const maxBytes = 5 << 20

type Item struct {
	Title, URL, Canonical string
	Published             time.Time
}
type Result struct {
	Items   []Item
	Skipped int
	Problem string
}

func Canonical(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || (u.Scheme != "https" && u.Scheme != "http") || len(raw) > 2000 || strings.ContainsAny(raw, " \r\n\t") {
		return ""
	}
	u.Host = strings.ToLower(u.Host)
	if u.Scheme == "https" && u.Port() == "443" || u.Scheme == "http" && u.Port() == "80" {
		u.Host = u.Host[:strings.LastIndex(u.Host, ":")]
	}
	if u.Path == "" {
		u.Path = "/"
	}
	u.Fragment = ""
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return ""
	}
	for k := range q {
		key := strings.ToLower(k)
		if strings.HasPrefix(key, "utm_") || key == "fbclid" || key == "gclid" || key == "at_medium" || key == "at_campaign" {
			q.Del(k)
		}
	}
	u.RawQuery = q.Encode()
	u.ForceQuery = false
	if len(u.String()) > 2000 {
		return ""
	}
	return u.String()
}

func Fetch(ctx context.Context, client *http.Client, address string) Result {
	req, err := http.NewRequestWithContext(ctx, "GET", address, nil)
	if err != nil {
		return Result{Problem: "invalid_source"}
	}
	req.Header.Set("User-Agent", "PersonalDashboard/1.0 RSS reader")
	resp, err := client.Do(req)
	if err != nil {
		return failure(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return Result{Problem: "http_error"}
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return failure(err)
	}
	return Parse(body)
}

func failure(err error) Result {
	if errors.Is(err, context.DeadlineExceeded) {
		return Result{Problem: "timeout"}
	}
	return Result{Problem: "network_error"}
}

// MaxClockSkew tolerates small publisher clock errors without admitting scheduled stories.
const MaxClockSkew = 15 * time.Minute

func Parse(body []byte) Result {
	return parseAt(body, time.Now())
}

func parseAt(body []byte, now time.Time) Result {
	if len(body) > maxBytes {
		return Result{Problem: "too_large"}
	}
	// Reject truncated XML even if the tolerant feed parser could recover a prefix.
	dec := xml.NewDecoder(bytes.NewReader(body))
	depth := 0
	for {
		token, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return Result{Problem: "malformed_feed"}
		}
		switch token.(type) {
		case xml.StartElement:
			depth++
		case xml.EndElement:
			depth--
		}
		if depth > 100 {
			return Result{Problem: "malformed_feed"}
		}
	}
	feed, err := gofeed.NewParser().Parse(bytes.NewReader(body))
	if err != nil || feed == nil || feed.FeedType != "rss" && feed.FeedType != "atom" {
		return Result{Problem: "malformed_feed"}
	}
	var out Result
	seen := map[string]bool{}
	for _, entry := range feed.Items {
		link := strings.TrimSpace(entry.Link)
		key := Canonical(link)
		title := strings.Join(strings.Fields(entry.Title), " ")
		published := entry.PublishedParsed
		if published == nil && feed.FeedType == "atom" {
			published = entry.UpdatedParsed
		}
		if key == "" || seen[key] || title == "" || !utf8.ValidString(title) || strings.ContainsRune(title, 0) ||
			published == nil || published.Year() < 1 || published.Year() > 9999 || published.After(now.Add(MaxClockSkew)) {
			out.Skipped++
			continue
		}
		seen[key] = true
		out.Items = append(out.Items, Item{title, link, key, published.UTC()})
		if len(out.Items) == 50 {
			break
		}
	}
	if len(out.Items) == 0 && out.Skipped > 0 {
		out.Problem = "no_valid_items"
	}
	return out
}
