-- +goose Up
SET LOCAL lock_timeout = '5s';
ALTER TABLE project_tasks
  ADD COLUMN input_hash text
    CHECK (input_hash IS NULL OR input_hash ~ '^[0-9a-f]{64}$');
COMMENT ON COLUMN project_tasks.input_hash IS 'Latest name/GitHub description/topics hash observed by the description reconciler';

-- Existing rows receive a baseline from the Go reconciler. This avoids
-- regenerating all existing nonempty descriptions merely because this migration
-- was deployed. New projects remain immediate through the INSERT trigger.
-- +goose Down
SET LOCAL lock_timeout = '5s';
ALTER TABLE project_tasks DROP COLUMN input_hash;
