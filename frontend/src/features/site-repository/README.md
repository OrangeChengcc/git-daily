# GitDaily 仓库 Star 前端

`repository-provider.tsx` 通过 `api.ts` 的 `getSiteRepository` 读取公开仓库 Star 总数；API 模块负责响应校验，Provider 负责共享状态、刷新计划和取消请求。`repository-star.tsx` 提供导航栏悬浮操作，复用 AuthProvider 登录状态；鼠标、键盘聚焦与触屏均可展开，Escape、外部点击和移出后关闭。浮层与上方仓库按钮等宽，昵称和快乐值在窄宽度下分行。

`star-provider.tsx` 位于根布局的 AuthProvider 内，按当前用户创建独立的内存状态；`star-store.ts` 保存真实响应、5 分钟有效期和进行中的请求。缓存同时保存 true/false，站内切页复用结果与请求；首次展开或缓存过期后再次展开才查询，不启动后台轮询。Star 成功后立即更新共享状态，并刷新公开总数。退出或切换用户时丢弃旧缓存并取消请求，迟到的响应不会覆盖新账号；失败保持未知而不缓存为 false，429 的重试期限也跨页面共享。刷新整个文档后缓存重新建立。

未登录时点击进入登录页并保留当前站内路径；已登录后首次展开才读取 Star 状态。确认已 Star 时显示感谢并禁止重复操作。401 引导登录，409 根据错误码引导重新授权，403 来源校验失败提示刷新，429 按 Retry-After 倒计时后才允许重试；不会使用 localStorage 伪造 GitHub Star 状态，也不会在登录返回后自动执行 Star。

## 独立接口

`star-api.ts` 集中封装请求，浏览器通过同源路径访问：

- `GET /api/v1/site/repository/star`：返回 `{ "starred": true | false }`，仅查询当前用户是否 Star GitDaily。
- `PUT /api/v1/site/repository/star`：幂等 Star，后端返回 204；请求不携带仓库或用户参数。
- 错误响应为 `{ "code": "机器可读错误码", "error": "受控提示" }`，契约见 `docs/openapi.yaml`。

Next.js 同源代理将请求和会话 Cookie 交给 Go，Go 使用用户 OAuth Token 操作固定仓库。用户接口与公开总数接口分开。前端只在真实成功响应后显示“已 Star”，并通过 RepositoryProvider.refresh 重新读取公开总数，不本地加一；刷新失败不回滚已经成功的 Star。后端写请求复用现有会话和 Origin 校验，此组件不经过站内项目收藏接口。

验证：`npm test` 覆盖 5 分钟边界、false 缓存、切页并发读取、重复写入合并、失败重试、限流、账号切换与延迟响应隔离。
