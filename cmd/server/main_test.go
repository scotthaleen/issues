package main

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/scotthaleen/issues/internal/config"

	"github.com/scotthaleen/go-toolbelt/httpserver"
)

func TestServerApp(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("Listen() error = %v", err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	a, srv, err := newServerApp(&config.ServerConfig{
		DB: filepath.Join(t.TempDir(), "issues.db"),
	}, logger, httpserver.WithListener(listener))
	if err != nil {
		t.Fatalf("newServerApp() error = %v", err)
	}
	if err := a.Start(context.Background()); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	t.Cleanup(func() { _ = a.Close(context.Background()) })

	client := &http.Client{Timeout: time.Second}
	resp, err := client.Get("http://" + srv.Addr().String() + "/health") //nolint:noctx
	if err != nil {
		t.Fatalf("GET /health error = %v", err)
	}
	defer resp.Body.Close() //nolint:errcheck
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /health status = %d, want %d", resp.StatusCode, http.StatusOK)
	}
}
