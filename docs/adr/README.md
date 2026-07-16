# Architecture Decision Records

We use ADRs to capture significant design decisions. Each ADR is a short
document explaining the context, decision, and consequences.

## Format

Each ADR follows this template:

- **Status**: proposed | accepted | deprecated | superseded
- **Context**: What is the issue?
- **Decision**: What did we decide?
- **Consequences**: What are the trade-offs?

## Index

- [0001: Client-server architecture over HTTP](0001-client-server-over-http.md)
- [0002: Pure Go SQLite with modernc.org/sqlite](0002-pure-go-sqlite.md)
- [0003: Two separate binaries from one module](0003-two-binaries-one-module.md)
- [0004: Public application lifecycle and typed registry](0004-context-based-generic-di.md)
- [0005: Go tool directives for dev tooling](0005-go-tool-directives.md)
- [0006: Stdlib net/http over Echo](0006-stdlib-net-http.md)
- [0007: CLI binary named issues](0007-cli-binary-naming.md)
- [0008: CalVer versioning](0008-calver-versioning.md)
