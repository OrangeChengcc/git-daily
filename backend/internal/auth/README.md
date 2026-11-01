# GitHub 登录

Go 负责 OAuth code 交换与用户资料读取，PostgreSQL 保存 users，Redis 保存一次性 OAuth 流程与登录会话。浏览器通过 Next.js 的 /api/auth/* 同源代理访问 Go；授权回调必须指向前端公开地址。

- GET /api/auth/github：创建随机 state、浏览器绑定 Cookie、PKCE verifier，跳转 GitHub；不申请额外 scope。
- GET /api/auth/github/callback：通过 state 与浏览器 Cookie 原子消费流程，用 code/verifier 换 Token，读取 /user 并按 github_id 更新用户，撤销浏览器旧会话，再设置新会话 Cookie。
- GET /api/auth/me：返回 {user, loginEnabled}；未登录或会话过期返回 user:null。Redis/数据库故障返回 503，不将故障误报为退出。
- POST /api/auth/logout：Origin 必须与 APP_BASE_URL 一致，拒绝 Sec-Fetch-Site: cross-site，删除当前会话并清除 Cookie；删除失败保留 Cookie 供重试。

用户表通过 sqlc 查询，只保存 ID、GitHub ID/用户名、昵称、头像和本地时间。GitHub Token 仅在请求内使用，不保存密码、邮箱、Token 或原始 GitHub 响应；不使用同步项目的 GITHUB_TOKEN 作为用户凭据。

00007 新增 registration_number，作为固定注册序号通过 /me 返回，在账号菜单展示。首次注册时锁定 site_counters.registrations 行、复查账号并在同一事务内分配序号、创建用户和更新累计注册人数；已有用户只更新资料，不占号。不要使用会在 UPSERT 冲突时消耗序号的自增列。数据迁移及计数口径见 ../statistics/README.md。

Redis 键前缀为 gitdaily:auth:v1:。flow:<SHA256(state:browserSecret)> 保存 verifier 与站内返回路径，10 分钟过期，GETDEL 防重放；session:<SHA256(token)> 保存用户 ID、创建与过期时间，默认 7 天，固定有效期且不自动续期。浏览器只持有随机会话 Token。Redis 必须支持 GETDEL（6.2+）。Redis 重启或丢失会话后需要重新登录。

Cookie 为 HttpOnly、SameSite=Lax、Path=/、不设置 Domain。生产 APP_BASE_URL 必须 HTTPS，自动启用 Secure 和 __Host- 前缀；HTTP 仅允许 localhost/127.0.0.1/::1。本地访问地址、APP_BASE_URL 和 GitHub 回调域名必须保持一致。多个并行登录流程以同一浏览器最近发起的登录为准。

配置见 backend/.env.example 和 README.md。没有配置 OAuth ID/Secret 时保留公开浏览，登录页显示暂未开放；只配置其中一个会启动失败。AUTH_SESSION_TTL 支持 1m 到 720h。项目读取的 Redis 故障回退不适用于认证；认证始终依赖会话存储。

单元测试：在 backend 执行 go test -race ./internal/auth ./internal/config。

真实依赖集成测试：设置 TEST_DATABASE_URL、TEST_REDIS_ADDR，可选 TEST_REDIS_PASSWORD，执行 go test -race ./internal/auth -run TestPostgresRedisOAuthIntegration -v。测试创建并清理独立 schema 和 Redis 键前缀，GitHub 使用本地模拟服务，不访问真实账号。
