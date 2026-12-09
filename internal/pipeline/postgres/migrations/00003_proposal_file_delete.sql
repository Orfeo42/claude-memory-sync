-- +goose Up
ALTER TABLE proposal_file ADD COLUMN IF NOT EXISTS delete_file boolean NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE proposal_file DROP COLUMN IF EXISTS delete_file;
