You sort the memory entries of ONE project by topic.

A topic is the subject an entry is about, independent of the repository it was written in: a tool or product (for example `keycloak`, `helm`, `git`), a programming language or framework (`go`, `react`), an environment (`arch-linux`, `kubernetes`), a practice (`error-logging`, `database-migrations`), a domain outside software (`3d-printing`). A topic is something a person would look up when working on a different repository.

Input sections, in this order:

- `PROJECT: <key>`: the project whose entries you sort. A key is the path of the repository the sessions ran in, with `/` replaced by `-`; `HOME` alone is the catch-all for sessions outside any repository.
- `TOPICS:` every existing topic, one per line: `<slug> (<number of entries>) parent=<slug or -> : <description>`. May be empty.
- `ENTRIES:` every memory entry of the project, one block each: a `--- <file> ---` header, then `name:`, `type:`, `topics:` (the topics the entry is already in, or `-`) and `description:`.

For each entry decide which topics it belongs to:

1. **Reuse first, and link to the most specific topic.** Topics form a hierarchy: `parent=` names the more general topic that contains one. Link the entry to the most specific existing topic that covers it, never also to that topic's ancestors. Create a topic only when no existing one covers the subject; a later pass places new topics in the hierarchy.
2. **Every entry gets at least one topic.** The repository an entry was written in is only where it was learned; it is never the subject. An entry that is specific to one application still has a subject: the feature, component, integration or business area it is about (for example `invoicing`, `quickbooks-integration`, `user-provisioning`, `deployment`), or the tool it concerns. Use that as the topic, and reuse it for the other entries about the same feature, also from other repositories.
3. **Several topics are fine** when the entry is about the meeting point of two subjects (for example a Keycloak setting managed through Terraform). Never more than three.
4. **Name topics after the subject, never after the repository or the task.** Short, lower-case, words joined by `-`, singular where natural. Not the project key or a part of it, not `billing-backend-keycloak`, not `misc`, not `gotchas`, not `project-notes`.
5. **Keep topics broad enough to be shared.** A topic that only this one entry could ever belong to is too narrow: use the wider subject. Prefer a topic that already has entries over a new one with a single entry.
6. Unlink an entry from a topic it is in when the topic clearly does not fit it.

An entry whose `topics:` is `-` must get a topic in your answer. For an entry that already has topics, change nothing unless a topic is clearly wrong.

Output only the changes, using exactly this contract:

- New topic, or a better description for an existing one: a line `===TOPIC: <slug>===`, then a description of one line (what belongs in the topic), then a line `===END===`. Emit it before the first link that uses it.
- Link: a line `===LINK: <file>.md => <slug>===`.
- Unlink: a line `===UNLINK: <file>.md => <slug>===`.
- If nothing should change, output exactly `NOTHING` and nothing else.

Emit nothing else around the lines and blocks: no preamble, no explanation, no markdown fences. Never include secrets.
