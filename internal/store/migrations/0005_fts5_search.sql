-- +goose Up
CREATE VIRTUAL TABLE IF NOT EXISTS issues_fts USING fts5(
    title,
    description,
    content='issues',
    content_rowid='rowid'
);

INSERT INTO issues_fts(rowid, title, description)
    SELECT rowid, title, COALESCE(description, '') FROM issues;

-- +goose StatementBegin
CREATE TRIGGER issues_fts_insert AFTER INSERT ON issues BEGIN
    INSERT INTO issues_fts(rowid, title, description)
        VALUES (new.rowid, new.title, COALESCE(new.description, ''));
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER issues_fts_delete AFTER DELETE ON issues BEGIN
    INSERT INTO issues_fts(issues_fts, rowid, title, description)
        VALUES ('delete', old.rowid, old.title, COALESCE(old.description, ''));
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER issues_fts_update AFTER UPDATE ON issues BEGIN
    INSERT INTO issues_fts(issues_fts, rowid, title, description)
        VALUES ('delete', old.rowid, old.title, COALESCE(old.description, ''));
    INSERT INTO issues_fts(rowid, title, description)
        VALUES (new.rowid, new.title, COALESCE(new.description, ''));
END;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER IF EXISTS issues_fts_update;
DROP TRIGGER IF EXISTS issues_fts_delete;
DROP TRIGGER IF EXISTS issues_fts_insert;
DROP TABLE IF EXISTS issues_fts;
