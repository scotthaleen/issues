# ADR 0004: Public Application Lifecycle and Typed Registry

**Status**: accepted

## Context

The server has components that depend on each other and must start and stop in
a defined order. The original implementation used private `internal/app` and
`internal/component` packages for lifecycle management and a context-based
generic registry. Those concepts are now maintained publicly in
`github.com/scotthaleen/go-app`.

Options:

- **Private lifecycle implementation**: Small, but duplicates the public
  implementation and its failure handling.
- **Reflection-based DI**: Powerful, but adds graph construction and runtime
  behavior that this application does not need.
- **go-app**: Explicit startup topology, typed app-scoped registry, startup
  rollback, reverse shutdown, signal handling, and error aggregation without
  reflection.

## Decision

Use `github.com/scotthaleen/go-app` for application lifecycle and the typed
app-scoped registry. Components implement `app.Provider`, resolve dependencies
with `app.MustGet[T]` at lifecycle boundaries, and expose initialization and
cleanup hooks through `app.NewComponent`.

Startup topology is explicit in `cmd/server`: toolbelt SQLite starts first, the
local issue store binds the live database second, and the toolbelt HTTP server
starts last. Shutdown reverses that order. Initialization completes when an
`OnStart` callback returns nil; readiness channels are provider-owned and are
only needed for genuinely asynchronous readiness.

Runtime goroutines use `app.RuntimeContext`, not the startup-control context.
Components can request daemon shutdown through `app.RequestShutdownFunc`.
`go-app` owns `SIGINT` and `SIGTERM` handling for the daemon.

## Consequences

- Startup order remains visible at the application assembly boundary.
- Startup failures roll back initialized components and preserve cleanup
  errors.
- HTTP drains before the SQLite connection closes.
- Missing required registry values fail at startup through `app.MustGet`.
- Registry lookup remains limited to lifecycle and assembly boundaries; domain
  methods and HTTP handlers use ordinary typed fields.
- The application depends on a small public lifecycle module instead of
  maintaining private framework code.
