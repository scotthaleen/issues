package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/scotthaleen/issues/internal/store"
	"github.com/scotthaleen/issues/internal/versioninfo"
)

// Handlers holds HTTP handler dependencies.
type Handlers struct {
	store *store.Store
}

// NewHandlers creates a new Handlers.
func NewHandlers(s *store.Store) *Handlers {
	return &Handlers{store: s}
}

// Health returns server health status.
func (h *Handlers) Health(w http.ResponseWriter, r *http.Request) {
	count, err := h.store.IssueCount(r.Context(), "")
	if err != nil {
		slog.Error("health check failed", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]any{
			"ok":    false,
			"error": "database check failed",
		})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"issues":  count,
		"version": versioninfo.Short(),
	})
}

// GetCriticalPath handles GET /critical-path?project=x.
func (h *Handlers) GetCriticalPath(w http.ResponseWriter, r *http.Request) {
	project := r.URL.Query().Get("project")

	entries, err := h.store.GetCriticalPath(r.Context(), project)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if entries == nil {
		entries = []store.CriticalPathEntry{}
	}
	writeJSON(w, http.StatusOK, entries)
}

// GetStats handles GET /stats?project=x.
func (h *Handlers) GetStats(w http.ResponseWriter, r *http.Request) {
	project := r.URL.Query().Get("project")

	stats, err := h.store.GetStats(r.Context(), project)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, stats)
}

// SearchIssues handles GET /issues/search?q=term&project=x.
func (h *Handlers) SearchIssues(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query().Get("q")
	project := r.URL.Query().Get("project")

	if query == "" {
		writeError(w, http.StatusBadRequest, errors.New("q query parameter is required"))
		return
	}

	issues, err := h.store.SearchIssues(r.Context(), query, project)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if issues == nil {
		issues = []store.Issue{}
	}
	writeJSON(w, http.StatusOK, issues)
}

// ListIssues handles GET /issues.
func (h *Handlers) ListIssues(w http.ResponseWriter, r *http.Request) {
	project := r.URL.Query().Get("project")
	status := r.URL.Query().Get("status")
	label := r.URL.Query().Get("label")
	owner := r.URL.Query().Get("owner")

	issues, err := h.store.ListIssues(r.Context(), project, status, label, owner)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if issues == nil {
		issues = []store.Issue{}
	}
	writeJSON(w, http.StatusOK, issues)
}

// CreateIssue handles POST /issues.
func (h *Handlers) CreateIssue(w http.ResponseWriter, r *http.Request) {
	var params store.CreateIssueParams
	if err := json.NewDecoder(r.Body).Decode(&params); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("invalid request body: %w", err))
		return
	}

	if params.Project == "" {
		writeError(w, http.StatusBadRequest, errors.New("project is required"))
		return
	}
	if params.Title == "" {
		writeError(w, http.StatusBadRequest, errors.New("title is required"))
		return
	}

	issue, err := h.store.CreateIssue(r.Context(), params)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}

	writeJSON(w, http.StatusCreated, issue)
}

// GetIssue handles GET /issues/{id}.
func (h *Handlers) GetIssue(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	issue, err := h.store.GetIssue(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusNotFound, fmt.Errorf("issue %s not found", id))
		return
	}
	writeJSON(w, http.StatusOK, issue)
}

// UpdateIssue handles PATCH /issues/{id}.
func (h *Handlers) UpdateIssue(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")

	var params store.UpdateIssueParams
	if err := json.NewDecoder(r.Body).Decode(&params); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("invalid request body: %w", err))
		return
	}

	issue, err := h.store.UpdateIssue(r.Context(), id, params)
	if err != nil {
		if errors.Is(err, store.ErrInvalidStatus) {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeError(w, http.StatusNotFound, fmt.Errorf("issue %s not found", id))
		return
	}

	writeJSON(w, http.StatusOK, issue)
}

// DeleteIssue handles DELETE /issues/{id}.
func (h *Handlers) DeleteIssue(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	issue, err := h.store.DeleteIssue(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusNotFound, fmt.Errorf("issue %s not found or already deleted", id))
		return
	}
	writeJSON(w, http.StatusOK, issue)
}

// CloseIssue handles POST /issues/{id}/close.
func (h *Handlers) CloseIssue(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")

	var body struct {
		Reason string `json:"reason"`
	}
	// Body is optional for close.
	_ = json.NewDecoder(r.Body).Decode(&body)

	issue, err := h.store.CloseIssue(r.Context(), id, body.Reason)
	if err != nil {
		writeError(w, http.StatusNotFound, fmt.Errorf("issue %s not found", id))
		return
	}
	writeJSON(w, http.StatusOK, issue)
}

// ReopenIssue handles POST /issues/{id}/reopen.
func (h *Handlers) ReopenIssue(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")

	issue, err := h.store.ReopenIssue(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusNotFound, fmt.Errorf("issue %s not found", id))
		return
	}
	writeJSON(w, http.StatusOK, issue)
}

// StartIssue handles POST /issues/{id}/start.
func (h *Handlers) StartIssue(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")

	var body struct {
		Branch   string `json:"branch"`
		Worktree string `json:"worktree"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("invalid request body: %w", err))
		return
	}
	if body.Branch == "" {
		writeError(w, http.StatusBadRequest, errors.New("branch is required"))
		return
	}

	issue, err := h.store.StartIssue(r.Context(), id, body.Branch, body.Worktree)
	if err != nil {
		writeError(w, http.StatusConflict, err)
		return
	}
	writeJSON(w, http.StatusOK, issue)
}

// ClaimIssue handles POST /issues/{id}/claim.
func (h *Handlers) ClaimIssue(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")

	var body struct {
		Owner string `json:"owner"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)

	issue, err := h.store.ClaimIssue(r.Context(), id, body.Owner)
	if err != nil {
		writeError(w, http.StatusConflict, err)
		return
	}
	writeJSON(w, http.StatusOK, issue)
}

// GetNextIssue handles GET /issues/next?project=x.
// Returns the single highest-priority ready issue.
func (h *Handlers) GetNextIssue(w http.ResponseWriter, r *http.Request) {
	project := r.URL.Query().Get("project")

	issue, err := h.store.GetNextIssue(r.Context(), project)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if issue == nil {
		writeError(w, http.StatusNotFound, fmt.Errorf("no ready issues"))
		return
	}
	writeJSON(w, http.StatusOK, issue)
}

// ListReadyIssues handles GET /issues/ready?project=x.
// Returns open issues with no unresolved blockers, sorted by priority.
func (h *Handlers) ListReadyIssues(w http.ResponseWriter, r *http.Request) {
	project := r.URL.Query().Get("project")

	issues, err := h.store.ListReadyIssues(r.Context(), project)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if issues == nil {
		issues = []store.Issue{}
	}
	writeJSON(w, http.StatusOK, issues)
}

// GetCurrentIssue handles GET /issues/current?project=x&branch=y.
func (h *Handlers) GetCurrentIssue(w http.ResponseWriter, r *http.Request) {
	project := r.URL.Query().Get("project")
	branch := r.URL.Query().Get("branch")

	if project == "" || branch == "" {
		writeError(w, http.StatusBadRequest, errors.New("project and branch query params are required"))
		return
	}

	issue, err := h.store.GetIssueByBranch(r.Context(), project, branch)
	if err != nil {
		writeError(w, http.StatusNotFound, fmt.Errorf("no in-progress issue for branch %s", branch))
		return
	}
	writeJSON(w, http.StatusOK, issue)
}

// AddComment handles POST /issues/{id}/comments.
func (h *Handlers) AddComment(w http.ResponseWriter, r *http.Request) {
	issueID := r.PathValue("id")

	var body struct {
		Body        string `json:"body"`
		Author      string `json:"author"`
		CommentType string `json:"comment_type"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("invalid request body: %w", err))
		return
	}
	if body.Body == "" {
		writeError(w, http.StatusBadRequest, errors.New("body is required"))
		return
	}

	comment, err := h.store.AddComment(r.Context(), issueID, body.Body, body.Author, body.CommentType)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusCreated, comment)
}

// ListComments handles GET /issues/{id}/comments.
func (h *Handlers) ListComments(w http.ResponseWriter, r *http.Request) {
	issueID := r.PathValue("id")

	comments, err := h.store.ListComments(r.Context(), issueID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if comments == nil {
		comments = []store.Comment{}
	}
	writeJSON(w, http.StatusOK, comments)
}

// ListDeps handles GET /issues/{id}/deps.
func (h *Handlers) ListDeps(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	deps, err := h.store.ListDependencies(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, deps)
}

// AddDep handles POST /issues/{id}/deps.
func (h *Handlers) AddDep(w http.ResponseWriter, r *http.Request) {
	fromID := r.PathValue("id")

	var body struct {
		ToID    string `json:"to_id"`
		DepType string `json:"dep_type"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("invalid request body: %w", err))
		return
	}
	if body.ToID == "" {
		writeError(w, http.StatusBadRequest, errors.New("to_id is required"))
		return
	}
	if body.DepType == "" {
		body.DepType = "blocks"
	}

	if err := h.store.AddDependency(r.Context(), fromID, body.ToID, body.DepType); err != nil {
		if errors.Is(err, store.ErrInvalidDependencyType) {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		if errors.Is(err, store.ErrDependencyCycle) {
			writeError(w, http.StatusConflict, err)
			return
		}
		writeError(w, http.StatusInternalServerError, err)
		return
	}

	deps, err := h.store.ListDependencies(r.Context(), fromID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusCreated, deps)
}

// RemoveDep handles DELETE /issues/{id}/deps/{toID}.
func (h *Handlers) RemoveDep(w http.ResponseWriter, r *http.Request) {
	fromID := r.PathValue("id")
	toID := r.PathValue("toID")

	if err := h.store.RemoveDependency(r.Context(), fromID, toID); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "removed"})
}

// --- Children ---

// ListChildren handles GET /issues/{id}/children.
func (h *Handlers) ListChildren(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	children, err := h.store.ListChildren(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if children == nil {
		children = []store.Issue{}
	}
	writeJSON(w, http.StatusOK, children)
}

// --- Labels ---

// ListLabels handles GET /issues/{id}/labels.
func (h *Handlers) ListLabels(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	labels, err := h.store.ListLabels(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if labels == nil {
		labels = []string{}
	}
	writeJSON(w, http.StatusOK, labels)
}

// AddLabel handles POST /issues/{id}/labels.
func (h *Handlers) AddLabel(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")

	var body struct {
		Label string `json:"label"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("invalid request body: %w", err))
		return
	}
	if body.Label == "" {
		writeError(w, http.StatusBadRequest, errors.New("label is required"))
		return
	}

	if err := h.store.AddLabel(r.Context(), id, body.Label); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}

	labels, err := h.store.ListLabels(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusCreated, labels)
}

// RemoveLabel handles DELETE /issues/{id}/labels/{label}.
func (h *Handlers) RemoveLabel(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	label := r.PathValue("label")

	if err := h.store.RemoveLabel(r.Context(), id, label); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "removed"})
}

// --- Handoffs ---

// CreateHandoff handles POST /issues/{id}/handoff.
func (h *Handlers) CreateHandoff(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")

	var body struct {
		Done      *string `json:"done"`
		Remaining *string `json:"remaining"`
		Decisions *string `json:"decisions"`
		Uncertain *string `json:"uncertain"`
		Author    *string `json:"author"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("invalid JSON: %w", err))
		return
	}

	handoff, err := h.store.CreateHandoff(r.Context(), store.CreateHandoffParams{
		IssueID:   id,
		Done:      body.Done,
		Remaining: body.Remaining,
		Decisions: body.Decisions,
		Uncertain: body.Uncertain,
		Author:    body.Author,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusCreated, handoff)
}

// GetLatestHandoff handles GET /issues/{id}/handoff.
func (h *Handlers) GetLatestHandoff(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")

	handoff, err := h.store.GetLatestHandoff(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if handoff == nil {
		writeError(w, http.StatusNotFound, fmt.Errorf("no handoffs for issue %s", id))
		return
	}
	writeJSON(w, http.StatusOK, handoff)
}

// ListHandoffs handles GET /issues/{id}/handoffs.
func (h *Handlers) ListHandoffs(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")

	handoffs, err := h.store.ListHandoffs(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if handoffs == nil {
		handoffs = []store.Handoff{}
	}
	writeJSON(w, http.StatusOK, handoffs)
}

// --- JSON helpers ---

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Error("failed to write response", "error", err)
	}
}

func writeError(w http.ResponseWriter, status int, err error) {
	if status >= 500 {
		// Log the real error server-side but don't leak details to the client.
		slog.Error("internal error", "status", status, "error", err)
		writeJSON(w, status, map[string]string{"error": "internal server error"})
		return
	}
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
