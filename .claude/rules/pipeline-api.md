---
paths:
  - "cmd/pipeline/**"
  - "internal/pipeline/**"
  - "internal/settings/**"
  - "internal/runs/**"
  - "internal/changes/**"
  - "build/pipeline.Dockerfile"
---

# pipeline-api

- **`cmd/pipeline`** — `pipeline-api`, the pipeline-state service (design: `.docs/11-pipeline-state-db.md`). huma v2 API on 8090 over its own Postgres 18 (`pipeline-db`), both on internal compose networks; only the API holds DB credentials. Holds three domains, each with its own tables, migrations and routes: proposals (status machine `pending→approved→applying→applied|failed`, `rejected`, `expired`, every change an event row), their files until applied, and rejections), settings (`internal/settings`: key/value with append-only versions; `secret.*` keys keep no history and are returned only to the writer/admin token) and runs (`internal/runs`: runs + steps, interrupted marking, retention prune). `internal/changes` is a fourth domain on the same API (own table and goose version table, routes under `/v1/changes`): the record of automatic knowledge-base changes (one per git commit: kind `merged|moved|lifted|archived|rewritten|topics|facts`, reason, paths, commit, undone or not), the base for the dream flow's report and undo (design: `.docs/15-knowledge-schema.md`). `internal/pipeline` is the domain (types, `CanTransition`, `KindOf`/`GroupOf`/`PathspecOf`, `ValidateTarget` = the canonical proposal whitelist, `Repository` interface + `Service`); `internal/pipeline/postgres` the repository (pgx + sqlx named params, embedded goose migrations run at startup, advisory-lock per target, `FOR UPDATE SKIP LOCKED` lease claim); `internal/pipeline/httpapi` the API (writer vs admin bearer token per operation, single error-log boundary; the admin token also passes the writer routes; `httpapi.Registrar` lets each extra domain register its routes on the shared API); `internal/pipeline/client` the typed client used by `memoryctl` and synth. Clients get `PIPELINE_URL` + `PIPELINE_TOKEN` (synth uses the admin token).
- A proposal file can be a deletion (`pipeline.File.Delete`, column `delete_file`, JSON `delete`): empty content and a real `base_sha256` are required, `proposalapply` removes the file (and its directory when empty) in the same commit as the written files, and a revision can neither add a deletion nor write a path the proposal deletes. Files of one proposal share one group, except that a proposal whose targets are all under `global/skills/` may span several skills; its name is the group of its first file.
- A proposal has an optional `reason` (at most 2000 characters) and each file an optional single-line `note` (at most 300), both fixed at creation and scanned for secrets and hidden characters; `proposalapply` writes the reason as the body of the apply commit.
