-- +goose Up
SET LOCAL lock_timeout = '5s';

-- Recreate the read view because PostgreSQL cannot remove a view column in place.
DROP VIEW project_catalog;
DROP TABLE project_tags;
DROP TABLE tags;

CREATE VIEW project_catalog AS
SELECT p.*, COALESCE(e.description, '')::text AS description
FROM projects p
LEFT JOIN project_enrichments e ON e.project_id = p.id;

COMMENT ON VIEW project_catalog IS 'Project read model with an optional application-owned introduction';

-- Derived search text and embeddings contain the removed labels/aliases.
-- The index worker rebuilds them from the remaining source fields using v2.
DELETE FROM project_search_index_jobs;
DELETE FROM project_search_documents;

-- +goose Down
SET LOCAL lock_timeout = '5s';
DROP VIEW project_catalog;

-- Structure only: deleted labels and assignments require the pre-upgrade backup.
CREATE TABLE tags (
    id bigserial PRIMARY KEY,
    slug text NOT NULL UNIQUE CHECK (btrim(slug) <> ''),
    name text NOT NULL UNIQUE,
    aliases text[] NOT NULL DEFAULT '{}',
    display_order integer NOT NULL DEFAULT 0
);
CREATE TABLE project_tags (
    project_id text NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    tag_id bigint NOT NULL REFERENCES tags(id) ON DELETE CASCADE,
    source text NOT NULL DEFAULT 'manual' CHECK (source IN ('manual', 'ai', 'legacy')),
    PRIMARY KEY (project_id, tag_id)
);
CREATE INDEX project_tags_tag_id_idx ON project_tags(tag_id, project_id);

CREATE VIEW project_catalog AS
SELECT p.*, COALESCE(e.description, '')::text AS description,
       ARRAY(SELECT t.name FROM project_tags pt JOIN tags t ON t.id = pt.tag_id
             WHERE pt.project_id = p.id ORDER BY t.display_order, t.slug)::text[] AS tags
FROM projects p
LEFT JOIN project_enrichments e ON e.project_id = p.id;
COMMENT ON TABLE project_tags IS 'Application tags; independent of the original GitHub topics';
COMMENT ON VIEW project_catalog IS 'Project read model; missing enrichments become empty descriptions and missing tags become empty arrays';

DELETE FROM project_search_index_jobs;
DELETE FROM project_search_documents;
