-- +goose Up

UPDATE issues
SET closed_at = CASE
        WHEN status = 'closed' THEN COALESCE(closed_at, updated_at)
        ELSE NULL
    END,
    close_reason = CASE
        WHEN status = 'closed' THEN close_reason
        ELSE NULL
    END,
    branch = CASE
        WHEN status = 'in_progress' THEN branch
        ELSE NULL
    END,
    worktree = CASE
        WHEN status = 'in_progress' THEN worktree
        ELSE NULL
    END
WHERE status IN ('open', 'in_progress', 'closed');

-- +goose Down

-- Lifecycle normalization is intentionally irreversible.
