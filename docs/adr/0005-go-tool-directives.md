# ADR 0005: Go Tool Directives for Dev Tooling

**Status**: accepted

## Context

The project uses golangci-lint and gofumpt for linting and formatting.
These tools need to be available on every developer machine at a
consistent version.

Options:

- **Global install** (`go install ...@latest`): Version drift between
  machines. Each developer has to remember to install/update.
- **tools.go pattern**: A `//go:build tools` file with blank imports.
  Pins versions in go.sum but requires a separate install step.
- **Go 1.24+ tool directive**: `go get -tool` adds a `tool` directive
  to go.mod. `go tool <name>` runs the tool at the pinned version.
  No separate install step — Go downloads and caches on first use.

## Decision

Use Go 1.25 `tool` directives in go.mod for all dev tools. The Taskfile
invokes them via `go tool golangci-lint` and `go tool gofumpt`.

Current tools:
- `github.com/golangci/golangci-lint/v2/cmd/golangci-lint`
- `mvdan.cc/gofumpt`

## Consequences

- **Pinned versions**: Every machine uses the exact same tool versions,
  tracked in go.mod and go.sum.
- **Zero setup**: `go mod download` gets everything. No separate install
  commands.
- **Larger go.sum**: Tool dependencies are included in the module graph.
  This is cosmetic — it doesn't affect binary size.
- **Go 1.24+ required**: Anyone building the project needs Go 1.24+.
  We target 1.25, so this is already a requirement.
