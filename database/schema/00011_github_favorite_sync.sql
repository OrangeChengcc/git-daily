-- +goose Up
ALTER TABLE user_favorites
    ADD COLUMN github_starred_at timestamptz,
    ADD COLUMN last_github_seen_at timestamptz;

DROP INDEX user_favorites_user_created_idx;
CREATE INDEX user_favorites_user_created_idx
    ON user_favorites (user_id, COALESCE(github_starred_at, created_at) DESC, project_id);

-- +goose Down
DROP INDEX user_favorites_user_created_idx;
CREATE INDEX user_favorites_user_created_idx
    ON user_favorites (user_id, created_at DESC, project_id);

ALTER TABLE user_favorites
    DROP COLUMN last_github_seen_at,
    DROP COLUMN github_starred_at;
