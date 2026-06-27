-- +goose Up

CREATE TABLE handoffs (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    issue_id   TEXT NOT NULL REFERENCES issues(id),
    done       TEXT,
    remaining  TEXT,
    decisions  TEXT,
    uncertain  TEXT,
    author     TEXT,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);

CREATE INDEX idx_handoffs_issue_id ON handoffs(issue_id);

-- +goose Down

DROP TABLE IF EXISTS handoffs;
