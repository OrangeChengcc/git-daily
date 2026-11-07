-- +goose Up
SET LOCAL lock_timeout = '5s';
-- Cache tokenization at write time; this does not change embedding input.
ALTER TABLE project_search_documents ADD COLUMN search_vector tsvector
    GENERATED ALWAYS AS (to_tsvector('simple', search_text)) STORED;
CREATE INDEX project_search_documents_search_vector_idx
    ON project_search_documents USING gin (search_vector);
DROP INDEX project_search_documents_keywords_idx;
COMMENT ON COLUMN project_search_documents.search_vector IS 'Stored keyword tokens; regenerated automatically when search_text changes';

-- +goose Down
SET LOCAL lock_timeout = '5s';
CREATE INDEX project_search_documents_keywords_idx
    ON project_search_documents USING gin (to_tsvector('simple', search_text));
DROP INDEX project_search_documents_search_vector_idx;
ALTER TABLE project_search_documents DROP COLUMN search_vector;
