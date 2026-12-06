-- +goose Up
CREATE TABLE IF NOT EXISTS changes (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    run_id     uuid NOT NULL,
    flow       text NOT NULL,
    kind       text NOT NULL,
    reason     text NOT NULL,
    summary    text NOT NULL,
    paths      text[] NOT NULL,
    commit_sha text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    undone_at  timestamptz,
    undo_sha   text,
    CONSTRAINT changes_kind_chk CHECK (kind IN ('merged','moved','lifted','archived'))
);

CREATE INDEX IF NOT EXISTS changes_created_idx ON changes (created_at DESC);
CREATE INDEX IF NOT EXISTS changes_run_idx ON changes (run_id);

-- +goose Down
DROP INDEX IF EXISTS changes_run_idx;
DROP INDEX IF EXISTS changes_created_idx;
DROP TABLE IF EXISTS changes;
