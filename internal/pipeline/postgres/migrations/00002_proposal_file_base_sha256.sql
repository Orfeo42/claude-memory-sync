-- +goose Up
ALTER TABLE proposal_file ADD COLUMN IF NOT EXISTS base_sha256 text;

-- +goose Down
ALTER TABLE proposal_file DROP COLUMN IF EXISTS base_sha256;
