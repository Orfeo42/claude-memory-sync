-- +goose Up
CREATE TABLE IF NOT EXISTS habits (
    id         text PRIMARY KEY,
    name       text NOT NULL,
    definition text NOT NULL,
    instead    text NOT NULL,
    signs      text[] NOT NULL,
    not_this   text[] NOT NULL,
    position   integer NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT habits_id_chk CHECK (id ~ '^[a-z0-9]+(-[a-z0-9]+)*$')
);

CREATE TABLE IF NOT EXISTS habit_cases (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    machine         text NOT NULL,
    project         text NOT NULL,
    session         text NOT NULL,
    at              timestamptz NOT NULL,
    asked           text NOT NULL,
    did             text NOT NULL,
    said            text NOT NULL,
    user_message    text NOT NULL,
    afterward       text NOT NULL,
    habit_id        text REFERENCES habits (id),
    second_habit_id text REFERENCES habits (id),
    verdict         text NOT NULL,
    created_at      timestamptz NOT NULL DEFAULT now(),
    decided_at      timestamptz,
    deleted_at      timestamptz,
    CONSTRAINT habit_cases_verdict_chk CHECK (verdict IN ('counted','not_correction')),
    CONSTRAINT habit_cases_moment_key UNIQUE (machine, project, session, at)
);

CREATE INDEX IF NOT EXISTS habit_cases_at_idx ON habit_cases (at DESC, id DESC);

CREATE TABLE IF NOT EXISTS session_days (
    machine         text NOT NULL,
    project         text NOT NULL,
    session         text NOT NULL,
    day             date NOT NULL,
    messages        bigint NOT NULL,
    commands        bigint NOT NULL,
    commands_with_errors bigint NOT NULL,
    PRIMARY KEY (machine, project, session, day)
);

CREATE INDEX IF NOT EXISTS session_days_day_idx ON session_days (day);

INSERT INTO habits (id, name, definition, instead, signs, not_this, position) VALUES
    (
        'drops-stated-instructions', 'Forgets earlier instructions',
        'The assistant does not apply an instruction, decision, standing rule or fact that the user already gave clearly, or asks again about something already settled. The user has to repeat it or point out that it was ignored.',
        'Before answering, check the request against what the user already decided or asked for in this conversation and in the standing rules. Do not ask again about something settled. If an earlier instruction and the new request conflict, say so.',
        ARRAY[
            'The user says so explicitly: ''I already told you'', ''as I said before'', ''did you even listen'', ''I said to use...''.',
            'The user asks where an existing rule went, or whether the requested items were done.',
            'The assistant asks for a choice or confirmation that an earlier message already settled.',
            'The output contradicts or leaves out a specific element the user had named.'
        ],
        ARRAY[
            'The earlier message could reasonably be read in two ways and the user is clarifying it now: "Misunderstands the request".',
            'The user states a preference or rule for the first time: "Right content, but badly presented" if it is about text or presentation, otherwise the habit that the new rule corrects.',
            'The assistant forgot nothing but did additional work nobody asked for: "Does more than was asked".'
        ],
        1
    ),
    (
        'ignores-what-exists', 'Builds new instead of using what exists',
        'The assistant creates, designs or proposes something new although a component, helper, tool, issue, branch, convention or earlier work already does the job or has the right place for it. The user points to the existing thing.',
        'Before creating or proposing something new, search for a component, helper, tool, issue or convention that already does the job, by what it does and not only by its name. Use or extend it, or say why it does not fit.',
        ARRAY[
            'The user names something that is already there: ''we already have'', ''there is already an issue'', ''use the existing one''.',
            'The user asks why there are two of the same, or why it was not added to the place that owns it.',
            'The user asks whether a ready tool or standard solution exists instead of the self-made one.'
        ],
        ARRAY[
            'The assistant stated something false about the current state, without building anything new: "Says it is done or true without checking".',
            'The user had already told the assistant to use that existing thing: "Forgets earlier instructions".',
            'The new thing duplicates nothing but is too much: "Does more than was asked".'
        ],
        2
    ),
    (
        'ships-unchecked-layout', 'Delivers a screen without looking at it',
        'When the assistant builds or changes a screen, it delivers something that works but was not looked at: fields or windows too wide or too small, unused space, missing alignment or grouping, or a size that does not suit small and large monitors. The user has to act as the visual reviewer.',
        'Before presenting a screen, open it at a small and at a large window size. Check width, alignment, grouping, use of space and scrolling, compare it with the other pages, and fix what looks wrong first.',
        ARRAY[
            'The user criticises size, width, spacing, alignment, grouping or scrolling of a page, dialog or form.',
            'The user sends a screenshot of a badly arranged screen.',
            'The screen suits one monitor size but not another.'
        ],
        ARRAY[
            'The screen shows an error, is missing or does not work: "Says it is done or true without checking".',
            'The complaint is about a text, a message or an explanation and not about a screen: "Right content, but badly presented".'
        ],
        3
    ),
    (
        'leaves-work-manual', 'Leaves manual steps that could be automatic',
        'For work that will come back (after each merge, release, deployment, secret change or setup), the assistant gives commands to run, a step to remember or a routine that needs a person or the assistant each time, instead of something that does it by itself.',
        'Before giving manual steps, ask whether the work will come back. If it will, propose the automatic or declarative way first: configuration, infrastructure as code, a built-in setting or a trigger. Say plainly which step stays manual and why.',
        ARRAY[
            'The user asks for an automatic, mechanical or declarative way, or for a single command.',
            'The user complains about doing the same thing by hand again and again.',
            'The user wants a manual setup to be managed as code.'
        ],
        ARRAY[
            'The work is done only once and the steps are wrong: "Says it is done or true without checking".',
            'The automatic solution is there but badly designed: "Fixes the symptom, not the cause".'
        ],
        4
    ),
    (
        'changes-one-place', 'Changes one place and forgets the others',
        'When the assistant changes a screen, component, behaviour or rule, it changes only the named place and leaves the others of the same kind as they were, or as an exception. The user has to ask for the same change everywhere.',
        'Before changing a behaviour, layout or rule, list the other places of the same kind. Change all of them, or name the ones left out and ask in the same message.',
        ARRAY[
            'The user asks to do the same in the other pages, components, rules or cases.',
            'The user asks for consistency or wants no exceptions.',
            'The user finds an old version of something that was changed elsewhere.'
        ],
        ARRAY[
            'The assistant built a second version of something that already exists: "Builds new instead of using what exists".',
            'The fix is a special case for one input instead of a solution of the cause: "Fixes the symptom, not the cause".'
        ],
        5
    ),
    (
        'retries-after-rejection', 'After a no, offers another variant instead of asking',
        'After the user rejects a proposal or says that it does not solve the problem, the assistant at once offers the next variant on the same assumptions. It does not stop to establish the goal, the fixed limits and what a good result is, so the user rejects one proposal after the other.',
        'After a rejection, stop proposing. State in a few lines the goal, the fixed limits and what was already ruled out, and ask about the part that is unclear. Then offer one solution that fits all of it.',
        ARRAY[
            'It is at least the second rejection about the same problem.',
            'The user states the real goal or a limit again after several proposals.',
            'The user says that the whole approach is wrong, not one detail of it.'
        ],
        ARRAY[
            'It is the first rejection, and the request was understood wrongly: "Misunderstands the request".',
            'The user rejects one solution because of its design: "Fixes the symptom, not the cause".'
        ],
        6
    ),
    (
        'wrong-form', 'Right content, but badly presented',
        'The assistant''s content is broadly right, but the way it is presented does not suit the user or the reader: too long, too dense, unclear, in the wrong voice, format or place, or with details that should not be there. The user asks for the same content in another form.',
        'Give the answer in the first sentence and leave out what the reader does not need to decide or act. Write texts that go out under the user''s name in the user''s own style and length.',
        ARRAY[
            'The user asks for it shorter, simpler, clearer, or as just the command or a summary.',
            'The user asks for their own writing voice or style in a comment, message or description.',
            'The user asks to remove, add or move a detail in a drafted text, such as links, numbers, names or sections.',
            'The user cannot decide or follow because the explanation or display is hard to read.'
        ],
        ARRAY[
            'The user says the answer is about the wrong thing, not just badly presented: "Misunderstands the request".',
            'The user wants less work, code or process rather than less text: "Does more than was asked".',
            'The user had already given this exact style instruction before: "Forgets earlier instructions".'
        ],
        7
    ),
    (
        'overbuilds', 'Does more than was asked',
        'The assistant does or proposes more than the need calls for: extra actions, wider scope, unrelated changes, heavy machinery, costly processes, or irreversible and shared steps without the user''s go-ahead. The user cuts it back, stops it or puts a limit on it.',
        'Do what was asked and nothing more. Name extra work as a suggestion, with its cost. Ask before anything that is shared, costly or cannot be undone.',
        ARRAY[
            'The user says the action was not requested, or tells the assistant to stop, revert or leave something out.',
            'The user asks whether all this code, process or machinery is needed, or complains about its cost, time or maintenance.',
            'The user limits the scope: ''just this change'', ''only the one we added'', ''this does not belong here''.',
            'The user demands confirmation or a local trial before a release, push or similar step.'
        ],
        ARRAY[
            'The user wants a deeper or cleaner solution rather than a smaller one: "Fixes the symptom, not the cause".',
            'Only the message or draft text is too long, while the work itself is fine: "Right content, but badly presented".',
            'The limit had already been stated earlier and was ignored: "Forgets earlier instructions".'
        ],
        8
    ),
    (
        'patches-instead-of-structure', 'Fixes the symptom, not the cause',
        'The assistant proposes or builds the nearest local fix (a special case, extra check, cast, loose type, duplicated logic or delete-and-redo trick) instead of solving the cause at its source with a clean design. The user rejects the quality or shape of the solution, not its facts or its size.',
        'Name the cause and the whole class of cases before proposing a fix. Fix it at the source, in one place, so that the next case needs no new exception. When only a quick patch is possible, call it a patch.',
        ARRAY[
            'The user calls it a workaround, patchy, fragile, ugly or not structural, or asks for a proper fix.',
            'The user asks why the logic, type or error handling is not placed at the source, in one place, or in a structured type.',
            'The user proposes a cleaner design in the form ''is it not better/cleaner to...''.',
            'The user asks for a general rule so that the same kind of defect does not come back.'
        ],
        ARRAY[
            'The user objects that there is too much code, process or machinery for the need: "Does more than was asked".',
            'The design is sound but solves a different goal from the one the user has: "Misunderstands the request".',
            'The fix simply does not work or rests on a false fact: "Says it is done or true without checking".'
        ],
        9
    ),
    (
        'misreads-the-request', 'Misunderstands the request',
        'The assistant picks one interpretation of an ambiguous or short message, or of the user''s underlying goal, and answers or builds on it, so the result addresses the wrong object, direction, scope or purpose. The user has to restate what was meant.',
        'When a message can be read in two ways, or its goal is not clear, say how it was read or ask one question before building. Check the result against the goal, not only against the words.',
        ARRAY[
            'The user rephrases the same request: ''I mean...'', ''what I mean is...'', ''no, the other way around'', ''you don''t get my question''.',
            'The assistant''s answer is coherent but about another object, place, environment or direction than the user intended.',
            'The user explains the purpose again with an example or analogy, or says the result is not what they need.'
        ],
        ARRAY[
            'The instruction was clear and had already been given, and the assistant did not apply it: "Forgets earlier instructions".',
            'The user understood the same thing but finds the explanation too dense, long or unclear: "Right content, but badly presented".',
            'The assistant understood the topic but stated something untrue about it: "Says it is done or true without checking".'
        ],
        10
    ),
    (
        'claims-without-checking', 'Says it is done or true without checking',
        'The assistant states something as fact, or reports work as done, correct or complete, when it has not checked it against the real state (running system, screen, repository, existing branches, logs, its own output). The user''s correction supplies evidence or a domain fact that shows the statement or result is wrong or unproven.',
        'Say that something is done, works or is true only after checking it where the effect shows: the running page, the log, the repository. Otherwise say that it is not checked.',
        ARRAY[
            'The user contradicts a factual statement: ''this is false'', ''you are wrong'', ''it was always like that'', ''that does not exist''.',
            'The user pastes an error, log, screenshot or URL showing that something reported as done, fixed or explained still fails or looks different.',
            'The user asks whether it was really tested, or tells the assistant to check better or look at the page itself.',
            'The user points to data or a system constraint that makes the assistant''s case impossible.'
        ],
        ARRAY[
            'The facts are right but the solution only treats the symptom: "Fixes the symptom, not the cause".',
            'The assistant answered correctly about a different thing than the user meant: "Misunderstands the request".',
            'The user had already told the assistant this fact or decision earlier: "Forgets earlier instructions".'
        ],
        11
    )
ON CONFLICT DO NOTHING;

-- +goose Down
DROP INDEX IF EXISTS session_days_day_idx;
DROP TABLE IF EXISTS session_days;
DROP INDEX IF EXISTS habit_cases_at_idx;
DROP TABLE IF EXISTS habit_cases;
DROP TABLE IF EXISTS habits;
