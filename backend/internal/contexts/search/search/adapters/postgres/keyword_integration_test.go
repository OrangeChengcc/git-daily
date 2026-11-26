package postgres

import (
	"database/sql"
	application "gitdaily/api/internal/contexts/search/search/application"
	"gitdaily/api/internal/testutil"
	"os"
	"reflect"
	"testing"

	"github.com/pressly/goose/v3"
)

// Keep the old query as an independent ranking oracle while changing retrieval.
const originalKeywordCandidates = `SELECT p.id AS project_id,
    (CASE WHEN lower(p.id) = lower((@p1)::text) OR lower(p.github_name) = lower((@p1)::text) THEN 100
       WHEN starts_with(lower(p.github_name), lower((@p1)::text)) THEN 80
       WHEN strpos(lower(p.id), lower((@p1)::text)) > 0 THEN 60 ELSE 0 END
     + CASE WHEN strpos(lower(COALESCE(p.github_description, '') || ' ' || p.description || ' ' || array_to_string(p.topics, ' ')), lower((@p1)::text)) > 0 THEN 10 ELSE 0 END
     + ts_rank_cd(to_tsvector('simple', COALESCE(d.search_text, p.id || ' ' || COALESCE(p.github_description, ''))), plainto_tsquery('simple', (@p1)))
    )::float8 AS keyword_score
FROM projects p LEFT JOIN project_search_documents d ON d.project_id = p.id
WHERE NOT p.disabled AND NOT p.archived
  AND (strpos(lower(p.id), lower((@p1)::text)) > 0
    OR strpos(lower(p.github_name), lower((@p1)::text)) > 0
    OR strpos(lower(COALESCE(p.github_description, '') || ' ' || p.description || ' ' || array_to_string(p.topics, ' ')), lower((@p1)::text)) > 0
    OR to_tsvector('simple', COALESCE(d.search_text, p.id || ' ' || COALESCE(p.github_description, ''))) @@ plainto_tsquery('simple', (@p1)))
ORDER BY keyword_score DESC, p.stars DESC NULLS LAST, p.id LIMIT 60
`

func TestKeywordCandidatesPreserveRankingAndGeneratedTokens(t *testing.T) {
	ctx, db := testutil.Database(t)
	exec := func(query string, args ...any) {
		t.Helper()
		if err := db.Exec(query, args...).Error; err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO projects(visibility,id,github_name,github_description,description,stars,topics,archived,disabled) VALUES('public','owner/browser','playwright','Browser automation','浏览器测试工具',100,ARRAY['testing'],false,false),('public','owner/fulltext','fulltext','Different purpose','',200,ARRAY['needle'],false,false),('public','owner/fallback','fallback','rareterm browser automation','',NULL,ARRAY[]::text[],false,false),('public','owner/local','local',NULL,'中文独有词条',1,ARRAY[]::text[],false,false),('public','owner/archived','archived','rareterm browser automation','',9999,ARRAY[]::text[],true,false),('public','owner/disabled','disabled','rareterm browser automation','',9999,ARRAY[]::text[],false,true);
 INSERT INTO projects(visibility,id,github_name,description,stars) SELECT 'public', 'owner/rank-'||n,'tool-'||n,'common tool',n FROM generate_series(1,80)n;`)
	exec(`INSERT INTO project_search_documents(project_id,search_text,content_hash,embedding_model,pipeline_version,embedding) VALUES
 ('owner/fulltext','rareterm browser automation needle',repeat('a',64),'fixture','fixture',?::text::public.vector),
 ('owner/archived','rareterm browser automation',repeat('a',64),'fixture','fixture',NULL),
 ('owner/disabled','rareterm browser automation',repeat('a',64),'fixture','fixture',NULL)`, VectorText(keywordTestVector(0)))
	for _, query := range []string{"browser automation", "rareterm", "needle", "playwright", "owner/browser", "中文独有词条", "common", "tool", "%_", "no-such-project", "RARETERM", "browser | automation"} {
		t.Run(query, func(t *testing.T) {
			var want []searchKeywordCandidatesRow
			if err := db.Raw(originalKeywordCandidates, sql.Named("p1", query)).Scan(&want).Error; err != nil {
				t.Fatal(err)
			}
			got, err := newQueries(db).SearchKeywordCandidates(ctx, query)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("keyword candidates/ranking changed for %q: got %+v; want %+v", query, got, want)
			}
		})
	}
	exec(`UPDATE project_search_documents SET search_text='uniquetoken replacement' WHERE project_id='owner/fulltext'`)
	hits, err := newQueries(db).SearchKeywordCandidates(ctx, "uniquetoken")
	if err != nil || len(hits) != 1 || hits[0].ProjectID != "owner/fulltext" {
		t.Fatal("generated tokens not updated with text", hits, err)
	}

	// Keyword preprocessing must not rewrite embedding data, including a rollback.
	fingerprint := func() string {
		t.Helper()
		var value string
		if err := db.Raw(`SELECT md5(string_agg(project_id||search_text||COALESCE(embedding::text,''),'' ORDER BY project_id)) FROM project_search_documents`).Scan(&value).Error; err != nil {
			t.Fatal(err)
		}
		return value
	}
	before := fingerprint()
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	migrations, err := goose.NewProvider(goose.DialectPostgres, pool, os.DirFS(testutil.DatabaseFiles("schema")))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = migrations.DownTo(ctx, 35); err != nil {
		t.Fatal(err)
	}
	if fingerprint() != before {
		t.Fatal("rollback changed embeddings or text")
	}
	if _, err = migrations.UpTo(ctx, 40); err != nil {
		t.Fatal(err)
	}
	if fingerprint() != before {
		t.Fatal("keyword migration changed embeddings or text")
	}
	hits, err = newQueries(db).SearchKeywordCandidates(ctx, "uniquetoken")
	if err != nil || len(hits) != 1 {
		t.Fatal("keyword rebuild failed after re-upgrade", hits, err)
	}
}

func keywordTestVector(axis int) []float32 {
	v := make([]float32, application.Dimensions)
	v[axis] = 1
	return v
}
