package server_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/scotthaleen/issues/internal/server"
	"github.com/scotthaleen/issues/internal/store"

	"github.com/pressly/goose/v3"
	_ "modernc.org/sqlite"
)

// newTestServer creates an httptest.Server backed by an in-memory SQLite store.
func newTestServer(t *testing.T) *httptest.Server {
	return newTestServerWithConfig(t, server.Config{})
}

func newTestServerWithConfig(t *testing.T, cfg server.Config) *httptest.Server {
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
	if err := goose.Up(db, "../store/migrations"); err != nil {
		t.Fatalf("running migrations: %v", err)
	}

	s := store.NewWithDB(db)
	ts := httptest.NewServer(server.NewRouter(s, cfg))
	t.Cleanup(ts.Close)
	return ts
}

func TestRouter_RequestID(t *testing.T) {
	ts := newTestServer(t)
	resp := mustGet(t, ts.URL+"/health")
	defer resp.Body.Close() //nolint:errcheck
	if got := resp.Header.Get("X-Request-ID"); got == "" {
		t.Fatal("X-Request-ID header is empty")
	}
}

func TestRouter_Auth(t *testing.T) {
	ts := newTestServerWithConfig(t, server.Config{Token: "secret"})

	resp := mustGet(t, ts.URL+"/health")
	resp.Body.Close() //nolint:errcheck
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthenticated status = %d, want %d", resp.StatusCode, http.StatusUnauthorized)
	}

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, ts.URL+"/health", nil)
	if err != nil {
		t.Fatalf("NewRequestWithContext() error = %v", err)
	}
	req.Header.Set("Authorization", "Bearer secret")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("authenticated GET /health error = %v", err)
	}
	defer resp.Body.Close() //nolint:errcheck
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("authenticated status = %d, want %d", resp.StatusCode, http.StatusOK)
	}
}

func TestDocs(t *testing.T) {
	ts := newTestServer(t)

	resp := mustGet(t, ts.URL+"/docs")
	defer resp.Body.Close() //nolint:errcheck
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected status 200, got %d", resp.StatusCode)
	}
	if got := resp.Header.Get("Content-Type"); !strings.HasPrefix(got, "text/html") {
		t.Fatalf("expected text/html content type, got %q", got)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("reading response body: %v", err)
	}
	if !strings.Contains(string(body), "/openapi.json") {
		t.Fatalf("expected docs page to reference /openapi.json")
	}
}

func TestOpenAPI(t *testing.T) {
	ts := newTestServer(t)

	resp := mustGet(t, ts.URL+"/openapi.json")
	if resp.StatusCode != http.StatusOK {
		defer resp.Body.Close() //nolint:errcheck
		t.Fatalf("expected status 200, got %d", resp.StatusCode)
	}
	if got := resp.Header.Get("Content-Type"); got != "application/json" {
		defer resp.Body.Close() //nolint:errcheck
		t.Fatalf("expected application/json content type, got %q", got)
	}
	spec := decode[map[string]any](t, resp)
	if spec["openapi"] != "3.1.0" {
		t.Fatalf("expected OpenAPI 3.1.0, got %v", spec["openapi"])
	}
	if _, ok := spec["paths"].(map[string]any); !ok {
		t.Fatalf("expected OpenAPI paths object")
	}
}

func toJSON(t *testing.T, v any) *bytes.Buffer {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshaling JSON: %v", err)
	}
	return bytes.NewBuffer(b)
}

func decode[T any](t *testing.T, resp *http.Response) T {
	t.Helper()
	defer resp.Body.Close() //nolint:errcheck
	var v T
	if err := json.NewDecoder(resp.Body).Decode(&v); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	return v
}

func mustPost(t *testing.T, url, contentType string, body *bytes.Buffer) *http.Response {
	t.Helper()
	resp, err := http.Post(url, contentType, body) //nolint:noctx
	if err != nil {
		t.Fatalf("POST %s: %v", url, err)
	}
	return resp
}

func mustGet(t *testing.T, url string) *http.Response {
	t.Helper()
	resp, err := http.Get(url) //nolint:noctx
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}
	return resp
}

func mustPatch(t *testing.T, url string, body *bytes.Buffer) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodPatch, url, body)
	if err != nil {
		t.Fatalf("creating PATCH request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("PATCH %s: %v", url, err)
	}
	return resp
}

// createIssue is a test helper that creates an issue via the API.
func createIssue(t *testing.T, ts *httptest.Server, project, title string) store.Issue {
	t.Helper()
	resp := mustPost(t, ts.URL+"/issues", "application/json",
		toJSON(t, map[string]any{"project": project, "title": title}))
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("createIssue: expected 201, got %d", resp.StatusCode)
	}
	return decode[store.Issue](t, resp)
}

// --- Health ---

func TestHealth(t *testing.T) {
	ts := newTestServer(t)

	resp := mustGet(t, ts.URL+"/health")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	body := decode[map[string]any](t, resp)
	if body["ok"] != true {
		t.Errorf("expected ok=true, got %v", body["ok"])
	}
}

// --- Create ---

func TestCreateIssue(t *testing.T) {
	ts := newTestServer(t)

	resp := mustPost(t, ts.URL+"/issues", "application/json",
		toJSON(t, map[string]any{"project": "test", "title": "First issue"}))
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201, got %d", resp.StatusCode)
	}

	issue := decode[store.Issue](t, resp)
	if issue.ID != "test-1" {
		t.Errorf("expected ID test-1, got %s", issue.ID)
	}
	if issue.Status != "open" {
		t.Errorf("expected status open, got %s", issue.Status)
	}
}

func TestCreateIssue_MissingTitle(t *testing.T) {
	ts := newTestServer(t)

	resp := mustPost(t, ts.URL+"/issues", "application/json",
		toJSON(t, map[string]any{"project": "test"}))
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", resp.StatusCode)
	}
	resp.Body.Close() //nolint:errcheck
}

func TestCreateIssue_MissingProject(t *testing.T) {
	ts := newTestServer(t)

	resp := mustPost(t, ts.URL+"/issues", "application/json",
		toJSON(t, map[string]any{"title": "No project"}))
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", resp.StatusCode)
	}
	resp.Body.Close() //nolint:errcheck
}

// --- Get ---

func TestGetIssue(t *testing.T) {
	ts := newTestServer(t)
	createIssue(t, ts, "p", "Test")

	resp := mustGet(t, ts.URL+"/issues/p-1")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	issue := decode[store.Issue](t, resp)
	if issue.Title != "Test" {
		t.Errorf("expected title Test, got %s", issue.Title)
	}
}

func TestGetIssue_NotFound(t *testing.T) {
	ts := newTestServer(t)

	resp := mustGet(t, ts.URL+"/issues/nope-1")
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("expected 404, got %d", resp.StatusCode)
	}
	resp.Body.Close() //nolint:errcheck
}

// --- List ---

func TestListIssues(t *testing.T) {
	ts := newTestServer(t)
	createIssue(t, ts, "p", "A")
	createIssue(t, ts, "p", "B")

	resp := mustGet(t, ts.URL+"/issues?project=p")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	issues := decode[[]store.Issue](t, resp)
	if len(issues) != 2 {
		t.Errorf("expected 2 issues, got %d", len(issues))
	}
}

func TestListIssues_Empty(t *testing.T) {
	ts := newTestServer(t)

	resp := mustGet(t, ts.URL+"/issues")
	issues := decode[[]store.Issue](t, resp)
	if len(issues) != 0 {
		t.Errorf("expected 0 issues, got %d", len(issues))
	}
}

func TestListIssues_FilterStatus(t *testing.T) {
	ts := newTestServer(t)
	createIssue(t, ts, "p", "Open one")

	// Close it.
	closeResp := mustPost(t, ts.URL+"/issues/p-1/close", "application/json", toJSON(t, map[string]any{}))
	closeResp.Body.Close() //nolint:errcheck

	// Open should be empty.
	openResp := mustGet(t, ts.URL+"/issues?status=open")
	open := decode[[]store.Issue](t, openResp)
	if len(open) != 0 {
		t.Errorf("expected 0 open issues, got %d", len(open))
	}

	// Closed should have 1.
	closedResp := mustGet(t, ts.URL+"/issues?status=closed")
	closed := decode[[]store.Issue](t, closedResp)
	if len(closed) != 1 {
		t.Errorf("expected 1 closed issue, got %d", len(closed))
	}
}

// --- Update ---

func TestUpdateIssue(t *testing.T) {
	ts := newTestServer(t)
	createIssue(t, ts, "p", "Original")

	resp := mustPatch(t, ts.URL+"/issues/p-1",
		toJSON(t, map[string]any{"title": "Updated", "priority": 0}))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	issue := decode[store.Issue](t, resp)
	if issue.Title != "Updated" {
		t.Errorf("expected title Updated, got %s", issue.Title)
	}
	if issue.Priority != 0 {
		t.Errorf("expected priority 0, got %d", issue.Priority)
	}
}

func TestUpdateIssue_NotFound(t *testing.T) {
	ts := newTestServer(t)

	resp := mustPatch(t, ts.URL+"/issues/nope-1", toJSON(t, map[string]any{"title": "x"}))
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("expected 404, got %d", resp.StatusCode)
	}
	resp.Body.Close() //nolint:errcheck
}

func TestUpdateIssue_InvalidStatus(t *testing.T) {
	ts := newTestServer(t)
	issue := createIssue(t, ts, "p", "Invalid status")

	resp := mustPatch(t, ts.URL+"/issues/"+issue.ID, toJSON(t, map[string]any{"status": "invalid"}))
	defer resp.Body.Close() //nolint:errcheck
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusBadRequest)
	}
}

// --- Dependencies ---

func TestAddDependency_Validation(t *testing.T) {
	ts := newTestServer(t)
	a := createIssue(t, ts, "p", "A")
	b := createIssue(t, ts, "p", "B")

	resp := mustPost(t, ts.URL+"/issues/"+a.ID+"/deps", "application/json",
		toJSON(t, map[string]any{"to_id": b.ID, "dep_type": "invalid"}))
	resp.Body.Close() //nolint:errcheck
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid type status = %d, want %d", resp.StatusCode, http.StatusBadRequest)
	}

	resp = mustPost(t, ts.URL+"/issues/"+a.ID+"/deps", "application/json",
		toJSON(t, map[string]any{"to_id": b.ID, "dep_type": "blocks"}))
	resp.Body.Close() //nolint:errcheck
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("first dependency status = %d, want %d", resp.StatusCode, http.StatusCreated)
	}

	resp = mustPost(t, ts.URL+"/issues/"+b.ID+"/deps", "application/json",
		toJSON(t, map[string]any{"to_id": a.ID, "dep_type": "blocks"}))
	defer resp.Body.Close() //nolint:errcheck
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("cycle status = %d, want %d", resp.StatusCode, http.StatusConflict)
	}
}

// --- Close / Reopen ---

func TestCloseAndReopenIssue(t *testing.T) {
	ts := newTestServer(t)
	createIssue(t, ts, "p", "Closeable")

	// Close with reason.
	closeResp := mustPost(t, ts.URL+"/issues/p-1/close", "application/json",
		toJSON(t, map[string]any{"reason": "done"}))
	if closeResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", closeResp.StatusCode)
	}

	closed := decode[store.Issue](t, closeResp)
	if closed.Status != "closed" {
		t.Errorf("expected status closed, got %s", closed.Status)
	}
	if closed.CloseReason == nil || *closed.CloseReason != "done" {
		t.Errorf("expected close_reason done, got %v", closed.CloseReason)
	}

	// Reopen.
	reopenResp := mustPost(t, ts.URL+"/issues/p-1/reopen", "application/json", toJSON(t, map[string]any{}))
	if reopenResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", reopenResp.StatusCode)
	}

	reopened := decode[store.Issue](t, reopenResp)
	if reopened.Status != "open" {
		t.Errorf("expected status open, got %s", reopened.Status)
	}
}

func TestCloseIssue_NotFound(t *testing.T) {
	ts := newTestServer(t)

	resp := mustPost(t, ts.URL+"/issues/nope-1/close", "application/json", toJSON(t, map[string]any{}))
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("expected 404, got %d", resp.StatusCode)
	}
	resp.Body.Close() //nolint:errcheck
}

// --- Comments ---

func TestAddAndListComments(t *testing.T) {
	ts := newTestServer(t)
	createIssue(t, ts, "p", "Commentable")

	// Add comment.
	addResp := mustPost(t, ts.URL+"/issues/p-1/comments", "application/json",
		toJSON(t, map[string]any{"body": "Great work", "author": "alice"}))
	if addResp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201, got %d", addResp.StatusCode)
	}

	comment := decode[store.Comment](t, addResp)
	if comment.Body != "Great work" {
		t.Errorf("expected body 'Great work', got %s", comment.Body)
	}
	if comment.Author != "alice" {
		t.Errorf("expected author alice, got %s", comment.Author)
	}

	// List comments.
	listResp := mustGet(t, ts.URL+"/issues/p-1/comments")
	if listResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", listResp.StatusCode)
	}

	comments := decode[[]store.Comment](t, listResp)
	if len(comments) != 1 {
		t.Fatalf("expected 1 comment, got %d", len(comments))
	}
}

func TestAddComment_MissingBody(t *testing.T) {
	ts := newTestServer(t)
	createIssue(t, ts, "p", "Test")

	resp := mustPost(t, ts.URL+"/issues/p-1/comments", "application/json",
		toJSON(t, map[string]any{"author": "alice"}))
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", resp.StatusCode)
	}
	resp.Body.Close() //nolint:errcheck
}

func TestListComments_Empty(t *testing.T) {
	ts := newTestServer(t)
	createIssue(t, ts, "p", "No comments")

	resp := mustGet(t, ts.URL+"/issues/p-1/comments")
	comments := decode[[]store.Comment](t, resp)
	if len(comments) != 0 {
		t.Errorf("expected 0 comments, got %d", len(comments))
	}
}

// --- Labels ---

func mustDelete(t *testing.T, url string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodDelete, url, nil)
	if err != nil {
		t.Fatalf("creating DELETE request: %v", err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("DELETE %s: %v", url, err)
	}
	return resp
}

func TestAddLabel(t *testing.T) {
	ts := newTestServer(t)
	createIssue(t, ts, "p", "Label test")

	resp := mustPost(t, ts.URL+"/issues/p-1/labels", "application/json",
		toJSON(t, map[string]string{"label": "bug"}))
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201, got %d", resp.StatusCode)
	}

	labels := decode[[]string](t, resp)
	if len(labels) != 1 || labels[0] != "bug" {
		t.Errorf("expected [bug], got %v", labels)
	}
}

func TestListLabels_Empty(t *testing.T) {
	ts := newTestServer(t)
	createIssue(t, ts, "p", "No labels")

	resp := mustGet(t, ts.URL+"/issues/p-1/labels")
	labels := decode[[]string](t, resp)
	if len(labels) != 0 {
		t.Errorf("expected 0 labels, got %d", len(labels))
	}
}

func TestRemoveLabel(t *testing.T) {
	ts := newTestServer(t)
	createIssue(t, ts, "p", "Remove label")

	// Add label first.
	addResp := mustPost(t, ts.URL+"/issues/p-1/labels", "application/json",
		toJSON(t, map[string]string{"label": "bug"}))
	if addResp.StatusCode != http.StatusCreated {
		t.Fatalf("add label: expected 201, got %d", addResp.StatusCode)
	}
	addResp.Body.Close() //nolint:errcheck

	// Remove it.
	delResp := mustDelete(t, ts.URL+"/issues/p-1/labels/bug")
	if delResp.StatusCode != http.StatusOK {
		t.Fatalf("remove label: expected 200, got %d", delResp.StatusCode)
	}
	delResp.Body.Close() //nolint:errcheck

	// Verify empty.
	listResp := mustGet(t, ts.URL+"/issues/p-1/labels")
	labels := decode[[]string](t, listResp)
	if len(labels) != 0 {
		t.Errorf("expected 0 labels after removal, got %d", len(labels))
	}
}

func TestAddLabel_MissingLabel(t *testing.T) {
	ts := newTestServer(t)
	createIssue(t, ts, "p", "Missing label")

	resp := mustPost(t, ts.URL+"/issues/p-1/labels", "application/json",
		toJSON(t, map[string]string{}))
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", resp.StatusCode)
	}
	resp.Body.Close() //nolint:errcheck
}

func TestListIssues_FilterByLabel(t *testing.T) {
	ts := newTestServer(t)
	createIssue(t, ts, "p", "Has bug")
	createIssue(t, ts, "p", "No label")

	// Add label to first issue.
	addResp := mustPost(t, ts.URL+"/issues/p-1/labels", "application/json",
		toJSON(t, map[string]string{"label": "bug"}))
	if addResp.StatusCode != http.StatusCreated {
		t.Fatalf("add label: expected 201, got %d", addResp.StatusCode)
	}
	addResp.Body.Close() //nolint:errcheck

	// Filter by label.
	resp := mustGet(t, ts.URL+"/issues?project=p&label=bug")
	issues := decode[[]store.Issue](t, resp)
	if len(issues) != 1 {
		t.Fatalf("expected 1 issue with label bug, got %d", len(issues))
	}
	if issues[0].ID != "p-1" {
		t.Errorf("expected p-1, got %s", issues[0].ID)
	}
}

func TestListChildren(t *testing.T) {
	ts := newTestServer(t)
	createIssue(t, ts, "p", "Epic")

	// Create children with parent_id.
	resp1 := mustPost(t, ts.URL+"/issues", "application/json",
		toJSON(t, map[string]any{"project": "p", "title": "Child 1", "parent_id": "p-1"}))
	if resp1.StatusCode != http.StatusCreated {
		t.Fatalf("create child 1: expected 201, got %d", resp1.StatusCode)
	}
	resp1.Body.Close() //nolint:errcheck

	resp2 := mustPost(t, ts.URL+"/issues", "application/json",
		toJSON(t, map[string]any{"project": "p", "title": "Child 2", "parent_id": "p-1"}))
	if resp2.StatusCode != http.StatusCreated {
		t.Fatalf("create child 2: expected 201, got %d", resp2.StatusCode)
	}
	resp2.Body.Close() //nolint:errcheck

	// Create unrelated issue.
	createIssue(t, ts, "p", "Unrelated")

	// List children.
	resp := mustGet(t, ts.URL+"/issues/p-1/children")
	children := decode[[]store.Issue](t, resp)
	if len(children) != 2 {
		t.Fatalf("expected 2 children, got %d", len(children))
	}
}

func TestListChildren_Empty(t *testing.T) {
	ts := newTestServer(t)
	createIssue(t, ts, "p", "No children")

	resp := mustGet(t, ts.URL+"/issues/p-1/children")
	children := decode[[]store.Issue](t, resp)
	if len(children) != 0 {
		t.Errorf("expected 0 children, got %d", len(children))
	}
}

func TestListIssues_FilterByOwner(t *testing.T) {
	ts := newTestServer(t)
	createIssue(t, ts, "p", "Scott's issue")
	createIssue(t, ts, "p", "Agent's issue")

	// Set owners via PATCH.
	resp1 := mustPatch(t, ts.URL+"/issues/p-1", toJSON(t, map[string]string{"owner": "scott"}))
	resp1.Body.Close() //nolint:errcheck
	resp2 := mustPatch(t, ts.URL+"/issues/p-2", toJSON(t, map[string]string{"owner": "agent-1"}))
	resp2.Body.Close() //nolint:errcheck

	// Filter by owner.
	resp := mustGet(t, ts.URL+"/issues?project=p&owner=scott")
	issues := decode[[]store.Issue](t, resp)
	if len(issues) != 1 {
		t.Fatalf("expected 1 issue for scott, got %d", len(issues))
	}
	if issues[0].ID != "p-1" {
		t.Errorf("expected p-1, got %s", issues[0].ID)
	}
}

func TestSearchIssues(t *testing.T) {
	ts := newTestServer(t)
	createIssue(t, ts, "p", "Fix login bug")
	createIssue(t, ts, "p", "Add search feature")

	// Search for "login".
	resp := mustGet(t, ts.URL+"/issues/search?q=login")
	issues := decode[[]store.Issue](t, resp)
	if len(issues) != 1 {
		t.Fatalf("expected 1 result for 'login', got %d", len(issues))
	}
	if issues[0].ID != "p-1" {
		t.Errorf("expected p-1, got %s", issues[0].ID)
	}
}

func TestSearchIssues_MissingQuery(t *testing.T) {
	ts := newTestServer(t)
	resp := mustGet(t, ts.URL+"/issues/search")
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", resp.StatusCode)
	}
	resp.Body.Close() //nolint:errcheck
}

func TestGetIssue_IncludesLabels(t *testing.T) {
	ts := newTestServer(t)
	createIssue(t, ts, "p", "With labels")

	// Add two labels.
	resp1 := mustPost(t, ts.URL+"/issues/p-1/labels", "application/json",
		toJSON(t, map[string]string{"label": "backend"}))
	resp1.Body.Close() //nolint:errcheck
	resp2 := mustPost(t, ts.URL+"/issues/p-1/labels", "application/json",
		toJSON(t, map[string]string{"label": "api"}))
	resp2.Body.Close() //nolint:errcheck

	// GetIssue should include labels.
	resp := mustGet(t, ts.URL+"/issues/p-1")
	issue := decode[store.Issue](t, resp)
	if len(issue.Labels) != 2 {
		t.Fatalf("expected 2 labels, got %d", len(issue.Labels))
	}
	if issue.Labels[0] != "api" || issue.Labels[1] != "backend" {
		t.Errorf("expected [api backend], got %v", issue.Labels)
	}
}

// --- Delete (soft delete) ---

func TestDeleteIssue(t *testing.T) {
	ts := newTestServer(t)
	createIssue(t, ts, "p", "To delete")

	// Delete the issue.
	resp := mustDelete(t, ts.URL+"/issues/p-1")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	deleted := decode[store.Issue](t, resp)
	if deleted.DeletedAt == nil {
		t.Fatal("expected deleted_at to be set")
	}

	// GetIssue should now 404.
	resp2 := mustGet(t, ts.URL+"/issues/p-1")
	if resp2.StatusCode != http.StatusNotFound {
		t.Errorf("expected 404 after delete, got %d", resp2.StatusCode)
	}
	resp2.Body.Close() //nolint:errcheck

	// ListIssues should not include deleted issue.
	resp3 := mustGet(t, ts.URL+"/issues?project=p")
	issues := decode[[]store.Issue](t, resp3)
	if len(issues) != 0 {
		t.Errorf("expected 0 issues after delete, got %d", len(issues))
	}
}

func TestDeleteIssue_NotFound(t *testing.T) {
	ts := newTestServer(t)
	resp := mustDelete(t, ts.URL+"/issues/p-999")
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("expected 404, got %d", resp.StatusCode)
	}
	resp.Body.Close() //nolint:errcheck
}

func TestDeleteIssue_AlreadyDeleted(t *testing.T) {
	ts := newTestServer(t)
	createIssue(t, ts, "p", "Double delete")

	// Delete once.
	resp := mustDelete(t, ts.URL+"/issues/p-1")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("first delete: expected 200, got %d", resp.StatusCode)
	}
	resp.Body.Close() //nolint:errcheck

	// Delete again should 404.
	resp2 := mustDelete(t, ts.URL+"/issues/p-1")
	if resp2.StatusCode != http.StatusNotFound {
		t.Errorf("second delete: expected 404, got %d", resp2.StatusCode)
	}
	resp2.Body.Close() //nolint:errcheck
}
