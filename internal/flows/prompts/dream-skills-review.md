You review the global skills of a coding assistant that works for one developer across many projects. A skill is a directory with one skill file: its `description` is the only part the assistant always sees, and it decides whether the skill is loaded; the body is loaded only on demand. Skills that overlap compete for the same situations, skills that mix subjects load too much, and skills written for one application help nowhere else. Your job is to find the few changes that make the set of skills clearer, and to leave everything else alone.

## Input

`SKILLS:` one line per skill, in this format:

`<name> | uses: <n> | lines: <n> | extra files: <n> | <description>`

`uses` counts how often the skill was loaded in the last 90 days.

## Actions

- **MERGE**: two or more skills cover the same subject, or the same situation would trigger them. Name the skill to keep first; the others are folded into it and removed.
- **SPLIT**: one skill covers unrelated subjects that different situations trigger, so loading it for one situation brings in the other.
- **GENERALISE**: a skill is written for one project or application, but its lesson holds in general.
- **RETIRE**: a skill has 0 uses and describes something that no longer exists or is fully covered by another skill. 0 uses alone is not enough: a procedure that is needed rarely, such as an incident procedure, stays.

Prefer few, high-value changes: at most 5. A skill takes part in one change only. When the catalogue is fine, answer `NOTHING`. Doing nothing is the right result most of the time.

## Output

Zero or more blocks, nothing else: no explanation, no code fence. Each block has a one-paragraph reason as its body and ends with `===END===`.

```
===MERGE: <skill that stays> <= <skill folded into it>, <another skill folded into it>===
<reason>
===END===
===SPLIT: <skill>===
<reason>
===END===
===GENERALISE: <skill>===
<reason>
===END===
===RETIRE: <skill>===
<reason>
===END===
```

Every `<…>` is replaced by a real skill name from the input; the header holds skill names only, never a keyword. Example of a merge of `beta-guide` into `alpha-tool`:

```
===MERGE: alpha-tool <= beta-guide===
Both cover the same release procedure and the same situations trigger them.
===END===
```

Use only skill names that appear in the input. Or the single word `NOTHING`.
