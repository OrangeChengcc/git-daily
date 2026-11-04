# 前端 API

个人 Star 状态由 AuthProvider 内的 RepositoryStarProvider 在根布局共享，真实查询结果按当前用户缓存 5 分钟；切页复用数据和进行中的请求，首次展开或过期后再展开才查询。成功写入立即更新共享状态，退出/换号取消旧请求并清空缓存；失败不缓存为 false，限流期限跨页面保存。缓存仅在当前文档内存中，不使用浏览器持久化存储。

顶部 Star 操作通过同源 `/api/v1/site/repository/star` GET/PUT 访问 Go 的用户接口，复用 HttpOnly 会话；成功后调用 RepositoryProvider.refresh 重新读取真实总数。来源错误与重新授权按 code 区分；429 根据 Retry-After 倒计时后再允许重试。登录回来不会自动提交 Star，浮层底部不提供额外仓库链接。

client.ts 仅在 Next.js 服务端请求 Go，通过 API_BASE_URL 配置地址。generated.ts 根据 docs/openapi.yaml 生成，用于请求响应类型。

登录接口由浏览器通过 /api/auth/* 同源访问，next.config.ts rewrites 转发至 Go 并保留 Cookie/Set-Cookie。AuthProvider 使用生成的 AuthResponse/User 类型，不依赖项目读取的 apiGet；若以后服务端读取用户信息，需要显式转发 Cookie，并禁用缓存。生产 rewrites 在构建时使用 API_BASE_URL，调整后需重新构建。

StatisticsProvider 位于持久化根布局，每个新文档生成一个随机 visitId，通过 /api/stats/visits 上报；站内导航不新增 ID，网络重试复用 ID，Strict Mode 重挂载及重复点击复用进行中的 Promise。SiteFooter 使用生成的 SiteStatistics 类型公开展示累计计数。/api/stats/* 同样通过 Next.js 代理。

根目录运行 make generate-api 更新类型。具体项目查询和展示配置合并在 features/projects/api.ts，前端不再请求 GitHub。

RepositoryProvider 位于根布局，通过同源 `/api/v1/site/repository` 获取 GitDaily 仓库的 Star 数，供所有页面 HeaderUtilities 共享。成功后每 10 分钟刷新，失败每分钟重试；切页复用已有数据，首次尚无数据时显示 `—`，真实零值显示 `0`。Go 复用服务端 GITHUB_TOKEN 读取固定仓库，Redis 与进程内保留成功快照，10 分钟后才重新获取；GitHub 故障返回旧值，无旧值才返回 503。该接口无需登录，不写入用户收藏。

Trending 页面通过 features/trending/api.ts 在服务端请求 Go：周期榜单读取 /api/v1/trending 的官网前 15 项；Top100 通过 /api/v1/top100?page=N 读取独立周榜快照的当前页（20 条），排名固定、项目资料实时关联，不加载或排序全量项目。两者都合并项目展示配置，异常时返回可识别的空状态。
