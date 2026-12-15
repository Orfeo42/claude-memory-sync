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
just web-check                      # web/ SPA: eslint, tsc, vitest, build
```

golangci-lint is **v2** (config `version: "2"` in `.golangci.yml`). The VS Code and Claude hook autofix layers both run this same binary/config — do not introduce a second formatter or lint config.

## Architecture

Hub-and-spoke sync of Claude Code memory files (`~/.claude` content) across machines, **git-native since v2** (design record: `.docs/08-git-native-sync.md`). This repo is **code only** — memory content never lives here. Five Go binaries (server, agent, memoryctl, pipeline-api, synth) plus a React SPA; server, pipeline-api and synth are containerized (`build/*.Dockerfile`, `deploy/server/compose.yaml`), `memoryctl` is run by hand, and the agent is a source-built Arch package (`packaging/arch/`). The server side (memory-server, pipeline-api, its Postgres, synth) ships as a Helm chart in `deploy/chart` deployed to the homelab k3s cluster. Images and chart are published to GHCR only when a GitHub release `vX.Y.Z` is published (version = tag without `v`, amd64 only, no `latest` tag); the same workflow's `package` job then bumps `pkgver`, the checksum and `.SRCINFO` in `packaging/arch/` and pushes them to `main` (machines update the agent with `paru -Syu` from the paru PKGBUILD repository pointing at `packaging/arch`):

- **`internal/gitutil`** — shared git shell-out helpers (`Run`, `RunOutput`, `HasStagedChanges`); the only place allowed to exec git.

## Ground rules (from README — apply to all phases)

- Sync is **opt-in by config, not a blacklist**: the agent config file names the roots to sync (`roots.<name>` with `path`, `kind` `claude` or `plain`, `send`, `receive`; see `.claude/rules/agent-sync.md`) and only paths named in a root's `send` list leave the machine; no folder is hardcoded, the default config holds one root `claude` at `~/.claude`, and a `plain` root is stored on the server under `roots/<name>/`, and the server uses only paths named in its own list (`sync_include` / `sync_exclude`). There is no hardcoded path list or deny list in code: the default lists (`internal/synclist`) are the only protection, so never widen a default to cover `sessions/`, `ide/`, `daemon/`, `.credentials.json`, `cache/`, `paste-cache/`, `telemetry/`, `history.jsonl`, `shell-snapshots/`, `jobs/`, `tasks/`, `file-history/`. A path that leaves a list is "no longer managed", never a deletion, on both sides.
- Transport is an HTTP JSON API (`internal/syncwire`, handlers in `internal/syncapi`, agent client in `internal/syncer`); the server does not serve the git protocol. Each machine has its own access token (hashed in the registry `MEMORY_MACHINES_FILE`, issued in the Settings page or with `memoryctl machine-token`) which the agent sends as its `MEMORY_TOKEN`; the machine identity comes from the token.
- GitHub is backup only (server-side daily push), never the sync path.
- Machine list is open-ended — never hardcode a fixed set of hosts.
- Phase docs live in `.docs/` (00–17); phase 8 (git-native sync, `.docs/08-git-native-sync.md`) is the current sync architecture, phase 11 (`.docs/11-pipeline-state-db.md`) the approval/proposal state design, phase 13 (`.docs/13-drop-windmill.md`) the current pipeline design (synth service) and Windmill cutover runbook, and phases 14 to 17 the knowledge layer (`.docs/14-knowledge-graph.md` graph, `.docs/15-knowledge-schema.md` dream, `.docs/16-topics.md` topics, `.docs/17-knowledge-pages.md` knowledge pages) — phases 9, 10 and 12 (Windmill) and phase 1 are superseded history. Migration runbook for the old single-repo `/data` layout lives in the phase 8 doc.

## Rules by area

Each file under `.claude/rules/` loads by itself when a file matching its paths is read or edited; before creating a NEW file in an area not touched yet in the session, read the matching rule file first.

| Rule file | Loads for | Covers |
|---|---|---|
| `.claude/rules/server.md` | `cmd/server/**`, `internal/gitserver/**`, `internal/githook/**` … | sync API server (HTTP JSON, per-machine tokens), repository layout |
| `.claude/rules/agent-sync.md` | `cmd/agent/**`, `internal/syncer/**`, `internal/manifest/**` … | agent, up/down-sync, manifest, sync lists, packaging |
| `.claude/rules/memoryctl.md` | `cmd/memoryctl/**`, `internal/workrepo/**`, `internal/intake/**` … | memoryctl CLI and the intake/ops/workrepo libraries |
| `.claude/rules/pipeline-api.md` | `cmd/pipeline/**`, `internal/pipeline/**`, `internal/settings/**` … | pipeline-api state service and its domains |
| `.claude/rules/synth-service.md` | `cmd/synth/**`, `internal/synthsched/**`, `internal/synthapi/**` … | synth service, API, settings, library, notify |
| `.claude/rules/knowledge-graph.md` | `internal/knowgraph/**`, `internal/usage/**` | knowledge graph and usage overlay |
| `.claude/rules/dream.md` | `internal/dream/**`, `internal/archive/**`, `internal/changeundo/**` … | dream flow, archive, change undo |
| `.claude/rules/topics.md` | `internal/topics/**`, `internal/flows/dreamtopics.go`, `internal/flows/dreamfacts.go` | topic layer, pages and facts |
| `.claude/rules/rules-lift.md` | `internal/lift/**`, `internal/flows/dreamrules.go`, `internal/dream/rulesretry.go` | rules stage: notes to skills and rules |
| `.claude/rules/skill-review.md` | `internal/skillreview/**`, `internal/flows/dreamskills.go`, `internal/dream/skillsreview.go`, `internal/flows/prompts/dream-skills-*.md` | skills review stage: merge, split, generalise, retire as proposals |
| `.claude/rules/web.md` | `web/**` | React SPA |
| `.claude/rules/go.md` | `**/*.go`, `.golangci.yml` | error handling and lint/style constraints |
