# Phase 15 — dream: automatic knowledge consolidation

Status: phases A to D implemented; phase E (global abstraction) pending.

## Goal

A nightly process that puts the knowledge base in order by itself, the way sleep consolidates memory: merge what is repeated, lift what is general out of the single project, and forget what is outdated, superseded or never used. It runs unattended; the user's control is a morning report with an undo for every change, not an approval queue.

## Decisions (user, 2026-12-06)

1. The per-machine agent may count how often each memory file and skill is used in local session logs and upload the counts only.
2. Merging, moving and archiving project entries applies automatically.
3. Changes to global rules and skills also apply automatically, with a report and a notification. synth only posts the event to a configurable endpoint; delivery (e-mail, Telegram) is out of scope for this software.
4. `feedback` entries (how the user wants work done) are never forgotten automatically.

Decisions of 2026-12-07:

5. Thresholds: 90 days of disuse, 3 global changes per night, a 20% archive stop per project (not applied to the first run).
6. `HOME` material: an entry about one repository moves to that repository's project (phase D); an entry about a topic becomes or extends a topic skill (phase E). The first dream run may exceed the cap of 3 global changes once, for that migration.

## Problem (canonical snapshot, 2026-12-06)

- **Placement follows the session's starting folder, not the topic.** The development project of this repo holds entries about unrelated work backends. The home-folder project (`HOME`, 62 entries) mixes 3D printing, desktop shell, invoicing evaluations, laptops, home network and work infrastructure. One topic (3D printing) is spread over four projects.
- **Duplicates.** 16 entries were promoted into global rules (the rules' "Evidence" sections list them) and still exist as entries. 7 file names exist in two projects at once.
- **Nothing is ever forgotten.** daily-synth condenses, but its fidelity gate blocks any loss of facts, so outdated material stays.
- **No usage signal.** Nothing records which entries Claude actually reads.
- **`MEMORY.md` is close to its load limit.** The largest index is 24,090 bytes against the 25 KB limit: about 230 bytes per line for 92 entries.

## How Claude Code loads knowledge

From the official documentation (code.claude.com/docs/en/memory, /skills); the skill limits come from a summarised read and must be rechecked before they are relied on.

| Layer | Loaded |
| --- | --- |
| Global `CLAUDE.md`, global rules without `paths:` | every session, at start |
| Global rule with `paths:` | when Claude reads, writes or edits a matching file |
| Skill | name and description at start, body when invoked |
| Project `MEMORY.md` | at start, first 200 lines or 25 KB; the rest is silently dropped |
| Project memory entry | on demand, found through its `MEMORY.md` line |

The project of a session is its git repository root, or the working directory outside git. Claude Code writes new memory into that project's folder: a rule can shape how an entry is written, not where. Placement is therefore fixed on the server, by the dream, never on the writer side.

## The dream cycle

One flow, `dream`, nightly after intake, one run at a time, under the shared `canonical.lock`. It works on the phase 14 graph: the entries changed since the last dream plus their graph neighbourhood, so a night's work is proportional to what changed. The first run has no previous marker and covers the whole base; that run is the migration of today's mess.

1. **Replay.** Collect changed entries and their neighbours (links, same-name entries in other projects, entries cited as rule evidence).
2. **Consolidate.** Inside one project, merge duplicates and near-duplicates into one entry. Move an entry filed under the wrong repository to the right one.
3. **Abstract.** When the same lesson appears in two or more projects, lift it: a preference becomes a global rule, topic knowledge becomes or extends a topic skill. The source entries are archived in the same change and links to them are rewritten.
4. **Forget.** Archive an entry when one of these holds:
   - it is superseded or contradicted by a newer entry (the newer one wins and says so);
   - it is a dated status note whose date has passed;
   - it was already lifted into a rule or skill;
   - it has no recorded use in the last 90 days, no inbound links, and is older than 90 days.
   `feedback` entries are exempt from the last rule and from any forgetting that is not "lifted into a rule". The 90 days of age in the last rule count from the entry's last commit, not from `updated`, so a commit that only writes a date restarts the count.
5. **Index.** Rebuild each `MEMORY.md` within budget.
6. **Report.** Write the dream report and send the notification.

### Fidelity rule for dreaming

The existing gate (a judge lists facts lost; any loss blocks the change) stays for consolidation, with one exception: when two merged entries, neither of type `feedback` or `unknown`, give different values for the same thing and both are dated, the later value replaces the older one. For forgetting and abstraction the judge gets the list of dropped facts with the recorded reason for each (`superseded-by <entry>`, `expired`, `lifted-to <rule|skill>`, `unused`), and blocks the change when a dropped fact has no reason or the reason does not hold.

### What the server cannot judge

The server holds only the knowledge files, not the code or the systems they describe. It can detect contradictions between entries, expired notes and disuse; it cannot check a fact against reality. Verifying facts against a repository or a running system is client-side work and belongs to the ai-orchestrator.

## Archive and undo

- **Archive, never delete.** A forgotten entry moves to `archive/projects/<key>/memory/<file>.md` in the canonical repo with a header recording the reason, the date and the dream run. The agents map only `global/**` and `projects/**` to local files, so archived entries disappear from every machine and from what Claude loads, and stay in the canonical repo.
- **Archive list.** The archive is also the list of things not to bring back: intake compares incoming client entries with the archive and treats an archived name with unchanged content as already known, so a machine that has not synced yet cannot resurrect it. The `updated` date is not part of that comparison, but a date later than the archived entry's (or than the archive time when it has none) means the note was stated again. Such a note, and changed content under an archived name, is new knowledge and goes through intake as usual.
- **Undo.** Every dream change is one git commit with a change record in pipeline-api. Undo is a `git revert` of that commit under the lock (restoring the files and removing the archive copy in one step), pushed, and marked on the record. A revert that conflicts with later edits is refused and reported; the only exception is a topic page that conflicts in its old Facts section, see "Facts removed" in `.docs/17-knowledge-pages.md`. Offered per change in the report and in the UI.

## Usage signal

The agent scans the local Claude Code session logs (`~/.claude/projects/<slug>/*.jsonl`) for reads of memory files and for skill invocations, and uploads counts only: canonical path, day, count. These counts carry no transcript content; cleaned session extracts do leave the machine, only for the projects listed in the agent config (see `.claude/rules/agent-sync.md`). Counts travel in the client repo as one file, so the pre-receive whitelist and the sync ground rules gain exactly that file. The server aggregates counts across machines per entry; they feed the "unused" rule, the graph (node size or colour) and the report.

Rules load automatically and leave no read trace, so rules are never forgotten for disuse.

Limits of the signal: only `Read` tool calls on a memory entry and `Skill` invocations are counted, so an entry read through a shell command leaves no trace. Claude Code keeps session logs for about 30 days by default, so a machine's first upload covers at most that; each file carries `since`, the earliest day its logs cover, and the "unused" rule applies only once every reporting machine covers the full 90 days. A machine whose agent does not report yet contributes nothing and does not hold the rule back.

## Autonomy and safeguards

Everything applies automatically. What replaces approval:

- every change is reversible (archive + undo);
- the guardrails already in place still apply to every write (secret patterns, hidden characters, frontmatter validation, path whitelist);
- a cap on global changes per night (default 3) and a byte budget for rules that load in every session, because a bad global rule changes Claude's behaviour on every machine until someone notices; changes over the cap wait for the next night;
- a global change is announced on its own line at the top of the report;
- a run that would archive more than a set share of a project (default 20%, not applied to the first run) stops and reports instead.

The dream commits directly to the work repo under the lock, as daily-synth's condense already does; it does not go through proposals, which are bound to one group and to whitelisted target paths and cannot express a move between projects or into the archive. Each dream change is recorded in its own domain in pipeline-api (`internal/changes`: run, kind `merged|moved|lifted|archived`, reason, summary, paths, commit, undone or not). That record feeds the report and the undo. Proposals are unchanged, and flows that are not the dream (taskmine's `bug`, `code-change`, `one-time-task` proposals) keep human approval.

## Reporting and notification

- **Dream report**: no separate model. A run's report is its summary counts plus the change records with that run id, shown in the run detail page with an undo per change; the changes page lists them across runs. Global changes first.
- **Notification endpoint**: synth does not deliver messages itself; this software only manages memory. When a dream run ends, and immediately when any flow ends failed or partial, synth sends one HTTP POST with a small JSON body (event, flow, run id, status, counts, link to the report) to a single configurable URL (`notify_url` setting, empty = off). Turning that into Telegram, e-mail or anything else is the job of whatever service listens there. A failed POST is recorded on the run and never fails the flow.

## Formats

- **Entries**: unchanged (`name`, `description`, `metadata.type`). No new classification field for now.
- **Rules**: the current Kind / Projects / Evidence format stays; the dream writes rules in it and uses `Projects:` and `Evidence` as it does today.
- **`MEMORY.md`**: index lines `- [Title](file.md) — hook` with the hook cut to 120 characters; whole file at most 150 lines and 18 KB; hot cache only for projects with at least 10 entries and at most a third of the budget.

## Phases

- **A — foundations.** Change records (`internal/changes`); archive and the archive check in intake; undo; `MEMORY.md` hook cap and hot-cache threshold; graph index nodes named after their project.
- **B — reporting.** Dream report model, runs page, notification endpoint setting and POST.
- **C — usage signal.** Agent log scan, upload, server aggregation, graph and report.
- **D — dream in projects.** The `dream` flow: replay, consolidate, forget, index, report. The first run cleans the existing base.
- **E — dream in global.** Abstraction into rules and skills with the caps.

## Phase D as built

- **Scope.** The marker is the ref `refs/dream/last-processed` in `canonical.git`, set after a pushed run to the commit the run started from. The run looks at the projects that own a path changed since the marker, plus the projects reached from those paths by a cross-project link or a same-name entry, plus the projects cited as evidence by a changed rule, plus every project that has an entry with the same file name as an entry of another project (a standing duplicate; when the knowledge has no clear home the prompt sends it to the project whose key sorts first). No marker means the first run: every project, and the archive stop is off. The dream's own commits count as changes, so a project the dream touched is looked at once more the next night.
- **Plan.** One model call per project (`dream-plan` prompt) returns a text plan: `===MERGE: keep.md <= a.md, b.md===` with the new content, `===REWRITE: x.md===` with the new content (one entry that contradicts itself or is too vague to read, rewritten with the same facts and the same type; recorded as kind `rewritten`), `===MOVE: x.md => <project>===`, `===MERGE-INTO: x.md => <project>===` with the new content (the entry and the entry of the same file name in the other project become one entry there; the model and the judge get those namesakes in a `SAME NAME IN OTHER PROJECTS` section; recorded as kind `merged`), `===ARCHIVE: y.md superseded z.md|expired|lifted global/rules/r.md===`. The code sets the `updated` date of the new content, whatever the model wrote, before the judge sees it: a merge gets the newest date of the kept and absorbed entries, a rewrite the date of its entry, a merge into another project the newest of the two entries; a combined entry has a date only when every part has one, otherwise the key is removed, and a model never sets a date. Known limit: a merged note has one date for all its facts, the newest of the merged notes, so an older fact in it can look newer than it is. The model sees the project's entries, the other project keys and the rules that cite the project. The "unused" rule never comes from the model: it is the graph's forget candidates, applied by code.
- **Checks before anything is written** (`internal/dream`): a file takes part in one change only; names, frontmatter, secrets and hidden characters as in every other write; a move target must be an existing project without an entry of that name; a `feedback` entry can be archived only as `lifted`; a `superseded` or `lifted` reference must exist; a `superseded` archive also needs an `updated` date on both entries, with the reference's strictly later. Then one judge call per project (`dream-fidelity` prompt) blocks single changes, not the whole project.
- **Apply.** Each change is written and committed under the lock as one commit limited to its own paths, then recorded in pipeline-api; a change whose record cannot be written is reverted. A merge, rewrite or archive makes the `[[links]]` of every project follow the file that took over, in the same commit (`internal/storelinks`): the surviving entry, or the rule or skill for `lifted`; a link becomes plain text only when nothing replaces the file, and a replacement that cannot be named without ambiguity leaves the link as it was, normally visibly broken.
- **Stop.** A project where the run would archive more than `dream_archive_max_percent` of the entries (default 20, at least one entry is always allowed) is skipped and its step fails, so the run ends `partial`.
- **Index.** `MEMORY.md` is rebuilt with every change. The run then measures each project's index against 150 lines and `dream_index_max_bytes` (default 18,000) and reports the ones over budget (`index_over_budget` in the summary, a `skipped` step per project); it does not cut the index, because the next intake would rebuild it in full.
- **Report.** Summary counts plus the change records of the run. A dream run sends the notification whatever its outcome.
- The per-project condense stage of daily-synth is gone, with its prompts and the `staleness_enabled` param: the dream does that work. Daily-synth keeps the cross-project distillation and the hot cache.
- The dream and daily-synth never run at the same time: starting one while the other runs is refused as already running. Default schedule `0 1 * * *`.

## Open decisions

None.
