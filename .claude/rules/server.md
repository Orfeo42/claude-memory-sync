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

- **`cmd/server`** — hub on the always-on home box. Hosts bare git repos under `<MEMORY_STORAGE_DIR>/repos/`: `canonical.git` (knowledge base, fetch-only over HTTP — receive-pack 403s at route level) and `clients/<id>.git` (one per machine, auto-created on first push with a pre-receive hook installed). `internal/gitserver` implements git smart-HTTP in Go (pkt-line advertisement + `git upload-pack|receive-pack --stateless-rpc`, gzip bodies, streaming); `internal/githook` is the pre-receive validation (branch must be `main`, path whitelist, blob modes 100644/100755 only, secret-pattern reject — whole push atomic), invoked as `server -githook-pre-receive` by the hook script. `internal/api` is now only healthz (huma v2) + bearer middleware wrapping both `/v1/` and `/git/`.
