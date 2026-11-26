package postgres

import (
	"context"
	"database/sql"

	"gorm.io/gorm"
)

type queries struct{ db *gorm.DB }

func newQueries(database *gorm.DB) *queries    { return &queries{db: database} }
func (q *queries) WithTx(tx *gorm.DB) *queries { return newQueries(tx) }

const countCurrentSearchDocuments = `SELECT count(*) FROM project_search_documents d JOIN projects p ON p.id = d.project_id
WHERE d.embedding IS NOT NULL AND d.embedding_model = (@p1) AND d.pipeline_version = (@p2)
  AND p.visibility = 'public' AND NOT p.disabled AND NOT p.archived
`

func (q *queries) CountCurrentSearchDocuments(ctx context.Context, arg countCurrentSearchDocumentsParams) (int64, error) {
	row := q.db.WithContext(ctx).Raw(countCurrentSearchDocuments, sql.Named("p1", arg.EmbeddingModel), sql.Named("p2", arg.PipelineVersion)).Row()
	var count int64
	err := row.Scan(&count)
	return count, err
}

const getProjectSearchDocument = `SELECT project_id, content_hash, embedding_model,
	       pipeline_version, embedding IS NOT NULL AS has_embedding
FROM project_search_documents WHERE project_id = (@p1)
`

func (q *queries) GetProjectSearchDocument(ctx context.Context, projectID string) (getProjectSearchDocumentRow, error) {
	var row getProjectSearchDocumentRow
	result := q.db.WithContext(ctx).Raw(getProjectSearchDocument, sql.Named("p1", projectID)).Scan(&row)
	if result.Error == nil && result.RowsAffected == 0 {
		return row, sql.ErrNoRows
	}
	return row, result.Error
}

func (q *queries) ListProjectSearchDocumentChecks(ctx context.Context, ids []string) ([]getProjectSearchDocumentRow, error) {
	var rows []getProjectSearchDocumentRow
	err := q.db.WithContext(ctx).Raw(`SELECT project_id, content_hash, embedding_model,
 pipeline_version, embedding IS NOT NULL AS has_embedding
 FROM project_search_documents WHERE project_id IN ?`, ids).Scan(&rows).Error
	return rows, err
}

const getSearchSource = `SELECT p.id, COALESCE(p.github_full_name, p.id)::text AS full_name,
       COALESCE(p.github_description, '')::text AS github_description,
       p.language, p.topics,
       COALESCE(left(r.content, 18000), '')::text AS readme
FROM projects p LEFT JOIN project_readmes r ON r.project_id = p.id AND NOT EXISTS (SELECT 1 FROM project_tasks t WHERE t.project_id=p.id AND t.task_type='readme' AND t.last_result='missing')
WHERE p.visibility = 'public' AND NOT p.disabled AND NOT p.archived AND p.id = (@p1)
ORDER BY p.stars DESC NULLS LAST, p.id
`

func (q *queries) GetSearchSource(ctx context.Context, id string) (getSearchSourceRow, error) {
	var row getSearchSourceRow
	result := q.db.WithContext(ctx).Raw(getSearchSource, sql.Named("p1", id)).Scan(&row)
	if result.Error == nil && result.RowsAffected == 0 {
		return row, sql.ErrNoRows
	}
	return row, result.Error
}

func (q *queries) ListSearchSourcesByIDs(ctx context.Context, ids []string) ([]getSearchSourceRow, error) {
	var rows []getSearchSourceRow
	err := q.db.WithContext(ctx).Raw(`SELECT p.id, COALESCE(p.github_full_name, p.id)::text AS full_name,
 COALESCE(p.github_description, '')::text AS github_description, p.language, p.topics,
 COALESCE(left(r.content, 18000), '')::text AS readme
 FROM projects p LEFT JOIN project_readmes r ON r.project_id = p.id
   AND NOT EXISTS (SELECT 1 FROM project_tasks t WHERE t.project_id=p.id AND t.task_type='readme' AND t.last_result='missing')
 WHERE p.visibility = 'public' AND NOT p.disabled AND NOT p.archived AND p.id IN ?`, ids).Scan(&rows).Error
	return rows, err
}

const listSearchDocumentVersions = `SELECT project_id, content_hash, embedding_model, pipeline_version
FROM project_search_documents WHERE embedding IS NOT NULL
`

func (q *queries) ListSearchDocumentVersions(ctx context.Context) ([]listSearchDocumentVersionsRow, error) {
	var items []listSearchDocumentVersionsRow
	result := q.db.WithContext(ctx).Raw(listSearchDocumentVersions).Scan(&items)
	return items, result.Error
}

const listSearchSources = `SELECT p.id, COALESCE(p.github_full_name, p.id)::text AS full_name,
       COALESCE(p.github_description, '')::text AS github_description,
       p.language, p.topics,
       COALESCE(left(r.content, 18000), '')::text AS readme
FROM projects p LEFT JOIN project_readmes r ON r.project_id = p.id AND NOT EXISTS (SELECT 1 FROM project_tasks t WHERE t.project_id=p.id AND t.task_type='readme' AND t.last_result='missing')
WHERE p.visibility = 'public' AND NOT p.disabled AND NOT p.archived
ORDER BY p.stars DESC NULLS LAST, p.id
`

func (q *queries) ListSearchSources(ctx context.Context) ([]listSearchSourcesRow, error) {
	var items []listSearchSourcesRow
	result := q.db.WithContext(ctx).Raw(listSearchSources).Scan(&items)
	return items, result.Error
}

const searchKeywordCandidates = `WITH fulltext_hits AS MATERIALIZED (
    SELECT d.project_id, ts_rank_cd(d.search_vector, plainto_tsquery('simple', (@p1))) AS rank_score
    FROM project_search_documents d
    WHERE d.search_vector @@ plainto_tsquery('simple', (@p1))
), unindexed AS MATERIALIZED (
	SELECT p.id, p.github_description
	FROM projects p LEFT JOIN project_search_documents d ON d.project_id = p.id
	WHERE d.project_id IS NULL AND p.visibility = 'public' AND NOT p.disabled AND NOT p.archived
), fallback_hits AS MATERIALIZED (
    SELECT p.id AS project_id,
        ts_rank_cd(to_tsvector('simple', p.id || ' ' || COALESCE(p.github_description, '')), plainto_tsquery('simple', (@p1))) AS rank_score
	    FROM unindexed p
	    WHERE to_tsvector('simple', p.id || ' ' || COALESCE(p.github_description, '')) @@ plainto_tsquery('simple', (@p1))
), candidates AS (
    SELECT project_id FROM fulltext_hits
    UNION SELECT project_id FROM fallback_hits
    UNION SELECT p.id FROM projects p
    WHERE p.visibility = 'public' AND NOT p.disabled AND NOT p.archived
	      AND p.search_match_text LIKE (
	          '%' || replace(replace(replace(lower((@p1)::text), '\', '\\'), '%', '\%'), '_', '\_') || '%'
	      ) ESCAPE '\'
	    UNION SELECT p.id FROM projects p
	    WHERE p.visibility = 'public' AND NOT p.disabled AND NOT p.archived
	      AND EXISTS (SELECT 1 FROM unnest(p.topics) AS topic WHERE strpos(lower(topic), lower((@p1)::text)) > 0)
)
SELECT p.id AS project_id,
    (CASE WHEN lower(p.id) = lower((@p1)::text) OR lower(p.github_name) = lower((@p1)::text) THEN 100
       WHEN starts_with(lower(p.github_name), lower((@p1)::text)) THEN 80
       WHEN strpos(lower(p.id), lower((@p1)::text)) > 0 THEN 60 ELSE 0 END
	     + CASE WHEN strpos(lower(COALESCE(p.github_description, '') || ' ' || p.description || ' ' || array_to_string(p.topics, ' ')), lower((@p1)::text)) > 0 THEN 10 ELSE 0 END
     + COALESCE(f.rank_score, b.rank_score, 0)
    )::float8 AS keyword_score
FROM candidates c JOIN projects p ON p.id = c.project_id
LEFT JOIN fulltext_hits f ON f.project_id = p.id
LEFT JOIN fallback_hits b ON b.project_id = p.id
WHERE p.visibility = 'public' AND NOT p.disabled AND NOT p.archived
ORDER BY keyword_score DESC, p.stars DESC NULLS LAST, p.id LIMIT 60
`

func (q *queries) SearchKeywordCandidates(ctx context.Context, query string) ([]searchKeywordCandidatesRow, error) {
	var items []searchKeywordCandidatesRow
	result := q.db.WithContext(ctx).Raw(searchKeywordCandidates, sql.Named("p1", query)).Scan(&items)
	return items, result.Error
}

const searchVectorCandidates = `SELECT d.project_id, (1 - (d.embedding <=> (@p1)::text::public.vector))::float8 AS similarity
FROM project_search_documents d JOIN projects p ON p.id = d.project_id
WHERE d.embedding IS NOT NULL AND d.embedding_model = (@p2)
  AND d.pipeline_version = (@p3) AND p.visibility = 'public' AND NOT p.disabled AND NOT p.archived
  AND (d.embedding <=> (@p1)::text::public.vector) <= 0.48
ORDER BY d.embedding <=> (@p1)::text::public.vector, d.project_id
LIMIT 60
`

func (q *queries) SearchVectorCandidates(ctx context.Context, arg searchVectorCandidatesParams) ([]searchVectorCandidatesRow, error) {
	var items []searchVectorCandidatesRow
	result := q.db.WithContext(ctx).Raw(searchVectorCandidates, sql.Named("p1", arg.Embedding), sql.Named("p2", arg.Model), sql.Named("p3", arg.Pipeline)).Scan(&items)
	return items, result.Error
}

const upsertProjectSearchDocument = `INSERT INTO project_search_documents (project_id, search_text, embedding, content_hash, embedding_model, pipeline_version, indexed_at)
VALUES ((@p1), (@p2), (@p6)::text::public.vector, (@p3), (@p4), (@p5), now())
ON CONFLICT (project_id) DO UPDATE SET
    search_text = EXCLUDED.search_text, embedding = EXCLUDED.embedding,
    content_hash = EXCLUDED.content_hash, embedding_model = EXCLUDED.embedding_model,
    pipeline_version = EXCLUDED.pipeline_version, indexed_at = now(), updated_at = now()
`

func (q *queries) UpsertProjectSearchDocument(ctx context.Context, arg upsertProjectSearchDocumentParams) error {
	return q.db.WithContext(ctx).Exec(upsertProjectSearchDocument, sql.Named("p1", arg.ProjectID), sql.Named("p2", arg.SearchText), sql.Named("p3", arg.ContentHash), sql.Named("p4", arg.EmbeddingModel), sql.Named("p5", arg.PipelineVersion), sql.Named("p6", arg.Embedding)).Error
}
