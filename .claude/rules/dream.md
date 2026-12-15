---
paths:
  - "internal/dream/**"
  - "internal/archive/**"
  - "internal/changeundo/**"
  - "internal/changes/**"
  - "internal/flows/dream.go"
---

# Dream flow

## Archive and undo

- `internal/archive` moves a forgotten entry to `layout.ArchivedNote(project, file)` (`knowledge/archive/projects/<key>/notes/<file>`) with a header carrying reason and content hash. Agents never map `archive/**` to local files.
- Intake's `drop_archived` step drops client candidates byte-identical to an archived entry, so an unsynced machine cannot bring one back.
- `internal/changeundo` undoes a recorded change under the lock (`workrepo.Revert` = `git revert`, push, mark undone; a conflicting revert is refused). It is served at `/api/changes`, `/api/changes/{id}`, `/api/changes/{id}/undo`.

## Deterministic half (`internal/dream`)

- `internal/dream` holds the deterministic half of the **dream** flow (phase 15 D, "Phase D as built" in `.docs/15-knowledge-schema.md`).
- The text plan contract:
  - `===MERGE: keep.md <= a.md===`…`===END===`
  - `===REWRITE: x.md===`…`===END===`
  - `===MERGE-INTO: x.md => <project>===`…`===END===` (merge with the same-name entry of another project, into that project)
  - `===MOVE: x.md => <project>===`
  - `===ARCHIVE: y.md superseded z.md|expired|lifted <store rule or skill path>===` (the lifted reference must be under `layout.RulesDir()` or `layout.SkillsDir()`)
- Plan validation covers one change per file, guardrails, `feedback` entries archived only as `lifted`, and existing references and move targets.
- `Apply` performs one change on the working tree: `[[link]]` rewrite and the paths to commit. There is no notes index to rebuild: the store keeps none (`.claude/rules/store.md`), and note file names reserved by a tool (`ReservesNoteFile`, Claude: `MEMORY.md`) are refused by plan validation.
- The scope of a run is the projects whose notes (`layout.KindNote` paths) changed since `refs/dream/last-processed` in `canonical.git`, plus graph neighbours and projects cited by changed rules; no marker = whole base.
- The archive cap is also part of this package.

## The flow (`internal/flows/dream.go`)

- It asks the `dream-plan` prompt per project.
- The three markers (`refs/dream/last-processed`, `facts-processed`, `rules-processed`, listed by `dream.MarkerRefs`) are refs of `canonical.git`; `internal/storemigrate` repoints them when it moves the store.
- It adds the graph's unused entries as `unused` archives without a model call.
- The `dream-fidelity` judge can block single changes.
- It then writes and commits each change under the lock (`workrepo.CommitPaths`, one commit limited to its paths), records it in `internal/changes` (a failed record reverts the commit), and pushes.
- It advances the marker only when no project failed.
