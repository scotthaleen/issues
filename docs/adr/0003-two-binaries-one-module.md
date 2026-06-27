# ADR 0003: Two Separate Binaries from One Module

**Status**: accepted

## Context

The system has two distinct roles: a server daemon and a CLI client. How
should we structure the Go code?

Options:

- **Single binary** with subcommands (`issue server start`, `issue list`):
  Simple, but the CLI binary would include SQLite, goose, and all server
  dependencies. Larger than necessary for every dev machine.
- **Two modules** (separate go.mod): Full isolation, but shared types
  (issue structs, API contracts) would need a third shared module or
  duplication.
- **One module, two binaries** (`cmd/server/`, `cmd/cli/`): Shared
  `internal/` packages, separate compilation. CLI only compiles in
  what it needs (cobra, net/http client). Server compiles in SQLite,
  goose, component framework.

## Decision

One Go module (`github.com/scotthaleen/issues`) with two binary entry points:

- `cmd/server/main.go` -> `issue-server` (~12MB, includes SQLite)
- `cmd/cli/main.go` -> `i` (~7MB, thin HTTP client)

Shared code lives in `internal/`. The `client/` package is used only by
the CLI. The `store/`, `server/`, `component/`, `app/` packages are used
only by the server. `config/` is shared.

## Consequences

- **Smaller CLI**: Developers only install a 7MB binary. No SQLite
  compiled in.
- **Shared types**: Issue structs, API contracts defined once in
  `internal/`, used by both binaries.
- **Single `go mod tidy`**: One dependency graph. CLI binary pulls in
  server deps at the module level, but the Go compiler only includes
  what's actually imported.
- **Different deploy targets**: Server goes on the infra box, CLI goes
  on every dev machine. `scp` the right binary to the right place.
