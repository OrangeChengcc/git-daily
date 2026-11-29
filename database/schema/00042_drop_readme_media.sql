-- +goose Up
SET LOCAL lock_timeout = '5s';
DROP TRIGGER public_media ON project_readme_media;
DROP TABLE project_readme_media;

-- +goose Down
-- Data is intentionally not restored; callers of the media API were removed.
SET LOCAL lock_timeout = '5s';
CREATE TABLE project_readme_media (
    project_id text NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    readme_hash text NOT NULL CHECK (readme_hash ~ '^[0-9a-f]{64}$'),
    position integer NOT NULL CHECK (position >= 0),
    kind text NOT NULL CHECK (kind IN ('image', 'animation', 'video')),
    url text NOT NULL,
    alt_text text,
    title text,
    recommended boolean NOT NULL DEFAULT false,
    PRIMARY KEY (project_id, readme_hash, position)
);
COMMENT ON TABLE project_readme_media IS 'External media URLs extracted from a README snapshot';
CREATE TRIGGER public_media BEFORE INSERT OR UPDATE ON project_readme_media FOR EACH ROW EXECUTE FUNCTION require_public_project_content();
