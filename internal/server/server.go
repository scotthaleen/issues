// Package server provides the HTTP API server for the issue tracker.
package server

import (
	"net/http"

	"github.com/scotthaleen/issues/internal/store"
)

// Config holds server configuration.
type Config struct {
	Token string
}

// NewRouter constructs the production routes and middleware.
func NewRouter(st *store.Store, cfg Config) http.Handler {
	h := NewHandlers(st)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /docs", h.Docs)
	mux.HandleFunc("GET /openapi.json", h.OpenAPI)
	mux.HandleFunc("GET /health", h.Health)
	mux.HandleFunc("GET /stats", h.GetStats)
	mux.HandleFunc("GET /critical-path", h.GetCriticalPath)
	mux.HandleFunc("GET /issues/search", h.SearchIssues)
	mux.HandleFunc("GET /issues", h.ListIssues)
	mux.HandleFunc("POST /issues", h.CreateIssue)
	mux.HandleFunc("GET /issues/next", h.GetNextIssue)
	mux.HandleFunc("GET /issues/ready", h.ListReadyIssues)
	mux.HandleFunc("GET /issues/current", h.GetCurrentIssue)
	mux.HandleFunc("GET /issues/{id}", h.GetIssue)
	mux.HandleFunc("PATCH /issues/{id}", h.UpdateIssue)
	mux.HandleFunc("DELETE /issues/{id}", h.DeleteIssue)
	mux.HandleFunc("POST /issues/{id}/close", h.CloseIssue)
	mux.HandleFunc("POST /issues/{id}/reopen", h.ReopenIssue)
	mux.HandleFunc("GET /issues/{id}/comments", h.ListComments)
	mux.HandleFunc("POST /issues/{id}/comments", h.AddComment)
	mux.HandleFunc("POST /issues/{id}/claim", h.ClaimIssue)
	mux.HandleFunc("POST /issues/{id}/start", h.StartIssue)
	mux.HandleFunc("GET /issues/{id}/handoff", h.GetLatestHandoff)
	mux.HandleFunc("GET /issues/{id}/handoffs", h.ListHandoffs)
	mux.HandleFunc("POST /issues/{id}/handoff", h.CreateHandoff)
	mux.HandleFunc("GET /issues/{id}/children", h.ListChildren)
	mux.HandleFunc("GET /issues/{id}/labels", h.ListLabels)
	mux.HandleFunc("POST /issues/{id}/labels", h.AddLabel)
	mux.HandleFunc("DELETE /issues/{id}/labels/{label}", h.RemoveLabel)
	mux.HandleFunc("GET /issues/{id}/deps", h.ListDeps)
	mux.HandleFunc("POST /issues/{id}/deps", h.AddDep)
	mux.HandleFunc("DELETE /issues/{id}/deps/{toID}", h.RemoveDep)

	// Apply middleware: request ID -> logging -> CORS -> auth -> body limit -> routes.
	var handler http.Handler = mux
	handler = withBodyLimit(handler)
	handler = withAuth(cfg.Token, handler)
	handler = withCORS(handler)
	handler = withLogging(handler)
	handler = withRequestID(handler)
	return handler
}
