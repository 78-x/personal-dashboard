-- +goose Up
CREATE TABLE dashboard.profiles (
    id smallint PRIMARY KEY CHECK (id = 1),
    birth_date date NOT NULL CHECK (birth_date BETWEEN DATE '0001-01-01' AND DATE '9999-12-31'),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE dashboard.categories (
    id smallint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    slug text UNIQUE NOT NULL,
    name text NOT NULL
);

INSERT INTO dashboard.categories (slug, name) VALUES
    ('business', 'Business'), ('entertainment', 'Entertainment'),
    ('health', 'Health'), ('science', 'Science'), ('sports', 'Sports'),
    ('technology', 'Technology'), ('world', 'World news');

CREATE TABLE dashboard.profile_interests (
    profile_id smallint REFERENCES dashboard.profiles(id),
    category_id smallint REFERENCES dashboard.categories(id),
    PRIMARY KEY (profile_id, category_id)
);

-- +goose Down
DROP TABLE dashboard.profile_interests, dashboard.categories, dashboard.profiles;
