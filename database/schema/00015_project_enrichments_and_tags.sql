-- +goose Up
SET LOCAL lock_timeout = '5s';
LOCK TABLE projects, categories IN ACCESS EXCLUSIVE MODE;

CREATE TABLE project_enrichments (
    project_id text PRIMARY KEY REFERENCES projects(id) ON DELETE CASCADE,
    description text NOT NULL,
    generated_at timestamptz,
    generator_version text,
    source_hash text CHECK (source_hash IS NULL OR source_hash ~ '^[0-9a-f]{64}$'),
    updated_at timestamptz NOT NULL DEFAULT now()
);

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

-- Do not invent generation metadata for descriptions that were curated manually.
INSERT INTO project_enrichments (project_id, description, generated_at, generator_version, source_hash)
SELECT p.id, p.description,
       CASE WHEN s.status = 'ready' AND s.summary = p.description THEN s.generated_at END,
       CASE WHEN s.status = 'ready' AND s.summary = p.description THEN s.prompt_version END,
       CASE WHEN s.status = 'ready' AND s.summary = p.description THEN s.readme_hash END
FROM projects p
LEFT JOIN project_readme_summaries s ON s.project_id = p.id
WHERE p.description <> '';

-- Retain even unused real categories, but "unclassified" is absence of tags.
INSERT INTO tags (slug, name, display_order)
SELECT CASE name
           WHEN 'AI' THEN 'ai'
           WHEN '开发工具' THEN 'developer-tools'
           WHEN '设计' THEN 'design'
           WHEN '效率' THEN 'productivity'
           ELSE 'legacy-' || md5(name)
       END, name, position
FROM categories WHERE name <> '未分类';

INSERT INTO project_tags (project_id, tag_id, source)
SELECT p.id, t.id, 'legacy'
FROM projects p JOIN tags t ON t.name = p.category;

ALTER TABLE projects DROP COLUMN description, DROP COLUMN category;
DROP TABLE categories;

-- A single read model keeps list, detail and Trending joins consistent.
CREATE VIEW project_catalog AS
SELECT p.*, COALESCE(e.description, '')::text AS description,
       ARRAY(SELECT t.name FROM project_tags pt JOIN tags t ON t.id = pt.tag_id
             WHERE pt.project_id = p.id ORDER BY t.display_order, t.slug)::text[] AS tags
FROM projects p
LEFT JOIN project_enrichments e ON e.project_id = p.id;

COMMENT ON TABLE project_enrichments IS 'Application-owned project introduction, independent of GitHub synchronization';
COMMENT ON COLUMN project_enrichments.source_hash IS 'SHA-256 of the input used to generate the introduction; NULL for legacy curated content';
COMMENT ON TABLE project_tags IS 'Application tags; independent of the original GitHub topics';
COMMENT ON VIEW project_catalog IS 'Project read model; missing enrichments become empty descriptions and missing tags become empty arrays';

-- +goose Down
SET LOCAL lock_timeout = '5s';
LOCK TABLE projects, project_enrichments, tags, project_tags IN ACCESS EXCLUSIVE MODE;

-- The old schema cannot represent multiple tags. Fail rather than discard them.
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM project_tags GROUP BY project_id HAVING count(*) > 1) THEN
        RAISE EXCEPTION 'Cannot restore single categories while projects have multiple tags; restore a pre-migration backup instead';
    END IF;
END $$;
-- +goose StatementEnd

DROP VIEW project_catalog;
CREATE TABLE categories (
    name text PRIMARY KEY,
    position integer NOT NULL UNIQUE
);
INSERT INTO categories (name, position)
SELECT name, row_number() OVER (ORDER BY display_order, slug)::integer FROM tags;
INSERT INTO categories (name, position)
SELECT '未分类', COALESCE(MAX(position), 0) + 1 FROM categories
ON CONFLICT (name) DO NOTHING;

ALTER TABLE projects ADD COLUMN description text NOT NULL DEFAULT '',
                     ADD COLUMN category text NOT NULL DEFAULT '未分类' REFERENCES categories(name);
UPDATE projects p SET description = e.description FROM project_enrichments e WHERE e.project_id = p.id;
UPDATE projects p SET category = t.name FROM project_tags pt JOIN tags t ON t.id = pt.tag_id
WHERE pt.project_id = p.id;
ALTER TABLE projects ALTER COLUMN description DROP DEFAULT, ALTER COLUMN category DROP DEFAULT;
CREATE INDEX projects_category_idx ON projects(category);

DROP TABLE project_tags;
DROP TABLE tags;
DROP TABLE project_enrichments;
