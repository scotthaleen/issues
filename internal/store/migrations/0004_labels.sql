-- +goose Up

CREATE TABLE labels (
    issue_id TEXT NOT NULL REFERENCES issues(id),
    label    TEXT NOT NULL,
    PRIMARY KEY (issue_id, label)
);

CREATE INDEX idx_labels_label ON labels(label);

-- +goose Down

DROP TABLE IF EXISTS labels;
