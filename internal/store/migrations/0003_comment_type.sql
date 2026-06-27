-- +goose Up

ALTER TABLE comments ADD COLUMN comment_type TEXT NOT NULL DEFAULT 'comment';

CREATE INDEX idx_comments_type ON comments(comment_type);

-- +goose Down

DROP INDEX IF EXISTS idx_comments_type;

-- SQLite does not support DROP COLUMN before 3.35; recreate is safe since
-- the goose Down path is for development only.
