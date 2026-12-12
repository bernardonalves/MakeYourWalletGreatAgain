-- +goose Up
-- Household-wide settings, one row per key; a missing row means the default.
CREATE TABLE settings (
  key   TEXT PRIMARY KEY,
  value TEXT NOT NULL
);

-- +goose Down
DROP TABLE settings;
