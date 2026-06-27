# AGENTS.md

Guide for AI coding agents working in this repository.

## Project

Lightweight, self-hosted issue tracker (`issues`) for AI-agent workflows.
Go client-server architecture: `issues` CLI talks to `issue-server` daemon over HTTP/JSON, backed by SQLite.
Module path: `github.com/scotthaleen/issues`. Go 1.25. Two binaries from one module.

## Commands

Build tool is `go-task` (taskfile.dev). The binary on this system is `go-task`.

```sh
go-task build          # build both binaries to dist/
go-task lint           # golangci-lint v2 (errcheck, govet, staticcheck, gocritic, revive, gofumpt)
go-task fmt            # gofumpt via golangci-lint fmt
go-task test           # go test -race -count=1 ./...
go-task check          # fmt + lint + test (run this before declaring work done)
go-task test:cover     # tests with coverage report
go-task install        # build + copy to ~/.local/bin, restarts systemd service
go-task dev            # run server locally with ISSUES_HOME=./tmp
```

Run a single test:
```sh
go test -race -run TestCreateIssue ./internal/store/
go test -race -run TestHealth ./internal/server/
```

Dev tooling uses `go tool` directives (ADR-0005). Never `go install` linters:
```sh
go tool golangci-lint run ./...   # not: golangci-lint run
go tool gofumpt -w .              # not: gofumpt -w .
```

## Issue Tracking

This project tracks its own issues. The server runs on `localhost:4747`.

### Repo setup (non-interactive, for agents)

```sh
issues init --server http://localhost:4747 --project myapp
issues init --server http://localhost:4747 --project myapp -f   # overwrite existing
```

### Common commands

```sh
issues list                          # open + in_progress issues (default)
issues list -s closed                # closed issues
issues show <id>                     # full detail
issues create "title" -t bug -d "description" --priority 1
issues update <id> --title "new" --priority 0
issues start <id>                    # create worktree + branch, set in_progress
issues start <id> --no-worktree      # just set status + branch
issues current                       # show issue for current worktree
issues done                          # close issue (auto-detect from .issue file)
issues done <id> --rm                # close + remove worktree and branch
issues close <id> -r "reason"
issues reopen <id>
issues delete <id>                   # soft-delete issue(s)
issues list -d                       # list deleted issues
issues comment <id> "comment body"
issues doctor                        # check setup health
```

All commands support `--json` for machine-readable output.

## Code Style

### Formatting

gofumpt enforced (stricter superset of gofmt). Run `go-task fmt` before committing.

### Imports

Two groups separated by a blank line. Stdlib and internal module packages sort together in group one; third-party packages in group two:

```go
import (
    "context"
    "fmt"
    "github.com/scotthaleen/issues/internal/store"
    "log/slog"

    "github.com/pressly/goose/v3"
    _ "modernc.org/sqlite" // SQLite driver
)
```

Blank imports always have an inline comment explaining why.

### Error Handling

- Wrap with `fmt.Errorf` using a lowercase gerund phrase: `fmt.Errorf("opening database: %w", err)`
- Include entity IDs when relevant: `fmt.Errorf("querying issue %s: %w", id, err)`
- Validation errors in handlers use `errors.New("field is required")`
- Always early-return on error. No else blocks after error checks.
- Deferred cleanup ignores errors with nolint: `defer rows.Close() //nolint:errcheck`

### Nolint Directives

Always specify the linter name. Always on the same line. Three patterns:
- `//nolint:errcheck` on deferred Close/Rollback and unactionable cleanup
- `//nolint:noctx` on `http.Get`/`http.Post` in test code only
- Never use bare `//nolint` without a linter name

### Naming

- **Packages**: short, single-word, lowercase: `store`, `server`, `config`, `ui`
- **Constructors**: `New()` returning a pointer. `NewWithDB(db)` for test variants.
- **Config types**: named `Config` within their package (`store.Config`, `server.Config`)
- **Params structs**: `<Verb><Noun>Params` (`CreateIssueParams`, `UpdateIssueParams`)
- **Receivers**: short — `s *Store`, `c *Client`, `h *Handlers`, `a *App`
- **Context**: always `ctx`. **Error**: always `err`.
- **Unused args**: `_` (`func(_ *cobra.Command, _ []string)`)
- **JSON tags**: snake_case with `omitempty` on pointer/optional fields

### Types and Pointers

- Optional/nullable DB fields use `*string`, `*int` (not sql.NullString)
- Single-entity returns are pointers (`*Issue`); lists are slices (`[]Issue`)
- Store layer returns `nil` slices for empty results; HTTP handlers normalize to `[]T{}` before JSON
- File permissions use Go-style octal: `0o755`, `0o644`
- Use `any` not `interface{}`

### Logging

`log/slog` exclusively. Structured key-value: `slog.Info("store started", "db", cfg.DBPath)`.
Never `fmt.Println` or `log.Printf` for runtime logging.

### HTTP Patterns (ADR-0006)

- Stdlib `net/http.ServeMux` with method+pattern routing: `mux.HandleFunc("GET /issues/{id}", h.GetIssue)`
- Path params via `r.PathValue("id")`, query params via `r.URL.Query().Get("key")`
- Handlers are methods on `Handlers` struct holding `*store.Store`
- JSON helpers: `writeJSON(w, status, v)`, `writeError(w, status, err)`
- Middleware composed as `http.Handler` wrappers: requestID -> logging -> auth -> routes

### Component/DI (ADR-0004)

Context-based generic DI: `component.Register[T](ctx, val)` / `component.MustGet[T](ctx)`.
Components implement `Provider` interface with lifecycle `Start(ctx)`/`Stop(ctx)`.
Sequential startup, reverse shutdown.

## Test Conventions

- Black-box testing: `package store_test`, `package server_test`
- No assertion libraries — use `t.Errorf` (non-fatal) and `t.Fatalf` (fatal) directly
- Test names: `Test<Method>` and `Test<Method>_<Scenario>` (`TestCloseIssue_NotFound`)
- Flat test functions, not table-driven (unless there are many similar cases)
- Section dividers: `// --- Create ---`, `// --- Comments ---`

### Test Helpers

Every helper takes `*testing.T` first and calls `t.Helper()`:

```go
func newTestStore(t *testing.T) *store.Store     // in-memory SQLite + migrations
func newTestServer(t *testing.T) *httptest.Server // full HTTP test server
func mustCreate(t *testing.T, s *store.Store, p store.CreateIssueParams) *store.Issue
func mustPost(t *testing.T, url, contentType string, body *bytes.Buffer) *http.Response
func ptr[T any](v T) *T { return &v }            // pointer to literal
func decode[T any](t *testing.T, resp *http.Response) T  // generic JSON decode
```

Use `must*` helpers for setup operations that should never fail. They call `t.Fatalf` on error.
Use `t.Cleanup()` for teardown: `t.Cleanup(func() { _ = db.Close() })`.

## Architecture Decisions

Recorded in `docs/adr/`. Key decisions:
- ADR-0001: Client-server over HTTP, port 4747
- ADR-0002: Pure Go SQLite (`modernc.org/sqlite`), CGO_ENABLED=0
- ADR-0003: Two binaries (`issues`, `issue-server`), one module, shared `internal/`
- ADR-0004: Context-based generic DI with lifecycle management
- ADR-0005: `go tool` directives for dev tooling (no global installs)
- ADR-0006: Stdlib `net/http` with Go 1.22+ routing (no frameworks)
- ADR-0007: CLI binary named `issues` (recommend `alias i=issues`)
- ADR-0008: CalVer `YYYY.MM.DD` via ldflags (no git tags)

## Directory Layout

```
cmd/cli/         CLI binary (issues) — cobra commands
cmd/server/      Server binary (issue-server) — cobra + systemd
internal/app/    Application orchestrator (startup/shutdown)
internal/client/ HTTP client for the API
internal/component/ Generic DI + lifecycle framework
internal/config/ Viper config: per-repo .issues/config.yaml + env vars
internal/logging/ slog + tint setup
internal/server/ HTTP server, handlers, middleware
internal/store/  SQLite store, goose migrations, domain types
internal/ui/     lipgloss styled CLI output
internal/versioninfo/ CalVer build info
docs/adr/        Architecture Decision Records
```

<!-- issues:start -->
## Issue Tracking

This project uses `issues` for issue tracking.
The server runs at `http://localhost:4747`. Project: `issues`.

**Read `.issues/workflow.md` for the full workflow** (worktrees, branching, merge protocol).

### Quick reference

```sh
issues list                          # open issues (default)
issues show <id>                     # full detail
issues next                          # highest-priority ready issue
issues start <id>                    # create worktree + branch, set in_progress
issues done <id> --rm               # close + remove worktree and branch
issues context                       # session orientation (current issue + handoff)
issues create "title" -d "desc"      # create new issue
issues comment <id> "body"           # add a comment
issues doctor                        # check setup health
```

All commands support `--json` for machine-readable output.
<!-- issues:end -->
