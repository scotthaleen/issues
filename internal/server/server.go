// Package server provides the HTTP API server for the issue tracker.
package server

import (
	"context"
	"fmt"
	"github.com/scotthaleen/issues/internal/component"
	"github.com/scotthaleen/issues/internal/store"
	"log/slog"
	"net"
	"net/http"
	"time"
)

// Config holds server configuration.
type Config struct {
	Port  int
	Token string
}

// Server is the HTTP API server component.
type Server struct {
	cfg     Config
	srv     *http.Server
	started chan struct{}
}

// New creates a new Server.
func New(cfg Config) *Server {
	return &Server{
		cfg:     cfg,
		started: make(chan struct{}),
	}
}

// Component returns the lifecycle component for the server.
func (s *Server) Component() *component.Component {
	return component.New(
		component.WithName("http-server"),
		component.WithStarted(s.started),
		component.WithOnStart(s.start),
		component.WithOnStop(s.stop),
	)
}

func (s *Server) start(ctx context.Context) error {
	st := component.MustGet[*store.Store](ctx)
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
	handler = withAuth(s.cfg.Token, handler)
	handler = withCORS(handler)
	handler = withLogging(handler)
	handler = withRequestID(handler)

	addr := fmt.Sprintf(":%d", s.cfg.Port)
	s.srv = &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("listening on %s: %w", addr, err)
	}

	slog.Info("http server started", "addr", addr)
	go func() {
		if err := s.srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			slog.Error("http server error", "error", err)
		}
	}()

	return nil
}

func (s *Server) stop(ctx context.Context) error {
	slog.Info("http server stopping")
	return s.srv.Shutdown(ctx)
}
