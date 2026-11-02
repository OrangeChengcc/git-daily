-- +goose Up
CREATE TABLE user_favorites (
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    project_id text NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, project_id)
);

CREATE INDEX user_favorites_user_created_idx
    ON user_favorites (user_id, created_at DESC, project_id);

COMMENT ON TABLE user_favorites IS 'Projects saved by authenticated GitDaily users, ordered by creation time';

-- +goose Down
DROP TABLE user_favorites;
