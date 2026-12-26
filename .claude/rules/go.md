---
paths:
  - "**/*.go"
  - ".golangci.yml"
---

# Go conventions

## Error handling (`internal/domain`)

Ported pseudo-stack design; all new error paths must use it:

- Sentinels are **constants**: `type sentinelError string` with `const ErrNotFound/ErrUnauthorized/ErrValidation/ErrConflict/ErrUpstream/ErrInternal`.
- Wrap with `domain.Error(err, msg, attrs...)` / `domain.WrapError(err, attrs...)` — nil-safe, auto-appends `origin` (`file:line`) attr. Structured context (namespace, path, client_id) travels **on the error**, not in intermediate logs.
- Log **once at the boundary** only: server boundary in `internal/syncapi/handler.go`, agent boundary in `cmd/agent` `runCycle`. `domain.LogError` / `domain.LogWarn` flatten `domain.ErrorAttrs` (origins as pseudo-stack) into the record. Never log-then-return mid-chain. (`internal/githook.ContainsSecret` and the other validators return errors or results, never log.)
- Level by fault source: upstream/dependency fault (`errors.Is(err, domain.ErrUpstream)`, `UpstreamError`, `UpstreamUnreachableError`) → Warn; own fault → Error; expected 4xx → not logged.
- HTTP mapping via `domain.StatusCodeFromError` + `domain.UserMessage` — upstream 5xx surfaces as 502, never blanket 500.

## Lint/style constraints baked into `.golangci.yml`

- sloglint: snake_case keys, static messages, `*Context` logger variants required, typed attrs.
- depguard bans `log` and `pkg/errors`; slog only.
- gofumpt needs `module-path: claude-memory-sync` in config (already set) — removing it causes phantom "not properly formatted" findings.
- No doc comments required (revive `exported` intentionally off) — repo convention is no comments at all.
- Mock dependencies with `moq`-generated mocks of consumer-side interfaces (`//go:generate go tool moq`; mocks are generated artifacts, gitignored, never committed). Git-touching code is tested against real git repos in `t.TempDir()` (the server side with real bare repositories under `t.TempDir()`); the syncer is tested against an `httptest` fake of the sync API (`internal/syncer/fakeserver_test.go`), not `file://` git remotes.
- gosec exclusions (`.golangci.yml`): G204 for `internal/gitutil/gitutil.go` and `internal/llm/llm.go`, G301 for `internal/gitserver/repo.go`; test files are exempt from gosec. Keep exec calls confined to those files.
- Secret patterns have a single source: Go, `internal/githook`, with `secrets.go` (notes, reused by `internal/guardrails`) and `strict.go` (session extracts) — the old shell duplicate died with `build/synthesizer/`.
