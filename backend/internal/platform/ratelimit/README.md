# 共享配额适配器

阅读入口：`cache.go` 封装 Redis Lua 固定窗口配额和搜索模型预算，`cache_integration_test.go` 验证并发原子性、跨实例共享、全局耗尽后的键数量与故障行为。

`httpx.PublicRateLimit` 通过接口在业务执行前检查请求配额；`search.EmbeddingBudget` 只在查询向量缓存未命中时扣除模型额度。实际组装在 `internal/bootstrap/app.go`，本包不依赖 HTTP 或业务实现。

先检查全局桶，再检查身份桶，成功后原子增加两者并设置过期时间。达到全局上限后不为新身份分配键；身份使用 SHA-256，Redis 中不直接存储来源 IP。时间取自 Redis，所有 API 实例使用相同前缀。预算持久性依赖 Redis AOF，清空/丢失 Redis 数据会重置配额。
