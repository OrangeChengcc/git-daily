# GitHub 登录

## 文件阅读地图

按“HTTP 输入输出 → 业务流程 → 数据类型与依赖 → 存储实现”的顺序阅读：

| 文件 | 职责 |
| --- | --- |
| `adapters/http/handler.go` | 登录、回调、会话的 HTTP 输入输出、Cookie 与错误映射 |
| `application/service.go` | 业务用例、规则和依赖协调 |
| `application/model.go` | 业务实体、输入和用例结果，不带 JSON/GORM 标签 |
| `application/interfaces.go` | 业务依赖契约；只使用业务类型 |
| `adapters/postgres/repository.go` | 数据库访问、存储类型转换和事务 |
| `adapters/postgres/persistence_model.go` | 私有 GORM 表映射、查询参数与结果投影 |
| `adapters/postgres/queries.go` | 模块私有 SQL/GORM 查询实现 |
| `adapters/redis/store.go` | Redis 流程与会话存储、私有 JSON 格式 |
| `adapters/upstream/github.go` | GitHub OAuth 客户端、上游协议结构及转换 |
| `application/errors.go` | 业务错误分类 |

Token 表和查询参数在 `adapters/postgres/token_persistence_model.go`；Cookie、安全校验和重定向留在 HTTP 边界，上游字段转换在 `adapters/upstream/github.go`。

Go 负责 GitHub OAuth App 用户授权、Token 交换与用户资料读取，PostgreSQL 保存 users 和加密后的 GitHub 用户 Token，Redis 保存一次性授权流程与登录会话。浏览器通过 Next.js 的 /api/auth/* 同源代理访问 Go；授权回调必须指向前端公开地址。

GitHub OAuth App 请求 `public_repo offline_access`，实现公开仓库 Star 的直接写入和双向同步。`public_repo` 同时包含公开仓库代码及其他操作权限，登录页会明确提示；`offline_access` 使访问令牌 8 小时过期并支持刷新。独立 Star 服务负责令牌读取、刷新、撤销和 Star API 调用，收藏模块不接触明文令牌。详见 [验证记录](../../../../../docs/github-star-permission-validation.md)。只有 GitHub 明确返回 401 时才撤销本地 Token；上游故障不会隐藏已有收藏。

- GET /api/auth/github：创建随机 state、浏览器绑定 Cookie、PKCE verifier，跳转 GitHub OAuth App 用户授权页，固定申请 `public_repo offline_access`。
- GET /api/auth/github/callback：通过 state 与浏览器 Cookie 原子消费流程，用 code/verifier 换用户 Token，读取 /user 并按 github_id 更新用户，Token 加密写入 PostgreSQL，通过 Redis Lua 原子保存新会话并撤销旧会话，成功后设置新会话 Cookie。新会话写入失败时不删除旧会话，也不覆盖浏览器原有会话 Cookie。
- GET /api/auth/me：返回 {user, loginEnabled}；未登录或会话过期返回 user:null。Redis/数据库故障返回 503，不将故障误报为退出。
- POST /api/auth/logout：Origin 必须与 APP_BASE_URL 一致，拒绝 Sec-Fetch-Site: cross-site，删除当前会话并清除 Cookie；删除失败保留 Cookie 供重试。

用户表通过 GORM 查询，只保存 ID、GitHub ID/用户名、昵称、头像和本地时间。OAuth App Access Token 和 Refresh Token 使用 AES-GCM 加密后保存，明文只在后端调用 GitHub 时短暂存在；不保存密码、邮箱或原始 GitHub 响应，也不使用同步项目的 GITHUB_TOKEN 作为用户凭据。

00007 新增 registration_number，作为固定注册序号通过 /me 返回，在账号菜单展示。00008 将计数改为每日汇总；首次注册使用独立的事务 advisory lock，复查账号后以每日注册数之和加一分配序号，在同一事务内创建用户并增加当日注册数；已有用户只更新资料，不占号。注册失败回滚，删除账号不减少汇总，不重用序号。数据迁移及计数口径见 ../statistics/README.md。

Redis 键前缀为 gitdaily:auth:v1:。flow:<SHA256(state:browserSecret)> 保存 verifier 与站内返回路径，10 分钟过期，GETDEL 防重放；session:<SHA256(token)> 保存用户 ID、创建与过期时间，默认 7 天，固定有效期且不自动续期。GitHub OAuth Token 不放入 Redis，浏览器只持有随机会话 Token。Redis 必须支持 GETDEL（6.2+）。Redis 重启或丢失会话后需要重新登录。

会话替换保持原有 Redis Key 和 Cookie 格式，Lua 先 SET 新会话再 DEL 旧会话；SET 被拒绝时不会执行 DEL。Token 刷新通过 `TokenStore.UpdateGitHubToken` 在 PostgreSQL 事务内对用户的 Token 行执行 `SELECT FOR UPDATE`，获得锁后重读最新令牌、检查过期时间，再调用 GitHub 并加密保存；多个实例共用同一数据库时，后到者会复用已刷新的令牌。锁持有至事务提交或回滚，等待锁和上游调用均受请求 context 限制；回调失败回滚，不覆盖已有令牌。此修复不需要数据库迁移。

Cookie 为 HttpOnly、SameSite=Lax、Path=/、不设置 Domain。生产 APP_BASE_URL 必须 HTTPS，自动启用 Secure 和 __Host- 前缀；HTTP 仅允许 localhost/127.0.0.1/::1。本地访问地址、APP_BASE_URL 和 GitHub 回调域名必须保持一致。多个并行登录流程以同一浏览器最近发起的登录为准。

配置见 backend/.env.example 和 README.md。没有配置 GitHub OAuth Client ID/Secret 时保留公开浏览，登录页显示暂未开放；只配置其中一个会启动失败。旧 GitHub App Client ID/Secret 不再作为 OAuth 凭据回退。启用登录时还必须配置 32 字节的 GITHUB_TOKEN_ENCRYPTION_KEY。AUTH_SESSION_TTL 支持 1m 到 720h。项目读取的 Redis 故障回退不适用于认证；认证始终依赖会话存储。

OAuth 交换 Token 和读取 /user 可通过 GITHUB_OAUTH_PROXY 指定 HTTP(S)/SOCKS5 代理；留空时遵循 Go 标准 HTTP_PROXY、HTTPS_PROXY、NO_PROXY 环境变量。GITHUB_WEB_PROXY 仅用于 Trending，不会自动用于登录。配置只在启动时加载，修改后重启 Go，并重新发起登录；已经消费的回调地址不能刷新重试。

GitHub 请求失败会记录固定 stage（token_exchange/user_profile）、受控 reason 与 HTTP 状态码，不记录 code、Token、Secret、请求 URL、GitHub 原始错误描述或底层网络错误。超时/网络故障跳回 /login?error=github_network，其他授权错误仍为 error=github；可根据后端 reason 区分 timeout、network_error、incorrect_client_credentials、redirect_uri_mismatch、bad_verification_code 等原因。

## 登录限流

发起登录与回调在创建流程、消费 state、请求 GitHub 或写用户前分别限流。每个来源的发起登录上限为 10 次/分钟，回调为 30 次/分钟；全站分别为 100 次/分钟、300 次/分钟。IPv4 按地址计数，IPv6 按 /64 网络计数。窗口从首次放行起固定 60 秒，拒绝请求不续期，也不消耗其他预算；固定窗口边界仍可能出现短时突发。/me 与 /logout 不占登录预算，用户仍可检查状态和退出。

计数保存在 gitdaily:auth:v1:limit: 下，使用 Redis Lua 原子检查并更新来源和全站计数，多实例共享，来源值只以 SHA-256 哈希入键，计数键自动过期。达到全站上限后不再为新来源创建键。超限返回 429 JSON 和 Retry-After（向上取整的秒数），不设置或清除 Cookie、不消费 OAuth 流程；等待后可重试尚未过期的回调。Redis 故障返回 503 和 Retry-After: 5，不绕过限流。

默认按 TCP 连接来源限流，忽略 X-Forwarded-For、X-Real-IP 和 Forwarded。经 Next.js rewrites 访问时，默认所有访客共用 Next.js 连接来源的预算；适合本机开发。生产需要真实客户端粒度时，通过 AUTH_TRUSTED_PROXY_CIDRS 显式配置代理的精确 CIDR（逗号分隔），Go 才会从右向左解析 X-Forwarded-For，跳过可信代理并使用第一个非可信来源；非法或过长的链回退为 TCP 来源。不要配置所有地址为可信，配置项会拒绝 /0。

Next.js rewrites 本身保留客户端提供的 X-Forwarded-For，不能仅将 Next.js 的地址加入信任列表。公网入口必须覆盖该请求头为实际连接来源（例如 Nginx 使用 proxy_set_header X-Forwarded-For $remote_addr），限制 Next.js 与 Go 仅接受指定上游，并将链路上的必要代理地址配置为可信。如果链路跨机器，代理间连接也要防止被篡改。限流是应用层保护，容量耗尽和分布式攻击还需入口网关限制。

单元测试：在 backend 执行 go test -race ./internal/contexts/identity/auth/... ./internal/config。

真实依赖集成测试：设置 TEST_DATABASE_URL、TEST_REDIS_ADDR，可选 TEST_REDIS_PASSWORD，执行 go test -race ./internal/contexts/identity/auth/... -run TestPostgresRedisOAuthIntegration -v。测试创建并清理独立 schema 和 Redis 键前缀，GitHub 使用本地模拟服务，不访问真实账号。

限流 Redis 集成测试只需 TEST_REDIS_ADDR（及可选 TEST_REDIS_PASSWORD），执行 go test -race ./internal/contexts/identity/auth/... -run TestRedisLoginRateLimitIntegration -v；覆盖独立预算、TTL、到期恢复、全站上限和多实例并发，不清空其他 Redis 数据。

## 分层阅读入口

`adapters/http/handler.go` 解析 HTTP、Cookie、重定向与状态码；`application/service.go` 组织登录、会话替换、当前用户和退出流程。`application/model.go`、`application/errors.go` 与 `application/interfaces.go` 定义业务数据、错误和依赖契约。`adapters/postgres/repository.go`、`adapters/postgres/token_repository.go`、`adapters/redis/store.go` 和 `adapters/upstream/github.go` 实现存储及 OAuth 协议；`adapters/redis/rate_limit.go` 实现 Redis 原子限流，`adapters/http/rate_limit_handler.go` 解析请求来源并映射限流响应。依赖在 `internal/bootstrap/app.go` 组装。

统一格式见 [后端架构规范](../../../../../docs/backend-architecture.md)。

## 模块内的模型与查询

用户和加密 Token 的 GORM 行类型分别位于 `adapters/postgres/persistence_model.go`、`adapters/postgres/token_persistence_model.go`，查询位于 `adapters/postgres/queries.go` 与 `adapters/postgres/token_queries.go`；业务 `User`、Token 和 HTTP 响应分别维护，存储类型不导出。
