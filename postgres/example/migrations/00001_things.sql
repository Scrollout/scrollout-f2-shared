-- +goose Up
CREATE TABLE things (
    name text PRIMARY KEY
);

-- +goose Down
DROP TABLE things;
