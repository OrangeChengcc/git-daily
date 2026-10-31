-- +goose Up
CREATE TABLE categories (
    name text PRIMARY KEY,
    position integer NOT NULL UNIQUE
);

CREATE TABLE projects (
    id text PRIMARY KEY CHECK (id ~ '^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$'),
    name text NOT NULL,
    description text NOT NULL,
    category text NOT NULL REFERENCES categories(name),
    fallback_language text NOT NULL,
    position integer NOT NULL UNIQUE,
    github_id bigint UNIQUE,
    github_description text,
    language text,
    stars bigint CHECK (stars >= 0),
    forks bigint CHECK (forks >= 0),
    license text,
    owner_login text,
    owner_avatar_url text,
    github_created_at timestamptz,
    github_updated_at timestamptz,
    pushed_at timestamptz,
    open_issues bigint,
    default_branch text,
    topics text[] NOT NULL DEFAULT '{}',
    homepage text,
    archived boolean NOT NULL DEFAULT false,
    synced_at timestamptz,
    sync_attempted_at timestamptz,
    sync_failed boolean NOT NULL DEFAULT false
);

CREATE INDEX projects_category_idx ON projects(category);

-- +goose Down
DROP TABLE projects;
DROP TABLE categories;
