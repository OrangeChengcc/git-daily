-- +goose Up

-- The current development PostgreSQL does not ship pgvector. Keep the
-- embedding as a JSON number array for now so the index data model can be
-- migrated without blocking local database upgrades. Once pgvector is
-- available, this column can be converted to vector(D) and indexed with
-- HNSW/IVFFlat without changing the surrounding tables.
CREATE TABLE project_search_documents (
    project_id text PRIMARY KEY REFERENCES projects(id) ON DELETE CASCADE,
    search_text text NOT NULL,
    embedding jsonb,
    content_hash text NOT NULL CHECK (content_hash ~ '^[0-9a-f]{64}$'),
    embedding_model text,
    pipeline_version text NOT NULL DEFAULT 'search-v1',
    indexed_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CHECK (embedding IS NULL OR jsonb_typeof(embedding) = 'array')
);

CREATE INDEX project_search_documents_content_hash_idx
    ON project_search_documents (content_hash);

CREATE TABLE project_search_index_jobs (
    id bigserial PRIMARY KEY,
    project_id text NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    content_hash text NOT NULL CHECK (content_hash ~ '^[0-9a-f]{64}$'),
    embedding_model text NOT NULL,
    pipeline_version text NOT NULL DEFAULT 'search-v1',
    status text NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'processing', 'succeeded', 'failed')),
    attempts integer NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    available_at timestamptz NOT NULL DEFAULT now(),
    locked_at timestamptz,
    last_error text,
    created_at timestamptz NOT NULL DEFAULT now(),
    finished_at timestamptz,
    UNIQUE (project_id, content_hash, embedding_model, pipeline_version)
);

CREATE INDEX project_search_index_jobs_due_idx
    ON project_search_index_jobs (available_at, id)
    WHERE status IN ('pending', 'failed');

CREATE INDEX project_search_index_jobs_project_idx
    ON project_search_index_jobs (project_id, created_at DESC);

COMMENT ON TABLE project_search_documents IS
    'Canonical searchable text and embedding snapshot for each project';
COMMENT ON COLUMN project_search_documents.embedding IS
    'JSON number array until pgvector is installed; convert to vector(D) for production similarity search';
COMMENT ON TABLE project_search_index_jobs IS
    'Retryable embedding generation jobs keyed by project content and model version';

-- +goose Down
DROP TABLE project_search_index_jobs;
DROP TABLE project_search_documents;
