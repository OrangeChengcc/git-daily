# 项目搜索

统一分层规则见 [后端架构规范](../../../docs/backend-architecture.md)。

| 职责 | 文件 |
| --- | --- |
| `/api/v1/search`、`/api/v1/search/inspirations` | `handler.go` |
| 查询向量、关键词与语义融合、降级 | `service.go` |
| 增量索引与任务处理 | `index_service.go` |
| 每分钟索引调度 | `scheduler.go` |
| sqlc、任务锁、版本检查与事务发布 | `repository.go` |
| Redis 查询向量缓存 | `cache.go` |
| Embedding HTTP 协议 | `embedding.go` |
| 检索文本生成 | `document.go` |
| 业务类型与能力接口 | `model.go`、`interfaces.go` |

Service 只依赖 Store、QueryCache 和 Embedder。模型不可用时保留关键词结果；Redis 故障不阻止查询。任务发布前复查领取版本和源内容，过期任务不能覆盖更新结果。

配置 `EMBEDDING_API_KEY` 后，由 `internal/app/jobs.go` 启动索引调度。单次构建索引使用 `cmd/index-search`，复用 `Service.IndexAll`。查询与灵感数据的对外结构保持 OpenAPI 约定。

验证：`go test -race ./internal/search`。设置 `TEST_DATABASE_URL` 启用隔离 PostgreSQL/pgvector 集成测试，上游模型使用本地模拟服务。
