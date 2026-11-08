-- +goose Up
SET LOCAL lock_timeout = '5s';

-- Keep the substring fallback searchable without recomputing the common project
-- fields for every request. The column is lower-cased for trigram matching.
ALTER TABLE projects ADD COLUMN search_match_text text GENERATED ALWAYS AS (
    lower(
        COALESCE(id, '') || ' ' ||
        COALESCE(github_name, '') || ' ' ||
        COALESCE(github_description, '') || ' ' ||
        COALESCE(description, '')
    )
) STORED;

CREATE EXTENSION IF NOT EXISTS pg_trgm WITH SCHEMA public;
CREATE INDEX projects_search_match_trgm_idx
    ON projects USING gin (search_match_text public.gin_trgm_ops);

-- Search currently stores 1024-dimensional Qwen3 vectors under this pipeline.
-- A partial HNSW index keeps unrelated model/pipeline rows out of the ANN graph.
CREATE INDEX project_search_documents_embedding_hnsw_idx
    ON project_search_documents USING hnsw (embedding public.vector_cosine_ops)
    WHERE embedding IS NOT NULL
      AND embedding_model = 'Qwen/Qwen3-Embedding-4B'
      AND pipeline_version = 'qwen3-search-v3';

-- +goose Down
SET LOCAL lock_timeout = '5s';
DROP INDEX project_search_documents_embedding_hnsw_idx;
DROP INDEX projects_search_match_trgm_idx;
ALTER TABLE projects DROP COLUMN search_match_text;
