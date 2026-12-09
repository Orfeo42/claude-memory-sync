---
paths:
  - "internal/knowgraph/**"
  - "internal/usage/**"
---

# Knowledge graph and usage

## Graph (`internal/knowgraph`)

- `internal/knowgraph` is the deterministic knowledge graph (design: `.docs/14-knowledge-graph.md`).
- Nodes are the knowledge files read from the work repo at git `HEAD` (never the working tree, which flows edit before committing).
- Edges are `[[slug]]` links (resolved by `name:` then file stem, own project, then global, then other projects) and `MEMORY.md` index entries.
- It computes degrees, orphans, broken links, index gaps, hubs and promotion candidates.
- It keeps per-file facts in `SYNTH_GRAPH_FILE` (default `/data/state/graph.json`), rebuilt incrementally from `git diff <built_from> HEAD`.
- It is served read-only at `/api/graph`, `/api/graph/report`, `/api/graph/node?id=<path>`.

## Usage overlay (`internal/usage`)

- `internal/usage` owns the `usage.json` format and `Load`, which sums the clients' files into per-path uses in a window.
- `internal/knowgraph` overlays it at serve time (never in the snapshot): nodes get `uses` and `last_used`.
- The report lists forget candidates: memory entries that are not `feedback`, unused for 90 days, without inbound links, older than 90 days, and only once usage data covers the whole window.
