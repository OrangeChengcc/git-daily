# 用户收藏

统一分层规则见 [后端架构规范](../../../docs/backend-architecture.md)。

| 职责 | 文件 |
| --- | --- |
| 列表、添加、删除、手动同步 HTTP | `handler.go` |
| 收藏公开用例 | `service.go` |
| GitHub Star 写入、全量关系同步、导入未收录项目 | `sync_service.go` |
| 启动与周期同步 | `scheduler.go` |
| PostgreSQL 收藏与项目数据 | `repository.go` |
| 业务数据、错误与依赖 | `model.go`、`errors.go`、`interfaces.go` |
| HTTP 会话解析契约 | `http_interfaces.go` |

入口为 `/api/v1/me/favorites`，子路径 `/sync` 支持手动同步。Handler 校验 Origin、请求体和会话，把可信用户 ID 传给 Service；Service 不接触 Cookie、SQL 或 OAuth 明文 Token。

GitHub 已成功接受 Star 操作后再更新本地关系；完整同步成功后才删除本轮不再存在的收藏。已有项目按稳定 GitHub ID 关联，新项目导入后失效项目列表缓存。Token 刷新、撤销和上游操作由独立 `stars.Service` 完成。

`internal/app/jobs.go` 启动周期同步，间隔为 `SYNC_INTERVAL`。同步使用 Star 服务锁协调站内操作，全量同步失败保留已有关系；上游限流、网络错误与授权失效保持区别。

验证：`go test -race ./internal/favorites ./internal/stars`。设置 `TEST_DATABASE_URL` 启用独立 schema 集成测试。

## 模块内的模型与查询

收藏行与查询参数位于 `persistence_model.go`，幂等写入、排序和同步清理查询位于 `queries.go`；HTTP 请求与响应分别位于 `request.go`、`response.go`。
