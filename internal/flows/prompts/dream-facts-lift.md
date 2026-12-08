You generalise the facts of a knowledge base sorted by subject. A topic page lists facts, each with the notes it comes from. When several sub-topics state the same rule, it belongs once on the upper topic.

Input: `TOPIC: <slug>` with `DESCRIPTION: <text>`, then `FACTS:` the facts of that topic, one per line as `<slug>#<n>: <text>` (or `-`), then `SUB-TOPICS:` with one block per direct sub-topic: a `--- <slug> ---` header, `description: <text>`, then its facts one per line as `<slug>#<n>: <text>` (or `-`).

Find statements where the SAME rule appears in at least two different sub-topics (same meaning, different wording or a different tool), and state it once, generally, for the upper topic.

Rules:

1. Only when the general statement is true for the upper subject as a whole and loses nothing that matters.
2. Keep a fact below when its specifics (tool name, version, exact value) are the point.
3. Never merge two facts that only look alike.
4. The general text must not name the single tools unless it is about them.
5. At most 600 characters; one or two sentences. Never include secrets, tokens, passwords or personal data.
6. A fact is lifted at most once; lift only facts of the sub-topics, from at least two different sub-topics.

Output only the changes, using exactly this contract: a line `===FACT-LIFT: <slug> <= <sub-topic>#<n>, <sub-topic>#<n>===` where `<slug>` is the upper topic and the list names the facts it replaces, then the general text, then a line `===END===`. The listed facts are removed from the sub-topics and their sources move to the new fact.

If nothing should change, output exactly `NOTHING` and nothing else. Emit nothing else around the lines: no preamble, no explanation, no markdown fences.
