# Issue Tracker Spec

Lightweight, self-hosted issue tracker for AI-agent workflows. Replaces beads
(`bd`). Serves multiple repos, worktrees, and machines over HTTP.

## Name

Working name: **`i`** (binary/alias). Long form: `issue`.

`i` is short, fast to type, and unambiguous in a shell. If collision is a
concern, the binary can be `issue` with `alias i=issue` left to the user.

---

## Architecture

```
Server (Go)                           Clients
┌──────────────────────┐
│  net/http             │◄──── i list          (any machine)
│  modernc.org/sqlite   │◄──── i create "..."  (any worktree)
│  ~/.config/issues/    │◄──── i show abc      (any repo)
│    issues.db          │
│    config.yaml        │
└───────────────────────┘
         :4747

Each repo:
  .issues/
    config.yaml        # server: http://192.168.1.10:4747
                       # project: demo
                       # (optional) token: ...
```

- **Server**: Single Go binary, `modernc.org/sqlite` (pure Go, CGO_ENABLED=0),
  `net/http` for the API. Runs as a systemd service or in tmux.
- **Client**: Separate Go binary (`i`). Reads `.issues/config.yaml` to find
  server. All commands are HTTP calls. Thin and fast — no server deps compiled in.
- **Storage**: One SQLite database on the server. All projects share it.
  Issues are scoped by `project` field (`demo`, `api`, `worker`, etc.).
- **Auth**: Optional bearer token. Good enough for LAN/VPN use.
- **Why Go**: Long-running daemon, tiny footprint (~10MB binary, ~5MB RSS),
  static binary with no runtime deps, same SQLite/migration stack as the
  existing Go service. Deployment is `scp` + `systemctl restart`.

---

## Data Model

### issues

| Column        | Type     | Notes                                    |
|---------------|----------|------------------------------------------|
| id            | TEXT PK  | `{project}-{seq}` e.g. `demo-42`        |
| project       | TEXT     | Project prefix: `demo`, `api`, `worker`  |
| title         | TEXT     | Short summary                            |
| description   | TEXT     | Longer context (nullable)                |
| status        | TEXT     | `open`, `in_progress`, `closed`          |
| priority      | INTEGER  | 0=critical, 1=high, 2=medium, 3=low, 4=backlog |
| issue_type    | TEXT     | `bug`, `feature`, `task`, `epic`, `chore`|
| owner         | TEXT     | Who created / is assigned (nullable)     |
| close_reason  | TEXT     | Why it was closed (nullable)             |
| branch        | TEXT     | Git branch working on this (nullable)    |
| worktree      | TEXT     | Filesystem path of worktree (nullable)   |
| created_at    | TEXT     | ISO 8601                                 |
| updated_at    | TEXT     | ISO 8601                                 |
| closed_at     | TEXT     | ISO 8601 (nullable)                      |
| parent_id     | TEXT     | FK to issues.id for epics/subtasks (nullable) |

Indexes: `status`, `project`, `priority`, `project+status`, `parent_id`,
`branch`, `worktree`.

**Project vs repo**: The `project` field is a short prefix (`demo`, `api`,
`worker`) — not the full repo name. IDs are `demo-42` not `demo-app-42`.
Shorter to type, easier to reference cross-project. The `.issues/config.yaml`
in each repo maps repo -> project name.

**Why `branch` and `worktree` live on the issue**: An issue is worked on in
one place at a time. When you `i start demo-42`, the CLI detects your current
git branch and worktree path and records them on the issue. When you `i done`,
they clear. This means from any worktree you can ask "what issue am I working
on?" and from any issue you can see "where is this being worked on?"

### comments

| Column     | Type     | Notes                           |
|------------|----------|---------------------------------|
| id         | INTEGER PK | Auto-increment                |
| issue_id   | TEXT     | FK to issues.id                 |
| body       | TEXT     | Comment text                    |
| author     | TEXT     | Who wrote it                    |
| created_at | TEXT     | ISO 8601                        |

### dependencies

| Column    | Type | Notes                                     |
|-----------|------|-------------------------------------------|
| from_id   | TEXT | The issue that depends on / is linked to  |
| to_id     | TEXT | The issue being depended on / linked to   |
| dep_type  | TEXT | `blocks`, `discovered-from`, `related`    |

PK: `(from_id, to_id, dep_type)`

### labels (future)

| Column   | Type | Notes              |
|----------|------|--------------------|
| issue_id | TEXT | FK to issues.id    |
| label    | TEXT | Arbitrary string   |

PK: `(issue_id, label)`

### sequences

| Column  | Type    | Notes                              |
|---------|---------|------------------------------------|
| project | TEXT PK | Project prefix                     |
| next_id | INTEGER | Next sequence number for this project |

Used by `CREATE` to generate `{project}-{next_id}`. Atomic increment
inside a transaction. No MAX()+1 query — dedicated counter is safer
under concurrent access.

### migrations

Managed by goose, not a custom table. Goose creates its own
`goose_db_version` table automatically.

---

## Migrations

Goose with embedded SQL files — same pattern as the existing Go service.

```
internal/store/migrations/
  0001_initial.sql       # issues, deps, comments, sequences
  0002_labels.sql
  0003_fts5.sql
```

Migrations are `//go:embed`'d into the binary via `embed.FS` and run
on server startup with `goose.Up()`. No external migration tool needed
at runtime. Same approach as `gateway/internal/store/`.

```go
import (
    "embed"
    "github.com/pressly/goose/v3"
)

//go:embed migrations/*.sql
var migrations embed.FS

func Migrate(db *sql.DB) error {
    goose.SetBaseFS(migrations)
    return goose.Up(db, "migrations")
}
```

### Future: FTS5 + sqlite-vec

```sql
-- 0003_fts5.sql
CREATE VIRTUAL TABLE issues_fts USING fts5(
  title, description, content=issues, content_rowid=rowid
);
-- triggers to keep in sync
```

FTS5 is built into `modernc.org/sqlite`. For sqlite-vec, would need
a CGO build or a pure-Go alternative. Cross that bridge when we get
there — FTS5 covers 90% of search needs.

---

## CLI Commands

All commands respect `.issues/config.yaml` in the current repo (or
`--server` / `ISSUE_SERVER` override).

### Core

```
i list [--status open|in_progress|closed] [--priority 0-4] [--type bug|...]
       [--project demo] [--all] [--json]
    List issues. Defaults: status=open, current project.
    Alias: i ls

i show <id> [--json]
    Show full issue details with comments and dependencies.

i create <title> [--description "..."] [--priority 2] [--type task]
                 [--parent <id>] [--json]
    Create an issue. Returns the new issue ID.
    Alias: i new

i update <id> [--status in_progress] [--priority 1] [--title "..."]
              [--description "..."] [--owner "..."] [--json]
    Update issue fields.

i close <id> [--reason "..."] [--json]
    Close an issue. Sets status=closed, closed_at=now.

i reopen <id> [--json]
    Reopen a closed issue. Clears closed_at and close_reason.
```

### Workflow

```
i ready [--json]
    Show open issues with no unresolved blockers. Sorted by priority.
    This is the "what should I work on" command.

i start <id> [--no-worktree]
    The primary "begin work" command. By default, creates a git worktree:

    1. Creates branch `<id>` (e.g. `demo-42`) from current HEAD
    2. Creates worktree at `../<repo>-<id>/` (sibling of main clone)
       e.g. /home/you/Projects/demo-app-demo-42/
    3. Writes `.issue` file in worktree root (gitignored) containing
       the issue ID — this is how `i current` works without a server call
    4. Sets status=in_progress, records branch + worktree path on issue
    5. Prints the worktree path so you can `cd` into it

    If --no-worktree: just sets status + branch (for when you're already
    in the right worktree or don't want one).

    Rejects if issue is already in_progress with a different worktree.

i done [<id>] [--reason "..."] [--rm]
    Complete work. If <id> omitted, reads from `.issue` file in cwd.

    1. Sets status=closed, closed_at=now, clears branch/worktree
    2. If --rm: removes the git worktree and deletes the branch
       (prompts if there are uncommitted changes)
    3. Without --rm: worktree stays (for PR review, etc.)

i current [--json]
    Show the issue for the current worktree. Reads `.issue` file from
    cwd (or nearest parent). Falls back to querying server by branch
    name if no `.issue` file found.

    This is the agent entry point: "what am I supposed to be doing?"

i worktrees [--json]
    List all active worktrees and their linked issues. Calls
    `git worktree list` and correlates with server issue data.
```

### Worktree Workflow

The enforced workflow for all new work:

```
# 1. Find work
$ i ready
  demo-42  P1  task  Add LRU cache to viewer
  demo-45  P2  task  Viewer event pagination

# 2. Start work (creates worktree)
$ i start demo-42
  Created branch: demo-42
  Created worktree: /home/you/Projects/demo-app-demo-42
  Wrote .issue file
  Status: in_progress

# 3. Work in the worktree
$ cd /home/you/Projects/demo-app-demo-42
$ opencode  # agent session scoped to this directory

# 4. Agent checks what it's working on
$ i current
  demo-42  P1  task  Add LRU cache to viewer
  Branch: demo-42
  Worktree: /home/you/Projects/demo-app-demo-42

# 5. Finish
$ i done --reason "Implemented with 200-frame LRU cap"
  Closed demo-42
  Worktree still at /home/you/Projects/demo-app-demo-42
  Run `i done --rm` to clean up, or merge first.

# 6. After merge, clean up
$ i done demo-42 --rm
  Removed worktree: /home/you/Projects/demo-app-demo-42
  Deleted branch: demo-42
```

**The `.issue` file**:
```
demo-42
```
One line, just the issue ID. Gitignored globally (`.gitignore` includes
`.issue`). The CLI reads this file to know which issue the current
worktree is working on — no server round-trip needed for `i current`.
Written by `i start`, cleared by `i done --rm`.

**Worktree naming convention**:
`../<repo>-<issue-id>/` as a sibling directory to the main clone.
This keeps all worktrees for a repo next to each other in the filesystem:

```
~/Projects/
  demo-app/              # main clone (bare or regular)
  demo-app-demo-42/      # worktree for demo-42
  demo-app-demo-45/      # worktree for demo-45
  api/                   # different repo
  api-api-8/            # worktree for api-8
```

**Why enforce worktrees**:
- No stash juggling, no "wrong branch" mistakes
- Each agent session is isolated to one issue
- `git worktree list` shows all active work at a glance
- `i worktrees` enriches that with issue context
- PRs map 1:1 to worktrees map 1:1 to issues
- Main branch stays clean — only merged code

### Dependencies

```
i dep add <from> <to> [--type blocks|discovered-from|related]
    Add a dependency. Default type: blocks.

i dep rm <from> <to>
    Remove a dependency.

i dep list <id>
    Show dependencies for an issue (both directions).
```

### Comments

```
i comment <id> <body>
    Add a comment to an issue.

i comments <id>
    List comments on an issue.
```

### Search (future, after FTS5)

```
i search <query> [--project ...] [--all]
    Full-text search across title and description.
```

### Cross-Project

```
i list --all
    List issues across all projects.

i list --project api
    List issues for a different project.

i show api-5
    Show any issue by full ID, regardless of current project.
    Project prefix in the ID is enough — no flag needed.

i dep add demo-34 api-5 --type blocks
    Cross-project dependency. "demo-34 is blocked by api-5".
    Works exactly like same-project deps, IDs are globally unique.

i create <title> --discovered-from api-5
    Create issue in current project, linked to an issue in another.
    Shortcut for: create + dep add discovered-from.

i children <id>
    List child issues (where parent_id = <id>). For epics.
```

**Cross-project visibility**: By default, `i list` and `i ready` show
only the current project (from `.issues/config.yaml`). Use `--all` to
see everything. `i show`, `i update`, `i dep` work on any issue by
full ID regardless of current project — the project prefix in the ID
is self-identifying.

**Epics**: An epic is just an issue with `type=epic`. Child issues
reference it via `parent_id`. Epics can span projects — a demo task
can have an api epic as parent. Keep it one level deep for now (no
epic -> story -> task nesting). If we need it later, the `parent_id`
FK already supports arbitrary depth.

### Board

```
i board [--project demo] [--all] [--json]
    Kanban-style view grouped by status. Default: current project.

    Example output:

    IN PROGRESS (2)
      demo-42  P1  task     Add LRU cache to viewer       feat/viewer-lru
      api-5   P1  feature  Structured verify output       feat/verify-structured

    BLOCKED (1)
      demo-34  P2  task     Retry logic for api calls     blocked by api-5

    READY (3)
      demo-38  P1  task     Archive cold storage
      demo-41  P2  task     FTS5 for memory search
      demo-45  P3  task     Viewer event pagination

    RECENT (3, last 7 days)
      demo-40  P2  task     Feed thumbnail sort            closed 2h ago
      demo-39  P2  task     Configurable NATS bind         closed 5h ago
      demo-37  P2  task     Worker persistence             closed 1d ago

i board --all
    Board across all projects. Groups by project within each status.
```

### Admin

```
i server start [--port 4747] [--db ~/.config/issues/issues.db]
    Start the server. Runs migrations on startup.

i server status
    Ping the server, show DB stats.

i stats [--project ...] [--all]
    Show counts by status, priority, type.
```

---

## HTTP API

All responses are JSON. All writes accept JSON body.

### Issues

```
GET    /issues?status=open&project=demo&priority=2
POST   /issues                  { title, description, priority, issue_type, project, parent_id }
GET    /issues/:id
PATCH  /issues/:id              { status, priority, title, description, owner, close_reason,
                                  branch, worktree }
DELETE /issues/:id              (soft-delete or hard-delete, TBD)

GET    /issues/ready?project=demo
GET    /issues/current?branch=feat/foo&worktree=/home/you/Projects/demo-app
GET    /issues/board?project=demo
GET    /issues/stats?project=demo
GET    /issues/:id/children
```

### Comments

```
GET    /issues/:id/comments
POST   /issues/:id/comments     { body, author }
```

### Dependencies

```
GET    /issues/:id/deps
POST   /issues/:id/deps         { to_id, dep_type }
DELETE /issues/:id/deps/:to_id
```

### Search (future)

```
GET    /search?q=sqlite+migration&project=demo
```

### Health

```
GET    /health                   { ok: true, issues: 142, version: "0.1.0" }
```

---

## Client Config

### Per-repo: `.issues/config.yaml`

```yaml
server: http://192.168.1.10:4747
project: demo
base_branch: main              # branch to create worktrees from
# token: optional-bearer-token
```

This file is committed to the repo. Every clone/worktree gets it.
The `project` field is the short prefix used in issue IDs.
Multiple repos can share a project if needed, or each gets its own.
`base_branch` controls what `i start` branches from (default: `main`).

### User-level: `~/.config/issues/config.yaml`

```yaml
# Default server (used when no .issues/config.yaml found)
server: http://192.168.1.10:4747
owner: you@example.com

# Server config (only matters on the machine running the server)
port: 4747
db: ~/.config/issues/issues.db
# token: optional-bearer-token
```

### Environment variables

```
ISSUE_SERVER=http://...    # Override server URL
ISSUE_PROJECT=demo         # Override project
ISSUE_TOKEN=...            # Override auth token
ISSUE_JSON=1               # Always output JSON (for agents)
```

---

## Agent Integration

Agents use `--json` flag or `ISSUE_JSON=1` for machine-readable output.

### AGENTS.md snippet (replaces beads section)

```markdown
## Issue Tracking

All work MUST be tracked. Do not start work without an issue.

    i ready              # Find available work
    i show <id>          # View issue details
    i start <id>         # Claim work
    i done <id>          # Complete work

Before starting any task, check `i ready` for unblocked work.
If you discover new work: `i create "..." --discovered-from <parent-id>`
```

### JSON output examples

```json
// i list --json
[
  {
    "id": "demo-42",
    "project": "demo",
    "title": "Add LRU cache to viewer",
    "status": "open",
    "priority": 2,
    "issue_type": "task",
    "created_at": "2026-02-24T10:00:00Z"
  }
]

// i ready --json
[
  {
    "id": "demo-42",
    "project": "demo",
    "title": "Add LRU cache to viewer",
    "priority": 2,
    "issue_type": "task",
    "blocked_by": [],
    "blocking": ["api-5"]
  }
]

// i current --json
{
  "id": "demo-42",
  "project": "demo",
  "title": "Add LRU cache to viewer",
  "status": "in_progress",
  "branch": "feat/viewer-lru",
  "worktree": "/home/you/Projects/demo-app"
}

// i create "Fix bug" --json
{
  "id": "demo-80",
  "project": "demo",
  "title": "Fix bug",
  "status": "open",
  "priority": 2,
  "issue_type": "task",
  "created_at": "2026-02-24T19:30:00Z"
}

// i show api-5 --json (cross-project)
{
  "id": "api-5",
  "project": "api",
  "title": "Add structured output to verify_step",
  "status": "in_progress",
  "priority": 1,
  "issue_type": "feature",
  "branch": "feat/verify-structured",
  "worktree": "/home/you/Projects/api",
  "children": [],
  "blocked_by": [],
  "blocking": ["demo-34"],
  "comments": [...]
}
```

---

## Mapping from beads (bd) commands

| bd command                              | i equivalent                                |
|-----------------------------------------|---------------------------------------------|
| `bd ready`                              | `i ready`                                   |
| `bd ready --json`                       | `i ready --json`                            |
| `bd show <id>`                          | `i show <id>`                               |
| `bd list`                               | `i list`                                    |
| `bd create "T" -p 1 -t bug --json`     | `i create "T" --priority 1 --type bug --json` |
| `bd create "T" --deps discovered-from:X`| `i create "T" --discovered-from X`          |
| `bd update <id> --status in_progress`   | `i start <id>`                              |
| `bd update <id> --priority 1`           | `i update <id> --priority 1`                |
| `bd close <id> --reason "Done"`         | `i done <id> --reason "Done"`               |
| `bd sync`                               | (not needed — server is source of truth)    |
| `bd onboard`                            | `i stats` + read AGENTS.md                  |
| (no equivalent)                         | `i current` (what issue for this worktree?) |
| (no equivalent)                         | `i list --all` (cross-project view)         |
| (no equivalent)                         | `i dep add demo-34 api-5` (cross-project)  |

### What we drop from beads

- Dolt backend, git hooks, JSONL sync — not needed with HTTP server
- `bd onboard`, `bd quickstart` — AGENTS.md is sufficient
- `bd dolt push/pull` — no distributed DB
- `bd formula`, `bd cook`, `bd mol` — workflow templating we never used
- `bd agent`, `bd slot` — agent state management we never used
- `bd jira`, `bd linear`, `bd gitlab` — forge integrations we don't want
- `bd worktree` — solved by architecture (all worktrees hit same server)
- `bd audit` — could add later if needed

### What we keep from td (ideas worth stealing)

- `td status` / `td resume` — session-oriented "where was I?" command.
  Could add `i status` that shows: current in_progress issues, recent
  closes, blocking chains. Good for session start.
- `td handoff` — structured working state capture. Could be a comment
  type or a dedicated endpoint for session boundaries.
- `td focus` / `td unfocus` — pinning a "current issue" per session.
  Useful but adds state. Evaluate later.
- `td critical-path` — dependency chain analysis. Worth adding once
  we have enough issues with deps to make it useful.
- `td log` — append-only log entries on issues (vs comments). Could
  just be comments with a `type` field.
- `td monitor` — live TUI dashboard. Fun but not essential.

---

## Implementation Plan

### Phase 1: Server + core CLI + worktree workflow

- [ ] Go module with `cmd/server/` and `cmd/cli/`
- [ ] Component DI framework (copy from gateway, simplify)
- [ ] App orchestrator with graceful shutdown (SIGINT/SIGTERM)
- [ ] Config: Viper, `.issues/config.yaml`, env vars
- [ ] Logging: slog + tint auto-detect
- [ ] Store: modernc.org/sqlite, goose embedded migrations
- [ ] Initial schema: issues, dependencies, comments, sequences
- [ ] HTTP server: CRUD + ready + current + board + health
- [ ] Auth middleware (optional bearer token)
- [ ] Request ID middleware + structured request logging
- [ ] CLI commands: list, show, create, update, close, reopen
- [ ] Workflow: ready, start (creates worktree), done, current
- [ ] `i init` — setup `.issues/config.yaml` + `.gitignore`
- [ ] `i worktrees` — list active worktrees with issue context
- [ ] `--json` flag on all commands
- [ ] Cross-project: any ID works anywhere, `--all` flag
- [ ] `i import --from beads` migration command
- [ ] Taskfile.yml: build, lint (golangci-lint), format, test
- [ ] Systemd unit file for server

### Phase 2: Dependencies + comments + epics + board + polish

- [ ] dep add/rm/list (including cross-project)
- [ ] comment add/list
- [ ] `--discovered-from` on create
- [ ] `ready` command respects blockers (including cross-project)
- [ ] `i children <id>` for epic subtask listing
- [ ] `i board` — kanban view per project and `--all`
- [ ] `i doctor` — health check
- [ ] `i cleanup` — remove merged worktrees
- [ ] `i open <id>` — jump to worktree

### Phase 3: Search

- [ ] FTS5 virtual table on title + description
- [ ] `i search` command (cross-project by default)

### Phase 4: Future

- [ ] `i stats` (counts/charts per project)
- [ ] sqlite-vec for fuzzy/semantic search
- [ ] SSE endpoint for live board updates (trak-style)
- [ ] Web UI (minimal — board view in browser)

---

## Go Implementation Notes

### Two Binaries

```
issue-server    # Daemon. Cobra root: `issue-server start`
i               # CLI client. Cobra root: `i list`, `i start`, etc.
```

Separate Go modules or separate `cmd/` entries in one module. The server
compiles in SQLite, goose, net/http, component framework. The CLI is
thin: Cobra + net/http client + git commands. No shared binary — different
deployment targets (server goes on your infra box, CLI goes on every dev
machine).

### Component DI (context-based generics)

Same pattern as an existing Go service. Proven across 12+ components.

```go
// Register a value into context by type
ctx = component.Register[*Store](ctx, store)

// Retrieve (zero-value if missing)
store := component.Get[*Store](ctx)

// Retrieve (fatal if missing)
store := component.MustGet[*Store](ctx)
```

### Component Lifecycle

Each component implements the `Provider` interface. Startup is sequential
via `Started()` channels. Shutdown is reverse order.

```go
type Server struct {
    starting chan struct{}
    srv      *http.Server
}

func (s *Server) Component() *component.Component {
    return component.New(
        component.WithName("http-server"),
        component.WithStarted(s.Starting),
        component.WithOnStart(s.Start),
        component.WithOnStop(s.Stop),
    )
}

func (s *Server) Start(ctx context.Context) error {
    store := component.MustGet[*Store](ctx)
    s.srv = &http.Server{Addr: ":4747", Handler: s.routes(store)}
    go s.srv.ListenAndServe()
    close(s.starting)
    return nil
}

func (s *Server) Stop(ctx context.Context) error {
    return s.srv.Shutdown(ctx)
}
```

### App Orchestrator (functional options)

```go
a := app.New(ctx, []app.Option{
    app.WithDependency[*config.Config](cfg),
    app.WithRegisteredComponent[*store.Store](db),
    app.WithRegisteredComponent[*server.Server](srv),
})
a.Run(verbosity)
```

For this tool, probably only 2-3 components: Store, Server, maybe a
background pruner. But the pattern scales if we add more later.

### Graceful Shutdown

Signal handling (SIGINT/SIGTERM) triggers context cancellation. Each
component gets a shutdown timeout (60s default). Shutdown is reverse
startup order: HTTP server drains connections first, then store closes.

```go
ctx, cancel := signal.NotifyContext(ctx, syscall.SIGINT, syscall.SIGTERM)
defer cancel()
```

This is stdlib. The app orchestrator listens on `ctx.Done()` and
calls each component's `Stop()` in reverse order.

### SQLite: modernc.org/sqlite (pure Go)

```go
import (
    "database/sql"
    _ "modernc.org/sqlite"
)

db, _ := sql.Open("sqlite", dbPath)
db.Exec("PRAGMA journal_mode=WAL")
db.Exec("PRAGMA foreign_keys=ON")
db.Exec("PRAGMA busy_timeout=5000")
```

Same driver used by an existing Go service. Pure Go, CGO_ENABLED=0, static binary.
WAL mode is essential for concurrent reads during writes.

### HTTP server: net/http stdlib

```go
mux := http.NewServeMux()
mux.HandleFunc("GET /issues", h.ListIssues)
mux.HandleFunc("POST /issues", h.CreateIssue)
mux.HandleFunc("GET /issues/{id}", h.ShowIssue)
mux.HandleFunc("PATCH /issues/{id}", h.UpdateIssue)
mux.HandleFunc("GET /health", h.Health)
```

Go 1.22+ `ServeMux` supports method+pattern routing natively. No
framework needed for ~15 endpoints.

**Middleware** (auth, logging, request ID):

```go
func withAuth(token string, next http.Handler) http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        if token != "" && r.Header.Get("Authorization") != "Bearer "+token {
            http.Error(w, "unauthorized", http.StatusUnauthorized)
            return
        }
        next.ServeHTTP(w, r)
    })
}
```

### Logging: slog + tint

```go
// JSON by default (machine consumption)
// Colored text when stderr is a TTY (human consumption)
if term.IsTerminal(int(os.Stderr.Fd())) {
    slog.SetDefault(slog.New(tint.NewHandler(os.Stderr, nil)))
} else {
    slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stderr, nil)))
}
```

Same pattern as the gateway. Verbosity: 0=WARN, 1=INFO, 2=DEBUG.

### CLI (client binary): Cobra

```go
// i (client binary)
var rootCmd = &cobra.Command{Use: "i"}
rootCmd.AddCommand(listCmd, showCmd, createCmd, startCmd, doneCmd, ...)
```

Each command: parse flags, read `.issues/config.yaml`, make HTTP call,
format output. The client binary knows nothing about SQLite or the
server internals.

### Server binary: Cobra + components

```go
// issue-server
var rootCmd = &cobra.Command{Use: "issue-server"}
rootCmd.AddCommand(startCmd)  // start the daemon
rootCmd.AddCommand(migrateCmd) // run migrations manually (optional)
```

### Config loading: Viper

```go
viper.SetConfigName("config")
viper.SetConfigType("yaml")
viper.AddConfigPath("$HOME/.config/issues")
viper.SetEnvPrefix("ISSUE")
viper.AutomaticEnv()
```

Same stack as the gateway. Reads `.issues/config.yaml` from repo root
for project/server info, `~/.config/issues/config.yaml` for user-level
defaults, env vars for overrides.

### Error handling

- Return errors, don't panic
- Wrap with context: `fmt.Errorf("creating issue: %w", err)`
- HTTP handlers: structured JSON error responses
- CLI: print error to stderr, exit 1
- Validate with `go-playground/validator/v10` for request structs

### Build

```bash
# Server
CGO_ENABLED=0 go build -ldflags="-s -w" -o issue-server ./cmd/server
# CLI
CGO_ENABLED=0 go build -ldflags="-s -w" -o i ./cmd/cli
```

### Project structure

```
issue/                              # Standalone Go module
├── go.mod
├── Taskfile.yml                    # build, lint, format, test
├── .golangci.yml
├── cmd/
│   ├── server/
│   │   └── main.go                 # Cobra: issue-server start
│   └── cli/
│       └── main.go                 # Cobra: i list, i start, etc.
├── internal/
│   ├── app/                        # App orchestrator (functional options)
│   ├── component/                  # Component DI (Register/Get/MustGet)
│   ├── config/                     # Viper config loading
│   ├── logging/                    # slog + tint setup
│   ├── server/                     # HTTP handlers, middleware, routes
│   ├── store/                      # SQLite queries + goose migrations
│   │   └── migrations/             # Embedded SQL files
│   └── client/                     # HTTP client (used by CLI commands)
└── dist/                           # Build output (gitignored)
```

### Lessons from the Gateway

Things that worked well and should be carried over:

1. **Component DI with generics** — clean, typesafe, no reflection.
2. **Sequential startup with `Started()` channels** — no race conditions.
3. **Embedded migrations** — binary is self-contained, no external files.
4. **Structured logging with auto-detect** — JSON for machines, color for humans.
5. **Viper config with env override** — flexible without being complex.
6. **`internal/` for everything** — no `pkg/` unless truly shared.
7. **Validation at the boundary** — validate HTTP request structs, not deep in the store.
8. **Context propagation everywhere** — cancel flows through cleanly.

Things to do differently:

1. **Two binaries from the start** — the gateway's embedded-binary-in-Bun
   approach works but is complex. Separate server and CLI is simpler.
2. **No Cobra for the server** — the server only has `start` and maybe
   `migrate`. Could be plain flags. But Cobra is fine for consistency.
3. **Health endpoint from day one** — the gateway added it late. Include
   `/health` and `/ready` from the start.
4. **Request IDs in logs** — middleware that generates a request ID and
   includes it in all log lines for that request. Makes debugging easier.

---

## Nice-to-Haves (First Project Using This)

Since this is the first project to use the tool, add quality-of-life
features that make adoption smooth:

### `i init`

```
i init --project demo --server http://192.168.1.10:4747
```

Run in a repo root. Creates `.issues/config.yaml`, adds `.issue` to
`.gitignore` (for worktree marker files). Verifies server is reachable.

### `i import`

```
i import --from beads --file .beads/issues.jsonl --project demo
```

One-shot migration from beads. Maps `demo-app-42` -> `demo-42`.
Preserves status, priority, type, description, timestamps, close_reason.

### `i doctor`

```
i doctor
  Server: http://192.168.1.10:4747 ✓ (v0.1.0, 142 issues)
  Project: demo
  Config: .issues/config.yaml ✓
  .gitignore: .issue ✓
  Worktrees: 2 active
    demo-app-demo-42/  demo-42 (in_progress)
    demo-app-demo-45/  demo-45 (in_progress)
  Stale worktrees: 0
```

Health check for the whole setup. Good for debugging agent issues.

### `i open <id>`

Open the worktree directory for an issue if it exists. Convenience
for jumping between issues:

```
$ i open demo-42
cd /home/you/Projects/demo-app-demo-42
```

Could output the path for `cd $(i open demo-42)` or use `direnv`-style
shell integration.

### `i cleanup`

Remove worktrees for closed issues. Safety check: only removes if
the branch has been merged or the worktree has no uncommitted changes.

```
i cleanup [--dry-run]
  Would remove: demo-app-demo-40/ (demo-40 closed 3d ago, branch merged)
  Would remove: demo-app-demo-39/ (demo-39 closed 5d ago, branch merged)
```

### Agent AGENTS.md Snippet (expanded)

```markdown
## Issue Tracking

All work MUST be tracked. Do not start work without an issue.

    i current            # What issue is this worktree for?
    i ready              # Find available work
    i show <id>          # View issue details
    i start <id>         # Create worktree and claim work
    i done               # Complete current issue

Workflow:
1. Check `i current` — if you're in a worktree, you already have an issue
2. Read the issue description: `i show <id>`
3. Do the work
4. When done: `i done --reason "what you did"`
5. If you discover new work: `i create "..." --discovered-from <current-id>`

IMPORTANT: Always work in a worktree. Never commit directly to main.
```

---

## Open Questions

1. **Two binaries, one module**: Single Go module with `cmd/server/` and
   `cmd/cli/`? Or separate modules? Single module is simpler. `internal/`
   is shared, `client/` package used by CLI, `server/` + `store/` + 
   `component/` used by server.

2. **ID format**: `{project}-{seq}` e.g. `demo-42`. Decided: short prefix,
   per-project auto-increment. Need a `sequences` table or `MAX()+1`.

3. **Soft delete**: Add `deleted_at` column, filter by default. Beads
   never deleted and that was fine.

4. **Server deployment**: systemd unit on the infra box (192.168.86.24).
   The same machine running NATS. Minimal resource usage.

5. **Migration from beads**: `i import` command reads JSONL, remaps IDs.

6. **Worktree conflict**: Reject second `i start` on same issue.
   One worktree per issue, enforced server-side.

7. **Project registry**: Accept any project string from clients. No
   upfront registration needed.

8. **Bare clone vs regular**: For worktree-first workflow, a bare clone
   (`git clone --bare`) is cleaner — no "main" checkout taking up space.
   But existing repos are regular clones. Support both: detect bare vs
   regular and adjust worktree path accordingly.

9. **Worktree base branch**: `i start` creates branch from current HEAD.
   Should it always branch from `main`/`master`? Probably yes — avoids
   accidentally branching from another feature branch. Make it configurable
   in `.issues/config.yaml`: `base_branch: main`.
