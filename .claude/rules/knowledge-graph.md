---
paths:
  - "internal/knowgraph/**"
  - "internal/usage/**"
---

# Knowledge graph and usage

`internal/knowgraph` is the deterministic knowledge graph (design: `.docs/14-knowledge-graph.md`): nodes are the knowledge files read from the work repo at git `HEAD` (never the working tree, which flows edit before committing), edges are `[[slug]]` links (resolved by `name:` then file stem, own project, then global, then other projects) and `MEMORY.md` index entries; it computes degrees, orphans, broken links, index gaps, hubs and promotion candidates, and keeps per-file facts in `SYNTH_GRAPH_FILE` (default `/data/state/graph.json`), rebuilt incrementally from `git diff <built_from> HEAD`. Served read-only at `/api/graph`, `/api/graph/report`, `/api/graph/node?id=<path>`. `internal/usage` owns the `usage.json` format and `Load`, which sums the clients' files into per-path uses in a window; `internal/knowgraph` overlays it at serve time (never in the snapshot): nodes get `uses` and `last_used`, and the report lists forget candidates (memory entries that are not `feedback`, unused for 90 days, without inbound links, older than 90 days, and only once usage data covers the whole window).
