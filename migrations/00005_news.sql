-- +goose Up
CREATE TABLE dashboard.articles (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    is_fixture boolean NOT NULL,
    canonical_url text NOT NULL,
    original_url text NOT NULL,
    title text NOT NULL,
    source text NOT NULL,
    category_id smallint NOT NULL REFERENCES dashboard.categories(id),
    published_at timestamptz NOT NULL,
    fetched_at timestamptz NOT NULL,
    preserve_history boolean NOT NULL DEFAULT false,
    UNIQUE (is_fixture, canonical_url)
);
CREATE INDEX articles_recent ON dashboard.articles(is_fixture,published_at DESC,id DESC);
CREATE INDEX articles_category ON dashboard.articles(is_fixture,category_id,published_at DESC,id DESC);

CREATE TABLE dashboard.news_source_state (
    is_fixture boolean NOT NULL,
    source text NOT NULL,
    last_attempt_at timestamptz NOT NULL,
    last_success_at timestamptz,
    last_error text NOT NULL,
    skipped integer NOT NULL,
    PRIMARY KEY(is_fixture,source)
);

-- +goose Down
DROP TABLE dashboard.news_source_state, dashboard.articles;
