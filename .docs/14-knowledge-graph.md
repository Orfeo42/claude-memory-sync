# Phase 14 — knowledge graph

Status: draft (2026-12-06).

## Goal

Give the knowledge base an explicit structure and use it to optimise synth:

1. A deterministic graph of the canonical knowledge base (notes, frontmatter, `[[links]]`, index membership), built in Go inside synth with no LLM and no new runtime.
2. Analyses on that graph (clusters, hubs, orphans, broken links) that feed daily-synth and taskmine, so the LLM works on focused candidates instead of rereading the whole corpus.
3. A graph page in the synth SPA to see the structure and judge what to cut, delete or restructure.

The ideas come from Graphify-Labs/graphify (frontmatter and wikilink extraction, extracted vs inferred edges, communities, hub nodes, budgeted neighbourhood queries, incremental rebuild). graphify itself is not a dependency: it is Python, young, changes its on-disk format often, and resolves links by file name, while our links use the `name:` slug.

## Out of scope

- "Dig deeper" tasks (research a note or cluster to find new or better-structured information, possibly reading transcripts or code on client machines). These belong to the ai-orchestrator once it is ready, not to synth.

## Current state (canonical snapshot, 2026-12-06)

- 420 Markdown files across 20 projects.
- 333 files declare a memory `type:` (user, feedback, project, reference).
- 261 files hold 429 `[[links]]` to 231 distinct targets; about 49 targets resolve to no file name and no `name:` slug.
- daily-synth today: `condense:<project>` sends a whole project to the LLM; `distill_scan` sends every project's `MEMORY.md` to the LLM to find cross-project clusters; `hotcache:<project>` sends a whole project again. taskmine mines the whole corpus.

## Graph model

Package `internal/knowgraph`, owning the model, the builder and the analyses. It reads the synth work repo (`WorkDir`), the same input `internal/footprint` and `internal/corpus` use, but at its git `HEAD` (`git ls-tree` + `git cat-file --batch`) rather than from the files on disk: daily-synth edits files before committing them, so the files on disk can be mid-change, while `HEAD` is always a consistent snapshot. Frontmatter is parsed by a shared `internal/frontmatter` package.

### Nodes

One node per knowledge file:

| Kind | Path pattern |
| --- | --- |
| `memory` | `projects/<key>/memory/<file>.md` except `MEMORY.md` |
| `index` | `projects/<key>/memory/MEMORY.md` |
| `rule` | `global/rules/<file>.md` |
| `skill` | `global/skills/<name>/SKILL.md` (one node per skill, other skill files counted as size) |
| `agent` | `global/agents/<file>.md` |
| `claude-md` | `global/CLAUDE.md` |

Node fields: `id` (the canonical path), `kind`, `project` (empty for global), `name` (frontmatter `name:`, else the file stem), `type` (frontmatter `metadata.type` or `type:`), `description`, `bytes`, `lines`, `last_commit` (unix time), `indexed` (memory nodes only: listed in the project's `MEMORY.md`), `scoped` (rules only: has `paths:` frontmatter), plus the computed metrics below.

`last_commit` comes from one `git log --format=%ct --name-only` pass over the work tree, never one git call per file.

### Edges

Every edge carries a provenance:

- `extracted`: present in the files. Kinds `link` (a `[[slug]]` in the body) and `index` (`MEMORY.md` lists the file).
- `inferred`: suggested by the LLM (phase C), with a confidence. Never written to the files directly: each inferred link becomes a proposal that adds the `[[link]]`, so once approved it turns into an `extracted` edge.

Link resolution order for `[[slug]]` in a file of project P: `name:` in P, file stem in P, `name:` in global, file stem in global, `name:` or stem in another project (edge flagged `cross_project`). Several matches at the same step: edge to each, flagged `ambiguous`. No match: recorded as a broken link, not as an edge.

### Storage and incremental rebuild

The graph is saved as `graph.json` under the synth state dir (`SYNTH_GRAPH_FILE`, default `/data/state/graph.json`, not in `canonical.git`), with a format version and the work-tree commit it was built from. A rebuild reads `git diff --name-status --no-renames <built-from> HEAD` and re-extracts only the changed files, then recomputes the analyses. A missing file, a format version mismatch or an unknown commit triggers a full rebuild.

### Analyses (all server-side)

- Degree in and out per node.
- Communities: Louvain via `gonum.org/v1/gonum/graph/community` (`Modularize`), latest gonum at writing time v0.17.0, seeded so the result is stable between runs.
- Hubs: top nodes by in-degree. A project hub linked from several projects is a candidate for promotion to `global/rules`.
- Orphans: memory nodes with no links in or out. Candidates for staleness review or a link proposal.
- Broken links: unresolved `[[slug]]`, with the file that holds them.
- Index gaps: memory files missing from `MEMORY.md` (Claude never loads them via the index) and `MEMORY.md` lines pointing to missing files.
- Budgeted neighbourhood query: breadth-first walk from one or more seed nodes, stopping at a token budget, returning the files to include as LLM context.

## API

Under the existing synth huma API, read-only:

- `GET /api/graph` — nodes and edges with per-node metrics and community id. Filters in the query (project, kind, type, community, orphans, broken links) are applied server-side; the response is what the page draws.
- `GET /api/graph/report` — counts, hubs, communities with members, orphans, broken links, index gaps.
- `GET /api/graph/node?id=<path>` — one node with content, frontmatter and neighbours by edge kind and provenance.

Node ids are canonical paths (they contain slashes, so they travel in the query, not the route path); never names or e-mails.

## Graph page (SPA)

A view to see the data structure and judge what to cut, delete or restructure. It does not change data; changes still go through synth flows and proposals.

- Renderer: sigma.js with graphology (WebGL, the whole corpus without paging; latest at writing time sigma 4.0.6, graphology 0.26.0, `@react-sigma/core` 6.0.0). Layout (ForceAtlas2 via `graphology-layout-forceatlas2`) runs in the browser: layout is drawing, not business logic. Every metric, community and filter comes from the API.
- Colour by community or type, size by in-degree; `inferred` edges dashed; orphans, broken links and index gaps highlighted.
- Side panel on click: rendered content (react-markdown, already a dependency), frontmatter, neighbours, metrics.
- Report tab: the `GET /api/graph/report` lists, each row opening the node in the graph.

## Use in synth

- **daily-synth `distill_scan`**: receives the cross-project communities as candidate clusters instead of every project's `MEMORY.md`; the LLM confirms or rejects each one. Same JSON Lines output, so `distill_write` is unchanged.
- **taskmine**: communities are offered as candidates for a skill or rule, with their member files as evidence.
- **Broken links and index gaps**: daily-synth proposes fixes (rewrite or drop the `[[slug]]`, add or remove the `MEMORY.md` line).
- **Hubs**: promotion candidates posted as `global/rules` proposals.
- **Context**: condense, intake novelty and hot-cache digest build their LLM input with the budgeted neighbourhood query instead of the whole project.
- **Inferred links**: the LLM suggests missing `[[links]]` between related notes; each becomes a proposal.
- **Run counters**: nodes, broken links, orphans, index gaps per run, so the runs page shows whether the base shrinks or grows.

## Phases

- **A — deterministic graph, no LLM.** `internal/knowgraph` (model, builder, link resolution, storage, incremental rebuild, hubs, orphans, broken links, index gaps), the read-only API, the graph page and report tab. Done when the page shows the real corpus and the report matches a manual spot check.
- **B — clusters.** Communities in the graph and the page; graph-driven `distill_scan`; taskmine candidates; hub promotion and broken-link / index-gap fix proposals; run counters.
- **C — inferred edges and budgeted context.** LLM-suggested links as proposals, shown dashed on the page; budgeted neighbourhood context for condense, intake novelty and hot-cache digest. Done when a daily-synth run uses fewer prompt tokens than the current one on the same corpus with no `lossy` steps added.

## Open decisions

1. Token budget default for the neighbourhood query: set from phase A numbers on the real corpus.
2. Whether hot-cache digest switches to graph-driven input in phase C or stays per project.
