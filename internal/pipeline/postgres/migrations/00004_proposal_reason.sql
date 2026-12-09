-- +goose Up
ALTER TABLE proposal ADD COLUMN IF NOT EXISTS reason text NOT NULL DEFAULT '';
ALTER TABLE proposal_file ADD COLUMN IF NOT EXISTS note text NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE proposal_file DROP COLUMN IF EXISTS note;
ALTER TABLE proposal DROP COLUMN IF EXISTS reason;
