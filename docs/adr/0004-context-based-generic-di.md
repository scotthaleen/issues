# ADR 0004: Context-Based Generic DI

**Status**: accepted

## Context

The server has components that depend on each other (HTTP server depends
on store). We need a way to wire them together and manage lifecycle
(start/stop order).

Options:

- **Manual wiring**: Pass dependencies explicitly in main(). Works for
  2-3 components but gets unwieldy as the system grows.
- **Reflection-based DI** (wire, dig, fx): Powerful but adds magic.
  Compile-time errors become runtime errors. Hard to trace what's
  happening.
- **Context-based generics**: Store typed values in context using
  `context.WithValue` with generic type keys. `Register[T]` / `Get[T]`
  / `MustGet[T]`. Type-safe at compile time, no reflection.

## Decision

Use context-based generic DI, the same pattern proven in an existing Go service
across 12+ components. Each component gets the context at
start time and retrieves its dependencies via `component.MustGet[T]`.

Components implement a `Provider` interface with a `Component()` method
that returns lifecycle hooks (start, stop, started channel). The app
orchestrator starts them sequentially and stops them in reverse order.

## Consequences

- **Type-safe**: `MustGet[*Store](ctx)` fails at startup with a clear
  panic, not a mysterious nil pointer later.
- **No reflection**: All wiring is explicit generic types.
- **Sequential startup**: `Started()` channels ensure each component is
  ready before the next one starts. No race conditions.
- **Reverse shutdown**: HTTP server drains first, then store closes.
- **Scales**: Pattern has worked for 12+ components in prior Go services.
  This tool only needs 2-3, but the pattern is ready if it grows.
- **Context coupling**: Dependencies are implicit in the context rather
  than explicit in function signatures. Acceptable trade-off for the
  lifecycle management benefits.
