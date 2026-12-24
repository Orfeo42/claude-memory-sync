# Phase 16 — topics: knowledge sorted by subject

Status: implemented (topic files, dream stages, topic-centred graph). No entry is moved yet; turning topics into skills is phase E.

## Goal

The project (the repository a session ran in) is where an entry was written, not what it is about. Knowledge is sorted by subject: a tool, a programming language, an environment, a practice. The project stays visible as a reference. Knowledge that is true for one repository only has no topic and stays in that project's memory folder, as today.

## Decisions (user, 2026-12-07)

1. The main axis is the topic, not the project. The project is a reference.
2. Topics are not a fixed list. They are created, linked, moved, merged and deleted by the dream, like entries.
3. Project-only knowledge stays in the project memory folder.
4. The graph shows knowledge around topics. Projects are shown, but never as the centre.
6. Knowledge is a hierarchy by generality. A general subject contains more specific ones (physics contains chemistry, which contains biology, which contains medicine), and the more general a topic the more important it is. A single entry, or a fact about one application, is the most specific thing and sits at the bottom. Every topic has a parent up to a few roots; the dream builds the levels upward, creating the general topic when several topics are cases of it.
5. The link to a project is true but it is a location, not knowledge. Every entry gets at least one topic; an entry specific to one application takes the feature, component or business area it is about as its subject, never the repository.

## What a topic is

One file per topic in the canonical repo: `topics/<slug>.md`. The folder is at the top level, next to `archive/`: agents map only `global/**` and `projects/**` to local files, so topics never reach a machine and never change what Claude Code loads. This phase moves no entry.

```markdown
---
name: keycloak
description: Keycloak realms, clients, tokens and the admin API
metadata:
  type: topic
---

Parent: [[identity]]

## Entries

- projects/HOME-dev-app/memory/keycloak-init-timeout.md
- projects/HOME-dev-lib/memory/m2m-audience-mapper.md
```

- `<slug>` is lower-case letters, digits and `-`, and equals `name`.
- `Parent:` is optional and names one other topic. A topic cannot be its own ancestor.
- `## Entries` lists canonical paths of memory entries, sorted, one per line. An entry can be in several topics. The topic file is the only place that records membership: entries are not edited, so no machine sees churn.
- A topic may have no entries when it groups other topics. A topic with neither entries nor child topics is deleted by code at the end of the step that emptied it, and the deletion cascades upward.

## How the dream manages topics

Two stages in the `dream` flow, after the per-project changes and before the index check. Neither goes through the fidelity judge: no knowledge is rewritten or removed.

### `topics:<project>` — sort a project's entries

Runs for a project that the run already looks at, and for any project with at least one entry that is in no topic. One model call (`dream-topics` prompt). The model sees every existing topic (slug, description, parent, number of entries) and, for the project, each entry's file name, name, type, description and current topics. It answers:

```text
===TOPIC: <slug>===
<one-line description>
===END===
===LINK: <file>.md => <slug>===
===UNLINK: <file>.md => <slug>===
NOTHING
```

`===TOPIC:` creates a topic or replaces the description of an existing one. The prompt requires reuse of an existing topic before a new one, and a topic for every entry. Projects are processed one after the other, so a topic created for one project is visible to the next.

### `topics:curate` — keep the set of topics in order

This step builds and maintains the hierarchy: a parent for every topic up to at most about seven roots, a new general topic where several topics are cases of one subject, entries at the most specific topic that fits, duplicates merged, single-entry topics absorbed.

One model call (`dream-topics-curate` prompt) when any topic changed in this run or since the marker, or while there are more than seven root topics. The model sees every topic with its description, parent and member entries (path, name, description). It answers:

```text
===TOPIC: <slug>===
<one-line description>
===END===
===TOPIC-MERGE: <keep> <= <other>, <another>===
===TOPIC-PARENT: <slug> => <parent>===
===TOPIC-PARENT: <slug> => none===
===RELINK: <entry path> : <from> => <to>===
NOTHING
```

A split is a new `===TOPIC:` plus `===RELINK:` lines. A merge moves the members and the children of the merged topics to the kept one.

### Checks

Slug format; a link, unlink or relink names an existing entry and an existing topic (or one created in the same answer); a parent exists and makes no cycle; a merge keeps a topic that exists; descriptions pass the secret and hidden-character guards. A line that fails is rejected and reported; the rest applies.

### Commits, records, undo

Each stage step is one commit limited to `topics/`, with one change record of kind `topics` (summary: counts of topics created, merged, deleted and of entries linked and unlinked). Undo is the revert of that commit; when a topic page conflicts, the revert merges that page without the old `## Facts` section (`topics.WithoutFacts`), see "Facts removed" in `.docs/17-knowledge-pages.md` for the limits.

### Entries that change path

When the dream merges, moves or archives an entry, the topic files that list the old path are updated in the same commit: the path is replaced by the surviving entry's path, or removed for an archive. Intake does not know topics; a path that no longer exists is dropped by the next `topics:<project>` step of that project.

## Graph

- New node kind `topic` and edge kinds `topic` (topic → entry) and `parent` (topic → parent topic).
- The server computes the hierarchy facts: a topic's `depth` (steps to its root), `total` (distinct entries in its subtree) and `children`; an entry's `depth` is one below its deepest topic. The report lists the topics as a tree, with the number of roots and the largest depth.
- The page draws a radial tree, not a force layout: roots in the centre, each level one ring further out, a topic's angular span proportional to what is beneath it, entries around their deepest topic, everything that is not in the tree on an outer ring. A topic's size comes from `total`. Selecting a topic highlights its whole subtree.
- The default view is topics with their entries. `MEMORY.md` index nodes and their edges are not part of the default view; the index gaps stay in the report.
- A memory node keeps its `project` and gets `topics`, the slugs it is a member of.
- Project reference nodes (kind `project`, id `projects/<key>`, edge kind `project` to each of the project's entries) are added only when the request asks for them (`projects=true`). They are a view-time overlay: never stored, never counted, never part of degrees. The page leaves them out of the layout, puts them on an outer ring with their name, and draws a project's edges only while that project or one of its entries is selected.
- Report: topics with their entry counts, entries without a topic per project.

## Later

A topic that is large and stable is the unit that becomes a topic skill or a path-scoped rule, which is what changes what Claude Code loads. That is phase E, now driven by topics.

## Build order

1. `internal/topics`: file format, plan contracts, checks, apply. Change kind `topics`.
2. Entry path changes update topics (`internal/dream`).
3. The two flow stages and prompts (`internal/flows`).
4. Graph model and API (`internal/knowgraph`).
5. Graph page (`web/`).
