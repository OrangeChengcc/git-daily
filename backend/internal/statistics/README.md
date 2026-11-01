# 网站累计统计

公开 GET /api/stats 返回 totalVisits 与 totalRegisteredUsers，读取不增加访问次数。浏览器 POST /api/stats/visits 上报 {visitId}，Origin 必须匹配 APP_BASE_URL，仅接受一个 UUID 和 JSON 请求体。

访问口径是每次打开或刷新网站、加载一个新浏览器文档计一次。根布局的 StatisticsProvider 为该文档生成随机 UUID；Next.js 站内导航、组件重复挂载效果和网络重试复用 ID。PostgreSQL 使用 site_visits 主键去重，并在同一条 SQL 中更新 site_counters.visits；任何步骤失败一起回滚。请求超时或网络重试不会重复计数。登录回站引发的完整页面加载也计一次。浏览器返回时若直接恢复已有文档、不重新加载，则不会新增访问。

累计访问从本功能启用时的 0 开始，无法恢复之前未采集的访问。它不是独立访客数，同一人刷新会增加次数；不执行 JavaScript、阻止上报或在上报成功前关闭页面的访问不计入。没有做人机识别或防刷承诺。

累计注册人数从迁移时已有用户数开始，之后只在成功创建新账号的数据库事务内增加；重复登录不增加，将来删除账号也不减少。users.registration_number 与注册计数在同一事务内分配，先锁 registrations 计数行并复查 GitHub ID，避免并发重复注册占号。插入失败回滚计数。老用户更新资料不锁统计计数行、不消耗序号。注册与访问使用不同计数行。

迁移 00007 为既有用户按 created_at、id 排序补充序号，新用户从下一个序号继续；已有序号不会因登录、改名或删除其他账号而改变。Down 会删除统计和序号，重新升级只能按当前账号重建，不能恢复原累计历史，回退前需备份。

只保存累计计数、随机访问 UUID 和服务端访问时间，不保存访客 IP、User-Agent、用户 ID、来源页面或页面路径。访问 ID 记录保留以支持长期幂等去重；未来如要清理，需要同时确定可接受的去重期限。

前端所有现有页面复用 SiteFooter，异常展示暂不可用，不伪造 0。Next.js 同源代理 /api/stats/*。统计持久化在 PostgreSQL，不依赖 Redis 的缓存或会话数据。

测试：设置 TEST_DATABASE_URL 后，在 backend 执行 go test -race ./internal/statistics ./internal/auth -run 'Statistics|Registration' -v。真实依赖测试只操作自动创建、退出清理的 schema，覆盖老数据补号、并发注册、失败回滚、删除账号不重用序号、访问并发与重试去重。
