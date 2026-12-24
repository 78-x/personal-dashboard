-- +goose Up
CREATE SCHEMA dashboard;

-- +goose Down
DROP SCHEMA dashboard RESTRICT;
