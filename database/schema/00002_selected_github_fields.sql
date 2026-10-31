-- +goose Up
ALTER TABLE projects
    ADD COLUMN github_name text,
    ADD COLUMN github_full_name text,
    ADD COLUMN html_url text,
    ADD COLUMN subscribers_count bigint CHECK (subscribers_count >= 0),
    ADD COLUMN disabled boolean NOT NULL DEFAULT false,
    ADD COLUMN visibility text CHECK (visibility IN ('public', 'private', 'internal')),
    ADD COLUMN is_fork boolean NOT NULL DEFAULT false,
    ADD COLUMN is_template boolean NOT NULL DEFAULT false,
    ADD COLUMN clone_url text,
    ADD COLUMN ssh_url text,
    DROP COLUMN license,
    DROP COLUMN owner_login,
    DROP COLUMN owner_avatar_url;

COMMENT ON COLUMN projects.id IS 'Stable application identifier; kept unchanged for existing local bookmarks';
COMMENT ON COLUMN projects.name IS 'Curated display name, separate from the GitHub repository name';
COMMENT ON COLUMN projects.description IS 'Curated Chinese introduction, separate from the GitHub description';
COMMENT ON COLUMN projects.github_full_name IS 'Latest owner/repository path returned by GitHub';

-- +goose Down
-- Removed owner/license values cannot be reconstructed by Down; restore a pre-migration backup if needed.
ALTER TABLE projects
    ADD COLUMN license text,
    ADD COLUMN owner_login text,
    ADD COLUMN owner_avatar_url text,
    DROP COLUMN github_name,
    DROP COLUMN github_full_name,
    DROP COLUMN html_url,
    DROP COLUMN subscribers_count,
    DROP COLUMN disabled,
    DROP COLUMN visibility,
    DROP COLUMN is_fork,
    DROP COLUMN is_template,
    DROP COLUMN clone_url,
    DROP COLUMN ssh_url;

COMMENT ON COLUMN projects.id IS NULL;
COMMENT ON COLUMN projects.name IS NULL;
COMMENT ON COLUMN projects.description IS NULL;
