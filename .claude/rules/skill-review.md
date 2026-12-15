---
paths:
  - "internal/skillreview/**"
  - "internal/flows/dreamskills.go"
  - "internal/dream/skillsreview.go"
  - "internal/flows/prompts/dream-skills-*.md"
---

# Skills review stage

## Purpose and flow

- `internal/skillreview` is the deterministic half of the dream's **skills review** stage (`internal/flows/dreamskills.go`), which compares the store's skills (`knowledge/skills/<name>/skill.md`) with each other and suggests merging, splitting, generalising or retiring them.
- The stage only creates proposals. It never commits to the knowledge base, so it takes no lock and holds no marker.
- It runs after the rules stage and before `topics:rebuild`. A failed step leaves the run `partial` and does not stop the dream.
- Step `skills:review` runs at most once every `skill_review_days` (param, default 7); the time of the last review is kept in `skills-review.json` beside the lock file (`internal/dream/skillsreview.go`). A younger review marks the step skipped.
- The `dream-skills-review` prompt (`synth_model`) reads the catalogue (`skillreview.Catalogue`: name, uses over 90 days, lines, extra files, description) and answers with a plan:
  - `===MERGE: keep <= a, b===` reason `===END===`
  - `===SPLIT: name===`, `===GENERALISE: name===`, `===RETIRE: name===`, each with a reason body
  - `NOTHING`
- An unparseable plan gets one retry; a second failure fails the step and the review time is not saved.

## Hard checks (`skillreview.Check`)

- Unknown skill names, a skill named by two candidates, and a skill whose `layout.Skill(name)` file has a proposal in status `pending` or `approved` are rejected.
- A skill with files besides `skill.md` is never merged away or retired.
- Retire needs usage data that covers the whole 90-day window (`usage.Totals.Covers`), 0 uses, and a file first committed at least `RetireMinAgeDays` (90) ago.
- At most 5 candidates are accepted per run.

## Rewrite, judge, proposal

- Each accepted candidate is its own step `skills:<action>:<name>`.
- Retire needs no rewrite. The other actions ask the `dream-skills-rewrite` prompt (`synth_model`) for `===SKILL: name===`…`===END===` blocks holding the complete new files.
- `skillreview.Resolve` checks the answer: merge returns exactly the kept skill, generalise the same skill with changed content, or one skill under a new valid name, in which case the old one is deleted (only for a skill with no files besides `skill.md`), split the original name plus new valid names; every file passes `lift.CheckSkillContent`.
- Every change, retire included, passes the `dream-skills-judge` prompt (`fidelity_model`; `OK` or `BLOCK: reason`, anything else fails the step).
- A change that passes becomes ONE proposal (`source_flow` `dream`): the leading skill's file first, then other written files, then deletions (`pipeline.File.Delete`), each with `base_sha256`.
- The proposal carries a reason (`skillreview.Reason`) and a note per file (`skillreview.Notes`).
- Run counters: `skills_proposed`, `skills_blocked`, `skills_rejected`, `skills_plan_retries`.
