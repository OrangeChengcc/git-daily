package projects

import (
	"context"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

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
		if _, err := provider.Up(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if after := scalar(`SELECT jsonb_agg(to_jsonb(p) ORDER BY id)::text FROM projects p`); before != after {
		t.Fatal("migration changed GitHub metadata, synchronization state or project identity")
	}
	if got := scalar(`SELECT count(*)::text FROM information_schema.columns WHERE table_schema=current_schema() AND table_name='projects' AND column_name IN ('description','category')`); got != "0" {
		t.Fatal("application content must leave the projects table", got)
	}
	if scalar(`SELECT (to_regclass(current_schema() || '.categories') IS NULL)::text`) != "true" {
		t.Fatal("old category table still exists")
	}
	if scalar(`SELECT count(*)::text FROM project_enrichments WHERE generated_at IS NULL AND source_hash IS NULL AND description='原有中文简介'`) != "1" {
		t.Fatal("curated introductions must survive without invented AI provenance")
	}
	if scalar(`SELECT count(*)::text FROM project_enrichments WHERE source_hash=repeat('a',64) AND generator_version='readme-v1' AND generated_at='2026-11-01T00:00:00Z'`) != "1" {
		t.Fatal("existing generation provenance was lost")
	}
	if scalar(`SELECT ((SELECT count(*) FROM user_favorites) + (SELECT count(*) FROM project_readmes) + (SELECT count(*) FROM project_search_documents))::text`) != "3" {
		t.Fatal("migration lost dependent data")
	}
	store := NewRepository(pool)
	empty, err := store.GetProject(ctx, "test/empty")
	if err != nil || empty.Description != "" || empty.Tags == nil || len(empty.Tags) != 0 {
		t.Fatalf("missing enrichment must not hide a project or produce null tags: %+v, %v", empty, err)
	}
	manual, err := store.GetProject(ctx, "test/manual")
	if err != nil || manual.Description != "原有中文简介" || !reflect.DeepEqual(manual.Tags, []string{"自定义分类"}) || !reflect.DeepEqual(manual.Topics, []string{"github-topic"}) {
		t.Fatalf("legacy labels and GitHub topics must remain separate: %+v, %v", manual, err)
	}
	// The old one-category schema must round-trip safely before multi-tag use.
	if _, err := provider.DownTo(ctx, 14); err != nil {
		t.Fatal(err)
	}
	if scalar(`SELECT description || ':' || category FROM projects WHERE id='test/manual'`) != "原有中文简介:自定义分类" {
		t.Fatal("rollback lost the original description or category")
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatal(err)
	}
	exec(`UPDATE tags SET aliases=ARRAY['artificial intelligence','人工智能'] WHERE slug='ai';
INSERT INTO project_tags(project_id,tag_id,source) SELECT 'test/manual',id,'ai' FROM tags WHERE slug='ai';`)
	multi, err := store.GetProject(ctx, "test/manual")
	if err != nil || !reflect.DeepEqual(multi.Tags, []string{"AI", "自定义分类"}) {
		t.Fatalf("project must support multiple ordered tags: %+v, %v", multi, err)
	}
	if _, err := provider.DownTo(ctx, 14); err == nil || !strings.Contains(err.Error(), "multiple tags") {
		t.Fatal("rollback must refuse to discard multiple tags", err)
	}
	if got, err := store.GetProject(ctx, "test/manual"); err != nil || len(got.Tags) != 2 {
		t.Fatal("failed rollback must be atomic", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO project_tags(project_id,tag_id) SELECT 'test/manual',id FROM tags WHERE slug='ai'`); err == nil {
		t.Fatal("duplicate tag assignment must be rejected")
	}
	exec(`DELETE FROM projects WHERE id='test/manual'`)
	if scalar(`SELECT ((SELECT count(*) FROM project_tags WHERE project_id='test/manual') + (SELECT count(*) FROM project_enrichments WHERE project_id='test/manual'))::text`) != "0" {
		t.Fatal("project deletion must cascade to enrichment and tags")
	}
	if scalar(`SELECT count(*)::text FROM tags`) != "2" {
		t.Fatal("project deletion must retain the shared tag dictionary")
	}
}
