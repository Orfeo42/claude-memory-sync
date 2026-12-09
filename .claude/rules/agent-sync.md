---
paths:
  - "cmd/agent/**"
  - "internal/syncer/**"
  - "internal/manifest/**"
  - "internal/usagescan/**"
  - "packaging/**"
---

# Agent and sync

- **`cmd/agent`** — per-machine agent, packaged for Arch Linux (`packaging/arch/`: PKGBUILD builds only `./cmd/agent`, template unit `claude-memory-agent@<user>.service`, pacman hook restarting instances on upgrade; `-version` prints the link-time `main.version`). Defaults: `MEMORY_CLAUDE_DIR` = `~/.claude`, `MEMORY_STATE_DIR` = `$STATE_DIRECTORY` (first path), else `$XDG_STATE_HOME/claude-memory-agent`, else `~/.local/state/claude-memory-agent`. `internal/syncer.Agent.RunCycle` on a ticker: `scanLocal` whitelists files under `~/.claude`; **up-sync** rebuilds a local staging git repo (`<state>/staging`) to mirror the scan, commits and pushes to `clients/<id>.git` (auth via `http.extraHeader` bearer config); **down-sync** fetch+resets a canonical mirror clone (`<state>/canonical-mirror`), then 3-way diff (local vs saved `canonical.json` base vs mirror) applies changes locally — `BothChanged` = local wins, skip + warn, but only while the local change is pending: once intake has processed the push (the path does not differ between `refs/intake/last-processed` of the client repo and the staging `HEAD`), canonical is the authority and the local file is overwritten with the canonical version or deleted when canonical does not have it (`settleProcessed`; off when the marker is unknown or canonical has no commits; a file that changed on disk during the cycle is skipped).

- **`internal/manifest`** — content-hash manifests + `manifest.Diff`, the 3-way diff engine down-sync relies on. Change kinds (`RemoteOnlyChange`, `RemoteDelete`, `BothChanged`, …) drive the apply step.

- **`internal/syncer/slug.go` / `localpath.go`** — mapping between local `~/.claude` paths and namespaced sync paths (slug prefix per machine identifies per-project memory dirs).

Sync whitelist (`internal/syncer/scan.go`): `CLAUDE.md` → `global/CLAUDE.md`, `rules/*.md` → `global/rules/`, `skills/` and `agents/` full trees → `global/skills/` / `global/agents/` (phase 2a), `projects/<slug>/memory/` → `projects/<canonical-key>/memory/`. One file is not a `~/.claude` file: `usage.json` at the root of the client repo, written by the agent from `internal/usagescan` (incremental scan of the local session logs for `Read` calls on memory entries and `Skill` invocations; counts per canonical path and UTC day only, never transcript content; state in `<state>/usage-scan.json`). The pre-receive hook whitelists exactly that path and rejects a file that fails `usage.Parse` or exceeds 1 MiB, so a server must be upgraded before its agents. It never enters the manifest or down-sync.

- The mirror of the topic pages into `<claude dir>/knowledge/` (see `topics.md`) runs only with `MEMORY_KNOWLEDGE_MIRROR=true` (default off, any other value besides `1`, `false`, `0` or empty stops the agent at start). With it off, `syncKnowledge` removes a `knowledge/` folder the agent created, recognised by a regular `PROTOCOL.md` equal to the embedded protocol file, through `os.Root` (a symlink is never followed), and logs one info line.
