# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Commands

```sh
just gen-mocks [dir]                # regenerate moq mocks (gitignored, incremental, hash-stamped)
just build [dir]                    # gen-mocks + go build
just test-short [dir]               # gen-mocks + unit tests (testcontainers tests skipped)
just test [dir]                     # gen-mocks + all tests incl. Postgres testcontainers (needs Docker)
just gen-mocks-force                # delete all generated mocks, then regenerate them
just lint [dir]                     # gen-mocks + golangci-lint (strict, must be 0 issues)
just fmt                            # gen-mocks + golangci-lint fmt
just lint-sh                        # shellcheck test/e2e.sh
go test -short -run 'TestName' ./internal/syncer/  # single test
golangci-lint run --fix ./internal/api/            # lint + autofix one package
golangci-lint fmt                   # format (gofumpt + goimports via config), same as just fmt
./test/e2e.sh                       # end-to-end test — requires Docker + Go, builds server image + agent and memoryctl binaries
just flowcheck [flags]              # run lessons + dream on a made-up store with real models (costs model calls)
just web-check                      # web/ SPA: eslint, tsc, vitest, build
```

golangci-lint is **v2** (config `version: "2"` in `.golangci.yml`). The VS Code and Claude hook autofix layers both run this same binary/config — do not introduce a second formatter or lint config.

## Architecture

Hub-and-spoke sync of Claude Code memory files (`~/.claude` content) across machines, **git-native since v2** (design record: issue #36). This repo is **code only** — memory content never lives here. Five Go binaries (server, agent, memoryctl, pipeline-api, synth) plus a React SPA, and `cmd/flowcheck`, a tool started by hand that checks the flows on a made-up store; server, pipeline-api and synth are containerized (`build/*.Dockerfile`, `deploy/server/compose.yaml`), `memoryctl` is run by hand, and the agent is a source-built Arch package (`packaging/arch/`). The server side (memory-server, pipeline-api, its Postgres, synth) ships as a Helm chart in `deploy/chart` deployed to the homelab k3s cluster. Images and chart are published to GHCR only when a GitHub release `vX.Y.Z` is published (version = tag without `v`, amd64 only, no `latest` tag); the same workflow's `package` job then bumps `pkgver`, the checksum and `.SRCINFO` in `packaging/arch/` and pushes them to `main` (machines update the agent with `paru -Syu` from the paru PKGBUILD repository pointing at `packaging/arch`):

- **`internal/gitutil`** — shared git shell-out helpers (`Run`, `RunOutput`, `HasStagedChanges`); the only place allowed to exec git.
- **Tool-neutral store** (design record: issue #46, rules: `.claude/rules/store.md`) — the server's knowledge base (`canonical.git`, the "store") is not a copy of one tool's folder. Two namespaces: the store (`internal/layout` is the only owner of its paths: `knowledge/instructions/main.md`, `knowledge/rules`, `knowledge/skills/<name>/skill.md`, `knowledge/agents`, `knowledge/projects/<key>/notes`, `knowledge/topics`, `knowledge/archive`, `plain/<root>`) and the machine namespace that agents, usage, deletions and the server sync lists use (`internal/machinelayout`: `global/...`, `projects/<key>/memory/...`, `roots/<name>/...`, unchanged for agents).
- **`internal/frontmatter`** is the only frontmatter reader and reads the neutral keys `type`, `applies_to` and `updated` (when the knowledge was last stated, not the last commit; `metadata.modified` in a Claude note); tool-only keys live under `extra.<tool>`; tool-shaped `metadata` and `paths` are rejected. **`internal/tooladapter`** defines `Adapter` (`Tool`, `ToKnowledge`, `FromKnowledge`, `ToKnowledgePath`, `FromKnowledgePath`, `ReservesNoteFile`, `DerivedFile`, `DerivedFiles`); the Claude adapter (`internal/tooladapter/claude`) is the only implementation and is registered in `internal/tooladapter/supported`. **`internal/machinestore.Converter`** routes by root kind and is used at two edges only: intake (machine file to store entries) and the sync API read side (store to machine files, rendered on demand and cached per store commit). The store keeps no notes index; the adapter derives from all store entries a `MEMORY.md` per project that lists its notes by topic on the way out, and the sync API also lists and serves such a derived file for a machine whose own repository holds it, so a file the tool expects is never reported absent.
- **`internal/storemigrate`** migrates an existing store once (one commit, round-trip check before writing, saved refs under `refs/migrations/store-layout/`, dream markers remapped, dry run, revert). It runs at synth start-up and with `memoryctl store-migrate`; the sync API answers 503 for a store that still needs it. `memoryctl store-path` prints a store path.

## Ground rules (from README — apply to all phases)

- Sync is **opt-in by config, not a blacklist**: the agent config file names the roots to sync (`roots.<name>` with `path`, `kind` `claude` or `plain`, `send`, `receive`, `sessions`; see `.claude/rules/agent-sync.md`) and only paths named in a root's `send` list leave the machine (besides the session extracts selected by a root's `sessions` list, below); no folder is hardcoded, the default config holds one root `claude` at `~/.claude`, and a `plain` root is stored on the server under `roots/<name>/`, and the server uses only paths named in its own list (`sync_include` / `sync_exclude`, written in machine-namespace terms). There is no hardcoded path list or deny list in code: the default lists (`internal/synclist`) are the only protection, so never widen a default to cover `sessions/`, `ide/`, `daemon/`, `.credentials.json`, `cache/`, `paste-cache/`, `telemetry/`, `history.jsonl`, `shell-snapshots/`, `jobs/`, `tasks/`, `file-history/`. A path that leaves a list is "no longer managed", never a deletion, on both sides.
- Transport is an HTTP JSON API (`internal/syncwire`, handlers in `internal/syncapi`, agent client in `internal/syncer`; the session extract batch is a stream of header lines and gzip parts answered in NDJSON); the server does not serve the git protocol. Each machine has its own access token (hashed in the registry `MEMORY_MACHINES_FILE`, issued on the Settings, Machines page or with `memoryctl machine-token`) which the agent sends as its `MEMORY_TOKEN`; the machine identity comes from the token.
- Raw session logs never leave the machine. Cleaned extracts of them do, only for the projects a root of the agent config selects under `sessions.include` / `sessions.exclude` (default none); the agent makes no model call, the server cleans again and keeps them outside git (`internal/extractstore`, `/data/extracts`), and they expire (`extract_retention_days`).
- GitHub is backup only (server-side daily push), never the sync path.
- Machine list is open-ended — never hardcode a fixed set of hosts.
- Never spell a store path or a machine path as a literal outside `internal/layout` and `internal/machinelayout`; tool-specific paths and frontmatter belong in an adapter.
- Design records are GitHub issues with the label `documentation`, grouped by milestone; read one with `gh issue view <number>`. There is no docs folder: write a new design into an issue, never into a file. Current designs: #36 git-native sync (with the migration runbook for the old single-repo `/data` layout), #39 approval and proposal state, #41 synth service (with the Windmill cutover runbook), #42 knowledge graph, #43 dream, #44 topics, #45 knowledge pages, #46 tool-neutral store, adapters and the store migration runbook. #27 is the agreed redesign that will replace the dream stages; do not add stages, limits or special cases to the old ones.

## Rules by area

Each file under `.claude/rules/` loads by itself when a file matching its paths is read or edited; before creating a NEW file in an area not touched yet in the session, read the matching rule file first.

| Rule file | Loads for | Covers |
|---|---|---|
| `.claude/rules/server.md` | `cmd/server/**`, `internal/gitserver/**`, `internal/githook/**` … | sync API server (HTTP JSON, per-machine tokens), repository layout |
| `.claude/rules/store.md` | `internal/layout/**`, `internal/machinelayout/**`, `internal/tooladapter/**`, `internal/machinestore/**`, `internal/storemigrate/**` | store and machine namespaces, frontmatter, adapters, conversion edges, store migration |
| `.claude/rules/agent-sync.md` | `cmd/agent/**`, `internal/syncer/**`, `internal/manifest/**` … | agent, up/down-sync, manifest, sync lists, packaging |
| `.claude/rules/memoryctl.md` | `cmd/memoryctl/**`, `internal/workrepo/**`, `internal/intake/**` … | memoryctl CLI and the intake/ops/workrepo libraries |
| `.claude/rules/pipeline-api.md` | `cmd/pipeline/**`, `internal/pipeline/**`, `internal/settings/**` … | pipeline-api state service and its domains |
| `.claude/rules/synth-service.md` | `cmd/synth/**`, `internal/synthsched/**`, `internal/synthapi/**`, `internal/repeats/**` … | synth service and flows (lessons included), API, settings, library, notify, repetition search |
| `.claude/rules/knowledge-graph.md` | `internal/knowgraph/**`, `internal/usage/**` | knowledge graph and usage overlay |
| `.claude/rules/dream.md` | `internal/dream/**`, `internal/archive/**`, `internal/storelinks/**`, `internal/changeundo/**` … | dream flow, archive, links following a removed file, change undo |
| `.claude/rules/topics.md` | `internal/topics/**`, `internal/flows/dreamtopics.go` | topic layer and pages |
| `.claude/rules/rules-lift.md` | `internal/lift/**`, `internal/flows/dreamrules.go`, `internal/dream/rulesretry.go` | rules stage: notes to skills and rules |
| `.claude/rules/skill-review.md` | `internal/skillreview/**`, `internal/flows/dreamskills.go`, `internal/dream/skillsreview.go`, `internal/flows/prompts/dream-skills-*.md` | skills review stage: merge, split, generalise, retire as proposals |
| `.claude/rules/flowcheck.md` | `cmd/flowcheck/**`, `internal/flowcheck/**` | flow check on a made-up store: set format, expectations, isolation |
| `.claude/rules/web.md` | `web/**` | React SPA |
| `.claude/rules/go.md` | `**/*.go`, `.golangci.yml` | error handling and lint/style constraints |
