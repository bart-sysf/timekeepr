-- +goose Up
CREATE TABLE instance (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    created_at TEXT NOT NULL
);

-- +goose Down
DROP TABLE instance;
