-- +goose Up
-- PostgreSQL requires a table rebuild to change physical column order.
-- Goose executes the copy and swap in one transaction; dependent objects cause
-- DROP TABLE to fail safely rather than being removed with CASCADE.
SET LOCAL lock_timeout = '5s';
LOCK TABLE projects IN ACCESS EXCLUSIVE MODE;

CREATE TABLE projects_reordered (
    -- Stable application identity and GitHub repository identity.
    id text NOT NULL CONSTRAINT projects_id_check CHECK (id ~ '^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$'),
    github_id bigint,
    github_name text,
    github_full_name text,

    -- Author.
    owner_login text,
    owner_avatar_url text,

    -- Introduction, classification and technology.
    description text NOT NULL,
    github_description text,
    category text NOT NULL CONSTRAINT projects_category_fkey REFERENCES categories(name),
    language text,
    topics text[] NOT NULL DEFAULT '{}',
    license text,

    -- Statistics.
    stars bigint CONSTRAINT projects_stars_check CHECK (stars >= 0),
    forks bigint CONSTRAINT projects_forks_check CHECK (forks >= 0),
    subscribers_count bigint CONSTRAINT projects_subscribers_count_check CHECK (subscribers_count >= 0),
    open_issues bigint,

    -- Repository state.
    default_branch text,
    visibility text CONSTRAINT projects_visibility_check CHECK (visibility IN ('public', 'private', 'internal')),
    archived boolean NOT NULL DEFAULT false,
    disabled boolean NOT NULL DEFAULT false,
    is_fork boolean NOT NULL DEFAULT false,
    is_template boolean NOT NULL DEFAULT false,

    -- Links.
    html_url text,
    homepage text,
    clone_url text,
    ssh_url text,

    -- GitHub timestamps, followed by local synchronization state.
    github_created_at timestamptz,
    github_updated_at timestamptz,
    pushed_at timestamptz,
    synced_at timestamptz,
    sync_attempted_at timestamptz,
    sync_failed boolean NOT NULL DEFAULT false
);

INSERT INTO projects_reordered (
    id, github_id, github_name, github_full_name,
    owner_login, owner_avatar_url,
    description, github_description, category, language, topics, license,
    stars, forks, subscribers_count, open_issues,
    default_branch, visibility, archived, disabled, is_fork, is_template,
    html_url, homepage, clone_url, ssh_url,
    github_created_at, github_updated_at, pushed_at,
    synced_at, sync_attempted_at, sync_failed
)
SELECT
    id, github_id, COALESCE(NULLIF(github_name, ''), name), github_full_name,
    owner_login, owner_avatar_url,
    description, github_description, category, language, topics, license,
    stars, forks, subscribers_count, open_issues,
    default_branch, visibility, archived, disabled, is_fork, is_template,
    html_url, homepage, clone_url, ssh_url,
    github_created_at, github_updated_at, pushed_at,
    synced_at, sync_attempted_at, sync_failed
FROM projects;

DROP TABLE projects;
ALTER TABLE projects_reordered RENAME TO projects;
ALTER TABLE projects ADD CONSTRAINT projects_pkey PRIMARY KEY (id);
ALTER TABLE projects ADD CONSTRAINT projects_github_id_key UNIQUE (github_id);
CREATE INDEX projects_category_idx ON projects(category);

COMMENT ON COLUMN projects.id IS 'Stable application identifier; kept unchanged for existing local bookmarks';
COMMENT ON COLUMN projects.github_id IS 'GitHub repository numeric identifier';
COMMENT ON COLUMN projects.github_name IS 'GitHub repository name, also used for display; replaces curated name';
COMMENT ON COLUMN projects.github_full_name IS 'Latest owner/repository path returned by GitHub';
COMMENT ON COLUMN projects.owner_login IS 'GitHub owner.login';
COMMENT ON COLUMN projects.owner_avatar_url IS 'GitHub owner.avatar_url';
COMMENT ON COLUMN projects.description IS 'Chinese short introduction; reserved for AI summaries and not overwritten by GitHub sync';
COMMENT ON COLUMN projects.github_description IS 'Original GitHub repository description';
COMMENT ON COLUMN projects.license IS 'GitHub license SPDX identifier, falling back to license name';

-- +goose Down
-- Restores the old required columns, but not their former curated values or
-- physical order. Use a pre-migration backup to recover the exact old data.
ALTER TABLE projects
    ADD COLUMN name text,
    ADD COLUMN fallback_language text,
    ADD COLUMN position integer;

WITH ranked AS (
    SELECT id, row_number() OVER (ORDER BY stars DESC NULLS LAST, id ASC)::integer AS position
    FROM projects
)
UPDATE projects p SET
    name = COALESCE(p.github_name, split_part(p.id, '/', 2)),
    fallback_language = COALESCE(p.language, '未指定语言'),
    position = ranked.position
FROM ranked WHERE p.id = ranked.id;

ALTER TABLE projects
    ALTER COLUMN name SET NOT NULL,
    ALTER COLUMN fallback_language SET NOT NULL,
    ALTER COLUMN position SET NOT NULL,
    ADD CONSTRAINT projects_position_key UNIQUE (position);

COMMENT ON COLUMN projects.name IS 'Curated display name, separate from the GitHub repository name';
COMMENT ON COLUMN projects.github_name IS NULL;
COMMENT ON COLUMN projects.description IS 'Curated Chinese introduction, separate from the GitHub description';
