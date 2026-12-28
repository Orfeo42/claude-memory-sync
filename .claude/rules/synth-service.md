---
paths:
  - "cmd/synth/**"
  - "internal/synthsched/**"
  - "internal/synthapi/**"
  - "internal/synthsettings/**"
  - "internal/repeats/**"
  - "internal/overview/**"
  - "internal/llm/**"
  - "internal/notify/**"
  - "internal/footprint/**"
  - "internal/library/**"
  - "internal/frontmatter/**"
  - "internal/hiddentext/**"
  - "internal/flows/**"
  - "internal/lessons/**"
  - "build/synth.Dockerfile"
  - "internal/startup/**"
  - "deploy/chart/**"
---

# Synth service

## Service and flows

- **`cmd/synth`** is the synthesis service, replacing the retired Windmill pipeline (design: `.docs/13-drop-windmill.md`; cutover runbook in the same doc).
- At start-up, before the scheduler starts, it builds the `machinestore.Converter` from `supported.Registry()` and runs the one-time moves of `internal/storemigrate` (`cmd/synth/storemigrate.go`): the store to the tool-neutral layout (`storemigrate.Apply`, see `.claude/rules/store.md`), pending/approved/failed proposals to store paths, and removal of prompt overrides byte-identical to an old default. The converter is passed to the flows, the graph and the usage source. Before the pipeline-state move it waits up to 2 minutes for pipeline-api through `internal/startup.WaitFor` (the only place for such a wait), logging each failed try as a warning, and exits with the last error after that; the limit must stay below the chart's startup probe (30 x 5 s).
- It is one container with an in-process gocron scheduler (`internal/synthsched`): schedules are stored as settings with defaults `*/45 * * * *` intake, `0 0 * * *` lessons, `0 1 * * *` dream, `*/10 * * * *` proposal-apply; stale runs are marked interrupted at startup; runs older than 90 days are pruned.
- The flow runner `internal/flows` has four flows: **intake**, **lessons**, **dream** and **proposal-apply**.
- **lessons** reads the parts of the stored session extracts not read yet (`internal/lessons`; the step `pick_sessions` groups all of them into batches per project; a session whose log cannot be read is counted as `sessions_unreadable`, stays unread and does not stop the others). A run handles at most `lessons_max_calls` batches, 0 asks nothing, and counts the batches it left as `batches_waiting`. One step `lessons:<project>` per batch asks `lessons_model` (prompt `lessons-extract`, default model `opus`) for lessons, drops those whose quoted evidence is not in the sessions, asks `synth_model` (prompt `lessons-check`) which are already written down in the notes of that project, the rules, the skills or the instructions (notes of other projects are not read), and writes each remaining one as a new note of the project (an existing note is never overwritten), one commit and one change of kind `learned` each. Both prompts answer in JSON that the Claude CLI checks against a JSON schema (`llm.Request.Schema`; the check schema is built per call from the labels of the lessons and their passages); an answer that is not the expected JSON, or a check that names a label outside its schema, fails the batch. Each distinct passage has one label in a check, any shown passage or other lesson may cover a lesson, a passage cover wins over a lesson cover, and a lesson named as its own cover counts as not known. At the end of a batch all lessons are saved, then the progress in `MEMORY_LESSONS_FILE` (default `state/lessons.json` next to the repos dir) moves past it, then the work clone is pushed: a failed push fails the step, but the committed notes stay in the work clone and go out with the next push of any flow, so the sessions are not read again. When saving a lesson fails the progress stays. A failed batch fails its step and the later batches of the same project are skipped in that run without counting against the limit. The quoted evidence is stored as the reason of the change, so it stays in Activity when the session itself expires.
- **dream** is described in `dream.md`, `topics.md` and `rules-lift.md`.
- The flow chart shown by `GET /api/flows/{name}/chart` lives in `internal/flows/chart.go`: a step or prompt added to or moved in a flow changes the chart in the same commit, and prompts take their flow from it.
- **intake** does a per-client diff since `refs/intake/last-processed`, the config merge, and an LLM novelty judgment per project, where the judge also names each dropped candidate that an existing note covers (`===COVERED:`). After all projects are judged and before the push, the `links` step (`storelinks.Follow`, committed as `intake: links`, work tree discarded on error) points links that use the name of a candidate saved under another name, merged or covered at the note that holds its content now, and then, on every run, links to archived notes at what took over (`archive.Replacements`); a candidate that ends up in more than one note gets no replacement, so its links stay visibly broken. It repairs notes deterministically (hidden characters, secrets, missing name/description/type, with `unknown` as the fallback type), holds file ops that still cannot be imported in `refs/intake/held` of the machine repository (`intake.ReadHeld`/`WriteHeld`, written before the marker advances, retried every run, reported as pending by the sync API so the agent never deletes them; the run ends `partial` with a `held` step; in a project with at least one held op, a candidate is named by a held op when its normalized file name (`guardrails.NormalizeFilenameCase`) is the held op's name or its raw file name is exactly in the op's sources, and is then always held; otherwise it is released only if for some applied name its raw file name is exactly in `ops.ApplyResult.AppliedSources[name]` (the sources of the last applied write of that name), or that list is empty and its normalized file name is that name; every other candidate of that project is held, across all clients of the run; the reason is, by precedence, the held op's own reason for a file with its name, `held op <name>: <reason>` for a file in its sources, and `unmatched held op <name>: <reason>` of the first held op for the rest), and counts `redacted`/`cleaned` from the `Redacted`/`Cleaned` push trailers plus `held`, `repaired` and `fix_<name>`.
- **proposal-apply** runs expire, `apply-approved`, post-skill evidence cleanup, and a report.
- The proposal flows `daily-synth` and `taskmine` were removed. Their job is the dream's `rules` stage, and proposals now only hold the changes that stage and the skills review stage send to review.
- Flow semantics: one run per flow at a time, the shared `canonical.lock` across flows (files in the work tree are written and committed under one lock, because another flow may discard uncommitted files as soon as the lock is free: `workrepo.WriteAndCommit` where the paths are known beforehand, otherwise write, `CommitPaths` and discard on error inside one `gitutil.WithFileLock`, as in the dream and the intake `links` step), skip-failures semantics per flow (one failing project does not stop the rest; the run ends `partial`), and one git commit per logical change.
- The dream flow has a fidelity gate: before a change is written, a judge prompt (`fidelity_model`) can block it.
- The per-project condense stage of daily-synth and its `lossy` step status were replaced by the dream; old run rows may still carry `lossy`.
- Run history lives in pipeline-api (`internal/runs`).

## LLM access

- `internal/llm` is the only package that execs `claude -p` (prompt on stdin).
- Every call passes `--no-session-persistence`, so the CLI keeps no copy of the prompt on disk, `--tools ""`, so the model has no tool to read a file or run a command, and the environment variable `CLAUDE_CODE_DISABLE_ATTACHMENTS=1`: without it the CLI itself adds the content of a file named as `@<path>` in a prompt (session text, notes), before the model runs and without any tool.
- It refuses to run with `ANTHROPIC_API_KEY` set.
- It takes the OAuth token from the settings DB first, then the `CLAUDE_CODE_OAUTH_TOKEN` env.

## API and settings

- The huma v2 API under `/api` (`internal/synthapi`) covers proposals (decision, retry, chat, revision), flows (list, run-now, schedules), runs, prompts, settings and params, the token, the library, changes, the graph and the footprint report. It fronts pipeline-api so the admin token stays server-side.
- The SPA from `web/` is served from `SYNTH_WEB_DIR`. Everything except the hashed files in `assets/` is sent with `Cache-Control: no-store`: otherwise a browser can reopen a saved `index.html` without asking the server, so a login proxy cannot redirect an ended session to its login page.
- `GET /api/overview` (`internal/synthapi/overview.go`) is computed by `internal/overview` (the web UI only renders it): attention items (pending proposals, per flow the latest finished run when it is failed, partial or interrupted, held files, machines that never had a token (a revoked one is not listed), broken links), flows with next run (`synthsettings.NextRun`, same local time zone as the scheduler), machines, store totals and the 10 newest changes; no work clone (`workrepo.HasClone`) or a clone with no commit (empty `canonical.git` on a fresh deploy) gives an empty store and 0 broken links without creating anything, and any source error, a corrupt clone included, fails the whole request.
- Every flow run records `commits`, the commits this run itself made (only when above 0): the `workrepo` commit helpers and `workrepo.Revert` count them on the counter the run's context carries (`workrepo.WithCommitCounter`), so another writer's commits are not counted and a run that made a commit is never idle; a new commit site must go through the `internal/workrepo` helpers (`TestCommitSites` catches a git commit verb written as a literal in a direct `gitutil` argument or a `[]string` literal of any other file, not one built another way); proposal-apply also counts `expired`, and a failed notification is counted as `notify_failed` without changing the run status.
- `GET /api/runs` takes `hide_idle` (default false) and passes it to pipeline-api (see `.claude/rules/pipeline-api.md`); `GET /api/runs/{id}` answers `run`, `steps` and `changes`, the run's changes from the changes API by `run_id` (at most 500, `[]` when none).
- `GET /api/proposals` adds `file_count` and `deleted_count` to each proposal (`files` stays in the answer).
- `GET /api/proposals/{id}` adds `change` (`new`, `changed`, `unchanged`, `deleted` or empty) and `diff` (unified, empty when there is none) to each file, compared through `Library.Read`/`Diff` with `HEAD` of synth's work clone, not with the store at that instant (`Read` only creates a missing clone; `workrepo.EnsureWork`, which each flow run, a library save and a change undo call, brings it up to date); both stay empty for applied, rejected and expired proposals and for a path the library refuses.
- There is no auth: anyone who reaches the port can approve proposals into the store's instructions, rules, skills and agents (synced to every machine), read and delete the sent sessions, and replace the token. The compose port is therefore bound to `127.0.0.1` by default (`SYNTH_BIND`); anywhere else it must sit behind a login proxy (the cluster's is configured in the homelab repo). `SYNTH_LOGOUT_URL` (default empty; else an absolute path on the same host: one leading `/`, not `//`, no backslash, no control character, no invalid percent escape; anything else fails start-up) is the proxy's logout path, and `GET /api/session` answers `{"logout_url"}` with it or an empty string.
- `internal/synthsettings` layers prompt overrides (with history and reset to the embedded defaults in `internal/flows/prompts/*.md`; an override that contains an old store term gets `Warnings` from `prompts.LegacyTerms`, shown on the prompt's own page, and is not changed; the embedded prompts name no store path), params (`synth_model`, `fidelity_model`, `lessons_model`, `lessons_max_calls`, `dream_archive_max_percent`, `skill_review_days`, `repeat_min_sessions`, `notify_url`, `extract_retention_days`, and the `lines` kind params `sync_include` and `sync_exclude`), schedules and the write-only token over the pipeline-api settings domain.
- `internal/footprint` computes the memory footprint report on demand (`/api/report/footprint`): per project the entry count and the notes' total bytes (`notes_bytes`) plus sessions and start-context figures, and for the shared knowledge the instructions bytes (`instructions_bytes`) and the rules split into unconditional and path-scoped (`applies_to`); `global.unconditional_rules` and `global.scoped_rules` list them as `{path, name, bytes}` plus `applies_to` for scoped ones, named by `library.NameOf`, sorted by bytes descending then path, never null, summing to the two rule byte figures. There are no `MEMORY.md` limits.
- `sync_include` and `sync_exclude` (kind `lines`, one pattern per line, parsed with `synclist.ParseLines`) are the server sync lists in machine-namespace paths (`global/skills`, `projects/*/memory`), not store paths; intake converts them (`.claude/rules/store.md`).
- `GET /api/sync/machines` (`internal/synthapi/sync.go`) returns the server lists and, per client repo with `refs/heads/main`, what `internal/syncstatus` reads from it: last push, the machine's own `sync.yaml` lists (absent for an old agent): the conflict setting and `roots`, an array sorted by root name (`[]` when the machine has none) of `{name, path, kind, send, receive}` with every include/exclude an array, files sent under `global/`, `projects/` and `roots/`, and how many of those the server lists do not match (`unused`, with a sample of 20 paths).
- The list is the union of machines with a repository and machines in the access registry (`internal/machines`, file `MEMORY_MACHINES_FILE`, default `state/machines.json` next to the repos dir), joined by name in `syncstatus.Source`: `last_push` is `null` for a machine that never pushed, and `access` is `null` or `{id, created_at, rotated_at, revoked_at}` of the active registry entry, else the most recently created one.
- `POST /api/sync/machines/token` (body `{"name"}`, name never in the path) issues or replaces that machine's token and answers `{access, token}`; invalid name is 422. The plaintext token appears only in this response and is never logged or listed.
- `DELETE /api/sync/machines/access/{id}` (opaque registry id) revokes: 204, unknown id 404.

## Session extracts

- Synth lists, shows, deletes and expires the cleaned session extracts the sync server stores (`internal/extractstore`) in `MEMORY_EXTRACTS_DIR` (default the `extracts` directory next to the repos dir, on the shared `/data` volume).
- `internal/synthapi/extracts.go` serves `GET /api/extracts` (`machine`, `project`, `offset`, `limit` 1 to 200, default 50), `GET /api/extracts/{id}` (opaque 32 character hex id), `GET /api/extracts/{id}/entries` (`log`, default `main`, `offset`, `limit` 1 to 500, default 100), `DELETE /api/extracts/{id}` (204, unknown id 404) and `POST /api/extracts/delete-project` (body `{"project"}`, name never in the path, answers `{"deleted": n}`). `/api/session` is the logout endpoint, not part of this API. Sessions and logs carry `tool`, the LLM tool they come from, empty for sessions stored without one; there is no filter on it. Session text is never logged.
- The param `extract_retention_days` (section `Sessions`, default 90) is the number of days a session stays after its last activity.
- The scheduler job `expire-extracts` (`45 2 * * *`, `internal/synthsched`) deletes older sessions every night; a param that cannot be read or is not a positive number deletes nothing. What was learned from a deleted session stays.

## Repeated errors and command sequences

- `internal/repeats` searches the stored session extracts for the same error or the same command sequence appearing in several sessions; the web UI lists them under Activity, Repeated.
- Nothing there is tied to one LLM tool: shell calls and outputs are the entries whose tool is `sessionextract.ToolShell`, and only shell calls make command sequences. A shell output line is an error when it starts like a message and holds a failure word, whether or not the entry is `failed`; of any other tool only a `failed` output counts, by its first non-empty line, which needs no such start. A command whose parsing panics is treated as unparsable.
- The sink numbers the tool calls of a log 1, 2, 3 in order, dropped ones included, and writes the number (`call`) on the call's entry and on its output's entry. An error gets its command by that number within the log, never by position; with number 0 or no such call the command is empty.
- The failure word must be in the normalised pattern (before it is cut), not only in quoted text or a path. What follows `no matches found: ` is `<glob>`. Directly repeated `<path>` placeholders are one.
- A step is the program of a shell call, with its subcommand for tools such as `gh`, `docker`, `kubectl` or `go`; direct repeats are one step. Shell builtins, shells, interpreters, text and file utilities, `curl` and every `git` command are not steps (`plumbingNames`).
- There is no frequency limit: a sequence is never left out because it is frequent. It is three to five distinct steps in any order; windows of one pattern that overlap in a log count once, and the order shown is the most frequent among the counted ones. A shorter sequence is left out only when every session holding it also holds one longer sequence that includes its steps.
- The listing's `projects` are those of all findings with enough sessions, whatever the kind, dismissed and project filters, plus the project asked for.
- Findings are kept only in memory and are never written to disk, so a deleted or expired session leaves no trace in them.
- Only the ids of dismissed findings are stored, in `MEMORY_REPEATS_DISMISSED_FILE` (default `state/repeats-dismissed.json` next to the repos dir).
- `internal/synthapi/repeats.go` serves `GET /api/repeats` (`kind` `error` or `sequence`, empty is all; `project`, `dismissed`, default false; `offset`; `limit` 1 to 200, default 50), `GET /api/repeats/{id}` (32 character hex id, answers the finding with its places, unknown id 404) and `POST /api/repeats/{id}/dismiss` and `/restore` (204).
- The param `repeat_min_sessions` (section `Sessions`, default 3) is the fewest sessions in which it must appear to be listed; below 2 counts as 2.
- Synth runs the search once in the background at start-up so the first page view is fast; a failure is logged as a warning and shutdown does not wait for it.
- Session text is never logged.

## Notifications

- `internal/notify` POSTs one JSON `run_finished` event to the `notify_url` param (empty = off) when a run ends `failed` or `partial` and after every dream run.
- The event lists the proposals created in the run (kind, name, reason).
- It is recorded as the run's `notify` step and never changes the run's outcome.
- Synth does no message delivery itself, and the URL is never logged.

## Library

- `internal/library` is the current-state view and the edit path of the knowledge base, served under `/api/library` (`internal/synthapi/library.go`).
- The listing covers every store file of kind instructions, rule, skill, skill file or agent at git `HEAD` (`library.isLibraryFile`, via `layout.Classify`) with kind (`instructions`, `rule`, `skill`, `skill-file`, `agent`, `other`), scope (`always`, `paths`, `on-demand`), size, skill uses over 30 days and a pending-proposal flag.
- `GET /api/library/file` reads one file.
- Chat and revision use the `library-chat` and `library-revise` prompts, for any store path `pipeline.ValidateTarget` accepts (instructions, rules, skills, agents and notes).
- `PUT /api/library/file` checks `base_sha256` against `HEAD` (409 when stale), runs the guardrails, commits only that path under the lock, pushes and records one change of kind `rewritten` (flow `library`).
- `GET /api/changes/{id}` returns the change's unified diff (`workrepo.ShowPaths`).

## Helper packages

- `internal/frontmatter` is the only YAML frontmatter reader (`go.yaml.in/yaml/v4`) and reads the neutral keys `type` and `applies_to`; tool-shaped `metadata` and `paths` are rejected (see `.claude/rules/store.md`).
- `internal/hiddentext` is the single source of the hidden-character guard (bidi controls, tag characters, zero-width characters, stray control characters), applied in the sync push validation (`internal/syncapi`), `ops-apply` and proposal create/revise.
