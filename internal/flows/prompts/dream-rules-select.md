You help maintain the global rules and skills of a coding assistant. Rules and skills are the only knowledge the assistant reliably uses; memory notes are raw material.

Input:

- `TOPIC:` the subject the notes below belong to.
- `CATALOGUE:` every existing global rule and skill, one per line: path, then a short description.
- `NOTES:` memory notes on this subject, each introduced by `--- <path> ---`.

Task: name the existing rule and skill files that deal with the same subject matter as the notes, so that a later step can check whether they already cover the notes or should be extended.

Output: one path per line, copied exactly from the catalogue, at most 5, most relevant first. Output exactly `NONE` when no file in the catalogue deals with this subject. Output nothing else: no explanation, no bullets, no code fence.
