# 网站每日统计

公开 GET /api/stats 返回 totalVisits 与 totalRegisteredUsers，累加 PostgreSQL site_daily_statistics 的每日新增数，不增加访问次数，也不依赖 Redis。浏览器 POST /api/stats/visits 上报 {visitId}，Origin 必须匹配 APP_BASE_URL，仅接受一个 UUID 和 JSON 请求体。

访问口径是每次打开或刷新网站、加载一个新浏览器文档计一次。根布局 StatisticsProvider 为该文档生成随机 UUID，站内导航与网络重试复用 ID。Go 将 UUID 规范化后使用 Redis SET NX 和 24 小时 TTL 去重，键前缀为 gitdaily:stats:v1:visit:，值为随机所有权凭据。数据库不保存访问 UUID、逐次访问时间、访客 IP、User-Agent、用户关联或页面路径。

数据库只保存 statistic_date、new_visits、new_registrations，每个 Asia/Shanghai（北京时间）自然日一行；访问使用 UPSERT 原子加一。首次注册通过独立的 PostgreSQL 事务 advisory lock 串行复查 GitHub ID，以累计注册数加一分配固定序号，并在同一事务创建用户、增加当日注册数。重复登录不增加，失败注册回滚，删除账号不减少每日汇总或重用序号。不要手工删除每日注册汇总，否则会影响累计值与后续序号。

Redis 不可用时访问上报返回 503，不直接写库绕过去重。明确 SQL 失败时通过比较所有权后删除 Redis 键，允许同一 UUID 重试；数据库写入成功但读取总数失败时保留键。连接中断或超时导致提交结果不明时也保留键，避免重试重复增加。Redis 与 PostgreSQL 没有分布式事务：进程在写入去重键后、写库前崩溃，以及不明提交结果等极端情况可能漏计；并发的重复请求可能先于首次写库完成而读到旧总数。本统计用于展示，不提供严格的一次且仅一次保证。

24 小时后去重键自动过期，Redis 重启、淘汰或清空也可能使键提前丢失；同一 UUID 此后再次上报可被重新计数。去重仅用于短期请求重试，不限制刷新次数，也不等于独立访客或防刷措施。正常刷新生成新 UUID。未执行 JavaScript、阻止上报或在上报完成前关闭页面的访问不计入。

00008 先按北京时间汇总旧 site_visits.visited_at 和 users.created_at，将旧累计计数中无法还原日期的差额计入迁移日，再删除 site_visits、site_counters。累计值和现有注册序号保留；缺失日期的历史不能视为真实的迁移日新增。升级前备份并停止旧 Go，执行 make db-migrate 后启动新 Go，避免新旧代码混用表结构。Down 恢复累计计数与空的旧明细表，无法恢复已删除的访问 UUID、逐次时间或每日分布。

前端所有页面继续通过 SiteFooter 展示累计访问次数和注册人数，异常显示暂不可用并可重试。Next.js 同源代理 /api/stats/*；API 响应形状和前端访问口径保持不变。

测试：设置 TEST_DATABASE_URL、TEST_REDIS_ADDR，可选 TEST_REDIS_PASSWORD，在 backend 执行 go test -race ./internal/statistics ./internal/auth -run 'Statistics|Registration' -v。集成测试使用独立临时 schema 与 Redis 键前缀，覆盖历史汇总与回退、北京时间午夜、并发去重、UUID 大小写规范化、TTL、数据库明确失败后重试、Redis 故障不写库，以及注册序号的并发、回滚与删除。
