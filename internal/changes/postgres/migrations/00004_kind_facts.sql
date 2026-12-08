-- +goose Up
ALTER TABLE changes DROP CONSTRAINT IF EXISTS changes_kind_chk;
ALTER TABLE changes ADD CONSTRAINT changes_kind_chk CHECK (kind IN ('merged','moved','lifted','archived','rewritten','topics','facts'));

-- +goose Down
ALTER TABLE changes DROP CONSTRAINT IF EXISTS changes_kind_chk;
ALTER TABLE changes ADD CONSTRAINT changes_kind_chk CHECK (kind IN ('merged','moved','lifted','archived','rewritten','topics')) NOT VALID;
