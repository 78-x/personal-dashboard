-- +goose Up
CREATE TABLE dashboard.category_weights (
    is_fixture boolean NOT NULL,
    category_id smallint REFERENCES dashboard.categories(id),
    weight smallint NOT NULL DEFAULT 0 CHECK (weight BETWEEN -10 AND 10),
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (is_fixture, category_id)
);
INSERT INTO dashboard.category_weights(is_fixture, category_id)
SELECT mode,id FROM dashboard.categories CROSS JOIN (VALUES(true),(false)) AS modes(mode);

CREATE TABLE dashboard.article_feedback (
    article_id bigint PRIMARY KEY REFERENCES dashboard.articles(id) ON DELETE RESTRICT,
    value smallint NOT NULL CHECK(value IN (-1,1)),
    updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE dashboard.feedback_events (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    is_fixture boolean NOT NULL,
    article_id bigint REFERENCES dashboard.articles(id) ON DELETE RESTRICT,
    previous_value smallint NOT NULL CHECK(previous_value BETWEEN -1 AND 1),
    new_value smallint NOT NULL CHECK(new_value BETWEEN -1 AND 1),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    CHECK ((article_id IS NULL AND previous_value=0 AND new_value=0)
        OR (article_id IS NOT NULL AND previous_value<>new_value))
);
CREATE INDEX feedback_history ON dashboard.feedback_events(is_fixture,id DESC);

-- +goose Down
DROP TABLE dashboard.feedback_events, dashboard.article_feedback, dashboard.category_weights;
