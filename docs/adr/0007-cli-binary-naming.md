# ADR 0007: CLI Binary Named `issues` with Alias Recommendation

**Status**: accepted

## Context

The spec originally proposed `i` as the CLI binary name — short, fast to
type. However:

- `i` collides with shell loop variables and common aliases.
- It's impossible to search for in code, docs, or shell history.
- If someone already has `alias i='...'`, it breaks silently.
- The spec itself flagged this concern.

## Decision

Name the binary `issues`. Recommend `alias i=issues` in documentation
for users who want the shortcut.

## Consequences

- **Discoverable**: `issues list`, `issues show` are self-documenting
  in shell history and scripts.
- **No collisions**: `issues` is unlikely to conflict with anything.
- **Power users alias**: One line in `.bashrc`/`.zshrc` gets the short
  form back. The CLI `--help` mentions this.
- **Spec references updated**: All docs and AGENTS.md snippets use
  `issues` as the command name.
