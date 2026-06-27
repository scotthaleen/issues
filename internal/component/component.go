// Package component provides a lightweight, type-safe dependency injection
// framework using Go generics and context. Components are registered into
// a context and retrieved by type.
package component

import "context"

// key is a typed context key to avoid collisions.
type key[T any] struct{}

// Register stores a value of type T into the context.
func Register[T any](ctx context.Context, val T) context.Context {
	return context.WithValue(ctx, key[T]{}, val)
}

// Get retrieves a value of type T from the context.
// Returns the zero value if not found.
func Get[T any](ctx context.Context) T {
	val, _ := ctx.Value(key[T]{}).(T)
	return val
}

// MustGet retrieves a value of type T from the context.
// Panics if not found.
func MustGet[T any](ctx context.Context) T {
	val, ok := ctx.Value(key[T]{}).(T)
	if !ok {
		panic("component: required dependency not registered")
	}
	return val
}

// Option configures a Component.
type Option func(*Component)

// Component holds lifecycle hooks for a service component.
type Component struct {
	Name    string
	started chan struct{}
	onStart func(context.Context) error
	onStop  func(context.Context) error
}

// New creates a Component with the given options.
func New(opts ...Option) *Component {
	c := &Component{
		started: make(chan struct{}),
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

// WithName sets the component name (used in logging).
func WithName(name string) Option {
	return func(c *Component) {
		c.Name = name
	}
}

// WithStarted sets the channel that signals the component has started.
func WithStarted(ch chan struct{}) Option {
	return func(c *Component) {
		c.started = ch
	}
}

// WithOnStart sets the function called when the component starts.
func WithOnStart(fn func(context.Context) error) Option {
	return func(c *Component) {
		c.onStart = fn
	}
}

// WithOnStop sets the function called when the component stops.
func WithOnStop(fn func(context.Context) error) Option {
	return func(c *Component) {
		c.onStop = fn
	}
}

// Start calls the component's start function and closes the started channel.
func (c *Component) Start(ctx context.Context) error {
	if c.onStart != nil {
		if err := c.onStart(ctx); err != nil {
			return err
		}
	}
	if c.started != nil {
		close(c.started)
	}
	return nil
}

// Stop calls the component's stop function.
func (c *Component) Stop(ctx context.Context) error {
	if c.onStop != nil {
		return c.onStop(ctx)
	}
	return nil
}

// Started returns a channel that is closed when the component has started.
func (c *Component) Started() <-chan struct{} {
	return c.started
}

// Provider is implemented by types that expose a Component for lifecycle management.
type Provider interface {
	Component() *Component
}
