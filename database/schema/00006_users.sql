-- +goose Up
CREATE TABLE users (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    github_id bigint NOT NULL UNIQUE CHECK (github_id > 0),
    github_login text NOT NULL CHECK (github_login <> ''),
    display_name text,
    avatar_url text,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    last_login_at timestamptz NOT NULL DEFAULT now()
);

COMMENT ON TABLE users IS 'GitDaily accounts identified by stable GitHub numeric IDs; OAuth tokens are not persisted';

-- +goose Down
DROP TABLE users;
