-- +goose Up
ALTER TABLE habit_cases
    ADD COLUMN IF NOT EXISTS sorted_habit_id text REFERENCES habits (id),
    ADD COLUMN IF NOT EXISTS sorted_verdict  text;

ALTER TABLE habits ADD COLUMN IF NOT EXISTS created_at timestamptz NOT NULL DEFAULT 'epoch';
ALTER TABLE habits ALTER COLUMN created_at SET DEFAULT now();

UPDATE habit_cases SET sorted_habit_id = habit_id, sorted_verdict = verdict
WHERE decided_at IS NULL AND deleted_at IS NULL AND sorted_verdict IS NULL;

CREATE TABLE IF NOT EXISTS habit_reviews (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    until      timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS habit_suggestions (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    review_id      uuid NOT NULL REFERENCES habit_reviews (id),
    kind           text NOT NULL,
    habit_id       text REFERENCES habits (id),
    name           text NOT NULL,
    definition     text NOT NULL,
    instead        text NOT NULL,
    signs          text[] NOT NULL,
    not_this       text[] NOT NULL,
    reason         text NOT NULL,
    case_ids       uuid[] NOT NULL,
    runs_found     integer NOT NULL,
    status         text NOT NULL DEFAULT 'pending',
    decided_reason text NOT NULL DEFAULT '',
    created_at     timestamptz NOT NULL DEFAULT now(),
    decided_at     timestamptz,
    CONSTRAINT habit_suggestions_kind_chk CHECK (kind IN ('new','definition')),
    CONSTRAINT habit_suggestions_habit_chk CHECK ((kind = 'definition') = (habit_id IS NOT NULL)),
    CONSTRAINT habit_suggestions_runs_chk CHECK (runs_found > 0),
    CONSTRAINT habit_suggestions_status_chk CHECK (status IN ('pending','approved','rejected'))
);

-- +goose Down
DROP TABLE IF EXISTS habit_suggestions;
DROP TABLE IF EXISTS habit_reviews;
ALTER TABLE habit_cases
    DROP COLUMN IF EXISTS sorted_habit_id,
    DROP COLUMN IF EXISTS sorted_verdict;
ALTER TABLE habits DROP COLUMN IF EXISTS created_at;
