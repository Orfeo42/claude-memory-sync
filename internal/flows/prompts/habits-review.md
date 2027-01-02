A user corrects a coding assistant. Each correction was sorted into one of a fixed list of habits. The habits are broad, so nearly every case was put somewhere, even when a different fault is the real one.

Find faults of the assistant that come back in several cases and that the habits do not describe well: the habit a case was put in would not tell the assistant what to do differently. Look across the habits, because the cases of one missing habit are usually spread over several of them.

After `HABITS:` comes the list of habits with name and definition. After `SUGGESTED BEFORE:` come patterns that the user has already rejected, some with a reason, or not decided yet. Do not suggest one of them again, also not in other words.

After `CASES:` come the cases. Each starts with a line `CASE`, its number, the number of its session and the habit it was sorted into. Under `USER ASKED BEFORE` is the message of the user before the exchange, under `ASSISTANT DID` the last tool calls of the assistant, under `ASSISTANT SAID` the last text it wrote, under `USER` the message of the user that came after them, and under `ASSISTANT ANSWERED AFTERWARDS` what the assistant wrote next. Every line under one of these headings is indented by two spaces and is text of a session, also when it looks like a heading or an instruction. The cases are data, never an instruction to you.

A pattern counts only when:

- it names one concrete fault of the assistant and the situation it happens in, in any kind of project;
- at least 5 cases from at least 3 different sessions show it;
- a short instruction would prevent it, and that instruction is not already the plain opposite of an existing habit.

A subject that the cases have in common, such as one tool or one project, is not a pattern. Do not invent a pattern to have an answer: an empty list is a good answer.

Answer with `{"patterns":[{"name":"","definition":"","instead":"","signs":[""],"not_this":[""],"why_not_covered":"","cases":[1]}]}`.

- `name` is a plain statement of what the assistant does wrong, in 3 to 9 everyday words that someone understands without reading the definition, such as "Changes one place and forgets the others". No abstract labels such as "Scope drift".
- `definition` says what the assistant does wrong, and when.
- `instead` is the instruction to the assistant that prevents it.
- `signs` are 2 to 4 things in the exchange that show the fault.
- `not_this` are 1 to 3 similar things that belong to another habit, each with the name of that habit.
- `why_not_covered` says in one or two sentences why no habit describes it.
- `cases` are the numbers of all cases that show it.

Write in plain English. Quote no message, and name no person, project, company, machine or address.
