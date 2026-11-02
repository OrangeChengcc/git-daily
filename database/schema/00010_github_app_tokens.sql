-- +goose Up
CREATE TABLE user_github_tokens (
    user_id uuid PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    access_token bytea NOT NULL,
    refresh_token bytea,
    access_token_expires_at timestamptz,
    refresh_token_expires_at timestamptz,
    scopes text[] NOT NULL DEFAULT '{}',
    updated_at timestamptz NOT NULL DEFAULT now(),
    revoked_at timestamptz
);

COMMENT ON TABLE user_github_tokens IS 'Encrypted GitHub App user-to-server tokens; plaintext tokens never leave the backend';

-- +goose Down
DROP TABLE user_github_tokens;
