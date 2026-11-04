-- +goose Up
SET LOCAL lock_timeout = '5s';
CREATE EXTENSION IF NOT EXISTS vector WITH SCHEMA public;
ALTER TABLE project_search_documents DROP CONSTRAINT project_search_documents_embedding_check;
ALTER TABLE project_search_documents ALTER COLUMN embedding TYPE public.vector(1024)
    USING embedding::text::public.vector(1024);
ALTER TABLE project_search_index_jobs ADD COLUMN search_text text NOT NULL DEFAULT '';
CREATE INDEX project_search_documents_keywords_idx
    ON project_search_documents USING gin (to_tsvector('simple', search_text));
CREATE INDEX project_search_index_jobs_processing_idx
    ON project_search_index_jobs (locked_at) WHERE status = 'processing';
COMMENT ON COLUMN project_search_documents.embedding IS '1024-dimensional Qwen3 embeddings; compare only within the same model and pipeline version';

-- +goose Down
DROP INDEX project_search_index_jobs_processing_idx;
DROP INDEX project_search_documents_keywords_idx;
ALTER TABLE project_search_index_jobs DROP COLUMN search_text;
ALTER TABLE project_search_documents ALTER COLUMN embedding TYPE jsonb USING embedding::text::jsonb;
ALTER TABLE project_search_documents ADD CONSTRAINT project_search_documents_embedding_check
    CHECK (embedding IS NULL OR jsonb_typeof(embedding) = 'array');
-- The shared vector extension is retained for other schemas/applications.
