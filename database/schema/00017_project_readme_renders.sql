-- +goose Up
CREATE TABLE project_readme_renders (
    project_id text PRIMARY KEY REFERENCES project_readmes(project_id) ON DELETE CASCADE,
    readme_hash text NOT NULL CHECK (readme_hash ~ '^[0-9a-f]{64}$'),
    source_url text NOT NULL,
    renderer_version text NOT NULL,
    html text NOT NULL,
    rendered_at timestamptz NOT NULL DEFAULT now()
);

COMMENT ON TABLE project_readme_renders IS 'Sanitized HTML fragments rendered in the background; matched to README content, source commit/path and renderer version';

-- +goose Down
DROP TABLE project_readme_renders;
