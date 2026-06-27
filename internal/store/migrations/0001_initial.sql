-- +goose Up

CREATE TABLE issues (
    id          TEXT PRIMARY KEY,
    project     TEXT NOT NULL,
    title       TEXT NOT NULL,
    description TEXT,
    status      TEXT NOT NULL DEFAULT 'open',
    priority    INTEGER NOT NULL DEFAULT 2,
    issue_type  TEXT NOT NULL DEFAULT 'task',
    owner       TEXT,
    close_reason TEXT,
    branch      TEXT,
    worktree    TEXT,
    created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    updated_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    closed_at   TEXT,
    parent_id   TEXT REFERENCES issues(id)
);

CREATE INDEX idx_issues_status ON issues(status);
CREATE INDEX idx_issues_project ON issues(project);
CREATE INDEX idx_issues_priority ON issues(priority);
CREATE INDEX idx_issues_project_status ON issues(project, status);
CREATE INDEX idx_issues_parent_id ON issues(parent_id);
CREATE INDEX idx_issues_branch ON issues(branch);
CREATE INDEX idx_issues_worktree ON issues(worktree);

CREATE TABLE comments (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    issue_id   TEXT NOT NULL REFERENCES issues(id),
    body       TEXT NOT NULL,
    author     TEXT,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);

CREATE INDEX idx_comments_issue_id ON comments(issue_id);

CREATE TABLE dependencies (
    from_id  TEXT NOT NULL REFERENCES issues(id),
    to_id    TEXT NOT NULL REFERENCES issues(id),
    dep_type TEXT NOT NULL DEFAULT 'blocks',
    PRIMARY KEY (from_id, to_id, dep_type)
);

CREATE INDEX idx_dependencies_to_id ON dependencies(to_id);

CREATE TABLE sequences (
    project TEXT PRIMARY KEY,
    next_id INTEGER NOT NULL DEFAULT 1
);

-- +goose Down

DROP TABLE IF EXISTS sequences;
DROP TABLE IF EXISTS dependencies;
DROP TABLE IF EXISTS comments;
DROP TABLE IF EXISTS issues;
