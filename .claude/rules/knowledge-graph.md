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
- The `[[slug]]` syntax (alias, heading, code exclusion) is parsed by `internal/notelinks`, which `internal/storelinks` also uses to make links follow removed files.
- It computes degrees, orphans, broken links, hubs and promotion candidates. The snapshot format has a version (`FormatVersion`); a snapshot of another version is discarded.
- It keeps per-file facts in `SYNTH_GRAPH_FILE` (default `/data/state/graph.json`), rebuilt incrementally from `git diff <built_from> HEAD`.
- It is served read-only at `/api/graph`, `/api/graph/report`, `/api/graph/node?id=<path>`, `/api/graph/neighbourhood?id=<path>&depth=<1..3>` and `POST /api/graph/search`.
- Every knowledge and topic node has `connections`: the number of edges touching it in the whole graph, whatever the filter, project edges not counted. A project node has the number of its members in the filtered view. It is computed at build time and not in the snapshot.
- The `project` filter of `/api/graph` and `POST /api/graph/search` takes a project key, or `/global` (`knowgraph.GlobalProject`) for the files outside any project; absent or empty means all. A project key never contains `/`, so it cannot collide. Nodes keep `project: ""`; topics are not part of `/global`.
- With `project` set, `/api/graph` also keeps the topics a remaining file belongs to and their parents up to the root, whatever the topics' own `type`, `orphans` and `broken` state, unless `kind` is set without `topic`; the topics come from the files matching every filter but `kind`, so `kind=topic` still returns them. Search does not add topics.
- `/api/graph` takes `kind` as a comma separated list.
- The report's `promotion_candidates` is the full list in the item shape and order of `hubs`, not cut at the hub limit.
- `/api/graph` takes `edge_kinds` (comma separated: `link`, `topic`, `parent`, `related`) and then returns only edges of those kinds, project edges dropped too; no node is removed for losing its edges.
- `POST /api/graph/search` is a POST so search text never lands in a URL. Its JSON body fields are all optional: `text`, `project`, `kinds`, `orphans`, `broken`, `sort`, `limit` (1..200, default 50), `offset`. Every word of `text` must occur, case-insensitive, in the name, description, id or a topic slug.
- Search never returns project nodes. `sort` is `name` (default, ascending, case-insensitive) or `size`, `uses`, `connections`, `updated` (descending), ties by name then id. `total` counts before paging and `projects` lists every project in the graph regardless of the filters, with `/global` when there are global files; each value is valid as `project`.
- `/api/graph/neighbourhood` returns the nodes within `depth` steps (default 1) of `id` over edges in either direction, the edges between them and their broken links; an unknown id, or a project node id, is 404.

## Usage overlay (`internal/usage`)

- `internal/usage` owns the `usage.json` format and `Load`, which sums the clients' files into per-path uses in a window. A client's usage keys are machine paths; `Load(ctx, reposDir, converter, now, windowDays)` translates each to its store path with `Converter.MachinePathToStorePath` and drops keys that have no store place, so `Totals.Paths` is keyed by store path.
- `internal/knowgraph` overlays it at serve time (never in the snapshot): nodes get `uses` and `last_used`.
- The report lists forget candidates: memory entries that are not `feedback`, unused for 90 days, without inbound links, older than 90 days, and only once usage data covers the whole window.
