package searchprojects_test

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"gitdaily/api/internal/config"
	catalogdb "gitdaily/api/internal/contexts/catalog/adapters/outbound/postgres"
	searchdb "gitdaily/api/internal/contexts/search/adapters/outbound/postgres"
	searchclient "gitdaily/api/internal/contexts/search/adapters/outbound/upstream"
	"gitdaily/api/internal/contexts/search/application/searchprojects"
	"gitdaily/api/internal/platform/postgres"
	tasksdb "gitdaily/api/internal/scheduling/projecttasks/adapters/postgres"
)

const resumeMetricsEnv = "RESUME_METRICS"

type keywordOnlyEmbedder struct{ model string }

func (e keywordOnlyEmbedder) Model() string { return e.model }

func (keywordOnlyEmbedder) Embed(context.Context, []string) ([][]float32, error) {
	return nil, fmt.Errorf("keyword-only baseline")
}

type searchMetricRow struct {
	query    string
	group    string
	keyword  bool
	hybrid   bool
	degraded bool
}

func TestResumeSearchMetrics(t *testing.T) {
	if os.Getenv(resumeMetricsEnv) != "1" {
		t.Skip("set RESUME_METRICS=1 to run the offline search benchmark")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()

	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.EmbeddingAPIKey == "" {
		t.Fatal("EMBEDDING_API_KEY is required")
	}
	db, err := postgres.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer postgres.Close(db)

	store := searchdb.NewRepository(db, tasksdb.NewStore)
	projects := catalogdb.NewRepository(db, tasksdb.NewStore)
	var ids []string
	if err := db.WithContext(ctx).Raw(`SELECT id FROM projects
		WHERE visibility='public' AND NOT disabled AND NOT archived
		ORDER BY stars DESC NULLS LAST, id LIMIT 50`).Scan(&ids).Error; err != nil {
		t.Fatal(err)
	}
	if len(ids) != 50 {
		t.Fatalf("expected 50 control projects, got %d", len(ids))
	}

	queries := make([]searchMetricRow, 0, len(ids)+len(chineseSearchQueries)+len(englishSearchQueries))
	for _, id := range ids {
		queries = append(queries, searchMetricRow{query: id, group: "control"})
	}
	for _, query := range chineseSearchQueries {
		queries = append(queries, searchMetricRow{query: query, group: "semantic_zh"})
	}
	for _, query := range englishSearchQueries {
		queries = append(queries, searchMetricRow{query: query, group: "semantic_en"})
	}

	keyword := searchprojects.New(store, keywordOnlyEmbedder{model: cfg.EmbeddingModel}, nil, projects)
	hybrid := searchprojects.New(store, searchclient.NewClient(cfg.EmbeddingAPIURL, cfg.EmbeddingAPIKey, cfg.EmbeddingModel), nil, projects)

	for i := range queries {
		row := &queries[i]
		a, err := keyword.Search(ctx, row.query)
		if err != nil {
			t.Fatalf("keyword search %q: %v", row.query, err)
		}
		b, err := hybrid.Search(ctx, row.query)
		if err != nil {
			t.Fatalf("hybrid search %q: %v", row.query, err)
		}
		row.keyword = len(a.Projects) == 0
		row.hybrid = len(b.Projects) == 0
		row.degraded = b.Degraded || b.Mode != "hybrid"
	}

	reportSearchMetrics(t, "all", queries)
	reportSearchMetrics(t, "control", filterSearchMetrics(queries, "control"))
	reportSearchMetrics(t, "semantic_zh", filterSearchMetrics(queries, "semantic_zh"))
	reportSearchMetrics(t, "semantic_en", filterSearchMetrics(queries, "semantic_en"))
}

func filterSearchMetrics(rows []searchMetricRow, group string) []searchMetricRow {
	out := make([]searchMetricRow, 0, len(rows))
	for _, row := range rows {
		if row.group == group {
			out = append(out, row)
		}
	}
	return out
}

func reportSearchMetrics(t *testing.T, name string, rows []searchMetricRow) {
	t.Helper()
	var evaluated, keywordEmpty, hybridEmpty, degraded int
	var keywordNoResult []string
	for _, row := range rows {
		if row.degraded {
			degraded++
			continue
		}
		evaluated++
		if row.keyword {
			keywordEmpty++
			keywordNoResult = append(keywordNoResult, row.query)
		}
		if row.hybrid {
			hybridEmpty++
		}
	}
	if evaluated == 0 {
		t.Logf("%s: no evaluated queries (degraded=%d)", name, degraded)
		return
	}
	a := float64(keywordEmpty) / float64(evaluated) * 100
	b := float64(hybridEmpty) / float64(evaluated) * 100
	relative := 0.0
	if a > 0 {
		relative = (a - b) / a * 100
	}
	t.Logf("%s: N=%d keyword_no_result=%d (%.1f%%) hybrid_no_result=%d (%.1f%%) absolute=%.1fpp relative=%.1f%% degraded=%d",
		name, evaluated, keywordEmpty, a, hybridEmpty, b, a-b, relative, degraded)
	t.Logf("%s keyword no-result queries: %v", name, keywordNoResult)
}

var chineseSearchQueries = []string{
	"人工智能", "机器学习", "深度学习", "大语言模型", "聊天机器人",
	"图像生成", "语音识别", "计算机视觉", "数据分析", "数据可视化",
	"网页自动化", "浏览器测试", "前端框架", "后端框架", "数据库",
	"缓存", "消息队列", "微服务", "容器编排", "持续集成",
	"代码编辑器", "终端工具", "命令行工具", "网络爬虫", "网络安全",
	"渗透测试", "加密", "区块链", "移动应用", "安卓开发",
	"iOS 开发", "游戏引擎", "视频处理", "音频处理", "文件同步",
	"笔记软件", "知识管理", "任务管理", "日历", "电子邮件",
	"天气", "地图", "股票", "量化交易", "推荐系统",
	"搜索引擎", "自然语言处理", "强化学习", "自动驾驶", "物联网",
}

var englishSearchQueries = []string{
	"automate clicks and form filling in a web browser",
	"build a simple operating system kernel for learning",
	"self hosted alternative to google photos",
	"terminal based file manager with preview",
	"distributed key value store written in go",
	"machine learning library for tabular data",
	"static site generator for documentation",
	"real time chat application with websockets",
	"container orchestration for home servers",
	"command line tool to download videos",
	"open source alternative to notion",
	"database migration tool for postgres",
	"load testing tool for http apis",
	"web scraping framework with headless browser",
	"personal knowledge base with markdown",
	"api gateway with rate limiting",
	"event driven workflow engine",
	"observability platform for logs and traces",
	"code search engine for large repositories",
	"recommendation system for ecommerce",
	"speech to text model for meetings",
	"image generation model with stable diffusion",
	"vector database for semantic search",
	"pdf parsing and text extraction library",
	"spreadsheet formula engine in javascript",
	"keyboard driven note taking app",
	"self hosted password manager",
	"infrastructure as code for kubernetes",
	"continuous integration runner for github",
	"feature flag service for microservices",
	"distributed task queue with redis",
	"graphql server with schema stitching",
	"websocket server for multiplayer games",
	"3d rendering engine for the web",
	"audio editor for podcasts",
	"video transcoding pipeline",
	"email server with spam filtering",
	"calendar synchronization tool",
	"stock market data analysis",
	"quantitative trading backtesting",
	"reinforcement learning environment",
	"autonomous driving simulation",
	"iot device management platform",
	"home automation hub",
	"privacy focused analytics",
	"static analysis tool for go",
	"fuzzing tool for security testing",
	"encryption library for messaging",
	"blockchain explorer",
	"weather forecast api",
}
