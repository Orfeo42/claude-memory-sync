-- +goose Up
ALTER TABLE habits ADD COLUMN IF NOT EXISTS trend_since timestamptz;
UPDATE habits SET trend_since = created_at WHERE trend_since IS NULL;
ALTER TABLE habits ALTER COLUMN trend_since SET DEFAULT now();
ALTER TABLE habits ALTER COLUMN trend_since SET NOT NULL;

ALTER TABLE habit_suggestions ADD COLUMN IF NOT EXISTS based_on timestamptz;
UPDATE habit_suggestions s SET based_on = r.until FROM habit_reviews r WHERE r.id = s.review_id AND s.based_on IS NULL;
ALTER TABLE habit_suggestions ALTER COLUMN based_on SET NOT NULL;

-- +goose Down
ALTER TABLE IF EXISTS habit_suggestions DROP COLUMN IF EXISTS based_on;
ALTER TABLE IF EXISTS habits DROP COLUMN IF EXISTS trend_since;
