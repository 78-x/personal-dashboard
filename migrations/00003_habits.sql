-- +goose Up
CREATE TABLE dashboard.habits (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name varchar(100) NOT NULL CHECK (name ~ '[^[:space:]]'),
    description text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    deleted_at timestamptz
);
CREATE INDEX habits_active ON dashboard.habits(id) WHERE deleted_at IS NULL;

CREATE TABLE dashboard.habit_completions (
    habit_id bigint REFERENCES dashboard.habits(id),
    completion_date date NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (habit_id, completion_date)
);
CREATE INDEX completions_by_date ON dashboard.habit_completions(completion_date, habit_id);

-- +goose Down
DROP TABLE dashboard.habit_completions, dashboard.habits;
