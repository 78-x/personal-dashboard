package entertainment

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type event struct {
	ID        int64     `json:"id"`
	Kind      string    `json:"kind"`
	Result    string    `json:"result"`
	CreatedAt time.Time `json:"createdAt"`
}

func record(ctx context.Context, p *pgxpool.Pool, kind, result string) (event, error) {
	e := event{Kind: kind, Result: result}
	err := p.QueryRow(ctx, `INSERT INTO dashboard.entertainment_draws(kind,result)
VALUES ($1,$2) RETURNING id,created_at`, kind, result).Scan(&e.ID, &e.CreatedAt)
	return e, err
}

func history(ctx context.Context, p *pgxpool.Pool, before int64, limit int) ([]event, error) {
	rows, err := p.Query(ctx, `SELECT id,kind,result,created_at FROM dashboard.entertainment_draws
WHERE ($1::bigint=0 OR id<$1) ORDER BY id DESC LIMIT $2`, before, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[event])
}
