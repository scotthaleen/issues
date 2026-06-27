package component_test

import (
	"context"
	"errors"
	"github.com/scotthaleen/issues/internal/component"
	"testing"
)

// --- Register / Get / MustGet ---

func TestRegisterAndGet(t *testing.T) {
	ctx := context.Background()
	ctx = component.Register[string](ctx, "hello")

	got := component.Get[string](ctx)
	if got != "hello" {
		t.Errorf("expected hello, got %s", got)
	}
}

func TestGet_NotRegistered(t *testing.T) {
	ctx := context.Background()

	got := component.Get[string](ctx)
	if got != "" {
		t.Errorf("expected zero value, got %s", got)
	}
}

func TestGet_IntZeroValue(t *testing.T) {
	ctx := context.Background()

	got := component.Get[int](ctx)
	if got != 0 {
		t.Errorf("expected 0, got %d", got)
	}
}

func TestMustGet(t *testing.T) {
	ctx := context.Background()
	ctx = component.Register[string](ctx, "world")

	got := component.MustGet[string](ctx)
	if got != "world" {
		t.Errorf("expected world, got %s", got)
	}
}

func TestMustGet_Panics(t *testing.T) {
	ctx := context.Background()

	defer func() {
		r := recover()
		if r == nil {
			t.Fatal("expected panic")
		}
		msg, ok := r.(string)
		if !ok || msg != "component: required dependency not registered" {
			t.Errorf("unexpected panic message: %v", r)
		}
	}()

	component.MustGet[string](ctx)
}

// --- Type isolation ---

func TestRegister_DifferentTypes(t *testing.T) {
	ctx := context.Background()
	ctx = component.Register[string](ctx, "text")
	ctx = component.Register[int](ctx, 42)

	if s := component.Get[string](ctx); s != "text" {
		t.Errorf("expected text, got %s", s)
	}
	if n := component.Get[int](ctx); n != 42 {
		t.Errorf("expected 42, got %d", n)
	}
}

type (
	serviceA struct{ name string }
	serviceB struct{ name string }
)

func TestRegister_PointerTypes(t *testing.T) {
	ctx := context.Background()
	ctx = component.Register[*serviceA](ctx, &serviceA{name: "a"})
	ctx = component.Register[*serviceB](ctx, &serviceB{name: "b"})

	a := component.MustGet[*serviceA](ctx)
	b := component.MustGet[*serviceB](ctx)

	if a.name != "a" {
		t.Errorf("expected a, got %s", a.name)
	}
	if b.name != "b" {
		t.Errorf("expected b, got %s", b.name)
	}
}

// --- Component lifecycle ---

func TestComponent_StartStop(t *testing.T) {
	started := false
	stopped := false

	c := component.New(
		component.WithName("test"),
		component.WithOnStart(func(_ context.Context) error {
			started = true
			return nil
		}),
		component.WithOnStop(func(_ context.Context) error {
			stopped = true
			return nil
		}),
	)

	if c.Name != "test" {
		t.Errorf("expected name test, got %s", c.Name)
	}

	ctx := context.Background()

	if err := c.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if !started {
		t.Error("expected started to be true")
	}

	// Started channel should be closed.
	select {
	case <-c.Started():
		// ok
	default:
		t.Error("started channel should be closed")
	}

	if err := c.Stop(ctx); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if !stopped {
		t.Error("expected stopped to be true")
	}
}

func TestComponent_StartError(t *testing.T) {
	errBoom := errors.New("boom")
	c := component.New(
		component.WithOnStart(func(_ context.Context) error {
			return errBoom
		}),
	)

	err := c.Start(context.Background())
	if !errors.Is(err, errBoom) {
		t.Errorf("expected boom error, got %v", err)
	}

	// Started channel should NOT be closed on error.
	select {
	case <-c.Started():
		t.Error("started channel should not be closed on error")
	default:
		// ok
	}
}

func TestComponent_NilHooks(t *testing.T) {
	c := component.New(component.WithName("empty"))
	ctx := context.Background()

	if err := c.Start(ctx); err != nil {
		t.Fatalf("Start with nil hook: %v", err)
	}
	if err := c.Stop(ctx); err != nil {
		t.Fatalf("Stop with nil hook: %v", err)
	}
}

func TestComponent_CustomStartedChannel(t *testing.T) {
	ch := make(chan struct{})
	c := component.New(
		component.WithStarted(ch),
	)

	if err := c.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}

	select {
	case <-ch:
		// ok — our custom channel was closed
	default:
		t.Error("custom started channel should be closed")
	}
}
