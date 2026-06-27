# Issue Workflow

This file describes the intended workflow for working on issues in this project.
It is tracked in git so all contributors and agents share the same process.

## Starting work

1. Run `issues next` to see the highest-priority ready issue, or pick one from `issues list`.
2. Run `issues start <id>` — this creates a **git worktree** and branch, and sets the issue to in_progress.
3. **cd into the worktree directory** (printed by start). All work happens there, never on the base branch.
4. The worktree root contains a `.issue` file that links it to the issue ID.

## While working

- `issues current` — shows which issue the current worktree is for.
- `issues context` — full session orientation: current issue, latest handoff, and recent comments.
- Commit and test normally inside the worktree.

## Finishing work

1. Ensure all tests pass and code is clean.
2. Commit your changes on the issue branch (inside the worktree).
3. Switch to the base branch (in the main checkout) and merge: `git merge <branch>`.
4. Run `issues done <id> --rm` — this closes the issue, removes the worktree, and deletes the branch.
5. Push the base branch to the remote.

## Lightweight alternative

For small fixes that don't need worktree isolation:

- `issues start <id> --no-worktree` — sets in_progress and records the branch, but no worktree.
- `issues claim <id>` — just sets in_progress, no branch or worktree.

## Handoffs

When stopping work mid-issue, leave a handoff for the next agent/session:

```sh
issues handoff <id> -d "what was done" -r "what remains" --decisions "key choices made"
```

The next agent runs `issues context` to pick up where you left off.

## Writing issues for agent consumption

A fresh agent in a worktree has no conversation history. Everything it knows
comes from the repo files and the issue itself. Invest time in the issue —
it's the briefing document.

### Title

Be specific. "Fix auth" is useless. "Return 401 instead of 500 when API key
is missing" tells the agent exactly what to verify.

### Description (-d flag)

Structure descriptions with these sections as relevant:

- **What**: The observable behavior or desired outcome.
- **Why**: Context the agent can't infer from code alone — user complaints,
  performance numbers, design goals.
- **Where**: File paths, function names, endpoints, or line numbers that are
  the starting point. `internal/server/handlers.go:GetIssue` is better than
  "look at the server code."
- **How (if known)**: Approach hints or constraints. "Use the existing
  middleware pattern in `server.go`" saves the agent from reinventing it.
- **Acceptance criteria**: What "done" looks like. "All existing tests pass,
  new test covers the 401 case, `go-task check` clean."
- **Out of scope**: What NOT to touch. Prevents scope creep.

### Example

```sh
issues create "Return 401 when API key is missing" \
  -t bug --priority 1 \
  -d "The server returns 500 when no X-API-Key header is sent. \
Expected: 401 with JSON error body. \
Look at internal/server/middleware.go:authMiddleware. \
The check exists but falls through to the next handler on empty string. \
Add a test in server_test.go. Must pass go-task check."
```

### Use labels and metadata

Labels, priority, type, and parent make issues discoverable and sortable.
An agent running `issues next` or `issues ready` relies on this metadata
to pick the right work.

```sh
issues create "Add pagination to list endpoint" \
  -t feature --priority 2 \
  -l api,server \
  --parent issues-40
```

### Use dependencies to express order

If issue B can't start until issue A lands, record it:

```sh
issues dep add issues-B issues-A   # B is blocked by A
```

`issues ready` and `issues critical-path` use this graph. An agent won't
pick up blocked work.

### Add context as comments during work

When you discover something non-obvious — a gotcha, a failed approach, a
design tradeoff — record it immediately:

```sh
issues comment <id> "SQLite FTS5 MATCH syntax breaks on bare AND/OR in user input. \
Wrapping search terms in double quotes fixes it. See store.go:sanitizeFTSQuery."
```

These comments survive agent restarts. The next agent sees them in
`issues context` and `issues show <id>`.

### Use handoffs at session boundaries

Handoffs are structured — not free-form comments. They have four fields
that a fresh agent can parse quickly:

```sh
issues handoff <id> \
  --done "Implemented store layer and migration" \
  --remaining "HTTP handler, CLI command, and tests" \
  --decision "Used a dedicated table instead of a comment type column" \
  --uncertain "Should the endpoint return 404 or 204 for empty results?"
```

The next agent runs `issues context` and gets this as a structured briefing.
Use handoffs when:

- You're stopping mid-issue (session limit, context window full, switching tasks).
- The issue spans multiple sessions.
- You made decisions that aren't obvious from the code.

### What goes where

| Information | Where to put it |
|---|---|
| Build commands, code style, conventions | `AGENTS.md` (repo-level) |
| Architectural decisions | ADRs in `docs/adr/` if the repo uses them |
| Workflow process | `.issues/workflow.md` (this file) |
| What to build and why | Issue description |
| Where to look, approach hints | Issue description |
| Discoveries during work | `issues comment` |
| Session boundary state | `issues handoff` |
| Cross-cutting gotchas | `AGENTS.md` discoveries section (if the repo has one) |

### Agent first steps in a new worktree

When starting in a fresh worktree, agents should:

1. `issues context` — current issue, last handoff, recent comments.
2. Read `AGENTS.md` (if it exists) — build commands, style, conventions.
3. Read `.issues/workflow.md` (this file) — process rules.
4. `issues show <id>` — full issue detail if context wasn't enough.
5. Start working. Commit early and often.

## Key rules

- **Never commit directly to the base branch** — always work in a worktree.
- One issue at a time. Finish or hand off before starting another.
- Use `issues comment <id> "note"` to leave notes for future reference.
- Write issues as if the reader has zero conversation history — because they do.
