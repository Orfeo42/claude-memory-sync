-- +goose Up
ALTER TABLE habit_suggestions ADD COLUMN IF NOT EXISTS based_on timestamptz;
UPDATE habit_suggestions s SET based_on = r.until FROM habit_reviews r WHERE r.id = s.review_id AND s.based_on IS NULL;
ALTER TABLE habit_suggestions ALTER COLUMN based_on SET NOT NULL;

-- +goose Down
ALTER TABLE IF EXISTS habit_suggestions DROP COLUMN IF EXISTS based_on;
