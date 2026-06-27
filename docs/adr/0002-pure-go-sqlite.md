# ADR 0002: Pure Go SQLite with modernc.org/sqlite

**Status**: accepted

## Context

The server needs a database. Options:

- **PostgreSQL / MySQL**: Overkill for a single-user/small-team issue
  tracker. Adds an external dependency to deploy and maintain.
- **SQLite with CGO** (mattn/go-sqlite3): Proven and fast, but requires
  CGO_ENABLED=1, a C compiler, and platform-specific build toolchains.
  Complicates cross-compilation and static builds.
- **SQLite pure Go** (modernc.org/sqlite): Transpiled from C via ccgo.
  Slightly slower than CGO SQLite but enables CGO_ENABLED=0 static
  binaries with zero external dependencies.
- **Embedded KV** (bbolt, badger): Lower-level, would need to build
  query/indexing ourselves.

## Decision

Use `modernc.org/sqlite` for a pure Go, CGO_ENABLED=0 build. This is
the same driver used in an existing Go service, where it has been reliable.

SQLite pragmas set on connection:
- `journal_mode=WAL` — concurrent reads during writes
- `foreign_keys=ON` — enforce referential integrity
- `busy_timeout=5000` — wait up to 5s instead of immediate SQLITE_BUSY

Migrations managed by goose with embedded SQL files (`//go:embed`).

## Consequences

- **Static binary**: `scp` + `systemctl restart` is the entire deploy.
  No runtime dependencies on the target machine.
- **~10-15% slower** than CGO SQLite on write-heavy workloads. Not
  meaningful for this use case (hundreds of issues, not millions).
- **Larger binary**: ~12MB for the server (includes transpiled SQLite).
  Acceptable.
- **FTS5 included**: modernc.org/sqlite includes FTS5 support, so
  full-text search works without CGO.
- **sqlite-vec not available**: Pure Go build can't load C extensions.
  If we need vector search later, we'd need a CGO build or a pure Go
  alternative. Cross that bridge when we get there.
