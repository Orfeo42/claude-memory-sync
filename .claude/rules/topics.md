---
paths:
  - "internal/topics/**"
  - "internal/flows/dreamtopics.go"
  - "internal/flows/dreamfacts.go"
---

# Topics and facts

## Topic layer (`internal/topics`)

- `internal/topics` is the topic layer (phase 16, `.docs/16-topics.md`): knowledge is sorted by subject, not by project.
- A topic is one file `layout.Topic(slug)` (`knowledge/topics/<slug>.md`) in the store holding a description, an optional `Parent:` and the store paths of its member notes (`knowledge/projects/<key>/notes/<file>.md`). The `topics/` machine path exists only for the optional agent mirror and is produced by the adapter.
- Entries are not edited, and an entry with no topic is project-only knowledge.
- Topics are not a fixed list: the dream creates, links, merges, re-parents and deletes them in two stages after the per-project changes (`internal/flows/dreamtopics.go`).
- Stage `topics:<project>` (prompt `dream-topics`) runs for projects in scope and projects never sorted.
- Stage `topics:curate` (prompt `dream-topics-curate`) runs when a topic changed.
- Each step is one commit limited to `layout.TopicsDir()` with one change record of kind `topics`, and no fidelity judge.
- `dream.Apply` repaths topic members when an entry is merged, moved or archived.
- The curate step can write `===RELATE: a <=> b===` and `===UNRELATE:` ops.
- A last step `topics:rebuild` re-renders every page and the index (one commit, one change record).

## Topic pages (phase 17)

- Since phase 17 (`.docs/17-knowledge-pages.md`) a topic file is a readable page with `Parent:`, `## Related`, `## Facts`, and the generated `## Sub-topics` and `## Notes` sections.
- `## Related` holds cross links between any two topics, each with a one-line reason, stored on both pages.
- `## Facts` holds statements with their source notes.
- `## Sub-topics` and `## Notes` carry one-line descriptions.
- `layout.TopicsIndex()` (`knowledge/topics/INDEX.md`) is the generated tree of all topics and is never a graph node.
- `topics.Parse` still reads the old `## Entries` format.

## Graph and SPA

- The graph is topic-centred: node kind `topic`, edge kinds `topic` and `parent`.
- Project reference nodes (kind `project`, a view-time overlay) appear only with `projects=true`.
- The graph has `related` edges, and `/api/graph/node` returns a structured `page` for a topic.
- The SPA shows a topic in the side panel of Knowledge, Network: its page, facts with sources, sub-topics, related topics and notes.

## Facts (between curate and rebuild)

- The facts steps run only when the `knowledge_pages` param is `true` (default `false`); when off the dream records one skipped `facts` step and does not advance the facts marker.
- Between curate and rebuild the dream writes the facts (`internal/flows/dreamfacts.go`, deterministic half in `internal/topics/factplan.go` and `facts.go`).
- Step `facts:<slug>` runs per topic, deepest first. It reads only the member notes that are new or changed since `refs/dream/facts-processed` (no marker = every note once), in chunks of 20, and asks the `dream-facts` prompt for a plan:
  - `===FACT: slug===` text, `sources: p, p`, `===END===`
  - `===FACT-SOURCE: slug#n <= p===`
  - `===FACT-REPLACE: slug#n===`…`===END===`
  - `===FACT-DROP: slug#n===`
- A new fact may be added only to the step's own topic, a source must be a note read in that step, and a fact is at most 600 characters.
- The input lists what earlier steps already took from the same notes, so a fact is not repeated on several pages.
- Step `facts:lift:<slug>` (prompt `dream-facts-lift`, parents with at least two children holding facts) moves a fact stated on several sub-topics up to the parent with all sources (`===FACT-LIFT: slug <= child#n, child#n===`).
- Every plan passes the `dream-facts-judge` prompt (`fidelity_model`; answer `OK` or `BLOCK <i>: reason`, anything else fails the step) before it is written.
- Each step is one commit limited to `layout.TopicsDir()` with one change record of kind `facts`.
- The facts marker advances on its own (step `advance_facts_marker`), independent of the dream marker.

## Agent mirror

- The agent mirrors the pages, the index and an embedded protocol file into `<claude dir>/knowledge/` only with `MEMORY_KNOWLEDGE_MIRROR=true` (default off); with it off the agent removes a `knowledge/` folder it created, recognised by its `PROTOCOL.md`. The agent receives the pages as machine paths `topics/<slug>.md` with note links in machine form (`[[projects/<key>/memory/<file>.md]]`), converted by the Claude adapter (`internal/tooladapter/claude/links.go`); the store keeps `[[knowledge/projects/<key>/notes/<file>.md]]`.
- It is download only, never scanned or pushed, note links are rewritten to local paths, and it is untouched while the store has no topics index.
