# ADR 0001: Client-Server Architecture over HTTP

**Status**: accepted

## Context

We need an issue tracker that works across multiple repos, worktrees, and
machines. Local database synchronization across worktrees was fragile and
created consistency issues.

Alternatives considered:

- **Local file-based**: Each worktree needs its own copy or
  sync mechanism. Concurrent access from multiple worktrees is error-prone.
- **Git-backed** (issues as files in repo): Merge conflicts on issue state,
  can't work cross-repo.
- **Client-server over HTTP**: Single source of truth, any client on the
  LAN can read/write, no sync needed.

## Decision

Use a client-server architecture with a JSON HTTP API. The server runs as
a daemon (systemd or tmux) on the LAN. Clients are thin CLI binaries that
make HTTP calls. All state lives in a single SQLite database on the server.

The server listens on port 4747 by default. Auth is an optional bearer
token, sufficient for LAN/VPN use.

## Consequences

- **Simple**: No distributed state, no sync, no merge conflicts.
- **Fast**: HTTP round-trip on LAN is <1ms. Acceptable for CLI use.
- **Single point of failure**: If the server is down, no issue tracking.
  Acceptable for small teams and self-hosted workflows. The server is tiny and
  stable (Go static binary, SQLite).
- **Cross-machine**: Any machine on the network can use the tracker.
  Worktrees on different machines all hit the same server.
- **Offline**: No offline support. Could add read caching later if needed,
  but hasn't been a problem in practice.
