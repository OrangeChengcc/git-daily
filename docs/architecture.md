# 架构与数据流

后端代码分层、模块格式和新增功能步骤见 [后端分层架构](backend-architecture.md)；逐模块入口见 [后端阅读导航](../backend/README.md)。本文描述前后端与存储之间的数据流。

## 当前实现

Next.js 在服务端通过 HTTP 调用 Go，Go 提供项目、README 原文与 HTML 和登录用户收藏数据。前端只负责渲染、交互和展示配置；收藏必须登录，并由 PostgreSQL 持久化。GitHub OAuth App 令牌只在 Go 后端加密保存。

```text
页面请求 → Next.js → Go /api/v1/projects → Redis
                                            └─ 缓存未命中/不可用 → PostgreSQL

Go 启动/每 15 分钟 → 到期项目（每项 24h）→ GitHub API → 资料变化时更新 PostgreSQL / 失效 Redis
Go 启动/周期任务 → GitHub Trending 网页各周期前 15 → 官方仓库 API 补齐资料 → PostgreSQL 项目 + Redis 榜单快照
Trending 页面 → Next.js → Go /api/v1/trending → 官网榜单快照（Redis / 进程内）
Go 导入命令 → GitHub Search 按 Star 发现仓库 → 逐仓库 GET 完整详情 → PostgreSQL 去重入库
浏览器 → Next.js 同源代理 → Go /api/v1/me/favorites → PostgreSQL user_favorites（按 starred_at/created_at 倒序）
Go 周期任务 → GitHub /user/starred → PostgreSQL user_favorites（按 starred_at 对齐）
README 同步 → GitHub README API → PostgreSQL project_readmes + project_readme_renders + 媒体外链
启动及每日扫描核对项目/README 文本 → project_tasks(search) → Embedding 生成 → project_search_documents
```

Go 查询接口不等待 GitHub。前端不再保存精选清单、分类定义或 GitHub 凭据，项目来自数据库；图标和颜色保留在 `frontend/src/features/projects/presentation.ts`。新仓库没有专属展示配置时使用默认样式。

## 持久化

`database/schema/00001_projects.sql` 创建分类和项目表，`00002_selected_github_fields.sql` 调整为已确认的 23 个顶层 GitHub 字段，00003 恢复三个作者与许可证字段。00004 删除 name、fallback_language、position 并整理实际列顺序，00015 曾拆出应用简介与分类，00031 已将简介合并回 `projects.description`，当前 projects 共 31 列，字段映射见 [数据库字段约定](database-fields.md)。项目表保存 GitHub 元数据、最近成功同步时间、最近尝试时间和同步失败状态；00024 删除 tags / project_tags，00033 删除兼容读取视图。仓库路径作为主键兼容既有本地收藏；GitHub 数字 ID 作为唯一元数据标识。

展示名称使用 github_name，缺失时前端从仓库路径推导。projects.description 保存中文短介绍，projects.github_description 保存原始简介，GitHub 同步不会覆盖前者。项目按 Star 数降序排列，空值最后，同分按 id 升序。

不预置项目清单；00024 已删除应用分类与标签功能。新数据库的项目表为空，重复初始化不会新增项目，也不会删除或覆盖已有项目及同步结果。表结构由 goose 管理，搜索弹幕单独初始化。查询通过 GORM 执行，常规 CRUD 使用查询构建器，存储模型与复杂 SQL 由各业务模块维护，`platform` 只管理连接等基础设施；不再使用 sqlc 生成代码。

## 同步与故障行为

- Go 启动及每 15 分钟检查项目资料到期任务，最多 50 项；成功后 24 小时再查，使用 `PROJECT_POLL_INTERVAL / PROJECT_CHECK_INTERVAL / PROJECT_BATCH_SIZE`。`make sync` 只处理一批到期任务。
- 项目元数据定时任务只刷新已有仓库；手动 make import-projects 默认按 Star 发现和导入 1000 个仓库；cmd/import-projects 支持最多 10000 项并自动按 Star 区间拆分搜索。空表时该任务不请求 GitHub；官网 Trending 任务独立获取榜单并补齐对应仓库资料。
- 单次 GitHub 请求超时 10 秒，资料同步批次上限 10 分钟；按数据库到期队列顺序处理，优先首次未尝试项目。失败 1h/6h 退避，明确限流时在进程内共享暂停，不批量标记未处理项目失败。
- 导入需要配置 GitHub Token，搜索公开、非 Fork、至少 10000 Star 的项目，保留已归档仓库。默认两个并发详情请求、全局 300 毫秒请求间隔；失败重试与限流等待由导入命令处理。
- 搜索结果仅用于发现，入库数据来自逐仓库 GET 的完整元数据；按 GitHub ID 去重，原 id 与中文简介保留，新项目完整入库后进入简介生成队列。路径复用冲突拒绝覆盖。
- 搜索页、所选详情字段与导入摘要保存在被忽略的 backend/.local/import-high-stars；同目录重跑可续传，重新获取最新数据时使用新 checkpoint 目录。
- 多实例使用 PostgreSQL advisory lock，持有连接直至该轮结束。进程退出后连接释放锁。
- 互斥锁按数据库 schema 隔离；临时集成测试 schema 不阻塞本机运行中的服务。
- GitHub 失败时只标记同步失败，不清空已有元数据；接口通过 `unavailable` 提示，仍返回历史成功数据。
- 对已录入但尚未同步的项目，返回数据库中的展示文案，stars 为 null、dataAvailable 为 false。
- Redis 查询缓存默认 1 分钟，每条同步结果写入后推进缓存版本。并发旧查询只能回填旧版本 key；Redis 不可用时回退 PostgreSQL。
- Redis 缓存失效失败时旧值至多保留一个 TTL。PostgreSQL 故障且无缓存命中时返回安全的 503 JSON。
- Next.js 连接 Go 失败时展示服务不可用提示，不再直接访问 GitHub 或伪造项目数据。

## 配置与凭据

Go 加载工作目录的 `.env`，已有进程环境变量优先。项目同步的 GitHub Token 仅来自 `GITHUB_TOKEN`，不再读取凭据文件。HTTP 请求不跟随上游重定向，避免凭据转发。

## GitHub Trending 官网榜单

页面只显示 GitHub 官网 `https://github.com/trending?since=daily|weekly|monthly` 各周期前 15 项；官网不足 15 项时按实际数量。github/trending.go 解析公开网页中的 article.Box-row、仓库标题链接和增长量 span，保留原顺序，不按 Star 或站内增长量重排。网页请求不携带 GitHub API 凭据，可单独配置 GITHUB_WEB_PROXY；未配置时使用标准 HTTP 代理环境变量。

`trending/scheduler.go` 调用 `trending/service.go`，在启动和 SYNC_INTERVAL 周期任务中读取三个官网榜单，对去重后的仓库以 300 毫秒间隔调用官方仓库 API 补齐资料。导入复用稳定应用 id 和中文介绍，收藏可在独立的 /saved 页面查询。使用专用榜单互斥锁，并在资料导入期间持有原元数据同步锁；首次榜单刷新完成后再启动全库元数据后台任务，避免初始榜单等待全库同步。

每个周期的完整结果发布为不可变的进程内快照，并写入 `gitdaily:trending:official:v3:{period}` Redis 键。缓存不设过期以保留上次成功结果，接口依据更新时间与最近失败状态标记 unavailable；Redis 故障时已有进程内快照仍可读。网页结构改变、上游失败或资料补齐不完整时不覆盖旧榜单。正常更新按 SYNC_INTERVAL，失败最多五分钟后重试，明确 API 限流时按 RetryAt 恢复。

GET /api/v1/trending 只读取快照；period 接受 daily/weekly/monthly，默认 daily，无效周期返回 400。返回最多 15 个项目，page 固定 1、pageSize 固定 15、total 为实际数量，不支持分页；未获取到该周期时返回空数组与 unavailable=true，不回退到全库项目。Next.js 服务端校验响应并合并展示配置，浏览器不持有凭据；页面沿用标题区域高度、主题与登录用户收藏状态；尚未同步或刷新失败时每 30 秒刷新可见页面。

本机开发复用原 PostgreSQL 5432 和 Redis 6379。项目数据位于独立 gitdaily 数据库，Redis 使用 DB 0 和项目键前缀。make deps-up/status 仅检查共享服务，deps-down 不停止共享服务。旧项目实例 15432/16379 已停止，旧数据与 dump 保留在 backend/.local 供回退。Go 监听 8080，前端监听 8766。Next.js 使用服务端变量 `API_BASE_URL`，不需要浏览器跨域请求。`/healthz` 检查进程；`/readyz` 检查 PostgreSQL 和 Redis，Redis 故障时 readiness 返回 503，但项目查询仍可从数据库读取。

## 尚未加入

项目管理后台和更大规模的任务队列尚未实现。主题等浏览器偏好沿用 localStorage；收藏需要登录，GitHub Star 列表同步到 user_favorites，独立 Star 服务负责 OAuth Token 刷新和 GitHub Star 写入，当前使用 `public_repo offline_access`；访问令牌 8 小时过期，令牌在 PostgreSQL 中 AES-GCM 加密。README 原文、预渲染 HTML 和外部媒体链接保存在 PostgreSQL，媒体文件不下载；项目简介生成使用名称、GitHub description 和 topics，任务状态统一保存在 project_tasks。项目发现与导入通过手动 Go 命令提供，定时任务同时负责刷新已入库项目、简介任务、README 和已授权用户的 Star 列表。

## 用户登录

00007 在 users 增加固定 registration_number 并按已有注册时间补号。首次创建新账号时对 registrations 计数行加事务锁，再次检查 GitHub ID，将序号分配、用户插入和累计注册更新一并提交，失败回滚。已注册用户直接更新资料，不推进注册序号。累计注册数不因未来删除账号而减少。

Next.js 将 /api/auth/* 同源代理到 Go，浏览器不跨域读取 API。Go 使用 GitHub OAuth Authorization Code + PKCE，state 与 HttpOnly 浏览器 Cookie 绑定，Redis GETDEL 原子消费 10 分钟有效的登录流程，拒绝跨浏览器回调与重放。成功后读取 GitHub /user，按 github_id 在 users 表 upsert，创建固定有效期的 Redis 会话；GitHub Access Token 和 Refresh Token 使用 AES-GCM 加密保存在 PostgreSQL，不返回浏览器。

00006 新增 users，内部 UUID 与 GitHub 数字 ID 分开。昵称、头像允许为空，created_at 保留首次注册时间，每次登录更新资料、updated_at 和 last_login_at。会话通过 Cookie 中的随机令牌识别，Redis 键只包含 SHA-256 哈希，默认 7 天过期。HTTPS 自动使用 Secure 与 __Host- Cookie；SameSite=Lax 允许 GitHub 顶层导航回调。退出通过 POST 校验配置的 Origin，删除当前会话并清除 Cookie。不存在有效会话时 /me 返回 user:null，依赖故障返回 503 并保留 Cookie 供重试。

前端根布局提供 AuthProvider 和 FavoritesProvider，各页面导航复用 AuthMenu，/login 展示登录、取消授权、流程过期和服务异常状态。登录成功返回校验过的站内路径；公开项目浏览不需要登录，但收藏操作会引导登录。收藏列表通过 `/api/v1/me/favorites/sync` 触发一次 GitHub 对齐，新增和删除分别使用幂等 PUT/DELETE，列表按 GitHub starred_at 倒序。README 媒体通过 `/api/v1/projects/{owner}/{repo}/readme-media` 返回原始外链，不经过本站代理。配置、Redis 命名空间与测试方式见 backend/internal/contexts/identity/auth/README.md。

## 站点仓库信息

顶部导航的 GitDaily 仓库 Star 数由独立 `site.Service` 提供，通过 `/api/v1/site/repository` 暴露。后端使用现有 GitHub 仓库客户端及 GITHUB_TOKEN 按需获取固定仓库信息，以本站获取时间判断 10 分钟新鲜度；进程内快照应对 Redis 故障，Redis 不过期快照支持重启后保留旧值。进程内串行刷新防止并发页面触发重复请求；失败一分钟内不重试，明确限流按 GitHub 的 RetryAt 延后。上游不可用且有旧值时返回 unavailable=true，无成功值才返回 503。根布局 RepositoryProvider 共享数量及定时刷新，导航栏不会因为此接口失败阻塞。

站点仓库额外提供 `/api/v1/site/repository/star` 的 GET/PUT，由现有会话识别用户，复用独立 stars.Service 与用户 OAuth Token。GET 通过 GitHub 单仓库接口区分 204 已 Star 与 404 未 Star；PUT 校验 Origin 后幂等 Star，确认成功才返回 204。成功写入推进公开总数缓存的共享版本与本实例原子版本，历史快照保留；前端重新读取真实数量，不本地加一。403 来源拒绝、409 需要授权、429 限流与 503 上游故障有独立错误码，限流按 Retry-After 冷却。入口不直接写 user_favorites，既有全量同步仍可能随后将该 Star 导入收藏。详见 backend/internal/contexts/community/site/README.md。

## GitHub 全站 Top100

Top100 排名仅存于 Redis 的 `gitdaily:top100:v1:current`，内容为有序项目 ID 与获取时间，无专用数据库表。Go 每小时检查年龄，满七天才从 GitHub 全站公开仓库搜索（包括 Fork 和已归档项目）读取按 Star 降序的前 100；补齐资料、解析稳定 ID 后，通过单次 SET 原子替换，不设 TTL，失败保留旧值。多实例复用数据库同步锁。`GET /api/v1/top100?page=N` 从 Redis 截取 20 个 ID，再关联当前项目资料；访问不请求 GitHub或排序全量项目。手动使用 `make sync-top100`。迁移和异常规则见 [Top100](top100.md)。

## 网站统计

根布局 StatisticsProvider 为每个新浏览器文档生成一个随机 UUID，首次挂载后通过同源 POST /api/stats/visits 上报。站内切页复用根布局，不重复上报；刷新会生成新 ID。Go 使用 Redis SET NX、24 小时 TTL 对 UUID 去重，只有首次接受才增加 PostgreSQL site_daily_statistics 的当日 new_visits。数据库仅保留日期、当日新增访问数与注册数，日期按 Asia/Shanghai 计算，不保留访问 UUID 或逐次访问时间。首次注册在用户创建事务内增加 new_registrations，重复登录不增加。GET /api/stats 通过 Redis 缓存累计结果 3 秒，未命中或缓存故障时对每日汇总求和，继续向 SiteFooter 返回累计数；新访问写入成功后强制回源并刷新缓存，重复访问可命中缓存。注册后的公开读取允许短暂缓存延迟，不影响注册事务与序号。前端复用进行中的上报 Promise，避免 Strict Mode 和重复点击产生并发上报。Redis 故障时不上报未去重的访问，查询汇总仍可用；去重键丢失或到期后相同 UUID 可再次计数。跨 Redis/PostgreSQL 无分布式事务，明确 SQL 失败时释放去重键，结果不明时保留以避免重复增加，极端故障可能漏计。迁移、口径和测试见 backend/internal/contexts/analytics/statistics/README.md。

## 字段范围变更

不保存完整 GitHub 嵌套对象或原始响应。00002 曾删除 owner_login、owner_avatar_url、license 列，新增仓库名称、完整路径、网页地址、订阅人数、状态、HTTPS/SSH 克隆地址。精选名称和中文介绍与 GitHub 原始值分开保存。以上为 00002 的历史范围；00003 已按后续要求恢复 owner_login、owner_avatar_url、license 三列，接口重新提供 owner 和 license，缓存版本为 v3。

00003 从 GitHub owner 对象提取用户名和头像地址，从 license 对象提取 SPDX 标识（无法识别时回退名称），单独存列，不保留其他嵌套属性。成功请求中的 null 会清除旧值，请求失败继续保留历史数据。

00004 合并项目名称、删除项目预置语言和人工排序，并在事务中复制、替换项目表以调整实际列顺序。保留字段逐项复制并恢复约束、索引；已有 github_name 优先，缺失时承接旧 name。当前 API 仅提供 githubName，Redis 缓存版本升级为 v4。AI 中文总结尚未实现。

项目详情页通过 `GET /api/v1/projects/{owner}/{repo}` 获取 PostgreSQL 中的项目、README 原文和预渲染 HTML，不再使用详情示例文案。Next.js 按请求读取，分别显示未收录、后端故障、等待同步和 HTML 准备状态。README 支持 GFM 与经过清理的 HTML，媒体由浏览器直接加载 HTTPS 外链；相对路径固定到同步时的真实仓库 commit。详情接口及验证方式见 [README 模块说明](../backend/internal/contexts/content/readme/README.md)。

00017 起，README 在后台同步时使用 Go 预渲染并清理为 HTML 片段，保存到 `project_readme_renders`，详情页直接展示，不在访问时解析 Markdown。渲染记录按正文哈希、来源 URL（commit/路径）与渲染器版本匹配；缺失或版本过期由后台自动回填，也可执行 `make render-readmes`，无需 GitHub/AI 请求或对象存储。原文保留用于重新渲染，HTML 与媒体链接不会替代原始数据。


00020 起 README 使用独立到期调度：`README_POLL_INTERVAL=1h`、`README_CHECK_INTERVAL=168h`、`README_BATCH_SIZE=50`。已有快照错峰，新导入项目由触发器创建立即到期任务。单 worker、数据库互斥锁、失败 1h/6h 退避和共享限流暂停；相同正文哈希、来源及渲染版本只更新检查状态。确认无 README 返回 missing，网络失败保留旧快照。预渲染过滤明确赞助/捐赠/贡献者章节及独立头像墙，媒体清单从过滤后 HTML 生成；技术 Support、Contributing 和项目 Logo 保留。详见 [README 模块说明](../backend/internal/contexts/content/readme/README.md)。


00021 / 00023 将项目资料接入 `project_sync_state` 每日错峰计划，资料不变仅更新检查状态，一批最多失效一次项目缓存。Trending 对未到期项目（含失败退避）复用旧资料，收藏只为新项目写一次预览，完整资料获取/导入推进同一计划。00032 起使用后台凭据的资料、README、Trending、Top100 共用进程内 `github.Pause`，两张 control 表删除；暂停不跨重启或实例，用户 OAuth 收藏请求保持独立。详见 [项目模块](../backend/internal/contexts/catalog/projects/README.md)。

## 项目混合搜索

搜索页通过 Next.js 同源代理调用 Go `/api/v1/search`，组合仓库名称/关键词召回与 pgvector 余弦召回，按加权 RRF 排序。SiliconFlow Qwen3-Embedding-4B 使用固定 1024 维，索引任务增量处理现有项目及 README，查询向量缓存到 Redis；模型故障回退关键词。灵感内容通过 `/api/v1/search/inspirations` 从数据库读取。部署、接口及任务一致性见 [混合搜索](hybrid-search.md)。

## 项目统一任务（00030）

项目资料、README、简介、搜索共用 `project_tasks`、领取租约、重试与 Scheduler，业务内容留在各自模块。四类通道独立调度；资料、README 和简介保留数据库事务触发请求，搜索在后台启动及每 24 小时扫描当前文本哈希，只处理新增、变化或模型/流水线版本过期的文档。原资料和 README 检查间隔、GitHub 限流暂停及前端 HTTP 字段保持兼容。字段、触发点、CLI 与升级步骤见 [项目统一任务](project-tasks.md)。
