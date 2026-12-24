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
- Archiving a note never leaves links to it: `archive.Move(workDir, record)` itself rewrites the `[[link]]` of every other note of the project and returns their paths, which join the commit and the change record of the operation (`dream.Apply` archive, `lift.Apply`).
- A link to a note archived as `superseded` or `duplicate` whose `Detail` names a note file that exists in the same project is retargeted to that note (label and anchor kept; a note that would link to itself is unlinked); every other reason, or a missing replacement, turns the link into its plain visible text.
- Links inside code fences and inline code, links to other notes and notes of other projects are untouched, and a live note with the same slug keeps its links. Link syntax and its recognition live in `internal/notelinks`, shared with `internal/knowgraph`.
- `archive.RewriteAllLinks` applies the same rewrite to every archive record of the store; the dream flow runs it as the step `unlink_archived` before `replay`, commits `dream: unlink archived notes` and records one change of kind `rewritten` only when something changed.
- Intake's `drop_archived` step drops client candidates byte-identical to an archived entry, so an unsynced machine cannot bring one back.
- `internal/changeundo` undoes a recorded change under the lock (`workrepo.RevertIgnoring` = `git revert`, push, mark undone; a conflicting revert is refused, except that a conflicting topic page is merged again with the old `## Facts` section taken out of all three versions (`topics.WithoutFacts`) and the revert is committed when that merge is clean; a page that the change created (unless git pairs it with an older page) or that was deleted since is not merged, so that conflict is refused). It is served at `/api/changes`, `/api/changes/{id}`, `/api/changes/{id}/undo`.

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

- On a store that is not empty it first runs `refresh_topics` (`dreamTopicsRebuild` in `internal/flows/dreamtopics.go`), which re-renders the topic pages and their index in a commit and change record of its own, so page updates left over from before the run do not end up in later changes. A failed refresh does not stop the run; the next topic write then carries those updates.
- It then runs `unlink_archived` (`internal/flows/dreamunlink.go`) under the lock, which removes links to already archived notes.
- It asks the `dream-plan` prompt per project.
- The two markers (`refs/dream/last-processed`, `rules-processed`, listed by `dream.MarkerRefs`) are refs of `canonical.git`; `internal/storemigrate` repoints them when it moves the store; a marker is not always an ancestor of `main`, so the `ensure_work` step fetches the marker refs into the work clone (`workrepo.FetchRefs`) before any diff against them.
- It adds the graph's unused entries as `unused` archives without a model call.
- The `dream-fidelity` judge can block single changes.
- It then writes and commits each change under the lock (`workrepo.CommitPaths`, one commit limited to its paths), records it in `internal/changes` (a failed record reverts the commit), and pushes.
- It advances the marker only when no project failed.
