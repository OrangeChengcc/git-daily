## 用途

GitHub OAuth 登录、会话、用户与用户 Token。

## 关键不变量

- OAuth 固定申请 `public_repo offline_access`；明文 Token 只在后端调用 GitHub 时短暂存在。
- Access Token 和 Refresh Token 用 AES-GCM 加密保存在 PostgreSQL；不保存邮箱、密码或原始 GitHub 响应。
- Redis 保存一次性 OAuth flow 和会话；flow 10 分钟过期并用 GETDEL 防重放，会话默认 7 天、不自动续期。
- 会话替换用 Lua 先 SET 新会话再 DEL 旧会话；SET 被拒绝时不删旧会话。
- Token 刷新通过 singleflight + PostgreSQL 行锁串行化；只有 GitHub 明确 401 才撤销本地 Token。
- Cookie 为 HttpOnly、SameSite=Lax；生产 HTTPS 自动使用 Secure 和 `__Host-` 前缀。
- 登录与回调按来源和全站分别限流；默认按 TCP 来源，只有配置 `AUTH_TRUSTED_PROXY_CIDRS` 后才解析 XFF。
- Redis/数据库故障返回 503，不把故障误报为用户退出。

## 验证入口

单元测试覆盖 Cookie、重定向和错误映射；`TEST_DATABASE_URL`/`TEST_REDIS_ADDR` 启用 OAuth 流程、Token 刷新、会话替换和限流集成测试。
