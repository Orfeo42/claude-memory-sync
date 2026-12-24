---
paths:
  - "internal/lift/**"
  - "internal/flows/dreamrules.go"
  - "internal/dream/rulesretry.go"
---

# Rules stage (lift)

## Purpose and flow

- `internal/lift` is the deterministic half of the dream's **rules** stage (`internal/flows/dreamrules.go`).
- The stage turns notes into global skills and path-scoped rules, the only forms of knowledge sessions reliably use.
- It runs after the topics are curated, as step `rules:<slug>` per topic.
- Each step reads the member notes that are new or changed since `refs/dream/rules-processed`, in chunks of 20.
- The `dream-rules-select` prompt (`fidelity_model`) picks at most 5 related files from the catalogue of the store's rules and skills (`layout.RulesDir()`, `layout.Skill(name)`, i.e. `knowledge/rules/*.md` and `knowledge/skills/*/skill.md`).
- The `dream-rules` prompt is then asked for a plan:
  - `===SKILL: name===`…`===END===` plus `sources: p, p` (the notes the text was drawn from) and an optional `covers: p` (the notes it fully replaces, which are archived)
  - `===RULE: file.md===`… (the rule body uses the neutral frontmatter: `applies_to`, not `paths`; the dream-rules prompt names no store path)
  - `===COVERED: <store rule or skill path> <= p, p===`
  - `NOTHING`

## Deciding each operation (`lift.Decide`)

- **apply**: a new skill, a new rule with `applies_to:` frontmatter, any change to an existing file, or `COVERED`.
- **review**: only a new rule without `applies_to:` or a rule losing its `applies_to:`, since those load in every session.
- **reject**: a new file whose notes come from fewer than two projects, unknown or reused notes, bad names, secrets, hidden characters.
- Every operation that is not rejected passes the `dream-rules-judge` prompt (`OK` or `BLOCK <i>: reason`).
- A blocked operation gets one correction through the `dream-rules-fix` prompt and one more judge call before it is dropped.
- An unparseable plan gets one retry.
- An operation whose target has a proposal in status `pending` or `approved` is neither written nor proposed (`waiting`).

## Applying and reviewing

- An applied operation is one commit and one change record of kind `lifted`: `lift.Apply` writes the file and archives the covered notes with reason `lifted`, then links in every project follow the rule or skill that covers the note (done inside `archive.Move`, see `dream.md`), and the changed files are among its paths.
- A review operation becomes a proposal (`source_flow` `dream`) on the Inbox page and is counted as `rules_review` in the run summary that `internal/notify` sends.
- A review proposal carries `base_sha256` for its file (`pipeline.File.BaseSHA256`: the content hash of the target when the proposal was written, or `absent`).
- A review proposal also carries the reason it needs a decision (the rule would load in every session, or the change removes its paths).
- `proposalapply` refuses to apply a proposal whose target changed since (`target changed since the proposal was written: <path>`).

## Marker and retry

- The rules marker advances whenever the scan succeeded (step `advance_rules_marker`).
- Topics whose step failed or had a waiting operation are kept in `rules-retry.json` beside the lock file (`internal/dream/rulesretry.go`) and are processed again with all their notes on the next run.
