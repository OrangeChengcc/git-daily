# 用户 GitHub Star 能力

## 文件阅读地图

本模块是内部业务能力，没有独立 HTTP 接口，因此不创建 Handler、Request 或 Response。阅读顺序为 `application/service.go` → `application/interfaces.go` → `application/errors.go`，具体 HTTP 客户端在 `internal/adapters/outbound/github`。

该模块没有独立 HTTP 路由。收藏与站点 Star 业务调用 `application/service.go`，共用用户授权读取、刷新、撤销和 GitHub Star 操作。

- `application/service.go`：检查、添加、删除、分页读取用户 Star，并协调操作与令牌刷新。
- `application/interfaces.go`：GitHub Client 能力；令牌存储和刷新复用 `auth` 的业务接口。
- `application/errors.go`：未连接 GitHub 等业务错误。

具体 GitHub HTTP 客户端位于 `internal/adapters/outbound/github`，实例在 `internal/bootstrap/app.go` 注入。Service 不持有 HTTP Request、数据库连接或 Redis 客户端。只有明确的授权失效才撤销本地 Token，网络错误与限流不伪装成未连接。

过期令牌刷新先通过 singleflight 合并进程内请求，再通过 `auth.TokenStore.UpdateGitHubToken` 串行化跨实例的读取、刷新与保存。存储实现持有 PostgreSQL 用户 Token 行锁；业务回调在锁内重新判断过期时间，因此其他实例已刷新时直接复用新令牌。刷新失败回滚、锁随事务释放，锁等待可随 context 取消。

验证：`go test -race ./internal/contexts/identity/stars/... ./internal/adapters/outbound/github`，使用模拟 GitHub，不修改真实账号 Star。

设置 `TEST_DATABASE_URL` 后执行 `go test -race ./internal/contexts/identity/stars/... -run TestPostgresRefreshAcrossInstancesIntegration -v`，使用独立数据库 schema，验证独立 Service 和 Repository 并发时只刷新一次。

统一格式见 [后端架构规范](../../../../../docs/backend-architecture.md)。
