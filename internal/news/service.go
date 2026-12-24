package news

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"dashboard/internal/config"
	"dashboard/internal/news/rss"
	"github.com/jackc/pgx/v5/pgxpool"
)

type source struct {
	sample   []byte
	Name     string `json:"name"`
	Category string `json:"category"`
	URL      string `json:"url"`
}
type Service struct {
	pool    *pgxpool.Pool
	sources []source
	fixture bool

	interval, dbTimeout time.Duration
	client              *http.Client
}

func New(ctx context.Context, p *pgxpool.Pool, c config.Config) (*Service, error) {
	s := &Service{pool: p, fixture: c.NewsMode == "fixture", interval: c.NewsInterval, dbTimeout: c.DB,
		client: &http.Client{Timeout: c.NewsTimeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	if s.fixture {
		for _, src := range []source{{Name: "Offline sample", Category: "science"}, {Name: "Fixture Technology", Category: "technology"}, {Name: "Fixture World", Category: "world"}} {
			file := src.Category
			if file == "science" {
				file = "sample"
			}
			sample, err := os.ReadFile("testdata/news/" + file + ".xml")
			if err != nil {
				return nil, err
			}
			src.sample = sample
			s.sources = append(s.sources, src)
		}
	} else {
		b, err := os.ReadFile(c.NewsSources)
		if err != nil {
			return nil, err
		}
		if json.Unmarshal(b, &s.sources) != nil || len(s.sources) == 0 {
			return nil, errors.New("invalid news source list")
		}
	}
	ctx, cancel := context.WithTimeout(ctx, c.DB)
	defer cancel()
	seen := map[string]bool{}
	for _, src := range s.sources {
		if strings.TrimSpace(src.Name) == "" || seen[src.Name] || !s.fixture && (rss.Canonical(src.URL) == "" || !strings.HasPrefix(src.URL, "https://")) {
			return nil, errors.New("sources require unique names and HTTPS URLs")
		}
		seen[src.Name] = true
		var valid bool
		if err := p.QueryRow(ctx, "SELECT EXISTS(SELECT FROM dashboard.categories WHERE slug=$1)", src.Category).Scan(&valid); err != nil || !valid {
			return nil, fmt.Errorf("cannot validate category for %s", src.Name)
		}
	}
	return s, nil
}

func (s *Service) Run(ctx context.Context) {
	for ctx.Err() == nil {
		s.refresh(ctx)
		select {
		case <-ctx.Done():
			return
		case <-time.After(s.interval):
		}
	}
}

func (s *Service) refresh(ctx context.Context) {
	results := make([]rss.Result, len(s.sources))
	var wg sync.WaitGroup
	jobs := make(chan int, len(results))
	for i := range results {
		jobs <- i
	}
	close(jobs)
	for range min(4, len(results)) {
		wg.Go(func() {
			for i := range jobs {
				if ctx.Err() != nil {
					return
				}
				if s.fixture {
					results[i] = rss.Parse(bytes.ReplaceAll(s.sources[i].sample, []byte("{{DATE}}"), []byte(time.Now().UTC().Truncate(24*time.Hour).Format(time.RFC1123Z))))
				} else {
					results[i] = rss.Fetch(ctx, s.client, s.sources[i].URL)
				}
			}
		})
	}
	wg.Wait()
	if ctx.Err() != nil {
		return
	}
	// Commit in configuration order so network timing cannot decide attribution.
	now := time.Now().UTC()
	success := false
	for i, r := range results {
		src := s.sources[i]
		if err := s.save(ctx, src, r, now); err != nil {
			slog.Error("news cache write failed", "source", src.Name)
			_ = s.save(ctx, src, rss.Result{Problem: "cache_error"}, now)
			continue
		}
		if r.Problem == "" {
			success = true
		} else {
			slog.Warn("feed unavailable", "source", src.Name, "reason", r.Problem)
		}
	}
	if success {
		cleanup, cancel := context.WithTimeout(ctx, s.dbTimeout)
		defer cancel()
		if err := s.prune(cleanup, now); err != nil {
			slog.Error("news retention failed")
		}
	}
}
