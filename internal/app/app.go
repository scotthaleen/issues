// Package app provides the application orchestrator. It manages component
// lifecycle: sequential startup, reverse shutdown, and signal handling.
package app

import (
	"context"
	"fmt"
	"github.com/scotthaleen/issues/internal/component"
	"log/slog"
	"time"
)

// Option configures the App.
type Option func(*App)

// App orchestrates component lifecycle.
type App struct {
	ctx        context.Context
	components []component.Provider
	deps       []func(context.Context) context.Context
}

// New creates a new App.
func New(ctx context.Context, opts ...Option) *App {
	a := &App{ctx: ctx}
	for _, opt := range opts {
		opt(a)
	}
	return a
}

// WithDependency registers a value into the context before components start.
func WithDependency[T any](val T) Option {
	return func(a *App) {
		a.deps = append(a.deps, func(ctx context.Context) context.Context {
			return component.Register[T](ctx, val)
		})
	}
}

// WithComponent adds a component to the lifecycle.
func WithComponent(p component.Provider) Option {
	return func(a *App) {
		a.components = append(a.components, p)
	}
}

// WithRegisteredComponent adds a component and registers it in the context by type.
func WithRegisteredComponent[T component.Provider](p T) Option {
	return func(a *App) {
		a.components = append(a.components, p)
		a.deps = append(a.deps, func(ctx context.Context) context.Context {
			return component.Register[T](ctx, p)
		})
	}
}

// Run starts all components sequentially, waits for context cancellation,
// then shuts down in reverse order.
func (a *App) Run() error {
	ctx := a.ctx
	for _, dep := range a.deps {
		ctx = dep(ctx)
	}

	// Start components in order.
	started := make([]component.Provider, 0, len(a.components))
	for _, p := range a.components {
		c := p.Component()
		slog.Info("starting component", "name", c.Name)
		if err := c.Start(ctx); err != nil {
			// Shutdown already-started components on failure.
			a.shutdown(ctx, started)
			return fmt.Errorf("starting %s: %w", c.Name, err)
		}
		started = append(started, p)
	}

	slog.Info("all components started")

	// Block until context is cancelled (signal).
	<-ctx.Done()
	slog.Info("shutdown signal received")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	a.shutdown(shutdownCtx, started)
	return nil
}

// shutdown stops components in reverse order.
func (a *App) shutdown(ctx context.Context, started []component.Provider) {
	for i := len(started) - 1; i >= 0; i-- {
		c := started[i].Component()
		slog.Info("stopping component", "name", c.Name)
		if err := c.Stop(ctx); err != nil {
			slog.Error("error stopping component", "name", c.Name, "error", err)
		}
	}
}
