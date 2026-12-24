package recommendations

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type change struct {
	ID       int64  `json:"articleId"`
	Category string `json:"category"`
	Feedback string `json:"feedback"`
	Weight   int    `json:"categoryWeight"`
	Changed  bool   `json:"changed"`
}

// All feedback mutations and resets take the same transaction lock per mode.
// READ COMMITTED gives subsequent statements a fresh snapshot after waiting.
func mutate(ctx context.Context, p *pgxpool.Pool, fixture bool, fn func(pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, p, func(tx pgx.Tx) error {
		key := 0
		if fixture {
			key = 1
		}
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(61342,$1)", key); err != nil {
			return err
		}
		return fn(tx)
	})
}

func set(ctx context.Context, p *pgxpool.Pool, fixture bool, id int64, value int) (change, error) {
	out := change{ID: id, Feedback: label(value)}
	err := mutate(ctx, p, fixture, func(tx pgx.Tx) error {
		var category, old int
		err := tx.QueryRow(ctx, `SELECT a.category_id,c.slug,coalesce(f.value,0),coalesce(w.weight,0)
FROM dashboard.articles a JOIN dashboard.categories c ON c.id=a.category_id
LEFT JOIN dashboard.article_feedback f ON f.article_id=a.id
LEFT JOIN dashboard.category_weights w ON w.category_id=a.category_id AND w.is_fixture=a.is_fixture
WHERE a.id=$1 AND a.is_fixture=$2 FOR UPDATE OF a`, id, fixture).Scan(&category, &out.Category, &old, &out.Weight)
		if err != nil || old == value {
			return err
		}
		out.Changed = true
		if value == 0 {
			_, err = tx.Exec(ctx, "DELETE FROM dashboard.article_feedback WHERE article_id=$1", id)
		} else {
			_, err = tx.Exec(ctx, `INSERT INTO dashboard.article_feedback(article_id,value) VALUES($1,$2)
ON CONFLICT(article_id) DO UPDATE SET value=excluded.value,updated_at=clock_timestamp()`, id, value)
		}
		if err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "UPDATE dashboard.articles SET preserve_history=true WHERE id=$1", id); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `INSERT INTO dashboard.feedback_events(is_fixture,article_id,previous_value,new_value)
VALUES($1,$2,$3,$4)`, fixture, id, old, value); err != nil {
			return err
		}
		var total int
		if err = tx.QueryRow(ctx, `SELECT coalesce(sum(f.value),0) FROM dashboard.article_feedback f
JOIN dashboard.articles a ON a.id=f.article_id WHERE a.is_fixture=$1 AND a.category_id=$2`, fixture, category).Scan(&total); err != nil {
			return err
		}
		out.Weight = max(-Bound, min(Bound, total))
		_, err = tx.Exec(ctx, `INSERT INTO dashboard.category_weights(is_fixture,category_id,weight) VALUES($1,$2,$3)
ON CONFLICT(is_fixture,category_id) DO UPDATE SET weight=excluded.weight,updated_at=clock_timestamp()`, fixture, category, out.Weight)
		return err
	})
	return out, err
}

func reset(ctx context.Context, p *pgxpool.Pool, fixture bool) error {
	return mutate(ctx, p, fixture, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM dashboard.article_feedback f USING dashboard.articles a
WHERE a.id=f.article_id AND a.is_fixture=$1`, fixture); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "UPDATE dashboard.category_weights SET weight=0,updated_at=clock_timestamp() WHERE is_fixture=$1", fixture); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "INSERT INTO dashboard.feedback_events(is_fixture,previous_value,new_value) VALUES($1,0,0)", fixture)
		return err
	})
}
