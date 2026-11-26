# 用户收藏

## 文件阅读地图

按“HTTP 输入输出 → 业务流程 → 数据类型与依赖 → 存储实现”的顺序阅读：

| 文件 | 职责 |
| --- | --- |
| `adapters/http/handler.go` | 收藏操作的 HTTP 输入输出、来源校验与会话解析接口 |
| `application/service.go` | 业务用例、规则和依赖协调 |
| `application/model.go` | 业务实体、输入和用例结果，不带 JSON/GORM 标签 |
| `application/interfaces.go` | 业务依赖契约；只使用业务类型 |
| `adapters/postgres/repository.go` | 数据库访问、存储类型转换和事务 |
| `adapters/postgres/persistence_model.go` | 私有 GORM 表映射、查询参数与结果投影 |
| `adapters/postgres/queries.go` | 模块私有 SQL/GORM 查询实现 |
| `application/errors.go` | 业务错误分类 |
| `adapters/jobs/scheduler.go` | 后台执行时机、取消和重试等待 |

统一分层规则见 [后端架构规范](../../../../../docs/backend-architecture.md)。

| 职责 | 文件 |
| --- | --- |
| 列表、添加、删除、手动同步 HTTP | `adapters/http/handler.go` |
| 收藏公开用例 | `application/service.go` |
| GitHub Star 写入、全量关系同步、导入未收录项目 | `application/sync_service.go` |
| 启动与周期同步 | `adapters/jobs/scheduler.go` |
| PostgreSQL 收藏与项目数据 | `adapters/postgres/repository.go` |
| 业务数据、错误与依赖 | `application/model.go`、`application/errors.go`、`application/interfaces.go` |
| HTTP 会话解析契约 | `adapters/http/handler.go` |

入口为 `/api/v1/me/favorites`，子路径 `/sync` 支持手动同步。Handler 校验 Origin、请求体和会话，把可信用户 ID 传给 Service；Service 不接触 Cookie、SQL 或 OAuth 明文 Token。

`GET /api/v1/me/favorites/projects` 只返回当前会话用户收藏的项目资料，按收藏时间排序，响应 `Cache-Control: no-store`。Service 先读取用户自己的收藏编号，再通过 Catalog 的 `ProjectsByIDs` 批量补齐资料；空收藏不查询 Catalog，目录返回顺序不影响收藏顺序，缺失条目被略过。这个读取流程不调用 GitHub，也不读取全站项目；前端用返回的收藏资料进行搜索与每页 15 条展示。

GitHub 已成功接受 Star 操作后再更新本地关系；完整同步成功后才删除本轮不再存在的收藏。已有项目按稳定 GitHub ID 关联，新项目导入后失效项目列表缓存。Token 刷新、撤销和上游操作由独立 `stars.Service` 完成。

完整同步优先一次批量解析本地项目，再批量 upsert 用户收藏关系；不支持批量能力的外部存储仍回退到逐条兼容路径。新项目导入完成后整批只失效一次项目列表缓存。

`internal/bootstrap/jobs.go` 启动周期同步，间隔为 `SYNC_INTERVAL`。添加/取消只在 GitHub 成功后幂等更新目标收藏，不再拉取全量 Star。全量同步与写入使用按用户隔离、可取消等待的进程内锁，锁覆盖上游请求和本地关系更新；不同用户可并发，空闲锁条目及时释放。全量同步失败保留已有关系；上游限流、网络错误与授权失效保持区别。

验证：`go test -race ./internal/contexts/personal_library/favorites ./internal/contexts/identity/stars`。设置 `TEST_DATABASE_URL` 启用独立 schema 集成测试。

## 模块内的模型与查询

收藏行位于 `adapters/postgres/persistence_model.go`，查询参数位于 `adapters/postgres/persistence_model.go`，幂等写入、排序和同步清理查询位于 `adapters/postgres/queries.go`；HTTP 请求与响应分别位于 `adapters/http/handler.go`。
