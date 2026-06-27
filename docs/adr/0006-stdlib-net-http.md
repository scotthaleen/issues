# ADR 0006: Stdlib net/http over Echo or other frameworks

**Status**: accepted

## Context

The server needs an HTTP router for ~15 JSON API endpoints. Options:

- **Echo**: Popular, middleware ecosystem, context helpers, binding/validation.
- **Chi**: Lightweight, stdlib-compatible, middleware chain.
- **Gin**: Fast, lots of features, custom context type.
- **Stdlib net/http**: Go 1.22+ `ServeMux` supports method+pattern routing
  (`GET /issues/{id}`), path parameters via `r.PathValue()`.

## Decision

Use stdlib `net/http`. Go 1.22+ ServeMux covers our routing needs natively.
Our middleware (request ID, logging, auth) is ~50 lines of straightforward
`http.Handler` wrappers. JSON encode/decode is `encoding/json` one-liners.

## Consequences

- **Zero dependencies** for the HTTP layer. One less thing to update,
  audit, or worry about API changes.
- **No magic**: Middleware is just function composition. Easy to read,
  easy to debug.
- **No binding/validation sugar**: We validate manually in handlers.
  Acceptable for ~15 endpoints. If the API grew significantly, we could
  add a validation library without changing the router.
- **No grouped routes**: Middleware applies globally or per-handler. Fine
  for our flat route structure. If we needed route groups with different
  middleware, Chi would be a reasonable upgrade that stays stdlib-compatible.
- **Standard signatures**: All handlers are `func(w http.ResponseWriter, r *http.Request)`.
  No framework-specific context types. Any Go developer can read the code.
