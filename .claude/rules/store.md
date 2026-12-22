---
paths:
  - "internal/layout/**"
  - "internal/machinelayout/**"
  - "internal/tooladapter/**"
  - "internal/machinestore/**"
  - "internal/storemigrate/**"
---

# Tool-neutral store and namespaces

Design record: `.docs/18-tool-neutral-store.md`.

## Two namespaces

- The **store** is `canonical.git` and its work tree. Its paths are spelled only by `internal/layout`: `knowledge/instructions/main.md`, `knowledge/rules/<file>.md`, `knowledge/skills/<name>/skill.md`, `knowledge/agents/<file>.md`, `knowledge/projects/<key>/notes/<file>.md`, `knowledge/topics/<slug>.md` and `INDEX.md`, `knowledge/archive/projects/<key>/notes/<file>.md`, `plain/<root>/<rel>`, and the root file `sync.yaml`.
- The **machine namespace** is what agents send and receive: `global/...`, `projects/<key>/memory/...`, `roots/<name>/...`, `topics/...`. Only `internal/machinelayout` spells it. It is also the namespace of `usage.json` keys, `deletions.json` records, the server sync lists (`sync_include` / `sync_exclude`), `sync.yaml` of a machine and the machine repositories under `clients/`.
- Code that means a store path calls `layout`; code that means a machine path calls `machinelayout`. Never write a store or machine path as a literal outside those two packages (and their tests). `layout.Classify(path)` returns the `Place` (kind, project, name, file) of a store path.
- A function name says which namespace it works in: `MachineConfigAreas` (intake, machine) versus `layout.ConfigAreas` (store), `MachinePathToStorePath`, `StorePathToMachinePath`.

## Frontmatter and adapters

- `internal/frontmatter` is the only frontmatter reader. Neutral keys: `name`, `description`, `type`, `applies_to` (rules only). Tool-only keys live under `extra.<tool>`. A document with top-level `metadata` or `paths` is rejected (`ErrToolShaped`; guardrails answer `ErrToolShapedFrontmatter`). Never read tool-shaped keys outside an adapter.
- `internal/tooladapter.Adapter` (`Tool`, `ToKnowledge`, `FromKnowledge`, `ToKnowledgePath`, `FromKnowledgePath`, `ReservesNoteFile`, `DerivedFile`) is the only code that knows a tool's paths and frontmatter. `internal/tooladapter/claude` is the only implementation. Adapters are registered in `internal/tooladapter/supported` (`supported.Registry()`), the only place to add one.
- The store keeps no notes index. The Claude adapter derives a `MEMORY.md` stub per project on the way out and drops the machine's own on the way in. `DerivedFile(toolPath)` returns the file a tool expects at a path whose content is derived and never stored (Claude: the notes index of any project), `machinestore.Converter.DerivedMachineFile` routes it by root kind; `ReservesNoteFile` names the note files a tool owns; `guardrails.NormalizeFilename` and `ops` refuse them.
- Skill file name in the store is `skill.md` (`layout.SkillFileName()`); on a Claude machine it is `SKILL.md` (`machinelayout.SkillFileName()`).
- The Claude adapter rewrites a `metadata` item to block form, on the way in and on the way out (before the store type is written into it; on the way out only when the entry has a top-level `type`), for one shape only: a non-empty flow mapping wholly on the `metadata:` line, the item being that single line, with only scalar keys and values and no comment, anchor, alias or tag; a key without a value, and a quoted value holding a non-printable character, also disqualify it. Every other shape, nested collections included, is left as it is, as is an allowlisted one whose block form would not parse back to the same values. A flow mapping or other non-block shape left that way gets the store type as one top-level `type:` line next to it, whether or not the type changed; an ordinary block mapping takes it inside the block. The store is the authority on the type: on the way in, a non-empty top-level `type` wins over a nested one, becomes the neutral `type` and never goes under `extra.claude` (further top-level `type` lines are dropped), while the metadata item is kept there unchanged; a file whose only type is in `metadata` takes that one. On the way out, a `type` line under `extra.claude` is dropped when the entry has a top-level `type`. Keys and values keep their order and values; a quoted scalar may be requoted. `storemigrate.Renormalize` rewrites an existing entry of the allowlisted shape under `extra.claude` when metadata holds more than the type and agrees with the top-level type (or has none); it reports as lossy, and leaves untouched, an entry whose metadata holds only the type (the conversion drops `extra`), whose allowlisted metadata type differs from the top-level one, with `type: unknown` next to a mapping without a type such as `{a: b}` (the `unknown` is dropped), or with a `type` line under `extra.claude` next to a top-level `type`, although the machine file rendered from either has one type only, the top-level one, inside the block.

## Conversion edges

- `internal/machinestore.Converter` routes by the kind of the root a machine path belongs to (`plain` is copied to `plain/<root>/<rel>`, other kinds go to their adapter; no adapter is `ErrUnmanagedPath`).
- Intake edge (machine to store): `intake.Scan` matches the server lists in machine terms and records the store path of each candidate; merge, restore and the note flow write converted entries; `intake.CandidateReader.StoreContent` reads a candidate in store form.
- Read edge (store to machine): `internal/syncapi/render.go` renders a store commit into machine files, cached per commit. `usage.Load` translates machine keys to store paths while aggregating.
- Nothing else converts. Flows, library, graph, topics, proposals and the archive see store paths only.

## Migration (`internal/storemigrate`)

- `PlanTree` classifies the old tree (legacy first segments `global`, `projects`, `topics`, `roots`, `archive`), `verifyRoundTrip` renders the plan back and compares it byte for byte with the old machine files, `Apply` commits once under the canonical lock and moves the dream markers (a marker at an older commit becomes a parentless commit that `main` does not reach, so the dream flow fetches the marker refs into the work clone with `workrepo.FetchRefs` before diffing), `Apply` plans from the canonical head of `main`, never from the work clone, so a work clone with unpushed commits blocks only a pending migration (`ErrUnpushedWork`); `Revert` undoes it only while the migration commit is still the head of `main`.
- An archive file keeps its header; only the `detail:` value changes when it is an old-layout machine path the converter places (a lifted note's rule or skill path): it becomes the store path. A bare note file name, free text, an empty value or an unplaceable path stays, and the other header lines and the `sha256:` line are kept. A store migrated earlier keeps old paths in its headers and is not reported pending because of them.
- Saved refs live under `refs/migrations/store-layout/`: `pre-main` and one per dream marker. A file no adapter places is "unplaced": it stays untouched and does not make the plan pending.
- It runs at synth start-up (`cmd/synth/storemigrate.go`) and through `memoryctl store-migrate` with one of `--dry-run`, `--apply`, `--revert`. The sync API answers 503 for a store whose plan is pending (`syncapi.ErrStoreNotMigrated`).
- `storemigrate.Renormalize` runs at synth start-up right after `Apply`: it converts every store entry to its machine file and back through the adapter and rewrites the entries whose conversion changed in one commit `store: renormalize through tool adapters`; an entry is rewritten only when the new content is a fixpoint (rendering and converting it again gives it byte for byte), and `frontmatter.Extends` holds (the body is identical and every frontmatter key of the old content survives with the same value, so a rewrite only adds information); a non-fixpoint is reported as unstable and a lossy one as lossy, both left untouched, and a failure of the pass is logged at start-up without stopping it, a run that finds nothing to rewrite makes no commit, so it is idempotent and lets the store converge whenever an adapter improves.
- Test the migration against real git repositories in `t.TempDir()` with a legacy fixture; a new adapter or layout change needs a round-trip test.
