# 前端 API

client.ts 仅在 Next.js 服务端请求 Go，通过 API_BASE_URL 配置地址。generated.ts 根据 docs/openapi.yaml 生成，用于请求响应类型。

登录接口由浏览器通过 /api/auth/* 同源访问，next.config.ts rewrites 转发至 Go 并保留 Cookie/Set-Cookie。AuthProvider 使用生成的 AuthResponse/User 类型，不依赖项目读取的 apiGet；若以后服务端读取用户信息，需要显式转发 Cookie，并禁用缓存。生产 rewrites 在构建时使用 API_BASE_URL，调整后需重新构建。

StatisticsProvider 位于持久化根布局，每个新文档生成一个随机 visitId，通过 /api/stats/visits 上报；站内导航不新增 ID，网络重试复用 ID。SiteFooter 使用生成的 SiteStatistics 类型公开展示累计计数。/api/stats/* 同样通过 Next.js 代理。

根目录运行 make generate-api 更新类型。具体项目查询和展示配置合并在 features/projects/api.ts，前端不再请求 GitHub。

Trending 页面通过 features/trending/api.ts 在服务端请求 Go：周期榜单读取 /api/v1/trending 的官网前 15 项；Top100 读取 /api/v1/projects 的已同步项目，按实时 Star 数排序后取前 100 项并分页。两者都合并项目展示配置，异常时返回可识别的空状态。
