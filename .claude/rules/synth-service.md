---
paths:
  - "cmd/synth/**"
  - "internal/synthsched/**"
  - "internal/synthapi/**"
  - "internal/synthsettings/**"
  - "internal/llm/**"
  - "internal/notify/**"
  - "internal/footprint/**"
  - "internal/library/**"
  - "internal/frontmatter/**"
  - "internal/hiddentext/**"
  - "internal/flows/**"
  - "build/synth.Dockerfile"
  - "deploy/chart/**"
---

# Synth service

## Service and flows

- **`cmd/synth`** is the synthesis service, replacing the retired Windmill pipeline (design: `.docs/13-drop-windmill.md`; cutover runbook in the same doc).
- It is one container with an in-process gocron scheduler (`internal/synthsched`): schedules are stored as settings with defaults `*/45 * * * *` intake, `0 1 * * *` dream, `*/10 * * * *` proposal-apply; stale runs are marked interrupted at startup; runs older than 90 days are pruned.
- The flow runner `internal/flows` has three flows: **intake**, **dream** and **proposal-apply**.
- **dream** is described in `dream.md`, `topics.md` and `rules-lift.md`.
- **intake** does a per-client diff since `refs/intake/last-processed`, the config merge, and an LLM novelty judgment per project.
- **proposal-apply** runs expire, `apply-approved`, post-skill evidence cleanup, and a report.
- The proposal flows `daily-synth` and `taskmine` were removed. Their job is the dream's `rules` stage, and proposals now only hold the changes that stage and the skills review stage send to review.
- Flow semantics: one run per flow at a time, the shared `canonical.lock` across flows, skip-failures semantics per flow (one failing project does not stop the rest; the run ends `partial`), and one git commit per logical change.
- The dream flow has a fidelity gate: before a change is written, a judge prompt (`fidelity_model`) can block it.
- The per-project condense stage of daily-synth and its `lossy` step status were replaced by the dream; old run rows may still carry `lossy`.
- Run history lives in pipeline-api (`internal/runs`).

## LLM access

- `internal/llm` is the only package that execs `claude -p` (prompt on stdin).
- It refuses to run with `ANTHROPIC_API_KEY` set.
- It takes the OAuth token from the settings DB first, then the `CLAUDE_CODE_OAUTH_TOKEN` env.

## API and settings

- The huma v2 API under `/api` (`internal/synthapi`) covers proposals (decision, retry, chat, revision), flows (list, run-now, schedules), runs, prompts, settings and params, the token, the library, changes, the graph and the footprint report. It fronts pipeline-api so the admin token stays server-side.
- The SPA from `web/` is served from `SYNTH_WEB_DIR`.
- There is no auth: anyone who reaches the port can approve proposals into `global/**` and replace the token. The compose port is therefore bound to `127.0.0.1` by default (`SYNTH_BIND`); on the cluster synth sits behind a Traefik basic-auth middleware.
- `internal/synthsettings` layers prompt overrides (with history and reset to the embedded defaults in `internal/flows/prompts/*.md`), params (`synth_model`, `fidelity_model`, `dream_archive_max_percent`, `skill_review_days`, `knowledge_pages`, `notify_url`, and the `lines` kind params `sync_include` and `sync_exclude`), schedules and the write-only token over the pipeline-api settings domain.
- `internal/footprint` computes the memory footprint report on demand (`/api/report/footprint`): per-project `MEMORY.md` lines/bytes against the harness limit, and the global CLAUDE.md and rules split into unconditional and path-scoped.
- `sync_include` and `sync_exclude` (kind `lines`, one pattern per line, parsed with `synclist.ParseLines`) are the server sync lists in namespace paths (`global/skills`, `projects/*/memory`).
- `GET /api/sync/machines` (`internal/synthapi/sync.go`) returns the server lists and, per client repo with `refs/heads/main`, what `internal/syncstatus` reads from it: last push, the machine's own `sync.yaml` lists (absent for an old agent): the conflict setting and `roots`, an array sorted by root name (`[]` when the machine has none) of `{name, path, kind, send, receive}` with every include/exclude an array, files sent under `global/`, `projects/` and `roots/`, and how many of those the server lists do not match (`unused`, with a sample of 20 paths).
- The list is the union of machines with a repository and machines in the access registry (`internal/machines`, file `MEMORY_MACHINES_FILE`, default `state/machines.json` next to the repos dir), joined by name in `syncstatus.Source`: `last_push` is `null` for a machine that never pushed, and `access` is `null` or `{id, created_at, rotated_at, revoked_at}` of the active registry entry, else the most recently created one.
- `POST /api/sync/machines/token` (body `{"name"}`, name never in the path) issues or replaces that machine's token and answers `{access, token}`; invalid name is 422. The plaintext token appears only in this response and is never logged or listed.
- `DELETE /api/sync/machines/access/{id}` (opaque registry id) revokes: 204, unknown id 404.

## MEMORY.md index

- The server does not generate a `MEMORY.md` index or a hot cache: every `projects/<key>/memory/MEMORY.md` is kept as the one-line stub `guardrails.IndexStub` (`guardrails.WriteIndexStub`).
- The dream step `index_stub` replaces older files in one commit.

## Notifications

- `internal/notify` POSTs one JSON `run_finished` event to the `notify_url` param (empty = off) when a run ends `failed` or `partial` and after every dream run.
- The event lists the proposals created in the run (kind, name, reason).
- It is recorded as the run's `notify` step and never changes the run's outcome.
- Synth does no message delivery itself, and the URL is never logged.

## Library

- `internal/library` is the current-state view and the edit path of the knowledge base, served under `/api/library` (`internal/synthapi/library.go`).
- The listing covers every `global/` file at git `HEAD` with kind, scope (`always`, `paths`, `on-demand`), size, skill uses over 30 days and a pending-proposal flag.
- `GET /api/library/file` reads one file.
- Chat and revision use the `library-chat` and `library-revise` prompts, for any path `pipeline.ValidateTarget` accepts (global files and memory notes).
- `PUT /api/library/file` checks `base_sha256` against `HEAD` (409 when stale), runs the guardrails, commits only that path under the lock, pushes and records one change of kind `rewritten` (flow `library`).
- `GET /api/changes/{id}` returns the change's unified diff (`workrepo.ShowPaths`).

## Helper packages

- `internal/frontmatter` is the YAML frontmatter parser (`go.yaml.in/yaml/v4`).
- `internal/hiddentext` is the single source of the hidden-character guard (bidi controls, tag characters, zero-width characters, stray control characters), applied in the sync push validation (`internal/syncapi`), `ops-apply` and proposal create/revise.
