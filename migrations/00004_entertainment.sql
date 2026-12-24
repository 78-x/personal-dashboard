-- +goose Up
CREATE TABLE dashboard.entertainment_draws (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    kind text NOT NULL,
    result text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    CHECK ((kind = 'dice' AND result IN ('1','2','3','4','5','6'))
        OR (kind = 'tarot' AND btrim(result) <> ''))
);

-- +goose Down
DROP TABLE dashboard.entertainment_draws;
