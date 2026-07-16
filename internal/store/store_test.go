package store_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/scotthaleen/issues/internal/store"

	"github.com/pressly/goose/v3"
	"github.com/scotthaleen/go-app"
	_ "modernc.org/sqlite"
)

// newTestStore opens an in-memory SQLite database with migrations applied.
func newTestStore(t *testing.T) *store.Store {
	t.Helper()

	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("opening in-memory db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	goose.SetBaseFS(nil)
	if err := goose.SetDialect("sqlite3"); err != nil {
		t.Fatalf("setting goose dialect: %v", err)
	}
	if err := goose.Up(db, "migrations"); err != nil {
		t.Fatalf("running migrations: %v", err)
	}

	return store.NewWithDB(db)
}

func ptr[T any](v T) *T { return &v }

func TestDatabaseLifecycle(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "nested", "issues.db")

	database, err := store.NewDatabase(dbPath)
	if err != nil {
		t.Fatalf("NewDatabase() error = %v", err)
	}
	issueStore := store.New()
	a := app.New(
		context.Background(),
		app.WithSignalHandling(false),
		app.WithSequentialStartup(app.Registered(database), app.Registered(issueStore)),
	)
	if err := a.Start(context.Background()); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	firstApp := a
	t.Cleanup(func() { _ = firstApp.Close(context.Background()) })

	created := mustCreate(t, issueStore, store.CreateIssueParams{Project: "test", Title: "persisted"})
	if created.ID == "" {
		t.Fatal("created issue has empty ID")
	}
	if err := a.Close(context.Background()); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	if database.DB() != nil {
		t.Fatal("database remains available after Close")
	}
	if issueStore.DB() != nil {
		t.Fatal("issue store retains database after Close")
	}

	database, err = store.NewDatabase(dbPath)
	if err != nil {
		t.Fatalf("second NewDatabase() error = %v", err)
	}
	issueStore = store.New()
	a = app.New(
		context.Background(),
		app.WithSignalHandling(false),
		app.WithSequentialStartup(app.Registered(database), app.Registered(issueStore)),
	)
	if err := a.Start(context.Background()); err != nil {
		t.Fatalf("second Start() error = %v", err)
	}
	t.Cleanup(func() { _ = a.Close(context.Background()) })

	got, err := issueStore.GetIssue(context.Background(), created.ID)
	if err != nil {
		t.Fatalf("GetIssue() after restart error = %v", err)
	}
	if got.Title != created.Title {
		t.Fatalf("GetIssue() title = %q, want %q", got.Title, created.Title)
	}
}

func TestMigrationNormalizesLifecycleMetadata(t *testing.T) {
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "issues.db"))
	if err != nil {
		t.Fatalf("opening database: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	goose.SetBaseFS(nil)
	if err := goose.SetDialect("sqlite3"); err != nil {
		t.Fatalf("setting goose dialect: %v", err)
	}
	if err := goose.UpTo(db, "migrations", 6); err != nil {
		t.Fatalf("migrating to version 6: %v", err)
	}
	_, err = db.Exec(`
		INSERT INTO issues (id, project, title, status, close_reason, branch, worktree, updated_at, closed_at)
		VALUES
			('p-1', 'p', 'Open', 'open', 'stale', 'stale-open', '/tmp/open', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z'),
			('p-2', 'p', 'Progress', 'in_progress', 'stale', 'active', '/tmp/active', '2026-01-02T00:00:00Z', '2026-01-02T00:00:00Z'),
			('p-3', 'p', 'Closed', 'closed', 'done', 'stale-closed', '/tmp/closed', '2026-01-03T00:00:00Z', NULL)
	`)
	if err != nil {
		t.Fatalf("inserting legacy lifecycle rows: %v", err)
	}
	if err := goose.Up(db, "migrations"); err != nil {
		t.Fatalf("migrating legacy database: %v", err)
	}

	type lifecycle struct {
		status      string
		closeReason *string
		branch      *string
		worktree    *string
		closedAt    *string
	}
	rows, err := db.Query(`SELECT status, close_reason, branch, worktree, closed_at FROM issues ORDER BY id`)
	if err != nil {
		t.Fatalf("querying normalized rows: %v", err)
	}
	defer rows.Close() //nolint:errcheck
	var got []lifecycle
	for rows.Next() {
		var item lifecycle
		if err := rows.Scan(&item.status, &item.closeReason, &item.branch, &item.worktree, &item.closedAt); err != nil {
			t.Fatalf("scanning normalized row: %v", err)
		}
		got = append(got, item)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterating normalized rows: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("normalized row count = %d, want 3", len(got))
	}
	if got[0].closeReason != nil || got[0].branch != nil || got[0].worktree != nil || got[0].closedAt != nil {
		t.Fatalf("open lifecycle metadata not cleared: %+v", got[0])
	}
	if got[1].closeReason != nil || got[1].closedAt != nil || got[1].branch == nil || got[1].worktree == nil {
		t.Fatalf("in-progress lifecycle metadata invalid: %+v", got[1])
	}
	if got[2].closeReason == nil || got[2].branch != nil || got[2].worktree != nil ||
		got[2].closedAt == nil || *got[2].closedAt != "2026-01-03T00:00:00Z" {
		t.Fatalf("closed lifecycle metadata invalid: %+v", got[2])
	}
}

// mustCreate is a test helper that creates an issue and fails the test on error.
func mustCreate(t *testing.T, s *store.Store, p store.CreateIssueParams) *store.Issue {
	t.Helper()
	issue, err := s.CreateIssue(context.Background(), p)
	if err != nil {
		t.Fatalf("mustCreate: %v", err)
	}
	return issue
}

// mustUpdate is a test helper that updates an issue and fails the test on error.
func mustUpdate(t *testing.T, s *store.Store, id string, p store.UpdateIssueParams) *store.Issue {
	t.Helper()
	issue, err := s.UpdateIssue(context.Background(), id, p)
	if err != nil {
		t.Fatalf("mustUpdate: %v", err)
	}
	return issue
}

// mustClose is a test helper that closes an issue and fails the test on error.
func mustClose(t *testing.T, s *store.Store, id, reason string) *store.Issue {
	t.Helper()
	issue, err := s.CloseIssue(context.Background(), id, reason)
	if err != nil {
		t.Fatalf("mustClose: %v", err)
	}
	return issue
}

// mustAddComment is a test helper that adds a comment and fails the test on error.
func mustAddComment(t *testing.T, s *store.Store, issueID, body, author string) *store.Comment {
	t.Helper()
	c, err := s.AddComment(context.Background(), issueID, body, author, "comment")
	if err != nil {
		t.Fatalf("mustAddComment: %v", err)
	}
	return c
}

// --- Create ---

func TestCreateIssue(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	issue, err := s.CreateIssue(ctx, store.CreateIssueParams{
		Project: "test",
		Title:   "First issue",
	})
	if err != nil {
		t.Fatalf("CreateIssue: %v", err)
	}

	if issue.ID != "test-1" {
		t.Errorf("expected ID test-1, got %s", issue.ID)
	}
	if issue.Project != "test" {
		t.Errorf("expected project test, got %s", issue.Project)
	}
	if issue.Title != "First issue" {
		t.Errorf("expected title 'First issue', got %s", issue.Title)
	}
	if issue.Status != "open" {
		t.Errorf("expected status open, got %s", issue.Status)
	}
	if issue.Priority != 2 {
		t.Errorf("expected default priority 2, got %d", issue.Priority)
	}
	if issue.IssueType != "task" {
		t.Errorf("expected default type task, got %s", issue.IssueType)
	}
}

func TestCreateIssue_CustomFields(t *testing.T) {
	s := newTestStore(t)

	desc := "A nasty bug"
	issue, err := s.CreateIssue(context.Background(), store.CreateIssueParams{
		Project:     "proj",
		Title:       "Bug report",
		Description: &desc,
		Priority:    ptr(0),
		IssueType:   ptr("bug"),
		Owner:       ptr("scott"),
	})
	if err != nil {
		t.Fatalf("CreateIssue: %v", err)
	}

	if issue.Priority != 0 {
		t.Errorf("expected priority 0, got %d", issue.Priority)
	}
	if issue.IssueType != "bug" {
		t.Errorf("expected type bug, got %s", issue.IssueType)
	}
	if issue.Description == nil || *issue.Description != desc {
		t.Errorf("expected description %q, got %v", desc, issue.Description)
	}
	if issue.Owner == nil || *issue.Owner != "scott" {
		t.Errorf("expected owner scott, got %v", issue.Owner)
	}
}

// --- Sequence ---

func TestCreateIssue_SequenceIncrement(t *testing.T) {
	s := newTestStore(t)

	for i := 1; i <= 5; i++ {
		issue := mustCreate(t, s, store.CreateIssueParams{Project: "seq", Title: "Issue"})
		expected := fmt.Sprintf("seq-%d", i)
		if issue.ID != expected {
			t.Errorf("issue #%d: expected ID %s, got %s", i, expected, issue.ID)
		}
	}
}

func TestCreateIssue_SequencePerProject(t *testing.T) {
	s := newTestStore(t)

	a := mustCreate(t, s, store.CreateIssueParams{Project: "alpha", Title: "A1"})
	b := mustCreate(t, s, store.CreateIssueParams{Project: "beta", Title: "B1"})

	if a.ID != "alpha-1" {
		t.Errorf("expected alpha-1, got %s", a.ID)
	}
	if b.ID != "beta-1" {
		t.Errorf("expected beta-1, got %s", b.ID)
	}
}

// --- Get ---

func TestGetIssue(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	created := mustCreate(t, s, store.CreateIssueParams{Project: "p", Title: "Test"})
	got, err := s.GetIssue(ctx, created.ID)
	if err != nil {
		t.Fatalf("GetIssue: %v", err)
	}
	if got.ID != created.ID {
		t.Errorf("expected %s, got %s", created.ID, got.ID)
	}
	if got.Title != "Test" {
		t.Errorf("expected title Test, got %s", got.Title)
	}
}

func TestGetIssue_NotFound(t *testing.T) {
	s := newTestStore(t)

	_, err := s.GetIssue(context.Background(), "nonexistent-99")
	if err == nil {
		t.Fatal("expected error for nonexistent issue")
	}
}

// --- List ---

func TestListIssues(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	mustCreate(t, s, store.CreateIssueParams{Project: "p", Title: "A"})
	mustCreate(t, s, store.CreateIssueParams{Project: "p", Title: "B"})
	mustCreate(t, s, store.CreateIssueParams{Project: "other", Title: "C"})

	all, err := s.ListIssues(ctx, "", "", "", "")
	if err != nil {
		t.Fatalf("ListIssues: %v", err)
	}
	if len(all) != 3 {
		t.Errorf("expected 3 issues, got %d", len(all))
	}

	proj, err := s.ListIssues(ctx, "p", "", "", "")
	if err != nil {
		t.Fatalf("ListIssues project: %v", err)
	}
	if len(proj) != 2 {
		t.Errorf("expected 2 issues for project p, got %d", len(proj))
	}

	open, err := s.ListIssues(ctx, "", "open", "", "")
	if err != nil {
		t.Fatalf("ListIssues status: %v", err)
	}
	if len(open) != 3 {
		t.Errorf("expected 3 open issues, got %d", len(open))
	}
}

func TestListIssues_OrderByPriority(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	mustCreate(t, s, store.CreateIssueParams{Project: "p", Title: "Low", Priority: ptr(3)})
	mustCreate(t, s, store.CreateIssueParams{Project: "p", Title: "Critical", Priority: ptr(0)})
	mustCreate(t, s, store.CreateIssueParams{Project: "p", Title: "Medium", Priority: ptr(2)})

	issues, err := s.ListIssues(ctx, "p", "", "", "")
	if err != nil {
		t.Fatalf("ListIssues: %v", err)
	}
	if len(issues) != 3 {
		t.Fatalf("expected 3 issues, got %d", len(issues))
	}
	if issues[0].Title != "Critical" {
		t.Errorf("expected first issue Critical, got %s", issues[0].Title)
	}
	if issues[1].Title != "Medium" {
		t.Errorf("expected second issue Medium, got %s", issues[1].Title)
	}
	if issues[2].Title != "Low" {
		t.Errorf("expected third issue Low, got %s", issues[2].Title)
	}
}

// --- Update ---

func TestUpdateIssue(t *testing.T) {
	s := newTestStore(t)

	created := mustCreate(t, s, store.CreateIssueParams{Project: "p", Title: "Original"})

	updated, err := s.UpdateIssue(context.Background(), created.ID, store.UpdateIssueParams{
		Title:    ptr("Updated"),
		Priority: ptr(1),
	})
	if err != nil {
		t.Fatalf("UpdateIssue: %v", err)
	}
	if updated.Title != "Updated" {
		t.Errorf("expected title Updated, got %s", updated.Title)
	}
	if updated.Priority != 1 {
		t.Errorf("expected priority 1, got %d", updated.Priority)
	}
}

func TestUpdateIssue_PartialUpdate(t *testing.T) {
	s := newTestStore(t)

	created := mustCreate(t, s, store.CreateIssueParams{
		Project:  "p",
		Title:    "Original",
		Priority: ptr(1),
	})

	updated, err := s.UpdateIssue(context.Background(), created.ID, store.UpdateIssueParams{
		Title: ptr("New Title"),
	})
	if err != nil {
		t.Fatalf("UpdateIssue: %v", err)
	}
	if updated.Title != "New Title" {
		t.Errorf("expected title 'New Title', got %s", updated.Title)
	}
	if updated.Priority != 1 {
		t.Errorf("priority should be unchanged at 1, got %d", updated.Priority)
	}
}

func TestUpdateIssue_NotFound(t *testing.T) {
	s := newTestStore(t)

	_, err := s.UpdateIssue(context.Background(), "nope-1", store.UpdateIssueParams{Title: ptr("x")})
	if err == nil {
		t.Fatal("expected error for nonexistent issue")
	}
}

func TestUpdateIssue_NoFields(t *testing.T) {
	s := newTestStore(t)

	created := mustCreate(t, s, store.CreateIssueParams{Project: "p", Title: "Test"})

	got, err := s.UpdateIssue(context.Background(), created.ID, store.UpdateIssueParams{})
	if err != nil {
		t.Fatalf("UpdateIssue empty: %v", err)
	}
	if got.Title != "Test" {
		t.Errorf("expected title Test, got %s", got.Title)
	}
}

func TestUpdateIssue_StatusMaintainsLifecycle(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	created := mustCreate(t, s, store.CreateIssueParams{Project: "p", Title: "Lifecycle"})
	open, err := s.UpdateIssue(ctx, created.ID, store.UpdateIssueParams{
		Branch:   ptr("must-not-attach"),
		Worktree: ptr("must-not-attach"),
	})
	if err != nil {
		t.Fatalf("UpdateIssue(open branch/worktree): %v", err)
	}
	if open.Branch != nil || open.Worktree != nil {
		t.Fatalf("open issue accepted branch/worktree: %v %v", open.Branch, open.Worktree)
	}
	mustUpdate(t, s, created.ID, store.UpdateIssueParams{
		Status:   ptr("in_progress"),
		Branch:   ptr("issues/p-1"),
		Worktree: ptr("/tmp/p-1"),
	})

	closed, err := s.UpdateIssue(ctx, created.ID, store.UpdateIssueParams{
		Status:      ptr("closed"),
		CloseReason: ptr("done"),
		Branch:      ptr("must-not-survive"),
		Worktree:    ptr("must-not-survive"),
	})
	if err != nil {
		t.Fatalf("UpdateIssue(status=closed): %v", err)
	}
	if closed.ClosedAt == nil || closed.CloseReason == nil || *closed.CloseReason != "done" {
		t.Fatalf("closed metadata = closed_at %v, reason %v", closed.ClosedAt, closed.CloseReason)
	}
	if closed.Branch != nil || closed.Worktree != nil {
		t.Fatalf("closed issue retained branch/worktree: %v %v", closed.Branch, closed.Worktree)
	}

	resumed, err := s.UpdateIssue(ctx, created.ID, store.UpdateIssueParams{
		Status:   ptr("in_progress"),
		Branch:   ptr("issues/resumed"),
		Worktree: ptr("/tmp/resumed"),
	})
	if err != nil {
		t.Fatalf("UpdateIssue(closed to in_progress): %v", err)
	}
	if resumed.Branch == nil || *resumed.Branch != "issues/resumed" ||
		resumed.Worktree == nil || *resumed.Worktree != "/tmp/resumed" {
		t.Fatalf("resumed issue branch/worktree = %v %v", resumed.Branch, resumed.Worktree)
	}
	mustClose(t, s, created.ID, "done again")

	reopened, err := s.UpdateIssue(ctx, created.ID, store.UpdateIssueParams{
		Status:      ptr("open"),
		CloseReason: ptr("must-not-survive"),
		Branch:      ptr("must-not-survive"),
		Worktree:    ptr("must-not-survive"),
	})
	if err != nil {
		t.Fatalf("UpdateIssue(status=open): %v", err)
	}
	if reopened.ClosedAt != nil || reopened.CloseReason != nil || reopened.Branch != nil || reopened.Worktree != nil {
		t.Fatalf("reopened issue retained lifecycle metadata: %+v", reopened)
	}
}

func TestUpdateIssue_InvalidStatus(t *testing.T) {
	s := newTestStore(t)
	created := mustCreate(t, s, store.CreateIssueParams{Project: "p", Title: "Invalid"})

	_, err := s.UpdateIssue(context.Background(), created.ID, store.UpdateIssueParams{Status: ptr("invalid")})
	if !errors.Is(err, store.ErrInvalidStatus) {
		t.Fatalf("UpdateIssue() error = %v, want ErrInvalidStatus", err)
	}
}

// --- Close / Reopen ---

func TestCloseIssue(t *testing.T) {
	s := newTestStore(t)

	created := mustCreate(t, s, store.CreateIssueParams{Project: "p", Title: "To close"})

	closed, err := s.CloseIssue(context.Background(), created.ID, "done")
	if err != nil {
		t.Fatalf("CloseIssue: %v", err)
	}
	if closed.Status != "closed" {
		t.Errorf("expected status closed, got %s", closed.Status)
	}
	if closed.CloseReason == nil || *closed.CloseReason != "done" {
		t.Errorf("expected close_reason done, got %v", closed.CloseReason)
	}
	if closed.ClosedAt == nil || *closed.ClosedAt == "" {
		t.Error("expected closed_at to be set")
	}
}

func TestCloseIssue_ClearsBranchAndWorktree(t *testing.T) {
	s := newTestStore(t)

	created := mustCreate(t, s, store.CreateIssueParams{Project: "p", Title: "Has branch"})
	mustUpdate(t, s, created.ID, store.UpdateIssueParams{
		Status:   ptr("in_progress"),
		Branch:   ptr("feature/test"),
		Worktree: ptr("/tmp/wt"),
	})

	closed := mustClose(t, s, created.ID, "")
	if closed.Branch != nil {
		t.Errorf("expected branch to be cleared, got %v", closed.Branch)
	}
	if closed.Worktree != nil {
		t.Errorf("expected worktree to be cleared, got %v", closed.Worktree)
	}
}

func TestCloseIssue_EmptyReason(t *testing.T) {
	s := newTestStore(t)

	created := mustCreate(t, s, store.CreateIssueParams{Project: "p", Title: "No reason"})
	closed, err := s.CloseIssue(context.Background(), created.ID, "")
	if err != nil {
		t.Fatalf("CloseIssue: %v", err)
	}
	if closed.CloseReason != nil {
		t.Errorf("expected nil close_reason, got %v", closed.CloseReason)
	}
}

func TestCloseIssue_NotFound(t *testing.T) {
	s := newTestStore(t)

	_, err := s.CloseIssue(context.Background(), "nope-1", "")
	if err == nil {
		t.Fatal("expected error for nonexistent issue")
	}
}

func TestReopenIssue(t *testing.T) {
	s := newTestStore(t)

	created := mustCreate(t, s, store.CreateIssueParams{Project: "p", Title: "To reopen"})
	mustClose(t, s, created.ID, "mistake")

	reopened, err := s.ReopenIssue(context.Background(), created.ID)
	if err != nil {
		t.Fatalf("ReopenIssue: %v", err)
	}
	if reopened.Status != "open" {
		t.Errorf("expected status open, got %s", reopened.Status)
	}
	if reopened.CloseReason != nil {
		t.Errorf("expected close_reason cleared, got %v", reopened.CloseReason)
	}
	if reopened.ClosedAt != nil {
		t.Errorf("expected closed_at cleared, got %v", reopened.ClosedAt)
	}
}

func TestReopenIssue_NotFound(t *testing.T) {
	s := newTestStore(t)

	_, err := s.ReopenIssue(context.Background(), "nope-1")
	if err == nil {
		t.Fatal("expected error for nonexistent issue")
	}
}

// --- Comments ---

func TestAddComment(t *testing.T) {
	s := newTestStore(t)

	issue := mustCreate(t, s, store.CreateIssueParams{Project: "p", Title: "Commentable"})

	comment, err := s.AddComment(context.Background(), issue.ID, "Hello", "alice", "progress")
	if err != nil {
		t.Fatalf("AddComment: %v", err)
	}
	if comment.Body != "Hello" {
		t.Errorf("expected body Hello, got %s", comment.Body)
	}
	if comment.Author != "alice" {
		t.Errorf("expected author alice, got %s", comment.Author)
	}
	if comment.IssueID != issue.ID {
		t.Errorf("expected issue_id %s, got %s", issue.ID, comment.IssueID)
	}
	if comment.ID == 0 {
		t.Error("expected non-zero comment ID")
	}
	if comment.CommentType != "progress" {
		t.Errorf("expected comment_type progress, got %s", comment.CommentType)
	}
}

func TestListComments(t *testing.T) {
	s := newTestStore(t)

	issue := mustCreate(t, s, store.CreateIssueParams{Project: "p", Title: "Multi-comment"})
	mustAddComment(t, s, issue.ID, "First", "alice")
	mustAddComment(t, s, issue.ID, "Second", "bob")
	mustAddComment(t, s, issue.ID, "Third", "alice")

	comments, err := s.ListComments(context.Background(), issue.ID)
	if err != nil {
		t.Fatalf("ListComments: %v", err)
	}
	if len(comments) != 3 {
		t.Fatalf("expected 3 comments, got %d", len(comments))
	}
	if comments[0].Body != "First" {
		t.Errorf("expected first comment body 'First', got %s", comments[0].Body)
	}
	if comments[2].Body != "Third" {
		t.Errorf("expected third comment body 'Third', got %s", comments[2].Body)
	}
}

func TestListComments_Empty(t *testing.T) {
	s := newTestStore(t)

	issue := mustCreate(t, s, store.CreateIssueParams{Project: "p", Title: "No comments"})
	comments, err := s.ListComments(context.Background(), issue.ID)
	if err != nil {
		t.Fatalf("ListComments: %v", err)
	}
	if comments != nil {
		t.Errorf("expected nil for no comments, got %v", comments)
	}
}

// --- IssueCount ---

func TestIssueCount(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	count, err := s.IssueCount(ctx, "")
	if err != nil {
		t.Fatalf("IssueCount: %v", err)
	}
	if count != 0 {
		t.Errorf("expected 0, got %d", count)
	}

	mustCreate(t, s, store.CreateIssueParams{Project: "a", Title: "1"})
	mustCreate(t, s, store.CreateIssueParams{Project: "a", Title: "2"})
	mustCreate(t, s, store.CreateIssueParams{Project: "b", Title: "3"})

	total, err := s.IssueCount(ctx, "")
	if err != nil {
		t.Fatalf("IssueCount total: %v", err)
	}
	if total != 3 {
		t.Errorf("expected total 3, got %d", total)
	}

	projA, err := s.IssueCount(ctx, "a")
	if err != nil {
		t.Fatalf("IssueCount a: %v", err)
	}
	if projA != 2 {
		t.Errorf("expected 2 for project a, got %d", projA)
	}

	projB, err := s.IssueCount(ctx, "b")
	if err != nil {
		t.Fatalf("IssueCount b: %v", err)
	}
	if projB != 1 {
		t.Errorf("expected 1 for project b, got %d", projB)
	}
}

// --- Labels ---

func TestAddLabel(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	issue := mustCreate(t, s, store.CreateIssueParams{Project: "p", Title: "Labeled"})

	if err := s.AddLabel(ctx, issue.ID, "bug"); err != nil {
		t.Fatalf("AddLabel: %v", err)
	}

	labels, err := s.ListLabels(ctx, issue.ID)
	if err != nil {
		t.Fatalf("ListLabels: %v", err)
	}
	if len(labels) != 1 || labels[0] != "bug" {
		t.Errorf("expected [bug], got %v", labels)
	}
}

func TestAddLabel_Duplicate(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	issue := mustCreate(t, s, store.CreateIssueParams{Project: "p", Title: "Dup label"})

	if err := s.AddLabel(ctx, issue.ID, "bug"); err != nil {
		t.Fatalf("AddLabel first: %v", err)
	}
	// Second add should be a no-op (INSERT OR IGNORE).
	if err := s.AddLabel(ctx, issue.ID, "bug"); err != nil {
		t.Fatalf("AddLabel duplicate: %v", err)
	}

	labels, err := s.ListLabels(ctx, issue.ID)
	if err != nil {
		t.Fatalf("ListLabels: %v", err)
	}
	if len(labels) != 1 {
		t.Errorf("expected 1 label after duplicate add, got %d", len(labels))
	}
}

func TestRemoveLabel(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	issue := mustCreate(t, s, store.CreateIssueParams{Project: "p", Title: "Remove label"})

	if err := s.AddLabel(ctx, issue.ID, "bug"); err != nil {
		t.Fatalf("AddLabel: %v", err)
	}
	if err := s.RemoveLabel(ctx, issue.ID, "bug"); err != nil {
		t.Fatalf("RemoveLabel: %v", err)
	}

	labels, err := s.ListLabels(ctx, issue.ID)
	if err != nil {
		t.Fatalf("ListLabels: %v", err)
	}
	if len(labels) != 0 {
		t.Errorf("expected 0 labels after removal, got %d", len(labels))
	}
}

func TestRemoveLabel_NotFound(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	issue := mustCreate(t, s, store.CreateIssueParams{Project: "p", Title: "No label"})

	err := s.RemoveLabel(ctx, issue.ID, "nonexistent")
	if err == nil {
		t.Fatal("expected error removing nonexistent label")
	}
}

func TestListLabels_Empty(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	issue := mustCreate(t, s, store.CreateIssueParams{Project: "p", Title: "No labels"})

	labels, err := s.ListLabels(ctx, issue.ID)
	if err != nil {
		t.Fatalf("ListLabels: %v", err)
	}
	if labels != nil {
		t.Errorf("expected nil for empty labels, got %v", labels)
	}
}

func TestListIssues_FilterByLabel(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	i1 := mustCreate(t, s, store.CreateIssueParams{Project: "p", Title: "Has bug"})
	mustCreate(t, s, store.CreateIssueParams{Project: "p", Title: "No label"})

	if err := s.AddLabel(ctx, i1.ID, "bug"); err != nil {
		t.Fatalf("AddLabel: %v", err)
	}

	// Filter by label.
	issues, err := s.ListIssues(ctx, "p", "", "bug", "")
	if err != nil {
		t.Fatalf("ListIssues with label: %v", err)
	}
	if len(issues) != 1 {
		t.Fatalf("expected 1 issue with label bug, got %d", len(issues))
	}
	if issues[0].ID != i1.ID {
		t.Errorf("expected %s, got %s", i1.ID, issues[0].ID)
	}

	// Without label filter should return both.
	all, err := s.ListIssues(ctx, "p", "", "", "")
	if err != nil {
		t.Fatalf("ListIssues no label: %v", err)
	}
	if len(all) != 2 {
		t.Errorf("expected 2 issues without label filter, got %d", len(all))
	}
}

func TestListChildren(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	parent := mustCreate(t, s, store.CreateIssueParams{Project: "p", Title: "Epic", IssueType: ptr("epic")})
	mustCreate(t, s, store.CreateIssueParams{Project: "p", Title: "Child 1", ParentID: &parent.ID})
	mustCreate(t, s, store.CreateIssueParams{Project: "p", Title: "Child 2", ParentID: &parent.ID})
	mustCreate(t, s, store.CreateIssueParams{Project: "p", Title: "Unrelated"})

	children, err := s.ListChildren(ctx, parent.ID)
	if err != nil {
		t.Fatalf("ListChildren: %v", err)
	}
	if len(children) != 2 {
		t.Fatalf("expected 2 children, got %d", len(children))
	}
}

func TestListChildren_Empty(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	issue := mustCreate(t, s, store.CreateIssueParams{Project: "p", Title: "No children"})

	children, err := s.ListChildren(ctx, issue.ID)
	if err != nil {
		t.Fatalf("ListChildren: %v", err)
	}
	if children != nil {
		t.Errorf("expected nil for empty children, got %v", children)
	}
}

func TestListIssues_FilterByOwner(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	mustCreate(t, s, store.CreateIssueParams{Project: "p", Title: "Scott's issue"})
	mustCreate(t, s, store.CreateIssueParams{Project: "p", Title: "Agent's issue"})

	// Set owners via update.
	mustUpdate(t, s, "p-1", store.UpdateIssueParams{Owner: ptr("scott")})
	mustUpdate(t, s, "p-2", store.UpdateIssueParams{Owner: ptr("agent-1")})

	// Filter by owner.
	scotts, err := s.ListIssues(ctx, "p", "", "", "scott")
	if err != nil {
		t.Fatalf("ListIssues owner=scott: %v", err)
	}
	if len(scotts) != 1 {
		t.Fatalf("expected 1 issue for scott, got %d", len(scotts))
	}
	if scotts[0].ID != "p-1" {
		t.Errorf("expected p-1, got %s", scotts[0].ID)
	}

	// No owner filter returns all.
	all, err := s.ListIssues(ctx, "p", "", "", "")
	if err != nil {
		t.Fatalf("ListIssues no owner: %v", err)
	}
	if len(all) != 2 {
		t.Errorf("expected 2 issues, got %d", len(all))
	}
}

func TestSearchIssues(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	mustCreate(t, s, store.CreateIssueParams{Project: "p", Title: "Fix login bug", Description: ptr("Users cannot log in")})
	mustCreate(t, s, store.CreateIssueParams{Project: "p", Title: "Add search feature"})
	mustCreate(t, s, store.CreateIssueParams{Project: "q", Title: "Login page redesign"})

	// Search for "login" across all projects.
	results, err := s.SearchIssues(ctx, "login", "")
	if err != nil {
		t.Fatalf("SearchIssues: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("expected 2 results for 'login', got %d", len(results))
	}

	// Search within a project.
	results, err = s.SearchIssues(ctx, "login", "p")
	if err != nil {
		t.Fatalf("SearchIssues project=p: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("expected 1 result for 'login' in project p, got %d", len(results))
	}

	// Search for "search".
	results, err = s.SearchIssues(ctx, "search", "")
	if err != nil {
		t.Fatalf("SearchIssues search: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("expected 1 result for 'search', got %d", len(results))
	}

	// Search with no results.
	results, err = s.SearchIssues(ctx, "nonexistent", "")
	if err != nil {
		t.Fatalf("SearchIssues nonexistent: %v", err)
	}
	if len(results) != 0 {
		t.Errorf("expected 0 results for 'nonexistent', got %d", len(results))
	}
}

func TestSearchIssues_Description(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	mustCreate(t, s, store.CreateIssueParams{Project: "p", Title: "Regular title", Description: ptr("This has a unique keyword xylophone in it")})
	mustCreate(t, s, store.CreateIssueParams{Project: "p", Title: "Another issue"})

	results, err := s.SearchIssues(ctx, "xylophone", "")
	if err != nil {
		t.Fatalf("SearchIssues: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("expected 1 result for description search, got %d", len(results))
	}
	if results[0].ID != "p-1" {
		t.Errorf("expected p-1, got %s", results[0].ID)
	}
}

func TestGetIssue_IncludesLabels(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	issue := mustCreate(t, s, store.CreateIssueParams{Project: "p", Title: "With labels"})

	if err := s.AddLabel(ctx, issue.ID, "backend"); err != nil {
		t.Fatalf("AddLabel: %v", err)
	}
	if err := s.AddLabel(ctx, issue.ID, "api"); err != nil {
		t.Fatalf("AddLabel: %v", err)
	}

	got, err := s.GetIssue(ctx, issue.ID)
	if err != nil {
		t.Fatalf("GetIssue: %v", err)
	}
	if len(got.Labels) != 2 {
		t.Fatalf("expected 2 labels on GetIssue, got %d", len(got.Labels))
	}
	// Labels sorted alphabetically.
	if got.Labels[0] != "api" || got.Labels[1] != "backend" {
		t.Errorf("expected [api backend], got %v", got.Labels)
	}
}

// --- Delete (soft delete) ---

func TestDeleteIssue(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	issue := mustCreate(t, s, store.CreateIssueParams{Project: "p", Title: "Will delete"})

	deleted, err := s.DeleteIssue(ctx, issue.ID)
	if err != nil {
		t.Fatalf("DeleteIssue: %v", err)
	}
	if deleted.DeletedAt == nil {
		t.Fatal("expected deleted_at to be set")
	}

	// GetIssue should fail (filters out deleted).
	_, err = s.GetIssue(ctx, issue.ID)
	if err == nil {
		t.Fatal("expected error from GetIssue after delete")
	}
}

func TestDeleteIssue_ExcludedFromList(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	mustCreate(t, s, store.CreateIssueParams{Project: "p", Title: "Keep"})
	del := mustCreate(t, s, store.CreateIssueParams{Project: "p", Title: "Delete me"})

	if _, err := s.DeleteIssue(ctx, del.ID); err != nil {
		t.Fatalf("DeleteIssue: %v", err)
	}

	issues, err := s.ListIssues(ctx, "p", "", "", "")
	if err != nil {
		t.Fatalf("ListIssues: %v", err)
	}
	if len(issues) != 1 {
		t.Fatalf("expected 1 issue, got %d", len(issues))
	}
	if issues[0].ID != "p-1" {
		t.Errorf("expected p-1 to remain, got %s", issues[0].ID)
	}
}

func TestDeleteIssue_ExcludedFromSearch(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	issue := mustCreate(t, s, store.CreateIssueParams{
		Project: "p",
		Title:   "Searchable item",
	})

	if _, err := s.DeleteIssue(ctx, issue.ID); err != nil {
		t.Fatalf("DeleteIssue: %v", err)
	}

	results, err := s.SearchIssues(ctx, "Searchable", "p")
	if err != nil {
		t.Fatalf("SearchIssues: %v", err)
	}
	if len(results) != 0 {
		t.Errorf("expected 0 search results after delete, got %d", len(results))
	}
}

func TestDeleteIssue_ExcludedFromStats(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	mustCreate(t, s, store.CreateIssueParams{Project: "p", Title: "Keep"})
	del := mustCreate(t, s, store.CreateIssueParams{Project: "p", Title: "Delete"})

	if _, err := s.DeleteIssue(ctx, del.ID); err != nil {
		t.Fatalf("DeleteIssue: %v", err)
	}

	stats, err := s.GetStats(ctx, "p")
	if err != nil {
		t.Fatalf("GetStats: %v", err)
	}
	if stats.Total != 1 {
		t.Errorf("expected total=1, got %d", stats.Total)
	}
	if stats.Open != 1 {
		t.Errorf("expected open=1, got %d", stats.Open)
	}
}

func TestDeleteIssue_ExcludedFromChildren(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	parent := mustCreate(t, s, store.CreateIssueParams{Project: "p", Title: "Parent"})
	mustCreate(t, s, store.CreateIssueParams{Project: "p", Title: "Child 1", ParentID: &parent.ID})
	child2 := mustCreate(t, s, store.CreateIssueParams{Project: "p", Title: "Child 2", ParentID: &parent.ID})

	if _, err := s.DeleteIssue(ctx, child2.ID); err != nil {
		t.Fatalf("DeleteIssue: %v", err)
	}

	children, err := s.ListChildren(ctx, parent.ID)
	if err != nil {
		t.Fatalf("ListChildren: %v", err)
	}
	if len(children) != 1 {
		t.Fatalf("expected 1 child, got %d", len(children))
	}
}

func TestDeleteIssue_ExcludedFromReady(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	issue := mustCreate(t, s, store.CreateIssueParams{Project: "p", Title: "Ready item"})

	if _, err := s.DeleteIssue(ctx, issue.ID); err != nil {
		t.Fatalf("DeleteIssue: %v", err)
	}

	ready, err := s.ListReadyIssues(ctx, "p")
	if err != nil {
		t.Fatalf("ListReadyIssues: %v", err)
	}
	if len(ready) != 0 {
		t.Errorf("expected 0 ready issues after delete, got %d", len(ready))
	}
}

func TestDeletedIssueCannotBeMutated(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	updatedIssue := mustCreate(t, s, store.CreateIssueParams{Project: "p", Title: "Original"})
	if _, err := s.DeleteIssue(ctx, updatedIssue.ID); err != nil {
		t.Fatalf("DeleteIssue(update target): %v", err)
	}
	if _, err := s.UpdateIssue(ctx, updatedIssue.ID, store.UpdateIssueParams{Title: ptr("Changed")}); err == nil {
		t.Fatal("UpdateIssue() error = nil for deleted issue")
	}
	var title string
	if err := s.DB().QueryRowContext(ctx, "SELECT title FROM issues WHERE id = ?", updatedIssue.ID).Scan(&title); err != nil {
		t.Fatalf("querying deleted update target: %v", err)
	}
	if title != "Original" {
		t.Fatalf("deleted issue title = %q, want Original", title)
	}

	closedIssue := mustCreate(t, s, store.CreateIssueParams{Project: "p", Title: "Close target"})
	if _, err := s.DeleteIssue(ctx, closedIssue.ID); err != nil {
		t.Fatalf("DeleteIssue(close target): %v", err)
	}
	if _, err := s.CloseIssue(ctx, closedIssue.ID, "changed"); err == nil {
		t.Fatal("CloseIssue() error = nil for deleted issue")
	}
	var status string
	if err := s.DB().QueryRowContext(ctx, "SELECT status FROM issues WHERE id = ?", closedIssue.ID).Scan(&status); err != nil {
		t.Fatalf("querying deleted close target: %v", err)
	}
	if status != "open" {
		t.Fatalf("deleted close target status = %q, want open", status)
	}

	reopenedIssue := mustCreate(t, s, store.CreateIssueParams{Project: "p", Title: "Reopen target"})
	mustClose(t, s, reopenedIssue.ID, "done")
	if _, err := s.DeleteIssue(ctx, reopenedIssue.ID); err != nil {
		t.Fatalf("DeleteIssue(reopen target): %v", err)
	}
	if _, err := s.ReopenIssue(ctx, reopenedIssue.ID); err == nil {
		t.Fatal("ReopenIssue() error = nil for deleted issue")
	}
	if err := s.DB().QueryRowContext(ctx, "SELECT status FROM issues WHERE id = ?", reopenedIssue.ID).Scan(&status); err != nil {
		t.Fatalf("querying deleted reopen target: %v", err)
	}
	if status != "closed" {
		t.Fatalf("deleted reopen target status = %q, want closed", status)
	}
}

func TestDeletedBlockerDoesNotBlockReadyIssue(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	dependent := mustCreate(t, s, store.CreateIssueParams{Project: "p", Title: "Dependent"})
	blocker := mustCreate(t, s, store.CreateIssueParams{Project: "p", Title: "Blocker"})
	if err := s.AddDependency(ctx, dependent.ID, blocker.ID, "blocks"); err != nil {
		t.Fatalf("AddDependency: %v", err)
	}
	blocked, err := s.HasUnresolvedBlockers(ctx, dependent.ID)
	if err != nil || !blocked {
		t.Fatalf("HasUnresolvedBlockers() = %v, %v, want true, nil", blocked, err)
	}
	if _, err := s.DeleteIssue(ctx, blocker.ID); err != nil {
		t.Fatalf("DeleteIssue(blocker): %v", err)
	}
	blocked, err = s.HasUnresolvedBlockers(ctx, dependent.ID)
	if err != nil || blocked {
		t.Fatalf("HasUnresolvedBlockers() = %v, %v, want false, nil", blocked, err)
	}
	ready, err := s.ListReadyIssues(ctx, "p")
	if err != nil {
		t.Fatalf("ListReadyIssues: %v", err)
	}
	if len(ready) != 1 || ready[0].ID != dependent.ID {
		t.Fatalf("ready issues = %+v, want only %s", ready, dependent.ID)
	}
}

func TestDeleteIssue_ExcludedFromCount(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	mustCreate(t, s, store.CreateIssueParams{Project: "p", Title: "Keep"})
	del := mustCreate(t, s, store.CreateIssueParams{Project: "p", Title: "Delete"})

	if _, err := s.DeleteIssue(ctx, del.ID); err != nil {
		t.Fatalf("DeleteIssue: %v", err)
	}

	count, err := s.IssueCount(ctx, "p")
	if err != nil {
		t.Fatalf("IssueCount: %v", err)
	}
	if count != 1 {
		t.Errorf("expected count=1, got %d", count)
	}
}

// --- Dependencies ---

func TestAddDependency_ValidatesType(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	from := mustCreate(t, s, store.CreateIssueParams{Project: "p", Title: "From"})
	to := mustCreate(t, s, store.CreateIssueParams{Project: "p", Title: "To"})

	err := s.AddDependency(ctx, from.ID, to.ID, "unknown")
	if !errors.Is(err, store.ErrInvalidDependencyType) {
		t.Fatalf("AddDependency() error = %v, want ErrInvalidDependencyType", err)
	}
}

func TestAddDependency_RejectsCycles(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	a := mustCreate(t, s, store.CreateIssueParams{Project: "p", Title: "A"})
	b := mustCreate(t, s, store.CreateIssueParams{Project: "p", Title: "B"})
	c := mustCreate(t, s, store.CreateIssueParams{Project: "p", Title: "C"})

	if err := s.AddDependency(ctx, a.ID, a.ID, "blocks"); !errors.Is(err, store.ErrDependencyCycle) {
		t.Fatalf("self dependency error = %v, want ErrDependencyCycle", err)
	}
	if err := s.AddDependency(ctx, a.ID, b.ID, "blocks"); err != nil {
		t.Fatalf("AddDependency(A, B): %v", err)
	}
	if err := s.AddDependency(ctx, b.ID, c.ID, "blocks"); err != nil {
		t.Fatalf("AddDependency(B, C): %v", err)
	}
	if err := s.AddDependency(ctx, c.ID, a.ID, "blocks"); !errors.Is(err, store.ErrDependencyCycle) {
		t.Fatalf("transitive cycle error = %v, want ErrDependencyCycle", err)
	}

	if err := s.AddDependency(ctx, c.ID, a.ID, "related"); err != nil {
		t.Fatalf("non-blocking cycle AddDependency() error = %v", err)
	}
	if err := s.AddDependency(ctx, a.ID, b.ID, "blocks"); err != nil {
		t.Fatalf("duplicate AddDependency() error = %v", err)
	}
}

func TestDeleteIssue_NotFound(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	_, err := s.DeleteIssue(ctx, "p-999")
	if err == nil {
		t.Fatal("expected error for non-existent issue")
	}
}

func TestDeleteIssue_AlreadyDeleted(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	issue := mustCreate(t, s, store.CreateIssueParams{Project: "p", Title: "Delete twice"})

	if _, err := s.DeleteIssue(ctx, issue.ID); err != nil {
		t.Fatalf("first delete: %v", err)
	}

	_, err := s.DeleteIssue(ctx, issue.ID)
	if err == nil {
		t.Fatal("expected error on second delete")
	}
}
