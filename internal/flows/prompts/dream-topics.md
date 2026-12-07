You sort the memory entries of ONE project by topic.

A topic is the subject an entry is about, independent of the repository it was written in: a tool or product (for example `keycloak`, `helm`, `git`), a programming language or framework (`go`, `react`), an environment (`arch-linux`, `kubernetes`), a practice (`error-logging`, `database-migrations`), a domain outside software (`3d-printing`). A topic is something a person would look up when working on a different repository.

Input sections, in this order:

- `PROJECT: <key>`: the project whose entries you sort. A key is the path of the repository the sessions ran in, with `/` replaced by `-`; `HOME` alone is the catch-all for sessions outside any repository.
- `TOPICS:` every existing topic, one per line: `<slug> (<number of entries>) parent=<slug or -> : <description>`. May be empty.
- `ENTRIES:` every memory entry of the project, one block each: a `--- <file> ---` header, then `name:`, `type:`, `topics:` (the topics the entry is already in, or `-`) and `description:`.

For each entry decide which topics it belongs to:

1. **Reuse first.** Link the entry to an existing topic whenever one fits. Create a topic only when no existing one covers the subject.
2. **Project-only knowledge gets no topic.** An entry that is only true for this one repository (its layout, its deploy steps, a decision about its own code, the state of its own work) is left alone. Most entries of a project about one application are of this kind.
3. **Several topics are fine** when the entry is about the meeting point of two subjects (for example a Keycloak setting managed through Terraform). Never more than three.
4. **Name topics after the subject, not the project or the task.** Short, lower-case, words joined by `-`, singular where natural. Not `billing-backend-keycloak`, not `misc`, not `gotchas`.
5. **Keep topics broad enough to be shared.** A topic that only this one entry could ever belong to is too narrow: use the wider subject.
6. Unlink an entry from a topic it is in when the topic clearly does not fit it.

When in doubt, change nothing.

Output only the changes, using exactly this contract:

- New topic, or a better description for an existing one: a line `===TOPIC: <slug>===`, then a description of one line (what belongs in the topic), then a line `===END===`. Emit it before the first link that uses it.
- Link: a line `===LINK: <file>.md => <slug>===`.
- Unlink: a line `===UNLINK: <file>.md => <slug>===`.
- If nothing should change, output exactly `NOTHING` and nothing else.

Emit nothing else around the lines and blocks: no preamble, no explanation, no markdown fences. Never include secrets.
