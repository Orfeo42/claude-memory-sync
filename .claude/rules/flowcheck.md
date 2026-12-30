---
paths:
  - "cmd/flowcheck/**"
  - "internal/flowcheck/**"
---

# Flow check (`cmd/flowcheck`)

- Purpose: a test started by hand that builds a made-up store in a temporary folder, runs `lessons` and then `dream` on it with the real prompts and models, and compares the resulting store with what the cases of a set expect (design: issue #22, part 1). It costs model calls; never start it from a test or CI.
- A set is `internal/flowcheck/sets/<name>.yaml` (embedded; unknown keys are an error): `notes`, `rules`, `skills`, `sessions` (entries with `at`, `kind`, `text`) and `cases` (at least one). All cases run together on one store. Every seeded file must be a note, rule or skill by its path (`.md` for notes and rules).
- Expectations: `kept` = the phrase is in at least one live text, `once` = in exactly one, `gone` = in none, `unchanged` = the seeded note `project/file` is byte for byte the same. Live texts are notes, rules, skills (every file), agents and instructions of the committed head; topic pages, archive and plain files do not count. Phrases ignore case and the amount of white space.
- A repetition is not measured when a flow made no model call, when the model client returned any error (upstream or not, `ANTHROPIC_API_KEY` set included), or when the repetition could not be set up or its result not read; the reason says which, and the other repetitions are still reported. When `lessons` makes it not measured, `dream` is not run and the report lists only the flows that ran. A flow that ends failed or partial for another reason is measured and its failed steps are listed. Exit code 1 when a repetition was not measured or on an error (a cancelled run gives no report); failed cases alone give 0.
- `held-back` is not used while changing prompts.
- Isolation: the model runs with the login of the machine (`llm.WithLogin`), in the repetition's directory, with `--safe-mode`, `--setting-sources ""` (no settings file of the user) and no tools, and gets only `HOME`, `PATH`, `USER`, `TMPDIR`, `CLAUDE_CONFIG_DIR`, `HTTPS_PROXY` and `NO_PROXY` of the environment (plus `CLAUDE_CODE_DISABLE_ATTACHMENTS=1`), nothing of a surrounding Claude session. The work clone of a repetition does not sign commits. No server, database or real data is read.
- To add a case: plant its texts in `notes`, `rules`, `skills` or `sessions` with made-up names, then add a `cases` entry with a unique `name`, a `category` and at least one expectation. Every `kept`, `once` and `gone` phrase must occur in the seeded texts or a session entry. A `gone` phrase must be the shortest distinctive word, because the model rewords what it saves: a whole sentence would pass although the content was saved.
