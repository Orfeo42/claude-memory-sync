# Phase 18 — tool-neutral store

Status: built. Builds on phase 8 (git-native sync, `.docs/08-git-native-sync.md`) and phases 14 to 17 (graph, dream, topics, knowledge pages), whose flows now work on the layout described here.

## Goal

The knowledge base the server keeps in `canonical.git` (the "store") describes knowledge, not one tool's folder. Before, the store copied the Claude Code layout (`global/CLAUDE.md`, `global/skills/<name>/SKILL.md`, `projects/<key>/memory/*.md` with a `MEMORY.md` index, `metadata.type` and `paths:` in the frontmatter). Anything that was not Claude Code would have had to imitate that layout.

Now the store has its own layout and its own neutral frontmatter. A tool-specific adapter translates between a machine's files and the store at the two edges where machine files enter and leave the server. The Claude adapter is the only adapter today; a second tool is added by writing one more adapter (see "Adding a tool"), not by changing the flows.

Not changed: the agent, the wire format (`internal/syncwire`), the machine repositories under `clients/`, and what a machine sees. A Claude machine still gets `CLAUDE.md`, `rules/`, `skills/<name>/SKILL.md` and `projects/<slug>/memory/` with `MEMORY.md`.

## The two namespaces

| Thing | Namespace | Owner |
|---|---|---|
| Paths in a request or response of the sync API, in `clients/<machine>.git`, in `manifest.json` | machine | `internal/machinelayout` |
| `usage.json` keys, `deletions.json` records, the server sync lists `sync_include` / `sync_exclude`, `sync.yaml` of a machine | machine | `internal/machinelayout`, `internal/synclist` |
| Intake candidates (`ConfigCandidate.Path`, `MemoryCandidate.Path`) | machine, with the store path beside them (`StorePath`) | `internal/intake` |
| Everything in `canonical.git` and its work tree: rules, skills, notes, topics, archive, proposals' `target_path`, change records, graph node ids, library paths | store | `internal/layout` |
| Dream markers (`refs/dream/*`), saved migration refs | store (refs of `canonical.git`) | `internal/dream`, `internal/storemigrate` |

`internal/layout` is the only package that spells a store path. `internal/machinelayout` is the only package that spells a machine path. Code that means a store path calls `layout`; code that means a machine path calls `machinelayout`; the only code that knows both is an adapter, `internal/machinestore` and `internal/storemigrate`.

The machine namespace keeps its shape: `global/...`, `projects/<key>/memory/...`, `roots/<name>/...`, `topics/...`. It is the contract with agents, and it is what the server sync lists are written in.

## Store layout

```text
knowledge/
  instructions/main.md
  rules/<file>.md
  skills/<name>/skill.md          plus any other file of the skill
  agents/<file>.md
  projects/<key>/notes/<file>.md
  topics/<slug>.md
  topics/INDEX.md
  archive/projects/<key>/notes/<file>.md
plain/<root>/<relative path>
sync.yaml                         server sync lists (root file)
```

- `knowledge/instructions/main.md` is the instructions every session loads (`CLAUDE.md` on a Claude machine).
- Skills use `skill.md` in lower case. `layout.Classify` recognises exactly that name as the skill file; any other file under the skill directory is a skill file of kind `skill-file`.
- `plain/<root>` holds the files of a machine root with kind `plain`, as they are. Adapters never touch it.
- `layout.Classify(path)` returns a `Place` (kind, project, name, file) for any store path; kinds are `instructions`, `rule`, `skill`, `skill-file`, `agent`, `note`, `topic`, `topics-index`, `archived-note`, `plain` and `other`. Paths outside the table give `other`.
- `layout.ConfigAreas()` (instructions, rules, skills, agents, plain) are the areas that intake merges from machines and the sync lists manage.

## Neutral frontmatter

`internal/frontmatter` is the only frontmatter reader. It reads these keys:

| Key | Meaning |
|---|---|
| `name`, `description` | as before |
| `type` | the kind of a note (`feedback`, `reference`, `topic`, ...) |
| `applies_to` | path globs of a rule; a rule without it loads in every session |
| `updated` | when the knowledge of a note was last stated, not when it was last committed: an RFC3339 time; the code writes it in UTC with milliseconds, for example `2026-12-15T15:58:33.482Z`, while a time that came from a machine keeps its own text |
| `extra.<tool>` | keys only that tool understands, kept as they are and given back to that tool |

`frontmatter.Parse` rejects a document that has `metadata` or `paths` at top level with `ErrToolShaped`. The guardrails (`ops-apply`, proposals, library save) turn that into `ErrToolShapedFrontmatter` ("frontmatter must use type and applies_to, not metadata or paths"), so nothing tool-shaped enters the store through a flow. A note or rule needs `name`, `description` and `type`.

Rule, Claude machine file to store:

```markdown
---
name: go
description: Go conventions
paths:
  - "**/*.go"
---
```

```markdown
---
name: go
description: Go conventions
applies_to:
  - "**/*.go"
---
```

Note, Claude machine file to store (a key the neutral set does not know moves under `extra.claude`):

```markdown
---
name: deploy-order
description: Order of the deploy steps
metadata:
  type: reference
model: opus
---
```

```markdown
---
name: deploy-order
description: Order of the deploy steps
type: reference
extra:
  claude:
    model: opus
---
```

Note date. Claude Code writes it as `modified` inside `metadata`; the store has it only as the top-level `updated`, never also under `extra.claude`:

```markdown
---
name: deploy-order
metadata:
  type: reference
  modified: 2026-12-15T15:58:33.482Z
---
```

```markdown
---
name: deploy-order
type: reference
updated: 2026-12-15T15:58:33.482Z
---
```

Coming in (notes only), a first-level `modified` of the `metadata` block whose value is a plain, unquoted RFC3339 time without a comment becomes `updated`, with the value's text unchanged, placed after `type`. The rest of the block follows the rules below: only `type` left becomes `type` alone, nothing left disappears, anything else goes to `extra.claude`. Any other `modified` value, and a `metadata` that is not a plain block mapping, stays under `extra.claude`. A top-level `updated` of a machine note stays the neutral key only when it is such a time and no `modified` was converted; otherwise it goes under `extra.claude`. Rules, skills, agents and topics are not converted.

Going out (notes only), `updated` becomes the last first-level entry `modified` of the `metadata` block, replacing a `modified` line the block already has. Without a `metadata` block under `extra.claude`, the block is written with `type` (unless it is `unknown` or missing) and `modified`. When the kept block is not a plain block mapping, or the value is not such a time, `updated` stays a top-level line.

Known limit: `modified` is always written as the last entry of `metadata`, so a machine note that has a converted `modified` earlier in the block does not convert back byte for byte. The store migration renders every migrated entry back to its machine file, compares the bytes and refuses with a round-trip mismatch (`migrated store renders differently`), so a store with such a note is not migrated.

Going out, the Claude adapter does the reverse: `type` becomes `metadata:` with a `type:` line, `applies_to` of a rule becomes `paths`, and the lines under `extra.claude` return to the top level. Apart from the `modified` entry of a note, a `metadata` block with anything besides one `type` line is not converted; it goes to `extra.claude` whole. `paths` on a skill, agent or note is also tool-only and goes to `extra.claude`. A document without frontmatter passes through unchanged. Topic pages carry `type: topic`.

## The adapter interface

`internal/tooladapter` defines the interface (`File` is a machine path with content, `Entry` a store path with content):

```go
type Adapter interface {
    Tool() string
    ToKnowledge(file File) ([]Entry, error)
    FromKnowledge(entries []Entry) ([]File, error)
    ToKnowledgePath(toolPath string) (string, bool)
    FromKnowledgePath(storePath string) (string, bool)
    ReservesNoteFile(file string) bool
    DerivedFile(toolPath string) (File, bool)
}
```

- `Tool()` is the name a root's `kind` is matched against (`claude`).
- `ToKnowledge` converts one machine file into zero or more store entries (zero for a file the store does not keep, such as `MEMORY.md`). A path that has no place gives `tooladapter.ErrUnknownPath`, unusable content `tooladapter.ErrMalformed`.
- `FromKnowledge` converts store entries into machine files; entries it has no place for are left out, and anything the tool needs besides them (the Claude `MEMORY.md` of each project that has notes) is added.
- `ToKnowledgePath` and `FromKnowledgePath` map a path only, without content; usage keys, sync-list matching and proposals use them.
- `DerivedFile` gives, for a tool path whose file is derived and never stored, the file as the tool expects it (Claude: the `MEMORY.md` stub of any project, with or without notes); it is false for every other path. `FromKnowledge` produces the same file.
- `ReservesNoteFile` says which note file names the tool owns, so a flow never writes a note with that name (Claude: `MEMORY.md`, case-insensitive). `guardrails.NormalizeFilename` and `ops` refuse such names.

The Claude adapter lives in `internal/tooladapter/claude` (`claude.go`, `toolpath.go` for the path maps, `frontmatter.go` and `frontmatter_from.go` for the key conversion, `links.go` for `[[...]]` links in topic pages). `internal/tooladapter.Registry` holds the adapters and looks one up by tool name. `internal/tooladapter/supported` builds the registry used by every binary.

### Adding a tool

1. Write `internal/tooladapter/<tool>` with a type that implements `Adapter`, with tests for both directions and for a round trip.
2. Register it by adding one argument in `internal/tooladapter/supported/supported.go`: `tooladapter.NewRegistry(claude.New(), <tool>.New())`.
3. Allow its root kind in `internal/synclist`, which validates the kinds a root may have (today `claude` and `plain`), and give the agent the path mapping for that kind (`internal/syncer`, `synclist.Client.Locate`), which today is written for `claude` and `plain` only.

What does not change: `internal/layout`, the flows (intake, dream, proposal-apply), the library, the graph, the topics, the proposals, the migration, the sync API handlers and the agent wire format. They only see store paths.

Open points the adapter must settle itself: how its tool path maps to the store kinds, what it does with files the store has no kind for (return `ErrUnknownPath`), and which note names it reserves.

## The two conversion edges

`internal/machinestore.Converter` routes by the kind of the root a machine path belongs to: `plain` goes to `plain/<root>/<rel>` untouched, any other kind goes to the adapter registered for it. A kind with no adapter is `ErrUnmanagedPath`.

Edge 1, intake (machine to store). `intake.Scan` reads the machine repositories in machine terms, applies the server sync lists in machine terms (`rules.Match(machinePath)`), then asks the converter for the store path of each candidate and keeps it as `StorePath`. The merge and the note flow write converted entries into the work tree (`MachineFileToStoreEntries`). `intake.CandidateReader.StoreContent` gives the converted content of a note candidate to the judge and to `intake.DropKnown`. The restore step of `intake.ApplyLists` converts the same way. A machine `MEMORY.md` produces no entry.

Edge 2, the sync API read side (store to machine). `GET /v1/sync/manifest` and `POST /v1/sync/files` render the store commit into machine files with `Converter.StoreEntriesToMachineFiles` and answer from that rendering. The result (entries with SHA-256 and size, and the file contents) is cached in memory per store commit, the last four commits. An entry that cannot be converted, and two entries that render to the same machine path with different content, are left out of the machine view and logged once as a warning with the count and paths.

What stays in machine terms: the push path (`machine repository` content is stored as the machine sent it), `manifest.json`, `usage.json` and `deletions.json` of a machine repository, the server sync lists, and the `Processed`/`Pending` answer of the manifest. `usage.Load` translates each usage key to a store path with `MachinePathToStorePath` while aggregating (keys with no store place are dropped), so the graph and the forget candidates work in store terms.

## What the store no longer holds

The store has no notes index. The Claude `MEMORY.md` is not stored: the adapter derives a one-line `# Memory index` stub for each project that has notes on the way out, and drops the machine's own copy on the way in. A machine that holds such a file for a project with no note would see it absent from the rendering and delete it, so the sync API adds, per machine, the derived files (`DerivedMachineFile`) found in that machine's repository head to the manifest and to `files`. Consequences:

- The dream step `index_stub`, `guardrails.IndexStub` and the index rebuild in `dream.Apply` are gone.
- The graph has no index nodes and no index edges (`FormatVersion` 4), and no `index` query parameter. Node kind `claude-md` is now `instructions`.
- The footprint report has no `MEMORY.md` line and byte limits and no percent of a limit: per project it gives the notes' total bytes and the entry count; globally `instructions_bytes` replaces `claude_md_bytes`.
- A flow can never write a note named like a reserved file.

## Prompts

The prompts name no store path. A prompt override that still contains an old term (`global/`, `MEMORY.md`, `CLAUDE.md`, `SKILL.md`, `metadata:`, `metadata.type`, `paths:`, `/memory/`) gets a warning on its own prompt page (`prompts.LegacyTerms`); the override is not changed.

## Proposals and commits

`pipeline.PathspecsOf(files)` returns the sorted, unique areas a proposal's files touch (a project directory, a skill directory, the rules directory, the agents directory or the file itself), and `workrepo.CommitPathspecs` commits all of them in one commit; a pathspec that no longer exists on disk counts when git still tracks it, so deletions are committed. Before this a proposal could only commit one area. `pipeline.ValidateTarget` accepts the instructions file, files under the rules, skills and agents directories, and notes.

## The migration

An existing store has the old layout. `internal/storemigrate` moves it once.

Plan (`PlanTree`). It reads every file of the `canonical.git` head. A path whose first segment is `global`, `projects`, `topics`, `roots` or `archive` is legacy; anything else (`sync.yaml`, paths already under `knowledge/` or `plain/`) is kept as it is. For each legacy file:

- `projects/<key>/memory/MEMORY.md`: dropped (no store place).
- `global/...` and `projects/<key>/memory/<file>.md`: converted with the Claude adapter and the default client config; the store path comes from the adapter.
- `topics/<slug>.md` and `topics/INDEX.md`: converted with the Claude adapter, including note links inside the page.
- `roots/<name>/<rel>`: moved to `plain/<name>/<rel>` unchanged.
- `archive/projects/<key>/memory/<file>.md`: moved to `knowledge/archive/projects/<key>/notes/<file>.md`; the archive header is kept and only the body is converted, plus the `detail:` value when it is an old machine path the converter places, which becomes the store path.
- A file no adapter places, or whose content cannot be converted, is "unplaced": it stays where it is, untouched, is reported, and is not served to machines.

Two files that map to the same store path fail the plan with `ErrConflictingTargets`.

Pre-write check. Before anything is written the plan is verified: the moved entries are rendered back to machine files and compared byte for byte with the old machine files (the old tree minus archive, dropped and unplaced files; the derived index stubs are ignored). A difference or a skipped entry fails with `ErrRoundTripMismatch` and the first ten paths; nothing is written. This is also done by `--dry-run`.

Apply (`storemigrate.Apply`, under the canonical lock):

1. A missing `canonical.git` or one without `refs/heads/main` is a no-op.
2. The work tree is ensured and must be clean (`ErrDirtyWorkTree` otherwise).
3. The plan is made and verified. No pending move or drop: nothing happens (the result lists only unplaced files).
4. `refs/migrations/store-layout/pre-main` is set to the old head.
5. The moved files are written and the old paths removed, with the directories left empty; one commit `store: move to the tool-neutral layout` is created and `main` is pushed.
6. The two dream markers (`refs/dream/last-processed`, `refs/dream/rules-processed`) are moved. A marker at the old head is repointed to the migration commit. A marker at an older commit is repointed to a new parentless commit holding the migrated tree of that commit (`store: migrated dream marker`), so the next dream run still diffs only what changed after it. That commit is not an ancestor of `main`, so the work clone does not hold it: the dream flow fetches the two marker refs into the work clone (`workrepo.FetchRefs`, step `ensure_work`) before it diffs against any of them, which also covers a store migrated by an earlier build. Each old marker value is saved first as `refs/migrations/store-layout/<marker name>` (`last-processed`, `rules-processed`). A marker whose tree has no legacy path is left alone.

The result is JSON: `migrated`, `commit`, `moved`, `dropped`, `unplaced`, `markers`.

Idempotence. Once nothing is left to move or drop, `Apply` changes nothing and returns `migrated: false`; unplaced files do not make it pending. Running it twice, or running it on a store that never was legacy, is safe.

Also at start-up, `cmd/synth` runs two more one-time steps against the pipeline API after the store move, both safe to repeat. Proposals in status pending, approved or failed whose files target an old path are converted to the new layout (paths, content, and `base_sha256` taken again from the store); a pending proposal that cannot be converted is expired with a note, and the rejection recorded for the old instructions group is copied to the new group name. Prompt overrides whose text is byte-identical to a previous default are removed so the new default applies; any other override stays.

Entry points. `cmd/synth` calls `storemigrate.Apply` at start-up, before the scheduler starts, and logs one line (`store migrated to the tool-neutral layout`, with the commit and counts), or a warning when unplaced files remain. `memoryctl store-migrate --repos-dir --work-dir --lock` runs it by hand with exactly one of `--dry-run`, `--apply` and `--revert`.

Sync API while unmigrated. The read side checks the commit it renders: if it has legacy paths and the plan is pending, the answer is `503` with the static JSON body (error class `domain.ErrUnavailable`, wrapped with `syncapi.ErrStoreNotMigrated`), for `manifest` and `files`. Pushes are not affected; machines keep sending and keep their last-known files.

Revert (`storemigrate.Revert`, under the lock, work tree clean). It needs `refs/migrations/store-layout/pre-main` (`ErrNotMigrated` otherwise) and that the migration commit is still the head of `main` (its parent is `pre-main`); any later commit on `main`, from intake, the dream, the library or a proposal, makes it fail with `ErrLaterCommits`. It sets `main` back to `pre-main`, fetches and hard-resets the work tree to `origin/main`, restores the two markers from their saved refs and deletes every ref under `refs/migrations/store-layout/`. Revert undoes only the store move. A synth of this version migrates again at its next start, so a revert is meaningful only while the previous release runs.

## Operating runbook: upgrading a running server

1. Back up `<MEMORY_STORAGE_DIR>/repos` (the `canonical.git` and `clients/` repositories) and the pipeline database. The migration adds one commit and a few refs, but a backup is the only recovery once later commits exist.
2. Stop the synth flows from running during the check (no run in progress); the migration takes the canonical lock and waits for a running flow.
3. Dry run with the new `memoryctl`: `memoryctl store-migrate --repos-dir <repos> --work-dir <work>/canonical --lock <state>/canonical.lock --dry-run`. Read the JSON:
   - `moved` is the number of files that get a new path (a file converted into several entries counts several times); it must be larger than 0 for an old store.
   - `dropped` lists the old notes indexes; one per project is expected.
   - `unplaced` lists files nobody can place. They are left as they are. Look at each: a stray file in an old folder is harmless, a note you expected to move is not.
   - An error `migrated store renders differently` or `migrated store does not render back to the old machine files` means a file would change on the machines; fix or remove that file in the store first. An error `two files migrate to the same store path` needs one of them renamed.
   - The dry run writes nothing; the head of `canonical.git` stays the same.
4. Deploy the new images and chart. Synth migrates at start-up (see above) and logs `store migrated to the tool-neutral layout`; pipeline-api and server need no separate step. Until the migration commit exists, the server answers the manifest and files endpoints with 503, and agents log a failed cycle and retry on their next tick. If you prefer to control the moment, run `memoryctl store-migrate ... --apply` yourself before starting the new synth.
5. Verify: `git --git-dir=<repos>/canonical.git log --oneline -3` shows the migration commit on top; `git ls-tree -r --name-only main` has `knowledge/` and `plain/` and no `global/`, `projects/`, `topics/`, `roots/` or `archive/` top-level path except unplaced files; `refs/migrations/store-layout/` holds `pre-main` and the saved markers; `GET /v1/sync/manifest` answers 200 with the same machine paths as before; an agent cycle writes no local change (files are byte-identical); the next dream run reports no unexpected scope.
6. Revert, if needed, before any new commit on `main`: stop synth, deploy the previous release, run `memoryctl store-migrate ... --revert`. After a later commit the revert refuses; restore from the step 1 backup instead.
