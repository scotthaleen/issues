// Package client provides an HTTP client for the issue tracker API.
// Used by the CLI binary to communicate with the server.
package client

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/scotthaleen/issues/internal/store"
)

// Client is an HTTP client for the issue tracker API.
type Client struct {
	baseURL    string
	token      string
	httpClient *http.Client
}

// New creates a new Client.
func New(baseURL, token string) *Client {
	return &Client{
		baseURL: baseURL,
		token:   token,
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
	}
}

// Health checks the server health.
func (c *Client) Health() (map[string]any, error) {
	var result map[string]any
	if err := c.get("/health", &result); err != nil {
		return nil, err
	}
	return result, nil
}

// GetCriticalPath returns issues sorted by transitive unblock impact.
func (c *Client) GetCriticalPath(project string) ([]store.CriticalPathEntry, error) {
	path := "/critical-path"
	if project != "" {
		path += "?project=" + url.QueryEscape(project)
	}
	var entries []store.CriticalPathEntry
	if err := c.get(path, &entries); err != nil {
		return nil, err
	}
	return entries, nil
}

// GetStats retrieves aggregate stats for a project (or all if empty).
func (c *Client) GetStats(project string) (*store.ProjectStats, error) {
	path := "/stats"
	if project != "" {
		path += "?project=" + url.QueryEscape(project)
	}
	var stats store.ProjectStats
	if err := c.get(path, &stats); err != nil {
		return nil, err
	}
	return &stats, nil
}

// ListIssues retrieves issues with optional filters.
func (c *Client) ListIssues(project, status, label, owner string) ([]store.Issue, error) {
	params := url.Values{}
	if project != "" {
		params.Set("project", project)
	}
	if status != "" {
		params.Set("status", status)
	}
	if label != "" {
		params.Set("label", label)
	}
	if owner != "" {
		params.Set("owner", owner)
	}
	path := "/issues"
	if len(params) > 0 {
		path += "?" + params.Encode()
	}
	var issues []store.Issue
	if err := c.get(path, &issues); err != nil {
		return nil, err
	}
	return issues, nil
}

// SearchIssues performs full-text search across issues.
func (c *Client) SearchIssues(query, project string) ([]store.Issue, error) {
	params := url.Values{}
	params.Set("q", query)
	if project != "" {
		params.Set("project", project)
	}
	var issues []store.Issue
	if err := c.get("/issues/search?"+params.Encode(), &issues); err != nil {
		return nil, err
	}
	return issues, nil
}

// GetIssue retrieves a single issue by ID.
func (c *Client) GetIssue(id string) (*store.Issue, error) {
	var issue store.Issue
	if err := c.get("/issues/"+id, &issue); err != nil {
		return nil, err
	}
	return &issue, nil
}

// CreateIssue creates a new issue.
func (c *Client) CreateIssue(params store.CreateIssueParams) (*store.Issue, error) {
	var issue store.Issue
	if err := c.post("/issues", params, &issue); err != nil {
		return nil, err
	}
	return &issue, nil
}

// UpdateIssue updates an existing issue.
func (c *Client) UpdateIssue(id string, params store.UpdateIssueParams) (*store.Issue, error) {
	var issue store.Issue
	if err := c.patch("/issues/"+id, params, &issue); err != nil {
		return nil, err
	}
	return &issue, nil
}

// DeleteIssue soft-deletes an issue.
func (c *Client) DeleteIssue(id string) (*store.Issue, error) {
	var issue store.Issue
	if err := c.do(http.MethodDelete, "/issues/"+id, nil, &issue); err != nil {
		return nil, err
	}
	return &issue, nil
}

// CloseIssue closes an issue with an optional reason.
func (c *Client) CloseIssue(id, reason string) (*store.Issue, error) {
	body := map[string]string{}
	if reason != "" {
		body["reason"] = reason
	}
	var issue store.Issue
	if err := c.post("/issues/"+id+"/close", body, &issue); err != nil {
		return nil, err
	}
	return &issue, nil
}

// ReopenIssue reopens a closed issue.
func (c *Client) ReopenIssue(id string) (*store.Issue, error) {
	var issue store.Issue
	if err := c.post("/issues/"+id+"/reopen", nil, &issue); err != nil {
		return nil, err
	}
	return &issue, nil
}

// AddComment adds a comment to an issue.
func (c *Client) AddComment(issueID, body, author, commentType string) (*store.Comment, error) {
	payload := map[string]string{"body": body, "author": author}
	if commentType != "" {
		payload["comment_type"] = commentType
	}
	var comment store.Comment
	if err := c.post("/issues/"+issueID+"/comments", payload, &comment); err != nil {
		return nil, err
	}
	return &comment, nil
}

// CreateHandoff records a structured session handoff on an issue.
func (c *Client) CreateHandoff(p store.CreateHandoffParams) (*store.Handoff, error) {
	var handoff store.Handoff
	if err := c.post("/issues/"+p.IssueID+"/handoff", p, &handoff); err != nil {
		return nil, err
	}
	return &handoff, nil
}

// GetLatestHandoff retrieves the most recent handoff for an issue.
func (c *Client) GetLatestHandoff(issueID string) (*store.Handoff, error) {
	var handoff store.Handoff
	if err := c.get("/issues/"+issueID+"/handoff", &handoff); err != nil {
		return nil, err
	}
	return &handoff, nil
}

// ListHandoffs retrieves all handoffs for an issue.
func (c *Client) ListHandoffs(issueID string) ([]store.Handoff, error) {
	var handoffs []store.Handoff
	if err := c.get("/issues/"+issueID+"/handoffs", &handoffs); err != nil {
		return nil, err
	}
	return handoffs, nil
}

// ClaimIssue sets an issue to in_progress with an owner but no git operations.
func (c *Client) ClaimIssue(id, owner string) (*store.Issue, error) {
	body := map[string]string{}
	if owner != "" {
		body["owner"] = owner
	}
	var issue store.Issue
	if err := c.post("/issues/"+id+"/claim", body, &issue); err != nil {
		return nil, err
	}
	return &issue, nil
}

// StartIssue marks an issue as in_progress with the given branch and worktree.
func (c *Client) StartIssue(id, branch, worktree string) (*store.Issue, error) {
	body := map[string]string{"branch": branch}
	if worktree != "" {
		body["worktree"] = worktree
	}
	var issue store.Issue
	if err := c.post("/issues/"+id+"/start", body, &issue); err != nil {
		return nil, err
	}
	return &issue, nil
}

// GetNext retrieves the single highest-priority ready issue.
func (c *Client) GetNext(project string) (*store.Issue, error) {
	params := url.Values{}
	if project != "" {
		params.Set("project", project)
	}
	path := "/issues/next"
	if len(params) > 0 {
		path += "?" + params.Encode()
	}
	var issue store.Issue
	if err := c.get(path, &issue); err != nil {
		return nil, err
	}
	return &issue, nil
}

// ListReady retrieves open issues with no unresolved blockers.
func (c *Client) ListReady(project string) ([]store.Issue, error) {
	params := url.Values{}
	if project != "" {
		params.Set("project", project)
	}
	path := "/issues/ready"
	if len(params) > 0 {
		path += "?" + params.Encode()
	}
	var issues []store.Issue
	if err := c.get(path, &issues); err != nil {
		return nil, err
	}
	return issues, nil
}

// GetCurrentIssue finds an in-progress issue by project and branch.
func (c *Client) GetCurrentIssue(project, branch string) (*store.Issue, error) {
	params := url.Values{}
	params.Set("project", project)
	params.Set("branch", branch)
	var issue store.Issue
	if err := c.get("/issues/current?"+params.Encode(), &issue); err != nil {
		return nil, err
	}
	return &issue, nil
}

// AddDependency adds a dependency between two issues.
func (c *Client) AddDependency(fromID, toID, depType string) (*store.DependencyList, error) {
	body := map[string]string{"to_id": toID, "dep_type": depType}
	var deps store.DependencyList
	if err := c.post("/issues/"+fromID+"/deps", body, &deps); err != nil {
		return nil, err
	}
	return &deps, nil
}

// RemoveDependency removes a dependency between two issues.
func (c *Client) RemoveDependency(fromID, toID string) error {
	return c.delete("/issues/" + fromID + "/deps/" + toID)
}

// ListDependencies retrieves dependencies for an issue.
func (c *Client) ListDependencies(id string) (*store.DependencyList, error) {
	var deps store.DependencyList
	if err := c.get("/issues/"+id+"/deps", &deps); err != nil {
		return nil, err
	}
	return &deps, nil
}

// ListChildren retrieves child issues (subtasks) for a parent issue.
func (c *Client) ListChildren(parentID string) ([]store.Issue, error) {
	var issues []store.Issue
	if err := c.get("/issues/"+parentID+"/children", &issues); err != nil {
		return nil, err
	}
	return issues, nil
}

// AddLabel adds a label to an issue.
func (c *Client) AddLabel(issueID, label string) ([]string, error) {
	body := map[string]string{"label": label}
	var labels []string
	if err := c.post("/issues/"+issueID+"/labels", body, &labels); err != nil {
		return nil, err
	}
	return labels, nil
}

// RemoveLabel removes a label from an issue.
func (c *Client) RemoveLabel(issueID, label string) error {
	return c.delete("/issues/" + issueID + "/labels/" + url.PathEscape(label))
}

// ListLabels retrieves all labels for an issue.
func (c *Client) ListLabels(issueID string) ([]string, error) {
	var labels []string
	if err := c.get("/issues/"+issueID+"/labels", &labels); err != nil {
		return nil, err
	}
	return labels, nil
}

// ListComments retrieves comments for an issue.
func (c *Client) ListComments(issueID string) ([]store.Comment, error) {
	var comments []store.Comment
	if err := c.get("/issues/"+issueID+"/comments", &comments); err != nil {
		return nil, err
	}
	return comments, nil
}

// --- HTTP helpers ---

func (c *Client) do(method, path string, body any, result any) error {
	var reqBody io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("marshaling request: %w", err)
		}
		reqBody = bytes.NewReader(b)
	}

	req, err := http.NewRequest(method, c.baseURL+path, reqBody)
	if err != nil {
		return fmt.Errorf("creating request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close() //nolint:errcheck

	if resp.StatusCode >= 400 {
		b, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("server returned %d: %s", resp.StatusCode, string(b))
	}

	if result != nil {
		if err := json.NewDecoder(resp.Body).Decode(result); err != nil {
			return fmt.Errorf("decoding response: %w", err)
		}
	}
	return nil
}

func (c *Client) get(path string, result any) error {
	return c.do(http.MethodGet, path, nil, result)
}

func (c *Client) post(path string, body any, result any) error {
	return c.do(http.MethodPost, path, body, result)
}

func (c *Client) patch(path string, body any, result any) error {
	return c.do(http.MethodPatch, path, body, result)
}

func (c *Client) delete(path string) error {
	return c.do(http.MethodDelete, path, nil, nil)
}
