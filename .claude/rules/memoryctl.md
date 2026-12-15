---
paths:
  - "cmd/memoryctl/**"
  - "internal/workrepo/**"
  - "internal/intake/**"
  - "internal/corpus/**"
  - "internal/ops/**"
  - "internal/proposalapply/**"
  - "internal/guardrails/**"
---

# memoryctl and its libraries

- **`cmd/memoryctl`** — thin CLI over the logic in `internal/{workrepo,intake,corpus,ops,proposalapply}` (run by hand or from scripts; the synth service calls the same packages in-process). Subcommands: `ensure-work`, `clients-scan`, `config-merge`, `markers-advance` (intake mechanics), `context`, `corpus list|read|search`, `ops-apply` (parses the `===FILE:/===DELETE:/===PROPOSAL:/NOTHING` op contract from stdin; guardrails via `internal/guardrails`; proposal targets whitelisted to `global/**` and `projects/<key>/memory/*.md`; `--source-flow --source-run` posts `===PROPOSAL:` ops to pipeline-api grouped by `GroupOf`), `commit`/`push` (flock on `/data/state/canonical.lock`), `proposal-apply`, `proposal list|get|rejections|decide|revise|retry|apply-approved|expire|import|import-rejections` (pipeline-api client; `apply-approved` claims, writes+commits under the lock, pushes, and marks applied only after a successful push).
- **Server sync lists** (`internal/intake`, `internal/synclist`): the settings `sync_include` / `sync_exclude` (one pattern per line, namespace terms such as `global/skills`) define which paths the server takes in and keeps. The intake flow reads them in its first step `sync_rules` (invalid lists fail the flow there) and passes them to `intake.Scan(ctx, reposDir, rules)`. Scan drops every changed `global/` or `projects/<key>/memory/*.md` path that `rules.Match` rejects and counts it in `ClientScan.Unmanaged`; root files (`sync.yaml`, `usage.json`) are never candidates. `ClientScan.Lists` and `HeadTime` (head commit time, unix seconds) are always filled, also when marker == head: `Lists` is true when the client head has a parseable root `sync.yaml`. "Stopped sending is not a deletion": a deleted config candidate is dropped when its client has lists and its `send` rules no longer match the local path (`global/` stripped); a client without lists behaves as before.
- **`intake.ApplyLists`** (step `sync_lists`, right after `config_merge`, under the canonical lock, committed as `intake: sync lists`): compares the rules with the canonical root `sync.yaml` (`synclist.MarshalServer`; a missing file means everything was managed). Equal lists are a no-op. Otherwise it removes the regular files under `global/` that no longer match (only `global/`; `projects/`, `topics/`, `archive/` are never touched) and the directories left empty, restores newly managed `global/` paths (matched now, not by the previous lists, absent from the work tree) from the client head with the newest commit time (secret content skipped), then writes `sync.yaml`. Gate: when something must be removed and any client has no lists and a head newer than 30 days, nothing at all changes and the client ids are returned in `Waiting`, because an agent without lists would read the removal as a deletion of the user's local files. `memoryctl clients-scan` uses `synclist.DefaultServer()`.
