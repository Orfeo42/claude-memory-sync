# claude-memory-sync

Centralize Claude Code memory (`CLAUDE.md`, `rules/`, per-project
`memory/`) across an open-ended number of personal machines. Hub model:
a Go server container on an always-on home box is the single sync
point, keeping the knowledge base (in a tool-neutral layout, see the
ground rules) in bare git repos behind an HTTP JSON API;
each machine runs a native agent (an Arch package, run by systemd)
that authenticates with its own access token and pushes the
difference of its listed `~/.claude` state. An async intake pass (the `synth` service) decides what enters the
shared knowledge base (`canonical`); agents poll it back down.

**This repo is CODE ONLY** (server, agent, deploy). Memory
content never lives here. Content locations: live files in `~/.claude`
per machine; the hub's git-backed storage volume; and a separate
private GitHub repo (`claude-memory`, content backup) the server
pushes to daily — backup only, never the sync path.

## Design and plans

Designs, decisions and open work are GitHub issues, grouped by [milestone](https://github.com/Orfeo42/claude-memory-sync/milestones?state=all). Finished design records are closed and carry the label [`documentation`](https://github.com/Orfeo42/claude-memory-sync/issues?q=label%3Adocumentation). The next step is [one process for all knowledge](https://github.com/Orfeo42/claude-memory-sync/issues/27).

## Release and deployment

Releases are cut by publishing a GitHub release `vX.Y.Z`. This publishes the three amd64 images `ghcr.io/orfeo42/claude-memory-sync-{server,pipeline,synth}:<version>` and the Helm chart `oci://ghcr.io/orfeo42/charts/claude-memory-sync:<version>`. The server side runs on the homelab k3s cluster (Flux); `deploy/server/compose.yaml` is legacy, kept only until the cutover. The per-machine agent is not an image: it is built from source as the Arch package in `packaging/arch/` (see its README for install, systemd setup and release steps).

## Ground rules (apply to every phase)

- Hub-based: sync goes through the home-box server (HTTP JSON API,
  one access token per machine issued on the server's Settings, Machines page
  or with `memoryctl machine-token`; the agent needs no git). GitHub is never the sync path — backup pushes happen
  server-side only. (Replaced the original "local-first P2P" rule,
  2026-07-19 — see [#29](https://github.com/Orfeo42/claude-memory-sync/issues/29).)
- Opt-in by config, not a blacklist: the agent's config file
  (`~/.config/claude-memory-agent/config.yaml`, created with defaults when
  missing) names the roots to sync. Each root has a path, a kind and its own
  `send` and `receive` lists; only paths named in `send` leave the machine, besides the cleaned session extracts of the projects a root selects under `sessions` (default none)
  and only paths named in `receive` are written to it. The server uses only
  paths named in its own list (server settings). No folder is assumed: the
  default config holds one root, `claude` at `~/.claude`.
- A root's kind is the mapping between its folder and the server's store:
  `claude` (Claude Code layout, converted by the Claude adapter) or
  `plain` (any other tool's folder, stored as is under `plain/<name>/`).
- Tool-neutral storage: the server's knowledge base is not a copy of one
  tool's folder. It has its own layout (`knowledge/instructions`,
  `knowledge/rules`, `knowledge/skills`, `knowledge/agents`,
  `knowledge/projects/<key>/notes`, `knowledge/topics`, `knowledge/archive`)
  and neutral frontmatter (`type`, `applies_to`, and `updated`, when the
  knowledge was last stated rather than last committed, which is
  `metadata.modified` in a Claude note; keys only one tool knows
  sit under `extra.<tool>`). A tool adapter translates between a machine's
  files and the store when files enter (intake) and leave (sync API); the
  Claude adapter is the only one today, so a machine still sees exactly
  the `CLAUDE.md`, `rules/`, `skills/` and `memory/` files it had. Another
  tool is supported by adding one adapter ([#46](https://github.com/Orfeo42/claude-memory-sync/issues/46)).
  The store keeps no `MEMORY.md` index: the adapter derives it. The paths
  in a machine's config and in the server lists stay in machine terms.
- No path list or deny list is hardcoded: the default lists are the only
  protection. Do not add `sessions/`, `ide/`, `daemon/`,
  `.credentials.json`, `cache/`, `paste-cache/`, `telemetry/`,
  `history.jsonl`, `shell-snapshots/`, `jobs/`, `tasks/` or `file-history/`
  to a `send` list; whatever is sent ends up in the server's git history and
  its backup.
- A path that leaves a list is no longer managed. It is never deleted
  because of that, on the machine or on the server side of another machine.
- Merging, rewriting and forgetting inside a project is done by the `dream` flow, and may auto-apply, with git as the safety
  net: one commit per logical change, reviewable/revertable after the
  fact (post-hoc audit — decided 2026-07-19, see [#33](https://github.com/Orfeo42/claude-memory-sync/issues/33)).
  Rule-generation (phase 4) still requires explicit human pre-approval —
  never auto-applied.
- Machine count/list is intentionally open-ended (1..n) — nothing here
  should hardcode a fixed set of hosts.
