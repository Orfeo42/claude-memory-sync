---
paths:
  - "internal/dream/**"
  - "internal/archive/**"
  - "internal/changeundo/**"
  - "internal/changes/**"
  - "internal/flows/dream.go"
---

# Dream flow

`internal/archive` moves a forgotten entry to `archive/projects/<key>/memory/` with a header carrying reason and content hash (agents never map `archive/**` to local files); intake's `drop_archived` step drops client candidates byte-identical to an archived entry so an unsynced machine cannot bring one back. `internal/changeundo` undoes a recorded change under the lock (`workrepo.Revert` = `git revert`, push, mark undone; a conflicting revert is refused), served at `/api/changes`, `/api/changes/{id}`, `/api/changes/{id}/undo`. `internal/dream` holds the deterministic half of the **dream** flow (phase 15 D, "Phase D as built" in `.docs/15-knowledge-schema.md`): the text plan contract (`===MERGE: keep.md <= a.md===`…`===END===`, `===REWRITE: x.md===`…`===END===`, `===MERGE-INTO: x.md => <project>===`…`===END===` (merge with the same-name entry of another project, into that project), `===MOVE: x.md => <project>===`, `===ARCHIVE: y.md superseded z.md|expired|lifted global/rules/r.md===`), plan validation (one change per file, guardrails, `feedback` entries archived only as `lifted`, existing references and move targets), `Apply` (one change on the working tree, `[[link]]` rewrite, index rebuild, the paths to commit), the scope of a run (projects changed since `refs/dream/last-processed` in `canonical.git` plus graph neighbours and projects cited by changed rules; no marker = whole base), and the archive cap. The flow in `internal/flows/dream.go` asks the `dream-plan` prompt per project, adds the graph's unused entries as `unused` archives without a model call, lets the `dream-fidelity` judge block single changes, then writes and commits each change under the lock (`workrepo.CommitPaths`, one commit limited to its paths), records it in `internal/changes` (a failed record reverts the commit), pushes, and advances the marker only when no project failed.
