package projects

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"testing"
	"time"

	"gitdaily/api/internal/testutil"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

func TestEnrichmentMigrationPostgresIntegration(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("set TEST_DATABASE_URL; test uses an isolated schema")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	schema := fmt.Sprintf("gitdaily_enrichment_test_%d", time.Now().UnixNano())
	quoted := pgx.Identifier{schema}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+quoted); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := admin.Exec(ctx, "DROP SCHEMA "+quoted+" CASCADE"); err != nil {
			t.Error(err)
		}
	}()
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	sqlDB := stdlib.OpenDB(*cfg.ConnConfig)
	defer sqlDB.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, os.DirFS("../../../database/schema"))
	if err != nil {
		t.Fatal(err)
	}
	exec := func(sql string) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	scalar := func(sql string) string {
		t.Helper()
		var value string
		if err := pool.QueryRow(ctx, sql).Scan(&value); err != nil {
			t.Fatal(err)
		}
		return value
	}
	if _, err := provider.UpTo(ctx, 14); err != nil {
		t.Fatal(err)
	}
	exec(`INSERT INTO categories VALUES ('AI',1),('自定义分类',2),('未分类',3);
INSERT INTO projects(id,description,category,github_description,topics) VALUES
 ('test/manual','原有中文简介','自定义分类','original description',ARRAY['github-topic']),
 ('test/generated','已有 AI 简介','AI',NULL,'{}'),
 ('test/empty','','未分类',NULL,'{}');
INSERT INTO project_readme_summaries(project_id,readme_hash,summary,status,prompt_version,generated_at)
 VALUES ('test/generated',repeat('a',64),'已有 AI 简介','ready','readme-v1','2026-11-01T00:00:00Z');
INSERT INTO project_readmes(project_id,source_url,content_hash,content,content_bytes,fetched_at)
 VALUES ('test/manual','https://example.com/README',repeat('b',64),'readme',6,now());
INSERT INTO project_search_documents(project_id,search_text,content_hash)
 VALUES ('test/manual','search content',repeat('c',64));
INSERT INTO users(id,github_id,github_login,registration_number)
 VALUES ('00000000-0000-0000-0000-000000000001',123,'test-user',1);
INSERT INTO user_favorites(user_id,project_id)
 VALUES ('00000000-0000-0000-0000-000000000001','test/manual');`)
	before := scalar(`SELECT jsonb_agg(to_jsonb(p) - 'description' - 'category' ORDER BY id)::text FROM projects p`)
	for range 2 {
		if _, err := provider.UpTo(ctx, 15); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO project_enrichments(project_id,description) VALUES ('test/empty','')`)
	if after := scalar(`SELECT jsonb_agg(to_jsonb(p) ORDER BY id)::text FROM projects p`); before != after {
		t.Fatal("migration changed GitHub metadata, synchronization state or project identity")
	}
	if got := scalar(`SELECT count(*)::text FROM information_schema.columns WHERE table_schema=current_schema() AND table_name='projects' AND column_name IN ('description','category')`); got != "0" {
		t.Fatal("application content must leave the projects table", got)
	}
	if scalar(`SELECT (to_regclass(current_schema() || '.categories') IS NULL)::text`) != "true" {
		t.Fatal("old category table still exists")
	}
	if scalar(`SELECT count(*)::text FROM project_enrichments WHERE description='原有中文简介'`) != "1" {
		t.Fatal("curated introductions must survive migration")
	}
	if scalar(`SELECT count(*)::text FROM project_enrichments WHERE description='已有 AI 简介'`) != "1" {
		t.Fatal("existing introductions must survive migration")
	}
	if scalar(`SELECT ((SELECT count(*) FROM user_favorites) + (SELECT count(*) FROM project_readmes) + (SELECT count(*) FROM project_search_documents))::text`) != "3" {
		t.Fatal("migration lost dependent data")
	}
	store := NewRepository(testutil.GORM(t, pool))
	empty, err := store.GetProject(ctx, "test/empty")
	if err != nil || empty.Description != "" {
		t.Fatalf("missing enrichment must not hide a project: %+v, %v", empty, err)
	}
	manual, err := store.GetProject(ctx, "test/manual")
	if err != nil || manual.Description != "原有中文简介" || !reflect.DeepEqual(manual.Topics, []string{"github-topic"}) {
		t.Fatalf("original introductions and GitHub topics must survive: %+v, %v", manual, err)
	}
	// Exercise removal with both populated tag data and an existing search index.
	if _, err := provider.UpTo(ctx, 23); err != nil {
		t.Fatal(err)
	}
	exec(`UPDATE tags SET aliases=ARRAY['removed-alias'] WHERE slug='ai';
INSERT INTO project_tags(project_id,tag_id,source) SELECT 'test/manual',id,'ai' FROM tags WHERE slug='ai';
INSERT INTO project_search_index_jobs(project_id,content_hash,embedding_model,search_text)
 VALUES ('test/manual',repeat('d',64),'test-model','removed-alias');`)
	retained := scalar(`SELECT jsonb_agg(to_jsonb(p) ORDER BY id)::text FROM projects p`)
	enrichments := scalar(`SELECT jsonb_agg(jsonb_build_object('project_id', e.project_id, 'description', e.description) ORDER BY e.project_id)::text FROM project_enrichments e`)
	for range 2 {
		if _, err := provider.Up(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if scalar(`SELECT count(*)::text FROM project_enrichments WHERE status='ready' AND description IN ('原有中文简介','已有 AI 简介')`) != "2" {
		t.Fatal("existing introductions must become ready enrichments")
	}
	if scalar(`SELECT count(*)::text FROM project_enrichments WHERE status='pending' AND project_id='test/empty'`) != "1" {
		t.Fatal("empty introductions must become pending generation work")
	}
	if scalar(`SELECT (to_regclass(current_schema() || '.tags') IS NULL AND to_regclass(current_schema() || '.project_tags') IS NULL)::text`) != "true" {
		t.Fatal("application tag tables must be removed")
	}
	if scalar(`SELECT jsonb_agg(to_jsonb(p) ORDER BY id)::text FROM projects p`) != retained || scalar(`SELECT jsonb_agg(jsonb_build_object('project_id', e.project_id, 'description', e.description) ORDER BY e.project_id)::text FROM project_enrichments e`) != enrichments {
		t.Fatal("removing labels must preserve all project and introduction data")
	}
	if scalar(`SELECT ((SELECT count(*) FROM user_favorites) + (SELECT count(*) FROM project_readmes))::text`) != "2" {
		t.Fatal("removing labels lost dependent source data")
	}
	if scalar(`SELECT ((SELECT count(*) FROM project_search_documents) + (SELECT count(*) FROM project_search_index_jobs))::text`) != "0" {
		t.Fatal("search indexes containing removed labels must be invalidated")
	}
	got, err := store.GetProject(ctx, "test/manual")
	if err != nil || got.Description != manual.Description || !reflect.DeepEqual(got.Topics, manual.Topics) {
		t.Fatalf("current read model lost introduction or GitHub topics: %+v, %v", got, err)
	}
	payload, err := json.Marshal(NewProjectResponse(got))
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(payload, &fields); err != nil {
		t.Fatal(err)
	}
	for _, removed := range []string{"tags", "category", "categories"} {
		if _, exists := fields[removed]; exists {
			t.Fatal("removed label fields leaked in API", removed)
		}
	}
	// Downgrade restores the previous structure, without inventing deleted labels.
	if _, err := provider.DownTo(ctx, 23); err != nil {
		t.Fatal(err)
	}
	if scalar(`SELECT count(*)::text FROM tags`) != "0" {
		t.Fatal("downgrade must not invent old labels")
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatal(err)
	}
	exec(`DELETE FROM projects WHERE id='test/manual'`)
	if scalar(`SELECT count(*)::text FROM project_enrichments WHERE project_id='test/manual'`) != "0" {
		t.Fatal("project deletion must still cascade to enrichment")
	}
}
