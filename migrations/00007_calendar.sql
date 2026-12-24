-- +goose Up
-- Old installations stored only an instant. Set the migration session TimeZone
-- to the original application zone. Never strand a previously recorded day.
ALTER TABLE dashboard.habits ADD COLUMN created_on date;
UPDATE dashboard.habits h SET created_on = LEAST(
    h.created_at::date,
    (SELECT min(completion_date) FROM dashboard.habit_completions WHERE habit_id=h.id)
);
ALTER TABLE dashboard.habits ALTER COLUMN created_on SET NOT NULL;

-- +goose Down
ALTER TABLE dashboard.habits DROP COLUMN created_on;
