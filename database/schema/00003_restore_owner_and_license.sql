-- +goose Up
ALTER TABLE projects
    ADD COLUMN owner_login text,
    ADD COLUMN owner_avatar_url text,
    ADD COLUMN license text;

COMMENT ON COLUMN projects.owner_login IS 'GitHub owner.login';
COMMENT ON COLUMN projects.owner_avatar_url IS 'GitHub owner.avatar_url';
COMMENT ON COLUMN projects.license IS 'GitHub license SPDX identifier, falling back to license name';

-- +goose Down
ALTER TABLE projects
    DROP COLUMN owner_login,
    DROP COLUMN owner_avatar_url,
    DROP COLUMN license;
