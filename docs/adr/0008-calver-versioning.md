# ADR 0008: CalVer Versioning

**Status**: accepted

## Context

We need a versioning scheme for the binaries. Options:

- **Semver with git tags** (`v1.2.3`): Conventional, well-understood.
  Requires manual tagging or release automation. Implies compatibility
  guarantees we're not ready to make while the project is beta.
- **CalVer** (`YYYY.MM.DD`): Date-based, derived automatically at build
  time. No manual tagging needed. Communicates "when was this built"
  which is the question we actually care about.

## Decision

Use CalVer (`YYYY.MM.DD`) derived from the build date via Taskfile
ldflags. Git commit hash is embedded alongside for traceability. No
git tags required -- the version is always just today's date.

```
2026.02.25 (commit: 08cb6729, built: 2026-02-25T04:27:21Z, linux/amd64)
```

The `versioninfo` package exposes `Version`, `Commit`, and `Date` vars
set at build time. Both binaries have a `version` subcommand.

## Consequences

- **Zero ceremony**: Every build gets a version automatically. No
  tagging, no release process, no version bumps.
- **Decoupled from git**: Version doesn't depend on tags or release
  branches. Build from any commit and get a dated version.
- **No compatibility signal**: CalVer doesn't say "breaking change"
  vs "patch". Acceptable while the project is beta and changing quickly.
- **Same-day builds**: Multiple builds on the same day get the same
  version string. The commit hash disambiguates. Could add a build
  counter suffix (`2026.02.25.2`) if this matters later.
