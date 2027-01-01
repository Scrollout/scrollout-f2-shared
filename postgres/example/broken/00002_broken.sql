-- +goose Up
-- The second statement fails, because this table does not exist.
CREATE TABLE half (
    name text PRIMARY KEY
);
ALTER TABLE absent ADD COLUMN name text;

-- +goose Down
DROP TABLE half;
