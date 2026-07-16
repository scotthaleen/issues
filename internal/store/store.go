// Package store manages the SQLite database connection, migrations,
// and provides query methods for issues, comments, and dependencies.
package store

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/pressly/goose/v3"
	"github.com/scotthaleen/go-app"
	toolbeltsqlite "github.com/scotthaleen/go-toolbelt/sqlite"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Store wraps a SQLite database connection.
type Store struct {
	db *sql.DB
}

// New creates an issue store. Its component binds the database managed by the
// registered toolbelt SQLite component.
func New() *Store {
	return &Store{}
}

// NewWithDB creates a Store with a pre-opened database connection.
// Intended for testing with in-memory databases.
func NewWithDB(db *sql.DB) *Store {
	return &Store{db: db}
}

// Component returns the lifecycle component for the store.
func (s *Store) Component() *app.Component {
	return app.NewComponent(
		app.WithName("issue store"),
		app.WithOnStart(s.start),
		app.WithOnStop(s.stop),
	)
}

func (s *Store) start(ctx context.Context) error {
	database := app.MustGet[*toolbeltsqlite.Store](ctx)
	if database.DB() == nil {
		return errors.New("sqlite database is not started")
	}
	s.db = database.DB()
	slog.InfoContext(ctx, "issue store started")
	return nil
}

func (s *Store) stop(_ context.Context) error {
	s.db = nil
	return nil
}

// NewDatabase creates the toolbelt SQLite component configured with the
// application's connection policy and embedded Goose migrations.
func NewDatabase(dbPath string) (*toolbeltsqlite.Store, error) {
	dir := filepath.Dir(dbPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("creating db directory: %w", err)
	}

	// Pragmas are encoded in the DSN because they apply per connection.
	dsn := dbPath + "?" + url.Values{
		"_pragma": []string{
			"journal_mode(WAL)",
			"foreign_keys(ON)",
			"busy_timeout(5000)",
		},
	}.Encode()

	return toolbeltsqlite.New(toolbeltsqlite.Config{
		DSN:          dsn,
		MaxOpenConns: 1,
		MaxIdleConns: 1,
		Migrate:      migrate,
	}), nil
}

func migrate(ctx context.Context, db *sql.DB) error {
	goose.SetBaseFS(migrations)
	if err := goose.SetDialect("sqlite3"); err != nil {
		return fmt.Errorf("setting goose dialect: %w", err)
	}
	if err := goose.UpContext(ctx, db, "migrations"); err != nil {
		return fmt.Errorf("running migrations: %w", err)
	}
	return nil
}

// DB returns the underlying *sql.DB. Use for direct queries when the
// convenience methods don't cover the use case.
func (s *Store) DB() *sql.DB {
	return s.db
}

// --- Issue types ---

// Issue represents a tracked issue.
type Issue struct {
	ID          string   `json:"id"`
	Project     string   `json:"project"`
	Title       string   `json:"title"`
	Description *string  `json:"description,omitempty"`
	Status      string   `json:"status"`
	Priority    int      `json:"priority"`
	IssueType   string   `json:"issue_type"`
	Owner       *string  `json:"owner,omitempty"`
	CloseReason *string  `json:"close_reason,omitempty"`
	Branch      *string  `json:"branch,omitempty"`
	Worktree    *string  `json:"worktree,omitempty"`
	CreatedAt   string   `json:"created_at"`
	UpdatedAt   string   `json:"updated_at"`
	ClosedAt    *string  `json:"closed_at,omitempty"`
	ParentID    *string  `json:"parent_id,omitempty"`
	DeletedAt   *string  `json:"deleted_at,omitempty"`
	Labels      []string `json:"labels,omitempty"`
}

// CreateIssueParams holds parameters for creating an issue.
type CreateIssueParams struct {
	Project     string  `json:"project" validate:"required"`
	Title       string  `json:"title" validate:"required"`
	Description *string `json:"description,omitempty"`
	Priority    *int    `json:"priority,omitempty"`
	IssueType   *string `json:"issue_type,omitempty"`
	Owner       *string `json:"owner,omitempty"`
	ParentID    *string `json:"parent_id,omitempty"`
}

// UpdateIssueParams holds parameters for updating an issue.
type UpdateIssueParams struct {
	Title       *string `json:"title,omitempty"`
	Description *string `json:"description,omitempty"`
	Status      *string `json:"status,omitempty"`
	Priority    *int    `json:"priority,omitempty"`
	IssueType   *string `json:"issue_type,omitempty"`
	Owner       *string `json:"owner,omitempty"`
	CloseReason *string `json:"close_reason,omitempty"`
	Branch      *string `json:"branch,omitempty"`
	Worktree    *string `json:"worktree,omitempty"`
	ParentID    *string `json:"parent_id,omitempty"`
}

// Comment represents a comment on an issue.
type Comment struct {
	ID          int    `json:"id"`
	IssueID     string `json:"issue_id"`
	Body        string `json:"body"`
	Author      string `json:"author"`
	CommentType string `json:"comment_type"`
	CreatedAt   string `json:"created_at"`
}

// Dependency represents a relationship between two issues.
type Dependency struct {
	FromID  string `json:"from_id"`
	ToID    string `json:"to_id"`
	DepType string `json:"dep_type"`
}

// Handoff captures structured session state at a boundary point.
type Handoff struct {
	ID        int     `json:"id"`
	IssueID   string  `json:"issue_id"`
	Done      *string `json:"done,omitempty"`
	Remaining *string `json:"remaining,omitempty"`
	Decisions *string `json:"decisions,omitempty"`
	Uncertain *string `json:"uncertain,omitempty"`
	Author    *string `json:"author,omitempty"`
	CreatedAt string  `json:"created_at"`
}

// CreateHandoffParams holds parameters for creating a handoff.
type CreateHandoffParams struct {
	IssueID   string  `json:"issue_id"`
	Done      *string `json:"done,omitempty"`
	Remaining *string `json:"remaining,omitempty"`
	Decisions *string `json:"decisions,omitempty"`
	Uncertain *string `json:"uncertain,omitempty"`
	Author    *string `json:"author,omitempty"`
}

// ProjectStats holds aggregate counts for a project.
type ProjectStats struct {
	Open        int            `json:"open"`
	InProgress  int            `json:"in_progress"`
	Closed      int            `json:"closed"`
	Total       int            `json:"total"`
	ByPriority  map[int]int    `json:"by_priority"`
	ByType      map[string]int `json:"by_type"`
	ClosedLast7 int            `json:"closed_last_7_days"`
}

// CriticalPathEntry holds an issue with the count of issues it transitively unblocks.
type CriticalPathEntry struct {
	Issue        Issue `json:"issue"`
	UnblockCount int   `json:"unblock_count"`
}

// --- Query methods ---

// CreateIssue creates a new issue with an auto-incremented sequence ID.
func (s *Store) CreateIssue(ctx context.Context, p CreateIssueParams) (*Issue, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("beginning transaction: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck

	// Get and increment the sequence for this project.
	var seq int
	err = tx.QueryRowContext(
		ctx,
		`INSERT INTO sequences (project, next_id) VALUES (?, 2)
		 ON CONFLICT(project) DO UPDATE SET next_id = next_id + 1
		 RETURNING next_id - 1`,
		p.Project,
	).Scan(&seq)
	if err != nil {
		return nil, fmt.Errorf("getting sequence: %w", err)
	}

	id := fmt.Sprintf("%s-%d", p.Project, seq)
	now := time.Now().UTC().Format(time.RFC3339)

	priority := 2
	if p.Priority != nil {
		priority = *p.Priority
	}
	issueType := "task"
	if p.IssueType != nil {
		issueType = *p.IssueType
	}

	_, err = tx.ExecContext(
		ctx,
		`INSERT INTO issues (id, project, title, description, status, priority, issue_type, owner, parent_id, created_at, updated_at)
		 VALUES (?, ?, ?, ?, 'open', ?, ?, ?, ?, ?, ?)`,
		id, p.Project, p.Title, p.Description, priority, issueType, p.Owner, p.ParentID, now, now,
	)
	if err != nil {
		return nil, fmt.Errorf("inserting issue: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("committing transaction: %w", err)
	}

	return s.GetIssue(ctx, id)
}

// GetIssue retrieves an issue by ID.
func (s *Store) GetIssue(ctx context.Context, id string) (*Issue, error) {
	issue := &Issue{}
	err := s.db.QueryRowContext(
		ctx,
		`SELECT id, project, title, description, status, priority, issue_type,
		        owner, close_reason, branch, worktree, created_at, updated_at, closed_at, parent_id, deleted_at
		 FROM issues WHERE id = ? AND deleted_at IS NULL`, id,
	).Scan(
		&issue.ID, &issue.Project, &issue.Title, &issue.Description,
		&issue.Status, &issue.Priority, &issue.IssueType,
		&issue.Owner, &issue.CloseReason, &issue.Branch, &issue.Worktree,
		&issue.CreatedAt, &issue.UpdatedAt, &issue.ClosedAt, &issue.ParentID, &issue.DeletedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("querying issue %s: %w", id, err)
	}

	labels, err := s.ListLabels(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("loading labels for %s: %w", id, err)
	}
	issue.Labels = labels

	return issue, nil
}

// ListIssues returns issues matching the given filters.
// If label is non-empty, only issues with that label are returned.
// If owner is non-empty, only issues with that owner are returned.
// If status is "deleted", only soft-deleted issues are returned.
func (s *Store) ListIssues(ctx context.Context, project, status, label, owner string) ([]Issue, error) {
	// Special handling: status "deleted" returns soft-deleted issues.
	showDeleted := status == "deleted"
	var deletedFilter string
	if showDeleted {
		deletedFilter = " deleted_at IS NOT NULL"
		status = "" // Don't filter by status further.
	} else {
		deletedFilter = " deleted_at IS NULL"
	}

	query := `SELECT id, project, title, description, status, priority, issue_type,
	                 owner, close_reason, branch, worktree, created_at, updated_at, closed_at, parent_id, deleted_at
	          FROM issues WHERE` + deletedFilter
	args := []any{}

	if project != "" {
		query += " AND project = ?"
		args = append(args, project)
	}
	if label != "" {
		query += " AND id IN (SELECT issue_id FROM labels WHERE label = ?)"
		args = append(args, label)
	}
	if owner != "" {
		query += " AND owner = ?"
		args = append(args, owner)
	}
	if status != "" {
		statuses := strings.Split(status, ",")
		if len(statuses) == 1 {
			query += " AND status = ?"
			args = append(args, status)
		} else {
			placeholders := make([]string, len(statuses))
			for i, s := range statuses {
				placeholders[i] = "?"
				args = append(args, strings.TrimSpace(s))
			}
			query += " AND status IN (" + strings.Join(placeholders, ",") + ")"
		}
	}

	query += " ORDER BY priority ASC, created_at DESC LIMIT 1000"

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("listing issues: %w", err)
	}
	defer rows.Close() //nolint:errcheck

	var issues []Issue
	for rows.Next() {
		var i Issue
		if err := rows.Scan(
			&i.ID, &i.Project, &i.Title, &i.Description,
			&i.Status, &i.Priority, &i.IssueType,
			&i.Owner, &i.CloseReason, &i.Branch, &i.Worktree,
			&i.CreatedAt, &i.UpdatedAt, &i.ClosedAt, &i.ParentID, &i.DeletedAt,
		); err != nil {
			return nil, fmt.Errorf("scanning issue: %w", err)
		}
		issues = append(issues, i)
	}
	return issues, rows.Err()
}

// validStatuses is the set of allowed issue status values.
var validStatuses = map[string]bool{
	"open":        true,
	"in_progress": true,
	"closed":      true,
}

var (
	// ErrInvalidStatus indicates an unsupported issue status.
	ErrInvalidStatus = errors.New("invalid issue status")
	// ErrInvalidDependencyType indicates an unsupported dependency type.
	ErrInvalidDependencyType = errors.New("invalid dependency type")
	// ErrDependencyCycle indicates a self-dependency or cycle in the blocks graph.
	ErrDependencyCycle = errors.New("dependency cycle")
)

// UpdateIssue updates an existing issue. Only non-nil fields are updated.
func (s *Store) UpdateIssue(ctx context.Context, id string, p UpdateIssueParams) (*Issue, error) {
	if p.Status != nil {
		if !validStatuses[*p.Status] {
			return nil, fmt.Errorf("%w %q: must be open, in_progress, or closed", ErrInvalidStatus, *p.Status)
		}
	}

	sets := []string{}
	args := []any{}
	now := time.Now().UTC().Format(time.RFC3339)

	if p.Title != nil {
		sets = append(sets, "title = ?")
		args = append(args, *p.Title)
	}
	if p.Description != nil {
		sets = append(sets, "description = ?")
		args = append(args, *p.Description)
	}
	if p.Status != nil {
		sets = append(sets, "status = ?")
		args = append(args, *p.Status)
		switch *p.Status {
		case "closed":
			sets = append(sets, "closed_at = COALESCE(closed_at, ?)", "branch = NULL", "worktree = NULL")
			args = append(args, now)
			sets = append(sets, "close_reason = ?")
			if p.CloseReason != nil {
				args = append(args, nilIfEmpty(*p.CloseReason))
			} else {
				args = append(args, nil)
			}
		case "open":
			sets = append(sets, "closed_at = NULL", "close_reason = NULL", "branch = NULL", "worktree = NULL")
		case "in_progress":
			sets = append(sets, "closed_at = NULL", "close_reason = NULL")
		}
	}
	if p.Priority != nil {
		sets = append(sets, "priority = ?")
		args = append(args, *p.Priority)
	}
	if p.IssueType != nil {
		sets = append(sets, "issue_type = ?")
		args = append(args, *p.IssueType)
	}
	if p.Owner != nil {
		sets = append(sets, "owner = ?")
		args = append(args, *p.Owner)
	}
	if p.CloseReason != nil && p.Status == nil {
		sets = append(sets, "close_reason = CASE WHEN status = 'closed' THEN ? ELSE NULL END")
		args = append(args, *p.CloseReason)
	}
	if p.Branch != nil {
		switch {
		case p.Status != nil && *p.Status == "in_progress":
			sets = append(sets, "branch = ?")
			args = append(args, *p.Branch)
		case p.Status == nil:
			sets = append(sets, "branch = CASE WHEN status = 'in_progress' THEN ? ELSE NULL END")
			args = append(args, *p.Branch)
		}
	}
	if p.Worktree != nil {
		switch {
		case p.Status != nil && *p.Status == "in_progress":
			sets = append(sets, "worktree = ?")
			args = append(args, *p.Worktree)
		case p.Status == nil:
			sets = append(sets, "worktree = CASE WHEN status = 'in_progress' THEN ? ELSE NULL END")
			args = append(args, *p.Worktree)
		}
	}
	if p.ParentID != nil {
		sets = append(sets, "parent_id = ?")
		args = append(args, *p.ParentID)
	}

	if len(sets) == 0 {
		return s.GetIssue(ctx, id)
	}

	sets = append(sets, "updated_at = ?")
	args = append(args, now)
	args = append(args, id)

	query := "UPDATE issues SET "
	for i, set := range sets {
		if i > 0 {
			query += ", "
		}
		query += set
	}
	query += " WHERE id = ? AND deleted_at IS NULL"

	result, err := s.db.ExecContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("updating issue %s: %w", id, err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return nil, fmt.Errorf("checking rows affected: %w", err)
	}
	if rows == 0 {
		return nil, fmt.Errorf("issue %s not found", id)
	}

	return s.GetIssue(ctx, id)
}

// CloseIssue closes an issue with an optional reason.
func (s *Store) CloseIssue(ctx context.Context, id, reason string) (*Issue, error) {
	now := time.Now().UTC().Format(time.RFC3339)
	result, err := s.db.ExecContext(
		ctx,
		`UPDATE issues SET status = 'closed', close_reason = ?, closed_at = ?,
		 branch = NULL, worktree = NULL, updated_at = ?
		 WHERE id = ? AND deleted_at IS NULL`,
		nilIfEmpty(reason), now, now, id,
	)
	if err != nil {
		return nil, fmt.Errorf("closing issue %s: %w", id, err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return nil, fmt.Errorf("checking rows affected: %w", err)
	}
	if rows == 0 {
		return nil, fmt.Errorf("issue %s not found", id)
	}
	return s.GetIssue(ctx, id)
}

// ReopenIssue reopens a closed issue.
func (s *Store) ReopenIssue(ctx context.Context, id string) (*Issue, error) {
	now := time.Now().UTC().Format(time.RFC3339)
	result, err := s.db.ExecContext(
		ctx,
		`UPDATE issues SET status = 'open', close_reason = NULL, closed_at = NULL,
		 branch = NULL, worktree = NULL, updated_at = ?
		 WHERE id = ? AND deleted_at IS NULL`,
		now, id,
	)
	if err != nil {
		return nil, fmt.Errorf("reopening issue %s: %w", id, err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return nil, fmt.Errorf("checking rows affected: %w", err)
	}
	if rows == 0 {
		return nil, fmt.Errorf("issue %s not found", id)
	}
	return s.GetIssue(ctx, id)
}

// --- Comment methods ---

// AddComment adds a comment to an issue.
func (s *Store) AddComment(ctx context.Context, issueID, body, author, commentType string) (*Comment, error) {
	if commentType == "" {
		commentType = "comment"
	}
	result, err := s.db.ExecContext(
		ctx,
		`INSERT INTO comments (issue_id, body, author, comment_type) VALUES (?, ?, ?, ?)`,
		issueID, body, author, commentType,
	)
	if err != nil {
		return nil, fmt.Errorf("adding comment: %w", err)
	}
	commentID, err := result.LastInsertId()
	if err != nil {
		return nil, fmt.Errorf("getting comment id: %w", err)
	}

	comment := &Comment{}
	err = s.db.QueryRowContext(
		ctx,
		`SELECT id, issue_id, body, author, comment_type, created_at FROM comments WHERE id = ?`,
		commentID,
	).Scan(&comment.ID, &comment.IssueID, &comment.Body, &comment.Author, &comment.CommentType, &comment.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("reading comment: %w", err)
	}
	return comment, nil
}

// ListComments retrieves comments for an issue.
func (s *Store) ListComments(ctx context.Context, issueID string) ([]Comment, error) {
	rows, err := s.db.QueryContext(
		ctx,
		`SELECT id, issue_id, body, author, comment_type, created_at FROM comments
		 WHERE issue_id = ? ORDER BY created_at ASC`, issueID,
	)
	if err != nil {
		return nil, fmt.Errorf("listing comments: %w", err)
	}
	defer rows.Close() //nolint:errcheck

	var comments []Comment
	for rows.Next() {
		var c Comment
		if err := rows.Scan(&c.ID, &c.IssueID, &c.Body, &c.Author, &c.CommentType, &c.CreatedAt); err != nil {
			return nil, fmt.Errorf("scanning comment: %w", err)
		}
		comments = append(comments, c)
	}
	return comments, rows.Err()
}

// --- Handoffs ---

// CreateHandoff records a structured session handoff on an issue.
func (s *Store) CreateHandoff(ctx context.Context, p CreateHandoffParams) (*Handoff, error) {
	// Verify issue exists.
	if _, err := s.GetIssue(ctx, p.IssueID); err != nil {
		return nil, err
	}

	result, err := s.db.ExecContext(
		ctx,
		`INSERT INTO handoffs (issue_id, done, remaining, decisions, uncertain, author)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		p.IssueID, p.Done, p.Remaining, p.Decisions, p.Uncertain, p.Author,
	)
	if err != nil {
		return nil, fmt.Errorf("creating handoff: %w", err)
	}
	handoffID, err := result.LastInsertId()
	if err != nil {
		return nil, fmt.Errorf("getting handoff id: %w", err)
	}

	h := &Handoff{}
	err = s.db.QueryRowContext(
		ctx,
		`SELECT id, issue_id, done, remaining, decisions, uncertain, author, created_at
		 FROM handoffs WHERE id = ?`, handoffID,
	).Scan(&h.ID, &h.IssueID, &h.Done, &h.Remaining, &h.Decisions, &h.Uncertain, &h.Author, &h.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("reading handoff: %w", err)
	}
	return h, nil
}

// GetLatestHandoff returns the most recent handoff for an issue, or nil if none.
func (s *Store) GetLatestHandoff(ctx context.Context, issueID string) (*Handoff, error) {
	h := &Handoff{}
	err := s.db.QueryRowContext(
		ctx,
		`SELECT id, issue_id, done, remaining, decisions, uncertain, author, created_at
		 FROM handoffs WHERE issue_id = ? ORDER BY created_at DESC LIMIT 1`, issueID,
	).Scan(&h.ID, &h.IssueID, &h.Done, &h.Remaining, &h.Decisions, &h.Uncertain, &h.Author, &h.CreatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("getting latest handoff for %s: %w", issueID, err)
	}
	return h, nil
}

// ListHandoffs returns all handoffs for an issue in chronological order.
func (s *Store) ListHandoffs(ctx context.Context, issueID string) ([]Handoff, error) {
	rows, err := s.db.QueryContext(
		ctx,
		`SELECT id, issue_id, done, remaining, decisions, uncertain, author, created_at
		 FROM handoffs WHERE issue_id = ? ORDER BY created_at ASC`, issueID,
	)
	if err != nil {
		return nil, fmt.Errorf("listing handoffs: %w", err)
	}
	defer rows.Close() //nolint:errcheck

	var handoffs []Handoff
	for rows.Next() {
		var h Handoff
		if err := rows.Scan(&h.ID, &h.IssueID, &h.Done, &h.Remaining, &h.Decisions, &h.Uncertain, &h.Author, &h.CreatedAt); err != nil {
			return nil, fmt.Errorf("scanning handoff: %w", err)
		}
		handoffs = append(handoffs, h)
	}
	return handoffs, rows.Err()
}

// DeleteIssue soft-deletes an issue by setting deleted_at.
func (s *Store) DeleteIssue(ctx context.Context, id string) (*Issue, error) {
	now := time.Now().UTC().Format(time.RFC3339)
	result, err := s.db.ExecContext(
		ctx,
		`UPDATE issues SET deleted_at = ?, updated_at = ? WHERE id = ? AND deleted_at IS NULL`,
		now, now, id,
	)
	if err != nil {
		return nil, fmt.Errorf("deleting issue %s: %w", id, err)
	}
	n, _ := result.RowsAffected()
	if n == 0 {
		return nil, fmt.Errorf("issue %s not found or already deleted", id)
	}

	// Return the deleted issue (GetIssue filters out deleted, so query directly).
	issue := &Issue{}
	err = s.db.QueryRowContext(
		ctx,
		`SELECT id, project, title, description, status, priority, issue_type,
		        owner, close_reason, branch, worktree, created_at, updated_at, closed_at, parent_id, deleted_at
		 FROM issues WHERE id = ?`, id,
	).Scan(
		&issue.ID, &issue.Project, &issue.Title, &issue.Description,
		&issue.Status, &issue.Priority, &issue.IssueType,
		&issue.Owner, &issue.CloseReason, &issue.Branch, &issue.Worktree,
		&issue.CreatedAt, &issue.UpdatedAt, &issue.ClosedAt, &issue.ParentID, &issue.DeletedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("querying deleted issue %s: %w", id, err)
	}
	return issue, nil
}

// IssueCount returns the total number of issues, optionally filtered by project.
func (s *Store) IssueCount(ctx context.Context, project string) (int, error) {
	query := "SELECT COUNT(*) FROM issues WHERE deleted_at IS NULL"
	args := []any{}
	if project != "" {
		query += " AND project = ?"
		args = append(args, project)
	}
	var count int
	if err := s.db.QueryRowContext(ctx, query, args...).Scan(&count); err != nil {
		return 0, fmt.Errorf("counting issues: %w", err)
	}
	return count, nil
}

// --- Dependency methods ---

// AddDependency adds a dependency between two issues.
func (s *Store) AddDependency(ctx context.Context, fromID, toID, depType string) error {
	switch depType {
	case "blocks", "discovered-from", "related":
	default:
		return fmt.Errorf("%w %q: must be blocks, discovered-from, or related", ErrInvalidDependencyType, depType)
	}
	if fromID == toID {
		return fmt.Errorf("%w: cannot add self-dependency on %s", ErrDependencyCycle, fromID)
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("beginning dependency transaction: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck

	if depType == "blocks" {
		var createsCycle bool
		err = tx.QueryRowContext(
			ctx, `
			WITH RECURSIVE reachable(id) AS (
				SELECT to_id FROM dependencies WHERE from_id = ? AND dep_type = 'blocks'
				UNION
				SELECT d.to_id FROM dependencies d
				JOIN reachable r ON d.from_id = r.id
				WHERE d.dep_type = 'blocks'
			)
			SELECT EXISTS(SELECT 1 FROM reachable WHERE id = ?)`, toID, fromID,
		).Scan(&createsCycle)
		if err != nil {
			return fmt.Errorf("checking dependency cycle: %w", err)
		}
		if createsCycle {
			return fmt.Errorf("%w: adding %s blocked by %s", ErrDependencyCycle, fromID, toID)
		}
	}

	_, err = tx.ExecContext(
		ctx,
		`INSERT INTO dependencies (from_id, to_id, dep_type) VALUES (?, ?, ?)
		 ON CONFLICT DO NOTHING`,
		fromID, toID, depType,
	)
	if err != nil {
		return fmt.Errorf("adding dependency: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("committing dependency: %w", err)
	}
	return nil
}

// RemoveDependency removes a dependency between two issues.
func (s *Store) RemoveDependency(ctx context.Context, fromID, toID string) error {
	result, err := s.db.ExecContext(
		ctx,
		`DELETE FROM dependencies WHERE from_id = ? AND to_id = ?`,
		fromID, toID,
	)
	if err != nil {
		return fmt.Errorf("removing dependency: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("checking rows affected: %w", err)
	}
	if rows == 0 {
		return fmt.Errorf("dependency from %s to %s not found", fromID, toID)
	}
	return nil
}

// DependencyInfo represents a dependency with direction context.
type DependencyInfo struct {
	IssueID  string `json:"issue_id"`
	DepType  string `json:"dep_type"`
	Title    string `json:"title"`
	Status   string `json:"status"`
	Priority int    `json:"priority"`
}

// DependencyList holds dependencies in both directions for an issue.
type DependencyList struct {
	BlockedBy []DependencyInfo `json:"blocked_by"`
	Blocking  []DependencyInfo `json:"blocking"`
	Related   []DependencyInfo `json:"related"`
}

// ListDependencies returns all dependencies for an issue in both directions.
func (s *Store) ListDependencies(ctx context.Context, id string) (*DependencyList, error) {
	result := &DependencyList{
		BlockedBy: []DependencyInfo{},
		Blocking:  []DependencyInfo{},
		Related:   []DependencyInfo{},
	}

	// Issues that block this one (from_id=this, to_id=blocker).
	rows, err := s.db.QueryContext(
		ctx,
		`SELECT d.to_id, d.dep_type, i.title, i.status, i.priority
		 FROM dependencies d JOIN issues i ON d.to_id = i.id
		 WHERE d.from_id = ?
		 ORDER BY i.priority ASC`, id,
	)
	if err != nil {
		return nil, fmt.Errorf("listing blocked-by deps: %w", err)
	}
	defer rows.Close() //nolint:errcheck

	for rows.Next() {
		var d DependencyInfo
		if err := rows.Scan(&d.IssueID, &d.DepType, &d.Title, &d.Status, &d.Priority); err != nil {
			return nil, fmt.Errorf("scanning dependency: %w", err)
		}
		switch d.DepType {
		case "blocks":
			result.BlockedBy = append(result.BlockedBy, d)
		case "related", "discovered-from":
			result.Related = append(result.Related, d)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Issues that this one blocks (from_id=dependent, to_id=this).
	rows2, err := s.db.QueryContext(
		ctx,
		`SELECT d.from_id, d.dep_type, i.title, i.status, i.priority
		 FROM dependencies d JOIN issues i ON d.from_id = i.id
		 WHERE d.to_id = ? AND d.dep_type = 'blocks'
		 ORDER BY i.priority ASC`, id,
	)
	if err != nil {
		return nil, fmt.Errorf("listing blocking deps: %w", err)
	}
	defer rows2.Close() //nolint:errcheck

	for rows2.Next() {
		var d DependencyInfo
		if err := rows2.Scan(&d.IssueID, &d.DepType, &d.Title, &d.Status, &d.Priority); err != nil {
			return nil, fmt.Errorf("scanning dependency: %w", err)
		}
		result.Blocking = append(result.Blocking, d)
	}
	if err := rows2.Err(); err != nil {
		return nil, err
	}

	return result, nil
}

// --- Labels ---

// AddLabel adds a label to an issue. No-op if already present.
func (s *Store) AddLabel(ctx context.Context, issueID, label string) error {
	_, err := s.db.ExecContext(
		ctx,
		`INSERT OR IGNORE INTO labels (issue_id, label) VALUES (?, ?)`,
		issueID, label,
	)
	if err != nil {
		return fmt.Errorf("adding label %q to %s: %w", label, issueID, err)
	}
	return nil
}

// RemoveLabel removes a label from an issue.
func (s *Store) RemoveLabel(ctx context.Context, issueID, label string) error {
	result, err := s.db.ExecContext(
		ctx,
		`DELETE FROM labels WHERE issue_id = ? AND label = ?`,
		issueID, label,
	)
	if err != nil {
		return fmt.Errorf("removing label %q from %s: %w", label, issueID, err)
	}
	n, _ := result.RowsAffected()
	if n == 0 {
		return fmt.Errorf("label %q not found on %s", label, issueID)
	}
	return nil
}

// ListLabels returns all labels for an issue.
func (s *Store) ListLabels(ctx context.Context, issueID string) ([]string, error) {
	rows, err := s.db.QueryContext(
		ctx,
		`SELECT label FROM labels WHERE issue_id = ? ORDER BY label`, issueID,
	)
	if err != nil {
		return nil, fmt.Errorf("listing labels for %s: %w", issueID, err)
	}
	defer rows.Close() //nolint:errcheck

	var labels []string
	for rows.Next() {
		var l string
		if err := rows.Scan(&l); err != nil {
			return nil, fmt.Errorf("scanning label: %w", err)
		}
		labels = append(labels, l)
	}
	return labels, rows.Err()
}

// SearchIssues performs a full-text search on issue titles and descriptions.
// If project is non-empty, results are filtered to that project.
// The query is quoted to prevent FTS5 syntax injection.
func (s *Store) SearchIssues(ctx context.Context, query, project string) ([]Issue, error) {
	// Sanitize: wrap in double quotes to treat the entire input as a literal
	// phrase, escaping any embedded double quotes. This prevents FTS5 syntax
	// injection (AND, OR, NOT, NEAR, column filters, etc).
	safeQuery := `"` + strings.ReplaceAll(query, `"`, `""`) + `"`

	sql := `SELECT i.id, i.project, i.title, i.description, i.status, i.priority, i.issue_type,
	               i.owner, i.close_reason, i.branch, i.worktree, i.created_at, i.updated_at, i.closed_at, i.parent_id, i.deleted_at
	        FROM issues i
	        JOIN issues_fts f ON i.rowid = f.rowid
	        WHERE issues_fts MATCH ? AND i.deleted_at IS NULL`
	args := []any{safeQuery}

	if project != "" {
		sql += " AND i.project = ?"
		args = append(args, project)
	}

	sql += " ORDER BY rank LIMIT 100"

	rows, err := s.db.QueryContext(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("searching issues: %w", err)
	}
	defer rows.Close() //nolint:errcheck

	var issues []Issue
	for rows.Next() {
		var i Issue
		if err := rows.Scan(
			&i.ID, &i.Project, &i.Title, &i.Description,
			&i.Status, &i.Priority, &i.IssueType,
			&i.Owner, &i.CloseReason, &i.Branch, &i.Worktree,
			&i.CreatedAt, &i.UpdatedAt, &i.ClosedAt, &i.ParentID, &i.DeletedAt,
		); err != nil {
			return nil, fmt.Errorf("scanning search result: %w", err)
		}
		issues = append(issues, i)
	}
	return issues, rows.Err()
}

// ListChildren returns all issues whose parent_id matches the given issue ID.
func (s *Store) ListChildren(ctx context.Context, parentID string) ([]Issue, error) {
	rows, err := s.db.QueryContext(
		ctx,
		`SELECT id, project, title, description, status, priority, issue_type,
		        owner, close_reason, branch, worktree, created_at, updated_at, closed_at, parent_id, deleted_at
		 FROM issues WHERE parent_id = ? AND deleted_at IS NULL
		 ORDER BY priority ASC, created_at DESC LIMIT 1000`, parentID,
	)
	if err != nil {
		return nil, fmt.Errorf("listing children of %s: %w", parentID, err)
	}
	defer rows.Close() //nolint:errcheck

	var issues []Issue
	for rows.Next() {
		var i Issue
		if err := rows.Scan(
			&i.ID, &i.Project, &i.Title, &i.Description,
			&i.Status, &i.Priority, &i.IssueType,
			&i.Owner, &i.CloseReason, &i.Branch, &i.Worktree,
			&i.CreatedAt, &i.UpdatedAt, &i.ClosedAt, &i.ParentID, &i.DeletedAt,
		); err != nil {
			return nil, fmt.Errorf("scanning child issue: %w", err)
		}
		issues = append(issues, i)
	}
	return issues, rows.Err()
}

// HasUnresolvedBlockers returns true if the issue has any open/in_progress blockers.
func (s *Store) HasUnresolvedBlockers(ctx context.Context, id string) (bool, error) {
	var count int
	err := s.db.QueryRowContext(
		ctx,
		`SELECT COUNT(*) FROM dependencies d
		 JOIN issues i ON d.to_id = i.id
		 WHERE d.from_id = ? AND d.dep_type = 'blocks'
		   AND i.status != 'closed' AND i.deleted_at IS NULL`, id,
	).Scan(&count)
	if err != nil {
		return false, fmt.Errorf("checking blockers for %s: %w", id, err)
	}
	return count > 0, nil
}

// ListReadyIssues returns open issues that have no unresolved (non-closed) blockers.
// This is the "what should I work on next" query.
func (s *Store) ListReadyIssues(ctx context.Context, project string) ([]Issue, error) {
	query := `SELECT i.id, i.project, i.title, i.description, i.status, i.priority, i.issue_type,
	                 i.owner, i.close_reason, i.branch, i.worktree, i.created_at, i.updated_at, i.closed_at, i.parent_id, i.deleted_at
	          FROM issues i
	          WHERE i.status = 'open'
	            AND i.deleted_at IS NULL
	            AND NOT EXISTS (
	              SELECT 1 FROM dependencies d
	              JOIN issues blocker ON d.to_id = blocker.id
	              WHERE d.from_id = i.id
	                AND d.dep_type = 'blocks'
	                AND blocker.status != 'closed'
	                AND blocker.deleted_at IS NULL
	            )`
	args := []any{}

	if project != "" {
		query += " AND i.project = ?"
		args = append(args, project)
	}

	query += " ORDER BY i.priority ASC, i.created_at DESC LIMIT 1000"

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("listing ready issues: %w", err)
	}
	defer rows.Close() //nolint:errcheck

	var issues []Issue
	for rows.Next() {
		var i Issue
		if err := rows.Scan(
			&i.ID, &i.Project, &i.Title, &i.Description,
			&i.Status, &i.Priority, &i.IssueType,
			&i.Owner, &i.CloseReason, &i.Branch, &i.Worktree,
			&i.CreatedAt, &i.UpdatedAt, &i.ClosedAt, &i.ParentID, &i.DeletedAt,
		); err != nil {
			return nil, fmt.Errorf("scanning issue: %w", err)
		}
		issues = append(issues, i)
	}
	return issues, rows.Err()
}

// GetNextIssue returns the single highest-priority ready issue, or nil if none.
func (s *Store) GetNextIssue(ctx context.Context, project string) (*Issue, error) {
	issues, err := s.ListReadyIssues(ctx, project)
	if err != nil {
		return nil, err
	}
	if len(issues) == 0 {
		return nil, nil
	}
	return &issues[0], nil
}

// GetIssueByBranch finds an in-progress issue by its branch name within a project.
func (s *Store) GetIssueByBranch(ctx context.Context, project, branch string) (*Issue, error) {
	issue := &Issue{}
	err := s.db.QueryRowContext(
		ctx,
		`SELECT id, project, title, description, status, priority, issue_type,
		        owner, close_reason, branch, worktree, created_at, updated_at, closed_at, parent_id, deleted_at
		 FROM issues WHERE project = ? AND branch = ? AND status = 'in_progress' AND deleted_at IS NULL`, project, branch,
	).Scan(
		&issue.ID, &issue.Project, &issue.Title, &issue.Description,
		&issue.Status, &issue.Priority, &issue.IssueType,
		&issue.Owner, &issue.CloseReason, &issue.Branch, &issue.Worktree,
		&issue.CreatedAt, &issue.UpdatedAt, &issue.ClosedAt, &issue.ParentID, &issue.DeletedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("querying issue by branch %s: %w", branch, err)
	}
	return issue, nil
}

// ClaimIssue sets an issue to in_progress with an owner but no branch or worktree.
// This is the lightweight alternative to StartIssue for when no git operations are needed.
// Uses an atomic conditional UPDATE to avoid TOCTOU races.
func (s *Store) ClaimIssue(ctx context.Context, id, owner string) (*Issue, error) {
	now := time.Now().UTC().Format(time.RFC3339)

	// Atomic claim: only succeeds if issue is open, or already in_progress
	// with the same owner (or no owner). Rejects closed issues and issues
	// claimed by a different owner.
	result, err := s.db.ExecContext(
		ctx,
		`UPDATE issues SET status = 'in_progress', owner = ?, updated_at = ?
		 WHERE id = ? AND deleted_at IS NULL
		   AND (status = 'open'
		        OR (status = 'in_progress' AND (owner IS NULL OR owner = '' OR owner = ?)))`,
		nilIfEmpty(owner), now, id, owner,
	)
	if err != nil {
		return nil, fmt.Errorf("claiming issue %s: %w", id, err)
	}
	rows, _ := result.RowsAffected()
	if rows == 0 {
		// Determine why it failed for a useful error message.
		issue, getErr := s.GetIssue(ctx, id)
		if getErr != nil {
			return nil, fmt.Errorf("issue %s not found", id)
		}
		if issue.Status == "closed" {
			return nil, fmt.Errorf("issue %s is closed", id)
		}
		if issue.Status == "in_progress" {
			return nil, fmt.Errorf("issue %s already claimed by %s", id, ptrOr(issue.Owner, "unknown"))
		}
		return nil, fmt.Errorf("issue %s cannot be claimed", id)
	}
	return s.GetIssue(ctx, id)
}

// StartIssue atomically sets an issue to in_progress with branch and worktree.
// Returns an error if the issue is already in_progress with a different worktree.
// Uses an atomic conditional UPDATE to avoid TOCTOU races.
func (s *Store) StartIssue(ctx context.Context, id, branch, worktree string) (*Issue, error) {
	now := time.Now().UTC().Format(time.RFC3339)

	// Atomic start: succeeds if issue is open, or already in_progress with
	// the same worktree (or no worktree). Rejects if in_progress with a
	// different worktree.
	result, err := s.db.ExecContext(
		ctx,
		`UPDATE issues SET status = 'in_progress', branch = ?, worktree = ?, updated_at = ?
		 WHERE id = ? AND deleted_at IS NULL
		   AND (status = 'open'
		        OR (status = 'in_progress' AND (worktree IS NULL OR worktree = '' OR worktree = ?)))`,
		branch, nilIfEmpty(worktree), now, id, worktree,
	)
	if err != nil {
		return nil, fmt.Errorf("starting issue %s: %w", id, err)
	}
	rows, _ := result.RowsAffected()
	if rows == 0 {
		// Determine why it failed.
		issue, getErr := s.GetIssue(ctx, id)
		if getErr != nil {
			return nil, fmt.Errorf("issue %s not found", id)
		}
		if issue.Status == "in_progress" && issue.Worktree != nil && *issue.Worktree != worktree {
			return nil, fmt.Errorf("issue %s already in progress in worktree %s", id, *issue.Worktree)
		}
		return nil, fmt.Errorf("issue %s cannot be started (status: %s)", id, issue.Status)
	}
	return s.GetIssue(ctx, id)
}

// ptrOr returns the dereferenced pointer value, or the fallback if nil.
func ptrOr(p *string, fallback string) string {
	if p != nil {
		return *p
	}
	return fallback
}

func nilIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// GetStats returns aggregate counts for a project (or all projects if empty).
func (s *Store) GetStats(ctx context.Context, project string) (*ProjectStats, error) {
	stats := &ProjectStats{
		ByPriority: map[int]int{},
		ByType:     map[string]int{},
	}

	// Count by status.
	statusQuery := `SELECT status, COUNT(*) FROM issues WHERE deleted_at IS NULL`
	var statusArgs []any
	if project != "" {
		statusQuery += " AND project = ?"
		statusArgs = append(statusArgs, project)
	}
	statusQuery += " GROUP BY status"

	rows, err := s.db.QueryContext(ctx, statusQuery, statusArgs...)
	if err != nil {
		return nil, fmt.Errorf("querying status counts: %w", err)
	}
	defer rows.Close() //nolint:errcheck

	for rows.Next() {
		var status string
		var count int
		if err := rows.Scan(&status, &count); err != nil {
			return nil, fmt.Errorf("scanning status count: %w", err)
		}
		switch status {
		case "open":
			stats.Open = count
		case "in_progress":
			stats.InProgress = count
		case "closed":
			stats.Closed = count
		}
		stats.Total += count
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Count by priority.
	priQuery := `SELECT priority, COUNT(*) FROM issues WHERE status != 'closed' AND deleted_at IS NULL`
	var priArgs []any
	if project != "" {
		priQuery += " AND project = ?"
		priArgs = append(priArgs, project)
	}
	priQuery += " GROUP BY priority"

	rows2, err := s.db.QueryContext(ctx, priQuery, priArgs...)
	if err != nil {
		return nil, fmt.Errorf("querying priority counts: %w", err)
	}
	defer rows2.Close() //nolint:errcheck

	for rows2.Next() {
		var priority, count int
		if err := rows2.Scan(&priority, &count); err != nil {
			return nil, fmt.Errorf("scanning priority count: %w", err)
		}
		stats.ByPriority[priority] = count
	}
	if err := rows2.Err(); err != nil {
		return nil, err
	}

	// Count by type (open issues only).
	typeQuery := `SELECT issue_type, COUNT(*) FROM issues WHERE status != 'closed' AND deleted_at IS NULL`
	var typeArgs []any
	if project != "" {
		typeQuery += " AND project = ?"
		typeArgs = append(typeArgs, project)
	}
	typeQuery += " GROUP BY issue_type"

	rows3, err := s.db.QueryContext(ctx, typeQuery, typeArgs...)
	if err != nil {
		return nil, fmt.Errorf("querying type counts: %w", err)
	}
	defer rows3.Close() //nolint:errcheck

	for rows3.Next() {
		var issueType string
		var count int
		if err := rows3.Scan(&issueType, &count); err != nil {
			return nil, fmt.Errorf("scanning type count: %w", err)
		}
		stats.ByType[issueType] = count
	}
	if err := rows3.Err(); err != nil {
		return nil, err
	}

	// Count closed in last 7 days.
	recentQuery := `SELECT COUNT(*) FROM issues WHERE status = 'closed'
	                AND closed_at >= datetime('now', '-7 days') AND deleted_at IS NULL`
	var recentArgs []any
	if project != "" {
		recentQuery += " AND project = ?"
		recentArgs = append(recentArgs, project)
	}

	err = s.db.QueryRowContext(ctx, recentQuery, recentArgs...).Scan(&stats.ClosedLast7)
	if err != nil {
		return nil, fmt.Errorf("querying recent closed count: %w", err)
	}

	return stats, nil
}

// GetCriticalPath returns open issues sorted by how many downstream issues they
// transitively unblock. An issue "unblocks" another if it appears in the
// transitive closure of the blocks relationship. Only open/in_progress issues
// are considered.
func (s *Store) GetCriticalPath(ctx context.Context, project string) ([]CriticalPathEntry, error) {
	// Step 1: Get all non-closed issues.
	issues, err := s.ListIssues(ctx, project, "open,in_progress", "", "")
	if err != nil {
		return nil, fmt.Errorf("listing issues for critical path: %w", err)
	}
	if len(issues) == 0 {
		return nil, nil
	}

	openSet := map[string]bool{}
	issueByID := map[string]Issue{}
	for _, i := range issues {
		openSet[i.ID] = true
		issueByID[i.ID] = i
	}

	// Step 2: Get all "blocks" dependencies where both sides are open.
	// blockedBy[X] = set of issues that block X (X depends on them).
	rows, err := s.db.QueryContext(
		ctx,
		`SELECT d.from_id, d.to_id FROM dependencies d
		 WHERE d.dep_type = 'blocks'`,
	)
	if err != nil {
		return nil, fmt.Errorf("querying dependency graph: %w", err)
	}
	defer rows.Close() //nolint:errcheck

	// blockers[X] = issues that X is waiting on (X is blocked by them).
	// unblocks[Y] = issues that Y directly unblocks when completed.
	blockers := map[string][]string{}
	unblocks := map[string][]string{}
	for rows.Next() {
		var fromID, toID string
		if err := rows.Scan(&fromID, &toID); err != nil {
			return nil, fmt.Errorf("scanning dependency edge: %w", err)
		}
		// from_id is blocked by to_id (from_id -> to_id means "to_id blocks from_id").
		if openSet[fromID] && openSet[toID] {
			blockers[fromID] = append(blockers[fromID], toID)
			unblocks[toID] = append(unblocks[toID], fromID)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Step 3: For each issue, compute the transitive set of issues it unblocks.
	// BFS from each issue following the unblocks edges.
	transitiveCount := map[string]int{}
	for id := range openSet {
		visited := map[string]bool{id: true}
		queue := unblocks[id]
		for len(queue) > 0 {
			curr := queue[0]
			queue = queue[1:]
			if visited[curr] {
				continue
			}
			visited[curr] = true
			transitiveCount[id]++
			queue = append(queue, unblocks[curr]...)
		}
	}

	// Step 4: Build result sorted by transitive unblock count desc, then priority asc.
	var result []CriticalPathEntry
	for _, i := range issues {
		count := transitiveCount[i.ID]
		result = append(result, CriticalPathEntry{
			Issue:        i,
			UnblockCount: count,
		})
	}

	sort.Slice(result, func(a, b int) bool {
		if result[a].UnblockCount != result[b].UnblockCount {
			return result[a].UnblockCount > result[b].UnblockCount
		}
		return result[a].Issue.Priority < result[b].Issue.Priority
	})

	return result, nil
}
