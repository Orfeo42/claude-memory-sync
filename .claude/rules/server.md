---
paths:
  - "cmd/server/**"
  - "internal/gitserver/**"
  - "internal/githook/**"
  - "internal/api/**"
  - "deploy/server/**"
  - "build/server.Dockerfile"
---

# Server and git hosting

- **`cmd/server`** — hub on the always-on home box. Hosts bare git repos under `<MEMORY_STORAGE_DIR>/repos/`: `canonical.git` (knowledge base, fetch-only over HTTP — receive-pack 403s at route level) and `clients/<id>.git` (one per machine, auto-created on first push with a pre-receive hook installed). `internal/gitserver` implements git smart-HTTP in Go (pkt-line advertisement + `git upload-pack|receive-pack --stateless-rpc`, gzip bodies, streaming); `internal/githook` is the pre-receive validation (branch must be `main`, no branch deletion, blob modes 100644/100755 only, secret-pattern reject, `usage.json` validation, a root `sync.yaml` that must be at most 64 KiB and parse with `synclist.ParseClient`, and a root `deletions.json` that must be at most `deletions.MaxSize` and parse with `deletions.Parse` (only the root files are checked, same size-then-parse mechanism for all three; a file of the same name in a subdirectory is an ordinary file) — whole push atomic; there is no path whitelist any more, which paths are kept is decided server-side at intake by the sync lists; pushed paths come in three shapes, `global/<P>` and `projects/<key>/...` from the `claude` root and `roots/<name>/<P>` from a `plain` root, and `global/` and `roots/` are both config areas that the server list must name, `roots/...` is not in the default server list), invoked as `server -githook-pre-receive` by the hook script. `internal/api` is only healthz (huma v2) + bearer middleware wrapping both `/v1/` and `/git/`.
