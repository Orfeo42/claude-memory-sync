---
paths:
  - "cmd/server/**"
  - "internal/gitserver/**"
  - "internal/githook/**"
  - "internal/api/**"
  - "internal/syncapi/**"
  - "deploy/server/**"
  - "build/server.Dockerfile"
---

# Server and sync API

- **`cmd/server`** — hub on the always-on home box. The server no longer speaks the git protocol: agents talk to it over an HTTP JSON API (`internal/syncwire` holds the paths, request/response types, limits and rejection codes). Storage stays git: bare repositories under `<MEMORY_STORAGE_DIR>/repos/`, `canonical.git` (knowledge base) and `clients/<machine name>.git` (one per machine, created by the first push, no hooks). Other services (intake, the UI) read those repositories directly.
- **Configuration** — `MEMORY_STORAGE_DIR` (default `/data`), `MEMORY_PORT` (default `8080`), `MEMORY_MACHINES_FILE` (default `<MEMORY_STORAGE_DIR>/state/machines.json`, read only in `cmd/server`). The shared `MEMORY_TOKEN` is gone.
- **`internal/api`** — huma v2 `GET /v1/healthz` (no auth) and the mount of `/v1/sync/` onto the `internal/syncapi` handler.
- **Authentication** — every sync endpoint needs `Authorization: Bearer <token>`. `internal/syncapi` resolves it with `machines.Store.Authenticate` through its own consumer-side `Authenticator` interface; failure is 401 with a static JSON body, a store failure is 500. The machine's identity (its `Name`, used for the repository directory) comes only from the token: no machine name or id appears in any path, query or body. Tokens are never logged or returned.
- **`POST /v1/sync/push`** — body `syncwire.PushRequest`, limited to `syncwire.MaxRequestSize` (413 over it); unknown JSON fields are rejected (400), wrong method is 405. Validation failures are 422 with `syncwire.Rejection{Code, Paths}`: `req.Validate()` (invalid path, hash mismatch, file too large), `Lists` must parse with `synclist.ParseClient` (`invalid_lists`), `Deletions` with `deletions.Parse` (`invalid_deletions`), `Usage` with `usage.Parse` (`invalid_usage`).
- **Push content rules** — a file's content comes from the request, or the server must already hold it: the machine repository head has the path and its server-written root `manifest.json` records the same SHA-256. Files for which neither holds give 409 `missing_content` with every such path sorted, and nothing is written. Content that is new in the push (and the root files) goes through `githook.ContainsSecret` and `hiddentext.Find`: `secret_detected` / `hidden_text` (422) list the offending paths.
- **Push write** — under an exclusive per-machine lock (`<repos>/clients/<name>.lock`, `gitutil.WithFileLock`) one commit is written on `refs/heads/main` with git plumbing on the bare repository (`hash-object`, `mktree`, `commit-tree`, `update-ref`; no worktree, no hooks), author and committer `memory-agent <<name>@memory-agent.local>`, message `sync: <n> paths changed`. The tree is exactly the request's files plus root `sync.yaml`, `usage.json` (only when sent), `deletions.json` (only when sent) and `manifest.json` (`{version, files: [{path, sha256}]}` sorted by path). A tree equal to the head tree writes no commit. Response `PushResponse{Commit, Changed}`, `Changed` counting non-root paths that differ from the previous head.
- **`GET /v1/sync/manifest`** — `ManifestResponse`: `Version` is the `canonical.git` head (empty repository gives empty version and lists), `Lists` the root `sync.yaml` text, `Files` every regular non-root file of the head tree with SHA-256 and size (cached in memory per commit), `Processed` is true when the machine repository has the intake marker `refs/intake/last-processed`, `Pending` the sorted synced paths (those with a directory part; root files such as `sync.yaml`, `usage.json`, `deletions.json`, `manifest.json` are excluded) that differ between that marker and the machine head.
- **`POST /v1/sync/files`** — `FilesRequest{Version, Paths}` read from `canonical.git` at that commit: invalid request 422, unknown commit 422 `unknown_version`, absent paths 422 `invalid_path` listing them, else 200 with content and SHA-256 of each file.
- **Errors and logging** — all responses are `application/json`; error text never reaches a body (only `Rejection` codes/paths or a static `{"error": ...}`). The handler logs once at the HTTP boundary with `domain.LogError`/`domain.LogWarn` (502 warns, 5xx errors, expected 4xx not logged); attrs may hold the machine name, never file content.
- **`internal/gitserver`** — only repository layout: `EnsureCanonical`, `EnsureClient`, `CanonicalDir`, `ClientDir`, `ClientLockPath`, `RepoExists`.
- **`internal/githook`** — only the secret pattern (`ContainsSecret`, also used by `internal/guardrails` and `internal/intake`); the pre-receive hook and the `-githook-pre-receive` server mode are removed. Git is executed only through `internal/gitutil`.
