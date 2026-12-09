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
