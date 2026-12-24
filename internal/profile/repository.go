package profile

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"time"
)

var errUnknown = errors.New("unknown category")

// CurrentSign returns an empty sign when no profile has been created.
func CurrentSign(ctx context.Context, p *pgxpool.Pool) (string, error) {
	var birth time.Time
	err := p.QueryRow(ctx, "SELECT birth_date FROM dashboard.profiles WHERE id=1").Scan(&birth)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return zodiac(birth), nil
}

type Category struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
}

func categories(ctx context.Context, p *pgxpool.Pool) ([]Category, error) {
	rows, err := p.Query(ctx, "SELECT slug,name FROM dashboard.categories ORDER BY slug")
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Category])
}

func read(ctx context.Context, p *pgxpool.Pool) (Input, error) {
	var in Input
	err := p.QueryRow(ctx, `SELECT to_char(birth_date,'YYYY-MM-DD'),
ARRAY(SELECT c.slug FROM dashboard.profile_interests i
JOIN dashboard.categories c ON c.id=i.category_id
WHERE i.profile_id=p.id ORDER BY c.slug)
FROM dashboard.profiles p WHERE id=1`).Scan(&in.BirthDate, &in.Interests)
	return in, err
}

func save(ctx context.Context, p *pgxpool.Pool, in Input) (bool, error) {
	tx, err := p.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = tx.Rollback(cleanup)
	}()
	tag, err := tx.Exec(ctx, `INSERT INTO dashboard.profiles(id,birth_date) VALUES(1,$1::text::date)
ON CONFLICT(id) DO NOTHING`, in.BirthDate)
	if err != nil {
		return false, err
	}
	created := tag.RowsAffected() == 1
	// Lock the singleton before replacing its interests, serializing competing writers.
	if !created {
		_, err = tx.Exec(ctx, `UPDATE dashboard.profiles SET birth_date=$1::text::date,updated_at=clock_timestamp() WHERE id=1`, in.BirthDate)
		if err != nil {
			return false, err
		}
	}
	if _, err = tx.Exec(ctx, "DELETE FROM dashboard.profile_interests WHERE profile_id=1"); err != nil {
		return false, err
	}
	tag, err = tx.Exec(ctx, `INSERT INTO dashboard.profile_interests(profile_id,category_id)
SELECT 1,id FROM dashboard.categories WHERE slug=ANY($1::text[])`, in.Interests)
	if err != nil {
		return false, err
	}
	if tag.RowsAffected() != int64(len(in.Interests)) {
		return false, errUnknown
	}
	return created, tx.Commit(ctx)
}
