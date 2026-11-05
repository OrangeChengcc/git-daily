# 用户 GitHub Star 能力

该模块没有独立 HTTP 路由。收藏与站点 Star 业务调用 `service.go`，共用用户授权读取、刷新、撤销和 GitHub Star 操作。

- `service.go`：检查、添加、删除、分页读取用户 Star，并协调操作与令牌刷新。
- `interfaces.go`：GitHub Client 能力；令牌存储和刷新复用 `auth` 的业务接口。
- `errors.go`：未连接 GitHub 等业务错误。

具体 GitHub HTTP 客户端位于 `internal/github`，实例在 `internal/app/app.go` 注入。Service 不持有 HTTP Request、数据库连接或 Redis 客户端。只有明确的授权失效才撤销本地 Token，网络错误与限流不伪装成未连接。

验证：`go test -race ./internal/stars ./internal/github`，使用模拟 GitHub，不修改真实账号 Star。

统一格式见 [后端架构规范](../../../docs/backend-architecture.md)。
