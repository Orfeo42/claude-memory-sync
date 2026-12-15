---
paths:
  - "internal/knowgraph/**"
  - "internal/usage/**"
  - "internal/notelinks/**"
---

# Knowledge graph and usage

## Graph (`internal/knowgraph`)

- `internal/knowgraph` is the deterministic knowledge graph (design: `.docs/14-knowledge-graph.md`).
- Nodes are the knowledge files read from the work repo at git `HEAD` (never the working tree, which flows edit before committing), classified by `layout.Classify`; node ids are store paths. Node kinds: `memory`, `rule`, `skill`, `agent`, `instructions`, `topic`, `project`.
- Edges are `[[slug]]` links (resolved by `name:` then file stem, own project, then files outside any project, then other projects), topic membership and parent links. The store has no notes index, so there are no index nodes or edges and no `index` query parameter.
- The `[[slug]]` syntax (alias, heading, code exclusion) is parsed by `internal/notelinks`, which `internal/archive` also uses to rewrite links to archived notes.
- It computes degrees, orphans, broken links, hubs and promotion candidates. The snapshot format has a version (`FormatVersion`); a snapshot of another version is discarded.
- It keeps per-file facts in `SYNTH_GRAPH_FILE` (default `/data/state/graph.json`), rebuilt incrementally from `git diff <built_from> HEAD`.
- It is served read-only at `/api/graph`, `/api/graph/report`, `/api/graph/node?id=<path>`.

## Usage overlay (`internal/usage`)

- `internal/usage` owns the `usage.json` format and `Load`, which sums the clients' files into per-path uses in a window. A client's usage keys are machine paths; `Load(ctx, reposDir, converter, now, windowDays)` translates each to its store path with `Converter.MachinePathToStorePath` and drops keys that have no store place, so `Totals.Paths` is keyed by store path.
- `internal/knowgraph` overlays it at serve time (never in the snapshot): nodes get `uses` and `last_used`.
- The report lists forget candidates: memory entries that are not `feedback`, unused for 90 days, without inbound links, older than 90 days, and only once usage data covers the whole window.
