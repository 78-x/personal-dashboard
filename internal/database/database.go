package database

import (
	"context"
	"dashboard/internal/config"
	"errors"
	"github.com/jackc/pgx/v5/pgxpool"
)

func Open(ctx context.Context, c config.Config) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(c.URL)
	if err != nil {
		return nil, errors.New("invalid PostgreSQL settings")
	}
	cfg.MaxConns = c.Max
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, errors.New("cannot initialize pool")
	}
	ctx, cancel := context.WithTimeout(ctx, c.DB)
	defer cancel()
	if err = Ready(ctx, pool); err != nil {
		pool.Close()
		return nil, err
	}
	return pool, nil
}

func Ready(ctx context.Context, p *pgxpool.Pool) error {
	var ok bool
	if err := p.QueryRow(ctx, `SELECT to_regclass('dashboard.profiles') IS NOT NULL
 AND to_regclass('dashboard.categories') IS NOT NULL
 AND to_regclass('dashboard.profile_interests') IS NOT NULL
 AND to_regclass('dashboard.habits') IS NOT NULL
 AND EXISTS(SELECT FROM pg_attribute WHERE attrelid=to_regclass('dashboard.habits') AND attname='created_on' AND NOT attisdropped)
 AND to_regclass('dashboard.feedback_events') IS NOT NULL
 AND to_regclass('dashboard.article_feedback') IS NOT NULL
 AND to_regclass('dashboard.category_weights') IS NOT NULL
 AND to_regclass('dashboard.articles') IS NOT NULL
 AND to_regclass('dashboard.news_source_state') IS NOT NULL
 AND to_regclass('dashboard.entertainment_draws') IS NOT NULL
 AND to_regclass('dashboard.habit_completions') IS NOT NULL`).Scan(&ok); err != nil {
		return errors.New("database unavailable")
	}
	if !ok {
		return errors.New("dashboard tables missing, apply migrations")
	}
	return nil
}
