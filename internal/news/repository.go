package news

import (
	"context"
	"dashboard/internal/news/rss"
	"dashboard/internal/recommendations"
	"github.com/jackc/pgx/v5"
	"time"
)

const retention = 30 * 24 * time.Hour

func (s *Service) save(ctx context.Context, src source, r rss.Result, now time.Time) error {
	ctx, cancel := context.WithTimeout(ctx, s.dbTimeout)
	defer cancel()
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var batch pgx.Batch
		for _, a := range r.Items {
			if a.Published.Before(now.Add(-retention)) {
				continue
			}
			batch.Queue(`INSERT INTO dashboard.articles AS old
(is_fixture,canonical_url,original_url,title,source,category_id,published_at,fetched_at)
VALUES ($1,$2,$3,$4,$5,(SELECT id FROM dashboard.categories WHERE slug=$6),$7,$8)
ON CONFLICT(is_fixture,canonical_url) DO UPDATE SET
title=excluded.title,original_url=excluded.original_url,fetched_at=excluded.fetched_at,
published_at=CASE WHEN old.is_fixture OR old.published_at>$9 THEN excluded.published_at ELSE old.published_at END
WHERE old.source=excluded.source`, s.fixture, a.Canonical, a.URL, a.Title, src.Name, src.Category, a.Published, now, now.Add(rss.MaxClockSkew))
		}
		batch.Queue(`INSERT INTO dashboard.news_source_state AS st
(is_fixture,source,last_attempt_at,last_success_at,last_error,skipped)
VALUES ($1,$2,$3,CASE WHEN $4::text='' THEN $3::timestamptz END,$4,$5)
ON CONFLICT(is_fixture,source) DO UPDATE SET last_attempt_at=excluded.last_attempt_at,
last_success_at=coalesce(excluded.last_success_at,st.last_success_at),
last_error=excluded.last_error,skipped=excluded.skipped`, s.fixture, src.Name, now, r.Problem, r.Skipped)
		return tx.SendBatch(ctx, &batch).Close()
	})
}

func (s *Service) prune(ctx context.Context, now time.Time) error {
	// An active feedback transaction holds the article lock. Revisit it next cycle.
	_, err := s.pool.Exec(ctx, `DELETE FROM dashboard.articles WHERE id IN (
 SELECT id FROM dashboard.articles WHERE is_fixture=$1 AND published_at<$2
 AND NOT preserve_history FOR UPDATE SKIP LOCKED)`, s.fixture, now.Add(-retention))
	return err
}

type Article struct {
	recommendations.Ranking
	ID        int64     `json:"id"`
	Title     string    `json:"title"`
	Source    string    `json:"source"`
	URL       string    `json:"url"`
	Category  string    `json:"category"`
	Published time.Time `json:"publishedAt"`
	Fixture   bool      `json:"isFixture"`
}

func (s *Service) articles(ctx context.Context, names []string, now time.Time, id int64, category, source string) ([]Article, error) {
	rows, err := s.pool.Query(ctx, `SELECT a.id,a.title,a.source,a.original_url,c.slug,a.published_at,a.is_fixture,i.category_id IS NOT NULL,coalesce(w.weight,0),coalesce(f.value,0)
FROM dashboard.articles a JOIN dashboard.categories c ON c.id=a.category_id
LEFT JOIN dashboard.profile_interests i ON i.category_id=c.id
LEFT JOIN dashboard.category_weights w ON w.is_fixture=a.is_fixture AND w.category_id=c.id
LEFT JOIN dashboard.article_feedback f ON f.article_id=a.id
WHERE a.is_fixture=$1 AND (a.source=ANY($2::text[]) OR ($3::bigint=a.id AND a.preserve_history))
AND (($3::bigint=0 AND a.published_at BETWEEN $4 AND $7) OR a.id=$3)
AND ($5='' OR c.slug=$5) AND ($6='' OR a.source=$6)
ORDER BY a.published_at DESC,a.id DESC`, s.fixture, names, id, now.Add(-retention), category, source, now.Add(rss.MaxClockSkew))
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Article, error) {
		var a Article
		var interested bool
		var weight, value int
		err := row.Scan(&a.ID, &a.Title, &a.Source, &a.URL, &a.Category, &a.Published, &a.Fixture, &interested, &weight, &value)
		if err == nil {
			a.Ranking = recommendations.Evaluate(now, a.Published, a.Category, interested, weight, value)
		}
		return a, err
	})
}

type state struct {
	Name     string     `json:"source"`
	Category string     `json:"category"`
	Attempt  *time.Time `json:"lastAttemptAt"`
	Success  *time.Time `json:"lastSuccessAt"`
	Problem  string     `json:"error,omitempty"`
	Skipped  int        `json:"skipped"`
	Status   string     `json:"status"`
	Cached   bool       `json:"hasCachedArticles"`
}

func (s *Service) states(ctx context.Context, names []string, now time.Time) ([]state, error) {
	rows, err := s.pool.Query(ctx, `SELECT n.name,st.last_attempt_at,st.last_success_at,coalesce(st.last_error,''),coalesce(st.skipped,0),
EXISTS(SELECT FROM dashboard.articles a WHERE a.is_fixture=$1 AND a.source=n.name AND a.published_at BETWEEN $3 AND $4)
FROM unnest($2::text[]) WITH ORDINALITY n(name,pos)
LEFT JOIN dashboard.news_source_state st ON st.is_fixture=$1 AND st.source=n.name ORDER BY n.pos`, s.fixture, names, now.Add(-retention), now.Add(rss.MaxClockSkew))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var states []state
	for rows.Next() {
		var st state
		if err := rows.Scan(&st.Name, &st.Attempt, &st.Success, &st.Problem, &st.Skipped, &st.Cached); err != nil {
			return nil, err
		}
		st.Category = s.sources[len(states)].Category
		switch {
		case st.Attempt == nil:
			st.Status = "loading"
		case st.Problem != "" || st.Success == nil || now.Sub(*st.Success) > 2*s.interval:
			st.Status = "unavailable"
			if st.Cached {
				st.Status = "stale"
			}
		default:
			st.Status = "ready"
		}
		states = append(states, st)
	}
	return states, rows.Err()
}
