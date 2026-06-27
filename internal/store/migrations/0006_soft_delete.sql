-- +goose Up
ALTER TABLE issues ADD COLUMN deleted_at TEXT;

-- +goose Down
ALTER TABLE issues DROP COLUMN deleted_at;
