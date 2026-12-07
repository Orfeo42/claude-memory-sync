# Phase 16 — topics: knowledge sorted by subject

Status: implemented (topic files, dream stages, topic-centred graph). No entry is moved yet; turning topics into skills is phase E.

## Goal

The project (the repository a session ran in) is where an entry was written, not what it is about. Knowledge is sorted by subject: a tool, a programming language, an environment, a practice. The project stays visible as a reference. Knowledge that is true for one repository only has no topic and stays in that project's memory folder, as today.

## Decisions (user, 2026-12-07)

1. The main axis is the topic, not the project. The project is a reference.
2. Topics are not a fixed list. They are created, linked, moved, merged and deleted by the dream, like entries.
3. Project-only knowledge stays in the project memory folder.
4. The graph shows knowledge around topics. Projects are shown, but never as the centre.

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
- A topic with no entries is deleted by code at the end of the step that emptied it.

## How the dream manages topics

Two stages in the `dream` flow, after the per-project changes and before the index check. Neither goes through the fidelity judge: no knowledge is rewritten or removed.

### `topics:<project>` — sort a project's entries

Runs for a project that the run already looks at, and for any project with entries of which none is in a topic (never sorted). One model call (`dream-topics` prompt). The model sees every existing topic (slug, description, parent, number of entries) and, for the project, each entry's file name, name, type, description and current topics. It answers:

```text
===TOPIC: <slug>===
<one-line description>
===END===
===LINK: <file>.md => <slug>===
===UNLINK: <file>.md => <slug>===
NOTHING
```

`===TOPIC:` creates a topic or replaces the description of an existing one. The prompt requires reuse of an existing topic before a new one, and leaves project-only entries without a topic. Projects are processed one after the other, so a topic created for one project is visible to the next.

### `topics:curate` — keep the set of topics in order

One model call (`dream-topics-curate` prompt) when any topic changed in this run or since the marker. The model sees every topic with its description, parent and member entries (path, name, description). It answers:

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

Each stage step is one commit limited to `topics/`, with one change record of kind `topics` (summary: counts of topics created, merged, deleted and of entries linked and unlinked). Undo is the usual revert of that commit.

### Entries that change path

When the dream merges, moves or archives an entry, the topic files that list the old path are updated in the same commit: the path is replaced by the surviving entry's path, or removed for an archive. Intake does not know topics; a path that no longer exists is dropped by the next `topics:<project>` step of that project.

## Graph

- New node kind `topic` and edge kinds `topic` (topic → entry) and `parent` (topic → parent topic).
- The default view is topics with their entries. `MEMORY.md` index nodes and their edges are not part of the default view; the index gaps stay in the report.
- A memory node keeps its `project` and gets `topics`, the slugs it is a member of.
- Project reference nodes (kind `project`, id `projects/<key>`, edge kind `project` to each of the project's entries) are added only when the request asks for them (`projects=true`). They are a view-time overlay: never stored, never counted, never part of degrees. The page draws them small and muted with weak edges, so they do not shape the layout; entries without a topic stay visible next to their project's reference.
- Report: topics with their entry counts, entries without a topic per project.

## Later

A topic that is large and stable is the unit that becomes a topic skill or a path-scoped rule, which is what changes what Claude Code loads. That is phase E, now driven by topics.

## Build order

1. `internal/topics`: file format, plan contracts, checks, apply. Change kind `topics`.
2. Entry path changes update topics (`internal/dream`).
3. The two flow stages and prompts (`internal/flows`).
4. Graph model and API (`internal/knowgraph`).
5. Graph page (`web/`).
