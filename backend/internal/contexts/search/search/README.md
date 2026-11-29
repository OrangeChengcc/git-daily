# 项目搜索

## 文件阅读地图

按“HTTP 输入输出 → 业务流程 → 数据类型与依赖 → 存储实现”的顺序阅读：

| 文件 | 职责 |
| --- | --- |
| `adapters/http/handler.go` | 搜索与灵感的 HTTP 输入输出、参数解析与响应转换 |
| `application/service.go` | 业务用例、规则和依赖协调 |
| `application/model.go` | 业务实体、输入和用例结果，不带 JSON/GORM 标签 |
| `application/interfaces.go` | 业务依赖契约；只使用业务类型 |
| `adapters/postgres/repository.go` | 数据库访问、存储类型转换和事务 |
| `adapters/postgres/persistence_model.go` | 私有 GORM 表映射、查询参数与结果投影 |
| `adapters/postgres/queries.go` | 模块私有 SQL/GORM 查询实现 |
| `adapters/redis/cache.go` | 缓存读写、私有 JSON 格式及业务类型转换 |
| `../../../process/projecttasks/adapters/jobs/scheduler.go` | 共享后台调度、取消和连续批处理 |

灵感的表与查询投影在 `adapters/postgres/inspiration_persistence_model.go`，查询实现仍在 `adapters/postgres/inspiration_queries.go`。

统一分层规则见 [后端架构规范](../../../../../docs/backend-architecture.md)。

| 职责 | 文件 |
| --- | --- |
| `/api/v1/search`、`/api/v1/search/inspirations` | `adapters/http/handler.go` |
| 查询向量、关键词与语义融合、降级 | `application/service.go` |
| 增量索引与任务处理 | `application/index_service.go` |
| 启动及每 24 小时扫描、每分钟消费到期任务 | `../../../process/projecttasks/adapters/jobs/scheduler.go`、`../../../bootstrap/jobs.go` |
| GORM、任务锁、版本检查与事务发布 | `adapters/postgres/repository.go` |
| Redis 查询向量缓存 | `adapters/redis/cache.go` |
| Embedding HTTP 协议 | `adapters/upstream/embedding.go` |
| 检索文本生成 | `application/document.go` |
| 业务类型与能力接口 | `application/model.go`、`application/interfaces.go` |

Service 只依赖 Store、ProjectReader、QueryCache 和 Embedder。模型不可用时保留关键词结果；Redis 故障不阻止查询。任务发布前复查领取版本和源内容，过期任务不能覆盖更新结果。

搜索结果的 `description` 保持项目站内中文简介，不再回填 GitHub 原始描述；`githubDescription` 独立保留。中文简介未生成时由前端显示占位。

配置 `EMBEDDING_API_KEY` 后，由 `internal/bootstrap/jobs.go` 启动索引调度。单次构建索引使用 `cmd/index-search`，复用 `Service.IndexAll`。查询与灵感数据的对外结构保持 OpenAPI 约定。

验证：`go test -race ./internal/contexts/search/search`。设置 `TEST_DATABASE_URL` 启用隔离 PostgreSQL/pgvector 集成测试，上游模型使用本地模拟服务。

检索文本只使用仓库名、GitHub 原始简介、语言、GitHub Topics 与 README，不读取应用标签。00024 清理旧索引及任务，流水线更新为 `qwen3-search-v2`，后台按现有配置重建；索引为空时保留关键词搜索。

## 模块内的模型与查询

索引任务、向量文档、灵感及查询投影由 `adapters/postgres/persistence_model.go`、`adapters/postgres/inspiration_persistence_model.go` 私有定义，查询在 `adapters/postgres/queries.go` 和 `adapters/postgres/inspiration_queries.go`。项目详情通过 `ProjectReader` 业务接口注入，Service 保留检索排序，不导入项目存储模型。

00030 将索引任务迁至 `project_tasks`（search）。00035 起统一在启动及每 24 小时全量核对当前文本哈希，缺少文档或哈希、模型、流水线版本不一致才入队；项目和 README 内容变化不再立即请求搜索任务。每分钟消费队列和重试，成功批次间隔一秒；发布前校验租约令牌与源内容，领取时跳过已有相同向量。任务不再保存输入快照或历史，成功文档继续保留。详见 [项目统一任务](../../../process/projecttasks/README.md)。

00034 起采用 `qwen3-search-v3`：向量来源不读取站内中文简介；更新 `projects.description` 不再触发搜索索引。简介仍用于展示和直接关键词匹配。启动校准或 `index-search` 重建当前 v3 文档，迁移保留已有文档、任务和租约。

搜索性能：00036 生成列 `search_vector` 在写入文本时预计算全文检索词，GIN 索引负责全文召回；只有缺少搜索文档的项目进入回退分支，避免对已索引项目重复 `to_tsvector`。Service 用 singleflight 合并相同查询的完整检索流程，取消只影响当前等待者，共享任务最多十秒，不同查询仍受四个并行模型请求限制。索引任务按批次读取来源和版本元数据，释放租约使用单条批量 UPDATE；缓存仍仅保存查询向量 24 小时。

00040 为项目 ID、名称和简介的包含匹配增加 `pg_trgm` GIN 索引，并为当前 Qwen3 v3 向量增加局部 HNSW 索引；Topics 保留小数组回退匹配。更换 Embedding 模型或流水线版本时，需要同步调整局部 HNSW 索引定义。

匿名搜索由 httpx.PublicRateLimit / ratelimit 保护；Redis 共享模型日预算只在缓存未命中时收费，失败或额度耗尽降级关键词。检索并发上限 16，查询向量缓存上限 5000。所有候选与索引源必须 visibility=public。
