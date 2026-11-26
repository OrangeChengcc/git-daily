# 网站每日统计

## 文件阅读地图

按“HTTP 输入输出 → 业务流程 → 数据类型与依赖 → 存储实现”的顺序阅读：

| 文件 | 职责 |
| --- | --- |
| `adapters/http/handler.go` | 统计查询与访问上报的 HTTP 输入输出、来源校验与响应转换 |
| `application/service.go` | 业务用例、规则和依赖协调 |
| `application/model.go` | 业务实体、输入和用例结果，不带 JSON/GORM 标签 |
| `application/interfaces.go` | 业务依赖契约；只使用业务类型 |
| `adapters/postgres/repository.go` | 累计统计查询、按日原子累加及存储错误分类 |
| `adapters/postgres/persistence_model.go` | 私有 GORM 表映射、查询参数与结果投影 |
| `adapters/redis/cache.go` | 缓存读写、私有 JSON 格式及业务类型转换 |
| `adapters/redis/deduplicator.go` | 访问去重和失败释放 |
| `application/errors.go` | 业务错误分类 |

公开 GET /api/stats 返回 totalVisits 与 totalRegisteredUsers，不增加访问次数。累计值来自 PostgreSQL site_daily_statistics 的每日新增数之和；Redis 最佳努力缓存读取结果 3 秒，缓存缺失、内容无效或故障时回退数据库，未配置 Redis 仍能查询。缓存读写各限制 150 毫秒，不缓存失败结果。浏览器 POST /api/stats/visits 上报 {visitId}，Origin 必须匹配 APP_BASE_URL，仅接受一个 UUID 和 JSON 请求体。

访问口径是每次打开或刷新网站、加载一个新浏览器文档计一次。根布局 StatisticsProvider 为该文档生成随机 UUID，站内导航与网络重试复用 ID。Go 将 UUID 规范化后使用 Redis SET NX 和 24 小时 TTL 去重，键前缀为 gitdaily:stats:v1:visit:，值为随机所有权凭据。数据库不保存访问 UUID、逐次访问时间、访客 IP、User-Agent、用户关联或页面路径。

数据库只保存 statistic_date、new_visits、new_registrations，每个 Asia/Shanghai（北京时间）自然日一行；访问使用 UPSERT 原子加一。首次注册通过独立的 PostgreSQL 事务 advisory lock 串行复查 GitHub ID，以累计注册数加一分配固定序号，并在同一事务创建用户、增加当日注册数。重复登录不增加，失败注册回滚，删除账号不减少每日汇总或重用序号。不要手工删除每日注册汇总，否则会影响累计值与后续序号。

Redis 不可用时访问上报返回 503，不直接写库绕过去重。明确 SQL 失败时通过比较所有权后删除 Redis 键，允许同一 UUID 重试；数据库写入成功但读取总数失败时保留键。连接中断或超时导致提交结果不明时也保留键，避免重试重复增加。Redis 与 PostgreSQL 没有分布式事务：进程在写入去重键后、写库前崩溃，以及不明提交结果等极端情况可能漏计；并发的重复请求可能先于首次写库完成而读到旧总数。本统计用于展示，不提供严格的一次且仅一次保证。

24 小时后去重键自动过期，Redis 重启、淘汰或清空也可能使键提前丢失；同一 UUID 此后再次上报可被重新计数。去重仅用于短期请求重试，不限制刷新次数，也不等于独立访客或防刷措施。正常刷新生成新 UUID。未执行 JavaScript、阻止上报或在上报完成前关闭页面的访问不计入。

00008 先按北京时间汇总旧 site_visits.visited_at 和 users.created_at，将旧累计计数中无法还原日期的差额计入迁移日，再删除 site_visits、site_counters。累计值和现有注册序号保留；缺失日期的历史不能视为真实的迁移日新增。升级前备份并停止旧 Go，执行 make db-migrate 后启动新 Go，避免新旧代码混用表结构。Down 恢复累计计数与空的旧明细表，无法恢复已删除的访问 UUID、逐次时间或每日分布。

新访问写库成功后绕过缓存读取最新总数并刷新缓存；重复访问与 GET 可以命中缓存。注册计数仍在原 PostgreSQL 事务内，注册后的公开统计允许约 3 秒缓存延迟；并发回源的响应顺序可能使缓存短暂回退，不作为强一致快照。此优化减少 GET 和重复上报的聚合查询，新访问仍保持一次 UPSERT 和一次总数查询。缓存属于展示层，不参与去重、注册序号或累计计数的计算。

前端所有页面继续通过 SiteFooter 展示累计访问次数和注册人数，异常显示暂不可用并可重试。同一文档复用进行中的上报 Promise，Strict Mode effect 重挂载及重复点击重试不会并发创建相同请求；真正卸载后忽略迟到响应，网络失败仍复用原 visitId 重试。Next.js 同源代理 /api/stats/*；API 响应形状和前端访问口径保持不变。

测试：设置 TEST_DATABASE_URL、TEST_REDIS_ADDR，可选 TEST_REDIS_PASSWORD，在 backend 执行 go test -race ./internal/contexts/analytics/statistics ./internal/contexts/identity/auth/... -run 'Statistics|Registration' -v。集成测试使用独立临时 schema 与 Redis 键前缀，覆盖缓存命中免查库、3 秒 TTL、过期回源、写入刷新、无效缓存与 Redis 故障回退，以及历史汇总与回退、北京时间午夜、并发去重、UUID 大小写规范化、TTL、数据库明确失败后重试、Redis 故障不写库，以及注册序号的并发、回滚与删除。

## 分层阅读入口

`adapters/http/handler.go` 解析 JSON、校验来源、调用业务、转换业务总数并映射状态码；`application/service.go` 校验访问 ID，并编排去重、计数、读取统计和缓存刷新。`application/model.go` 保存累计结果，`application/errors.go` 保存参数错误及可安全重试的存储错误。`adapters/postgres/repository.go` 只负责 PostgreSQL 统计读取和按日累加；`adapters/redis/deduplicator.go` 负责 Redis 访问去重及失败释放；`adapters/redis/cache.go` 负责 Redis 统计快照。Service 保留提交不明时不释放去重键的语义。

统一格式见 [后端架构规范](../../../../../docs/backend-architecture.md)。

## 模块内的模型与查询

每日统计的表映射与聚合投影统一位于 `adapters/postgres/persistence_model.go`，数据库查询在 `adapters/postgres/repository.go`，访问请求和对外总数都在 `adapters/http/handler.go`；业务总数由 `application/model.go` 定义，缓存格式在 `adapters/redis/cache.go`。

访问上报先 GET /api/stats/visit-token?visitId=UUID 获取 15 分钟签名凭证，POST 携带 visitId、visitToken 和服务端 HttpOnly Cookie。相同文档重试保持凭证和编号不变；签发与上报共享 IP/全局配额。HTTPS 部署必须设置稳定的 VISIT_SIGNING_KEY。Redis 去重容量 50000 条，满额/故障关闭写入，不影响已持久化累计统计的读取。
