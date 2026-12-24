package habits

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type habit struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
}
type daily struct {
	habit
	Completed bool `json:"completed"`
}
type history struct {
	ID       int64    `json:"habitId"`
	Name     string   `json:"name"`
	Archived bool     `json:"archived"`
	Dates    []string `json:"completedDates"`
}

var archived = errors.New("habit is archived")
var tooEarly = errors.New("date precedes habit creation")

func list(ctx context.Context, p *pgxpool.Pool, date string) ([]daily, error) {
	rows, err := p.Query(ctx, `SELECT h.id,h.name,h.description,c.habit_id IS NOT NULL
FROM dashboard.habits h LEFT JOIN dashboard.habit_completions c
ON c.habit_id=h.id AND c.completion_date=$1::text::date
WHERE h.deleted_at IS NULL AND h.created_on<=$1::text::date ORDER BY h.id`, date)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (daily, error) {
		var d daily
		err := r.Scan(&d.ID, &d.Name, &d.Description, &d.Completed)
		return d, err
	})
}

func report(ctx context.Context, p *pgxpool.Pool, from, to string) ([]history, error) {
	rows, err := p.Query(ctx, `SELECT h.id,h.name,h.deleted_at IS NOT NULL,
array_agg(to_char(c.completion_date,'YYYY-MM-DD') ORDER BY c.completion_date)
FROM dashboard.habit_completions c JOIN dashboard.habits h ON h.id=c.habit_id
WHERE c.completion_date BETWEEN $1::text::date AND $2::text::date
GROUP BY h.id ORDER BY h.id`, from, to)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[history])
}

func create(ctx context.Context, p *pgxpool.Pool, in edit, now time.Time) (habit, error) {
	var h habit
	err := p.QueryRow(ctx, `INSERT INTO dashboard.habits(name,description,created_at,created_on)
VALUES($1,coalesce($2::text,''),$3,$4::text::date) RETURNING id,name,description`, in.Name, in.Description, now, now.Format(time.DateOnly)).Scan(&h.ID, &h.Name, &h.Description)
	return h, err
}

// Lock this habit before checking its state so archival cannot race a completion.
func change(ctx context.Context, p *pgxpool.Pool, id int64, apply func(pgx.Tx, time.Time) error) error {
	return pgx.BeginFunc(ctx, p, func(tx pgx.Tx) error {
		var created time.Time
		var deleted bool
		err := tx.QueryRow(ctx, "SELECT created_on,deleted_at IS NOT NULL FROM dashboard.habits WHERE id=$1 FOR UPDATE", id).Scan(&created, &deleted)
		if err != nil {
			return err
		}
		if deleted {
			return archived
		}
		return apply(tx, created)
	})
}

func complete(ctx context.Context, p *pgxpool.Pool, id int64, date string, on bool) error {
	return change(ctx, p, id, func(tx pgx.Tx, created time.Time) error {
		if date < created.Format(time.DateOnly) {
			return tooEarly
		}
		sql := `DELETE FROM dashboard.habit_completions WHERE habit_id=$1 AND completion_date=$2::text::date`
		if on {
			sql = `INSERT INTO dashboard.habit_completions(habit_id,completion_date)
VALUES($1,$2::text::date) ON CONFLICT (habit_id,completion_date) DO NOTHING`
		}
		_, err := tx.Exec(ctx, sql, id, date)
		return err
	})
}

func update(ctx context.Context, p *pgxpool.Pool, id int64, in edit) (habit, error) {
	var h habit
	err := change(ctx, p, id, func(tx pgx.Tx, _ time.Time) error {
		return tx.QueryRow(ctx, `UPDATE dashboard.habits SET name=coalesce($2,name),description=coalesce($3,description)
WHERE id=$1 RETURNING id,name,description`, id, in.Name, in.Description).Scan(&h.ID, &h.Name, &h.Description)
	})
	return h, err
}

func archive(ctx context.Context, p *pgxpool.Pool, id int64, now time.Time) error {
	return change(ctx, p, id, func(tx pgx.Tx, _ time.Time) error {
		_, err := tx.Exec(ctx, "UPDATE dashboard.habits SET deleted_at=$2 WHERE id=$1", id, now)
		return err
	})
}
