---
paths:
  - "internal/dream/**"
  - "internal/archive/**"
  - "internal/storelinks/**"
  - "internal/notelinks/**"
  - "internal/changeundo/**"
  - "internal/changes/**"
  - "internal/flows/dream.go"
---

# Dream flow

## Archive and undo

- `internal/archive` moves a forgotten entry to `layout.ArchivedNote(project, file)` (`knowledge/archive/projects/<key>/notes/<file>`) with a header carrying reason and content hash. Agents never map `archive/**` to local files.
- Links follow a removed file in the same commit, in all projects: `archive.Move` returns the paths whose links changed, and they join the commit and the change record of the operation (`dream.Apply` archive, `lift.Apply`). The replacement is the rule or skill in `Detail` for `lifted`, the note named in `Detail` (same project) for `superseded` and `duplicate`, and nothing for `expired` and `unused`. `dream.Apply` does the same for merge (absorbed and old kept names to the kept note), merge into another project (source names to the target note) and rewrite (old names to the same note); a move changes no link. The dream run keeps the replacements of every committed and recorded change (`Applied.Replaced`) and applies them again (`ApplyOptions.Earlier`) when a later merge, rewrite or lifted rule or skill writes content.
- Intake also looks up the archive: its `links` step applies the run's own replacements and then `archive.Replacements` (every archived note whose record has a target, except names that more than one record holds), so a link that arrives after its target was archived follows the same file; `expired` and `unused` records have no target, so such a link stays visibly broken.
- Accepted limits: links are not followed when the proposal clean-up removes a note cited as skill evidence, when intake changes only the `name:` of a note, or when a link arrives after the run in which its target was merged by Dream or renamed, merged or covered by intake (only archived notes leave a lasting record); a link update in a rule, skill or agent makes a pending proposal for that file fail with "target changed", like any other edit; a removed note whose name is also the file name of another live note as close or closer keeps its links unchanged; and a note moved or merged into another project while a rule, skill or agent has the same name leaves links that now mean that file. The list with possible fixes is GitHub issue #14.
- `internal/storelinks` is the one owner of link resolution and of links following a removed file (`Follow`): a link turns into its plain visible text only when nothing replaces the file (or it would link to itself), and a replacement that cannot be named without ambiguity leaves the link as it was, normally visibly broken.
- Links inside code fences and inline code and links to other files are untouched, and a link is left unchanged while a live file with that name or file name is as close to it as the removed file was, or closer (own project, then files outside any project, then other projects). Link syntax and its recognition live in `internal/notelinks`, shared with `internal/knowgraph`.
- Intake's `drop_archived` step drops client candidates that are the same note as an archived entry (equal apart from the `updated` date) and carry no date later than it, so an unsynced machine cannot bring one back; the baseline is the `updated` of the archived body, or the archive time when it has none. A same-text candidate with a later date was stated again after the archived version and goes to the judge.
- `internal/changeundo` undoes a recorded change under the lock (`workrepo.RevertIgnoring` = `git revert`, push, mark undone; a conflicting revert is refused, except that a conflicting topic page is merged again with the old `## Facts` section taken out of all three versions (`topics.WithoutFacts`) and the revert is committed when that merge is clean; a page that the change created (unless git pairs it with an older page) or that was deleted since is not merged, so that conflict is refused). It is served at `/api/changes`, `/api/changes/{id}`, `/api/changes/{id}/undo`.

## Deterministic half (`internal/dream`)

- `internal/dream` holds the deterministic half of the **dream** flow (phase 15 D, "Phase D as built" in issue #43).
- The text plan contract:
  - `===MERGE: keep.md <= a.md===`…`===END===`
  - `===REWRITE: x.md===`…`===END===`
  - `===MERGE-INTO: x.md => <project>===`…`===END===` (merge with the same-name entry of another project, into that project)
  - `===MOVE: x.md => <project>===`
  - `===ARCHIVE: y.md superseded z.md|expired|lifted <store rule or skill path>===` (the lifted reference must be under `layout.RulesDir()` or `layout.SkillsDir()`)
- Plan validation covers one change per file, guardrails, a `feedback` entry archived only as `lifted`, or as `superseded` by a later `feedback` entry, an unknown-type entry only as `lifted`, and existing references and move targets. A `superseded` archive also needs both notes to have an `updated` date, with the replacement's strictly later (`replacement is not newer`).
- `SetDates` sets the `updated` date of new content, so the model's value is not kept (except in a header `SetUpdated` cannot edit, see `store.md`): a merge gets the newest date of the kept and absorbed notes, a rewrite the date of its note, a merge into another project the newest of the two notes; a combined note has a date only when every part has one (`frontmatter.Newest`), otherwise the key is removed, and the model never sets it. The flow calls it after validation and before the judge; moves and archives have no content. A merge keeps every fact, except that the later of two different values for the same thing replaces the older one when both notes are dated and neither is of type `feedback` or `unknown` (only the two prompts say so, no code checks it).
- `Apply` performs one change on the working tree: `[[link]]` rewrite and the paths to commit. There is no notes index to rebuild: the store keeps none (`.claude/rules/store.md`), and note file names reserved by a tool (`ReservesNoteFile`, Claude: `MEMORY.md`) are refused by plan validation.
- The scope of a run is the projects whose notes (`layout.KindNote` paths) changed since `refs/dream/last-processed` in `canonical.git`, plus graph neighbours and projects cited by changed rules; no marker = whole base.
- The archive cap is also part of this package.

## The flow (`internal/flows/dream.go`)

- On a store that is not empty it first runs `refresh_topics` (`dreamTopicsRebuild` in `internal/flows/dreamtopics.go`), which re-renders the topic pages and their index in a commit and change record of its own, so page updates left over from before the run do not end up in later changes. A failed refresh does not stop the run; the next topic write then carries those updates.
- It asks the `dream-plan` prompt per project.
- The two markers (`refs/dream/last-processed`, `rules-processed`, listed by `dream.MarkerRefs`) are refs of `canonical.git`; `internal/storemigrate` repoints them when it moves the store; a marker is not always an ancestor of `main`, so the `ensure_work` step fetches the marker refs into the work clone (`workrepo.FetchRefs`) before any diff against them.
- It adds the graph's unused entries as `unused` archives without a model call.
- The `dream-fidelity` judge can block single changes.
- It then writes and commits each change under the lock (`workrepo.CommitPaths`, one commit limited to its paths), records it in `internal/changes` (a failed record reverts the commit), and pushes.
- It advances the marker only when no project failed.
