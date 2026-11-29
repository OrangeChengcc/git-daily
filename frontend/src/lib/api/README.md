# 前端 API

每日推荐通过 `features/daily/api.ts` 在 Next.js 服务端读取 Go 的 `/api/v1/daily`；`response.ts` 校验日期、唯一项目和资料字段，并保持后端发布顺序及历史成员，不在前端分档或重抽。日历范围使用接口的 `startDate`、`today`。公共推荐缓存由 Go 管理，收藏状态继续由 FavoritesProvider 独立维护。

组件和 Provider 通过 `features/<业务>/api.ts` 调用后端，业务 API 负责接口地址、HTTP 方法、请求体、响应字段校验与业务错误转换，再调用公共请求层。Provider 负责状态、缓存、请求合并、定时刷新、乐观更新与中文提示，不直接调用 `fetch`、`browserJson` 或 `browserRequest`。

认证模块提供 `getAuth`、`logoutSession` 与生成 OAuth 跳转链接的 `githubLoginUrl`；收藏模块提供 `getFavorites`、`syncFavorites`、`addFavorite`、`removeFavorite`，将读取时的 409 转为 `FavoritesError(reauthorization_required)`、写入时的 403 转为 `FavoritesError(permission_denied)`。统计模块提供 `recordVisit`，visitId 生成与重试继续归 Provider。

请求分为三层：`request.ts` 是浏览器/服务端共享的传输层，`browser.ts` 只接受同源 `/api/` 路径并携带同源 Cookie，`client.ts` 仅在 Next.js 服务端通过 `API_BASE_URL` 请求 Go。浏览器默认 8 秒超时，服务端默认 5 秒，收藏同步显式设为 15 秒；调用方取消信号与超时同时生效。默认 `cache: no-store`，业务缓存仍由各 Provider 和 Go 管理。

`request` / `browserRequest` 返回已检查 HTTP 状态的 Response，适用于 204 无正文写操作；`requestJson` / `browserJson` 统一解析 JSON，`readJson` 供需按状态分支的接口使用。生成类型只描述契约，具体字段校验仍在业务模块。公共层不自动重试；统计上报等业务重试仍由原模块控制。

共享 `ApiError` 包含 `kind`（http/network/timeout/aborted/invalid_response）、`status`、可选业务 `code` 和以秒计的 `retryAfter`。没有 HTTP 响应时 status 为 0；JSON 无法解析时保留成功响应状态并标记 invalid_response。Retry-After 支持秒数和 HTTP 日期，429 缺失或无效时默认 60 秒。底层异常不使用后端 error 文案作为展示信息，各业务继续负责中文提示。站点 Star 保留 RepositoryStarError 子类及原业务分支。

项目读取、登录、收藏、统计、站点仓库和搜索均已接入公共层。搜索显式保留 12 秒超时，灵感请求保留 5 秒超时；`features/search/use-project-search.ts` 管理请求状态、重试与取消，切换查询或卸载时丢弃旧结果，灵感失败不影响搜索。

根布局通过 `app/providers.tsx` 集中声明 Provider 依赖。收藏由稳定 userId 对应的 FavoritesStore 管理，身份资料刷新不重复同步；各项目独立回滚，读取响应保留刷新期间的本地修改。导航由 `components/layout/site-header.tsx` 统一渲染，收藏页保留点击当前导航重置筛选的行为。


client.ts 仅在 Next.js 服务端请求 Go，通过 API_BASE_URL 配置地址。generated.ts 根据 docs/openapi.yaml 生成，用于请求响应类型。

登录接口由浏览器通过 /api/auth/* 同源访问，next.config.ts rewrites 转发至 Go 并保留 Cookie/Set-Cookie。AuthProvider 使用生成的 AuthResponse/User 类型，不依赖项目读取的 apiGet；若以后服务端读取用户信息，需要显式转发 Cookie，并禁用缓存。生产 rewrites 在构建时使用 API_BASE_URL，调整后需重新构建。

StatisticsProvider 位于持久化根布局，每个新文档生成一个随机 visitId，通过 /api/stats/visits 上报；站内导航不新增 ID，网络重试复用 ID，Strict Mode 重挂载及重复点击复用进行中的 Promise。SiteFooter 使用生成的 SiteStatistics 类型公开展示累计计数。/api/stats/* 同样通过 Next.js 代理。

在仓库根目录运行 `make generate-api` 更新类型。

HeaderUtilities 中的仓库入口是 `components/layout/repository-link.tsx` 的静态 GitHub 链接，不再调用后端接口。

Trending 页面通过 features/trending/api.ts 在服务端请求 Go：周期榜单读取 /api/v1/trending 的官网前 15 项；Top100 通过 /api/v1/top100?page=N 读取当前周榜的分页数据（20 条），排名固定、项目资料实时关联，不加载或排序全量项目。两者都合并项目展示配置，异常时返回可识别的空状态。
