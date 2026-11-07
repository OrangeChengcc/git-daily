# GitDaily

每日推荐已接入固定名单：按 1k、10k、20k、30k、50k 分档随机抽取，默认每天 10 个，30 天冷却；北京时间每日 00:05 自动生成，启动时补齐当天。升级执行 `make db-migrate`，手动生成今天使用 `make generate-daily`。接口、配额、缓存与故障规则见 [每日推荐说明](docs/daily-recommendations.md)。

每日开源精选。Next.js 负责展示，Go 负责项目查询、GitHub 定时同步和数据持久化；PostgreSQL 保存数据，Redis 缓存项目列表。

## 目录

```text
frontend/                 Next.js、React、TypeScript、原生 CSS
  src/app/                页面入口、布局与样式
  src/features/projects/  页面组件、Go API 调用与展示配置
  src/lib/api/            HTTP 客户端与 OpenAPI 生成类型
  src/hooks/              localStorage 主题等浏览器级状态
  src/features/favorites/ 登录用户收藏状态与 API 交互
backend/                  Go、Gin、GORM、PostgreSQL、go-redis、Goose
  cmd/api/                参数、配置、信号与单次命令入口
  internal/app/           服务依赖组装、后台任务清单与 HTTP 生命周期
  internal/server/        HTTP 路由和中间件
  cmd/db/                 数据库迁移、初始化命令
  cmd/import-projects/    GitHub 高 Star 项目发现与批量导入命令
  internal/config/        环境配置及 GitHub 凭据读取
  internal/github/        GitHub API 客户端
  internal/projects/      项目 API、同步业务、数据库访问、Redis 缓存
  internal/platform/      PostgreSQL、Redis 连接与基础设施
  templates/module/       新业务模块分层模板
database/schema/          goose 表结构迁移
database/seeds/           可重复执行的搜索弹幕初始化数据，不预置项目
CHANGELOG/                版本记录
deploy/                   本机服务脚本、Dockerfile、可选 Compose
docs/                     架构说明、OpenAPI 接口契约
Makefile                  开发、生成、同步和检查命令
```

后端统一采用 `Router → Handler → Service → Repository / Cache / Client`，后台任务通过 `Scheduler → Service` 复用业务。阅读入口见 [后端导航](backend/README.md)，职责和新增功能规范见 [后端架构](docs/backend-architecture.md)，可复制骨架见 [模块模板](backend/templates/module/README.md)。

## 本地开发

需要 Node.js、Go 1.26 或更新版本，以及本机 PostgreSQL 和 Redis。日常开发不依赖 Docker。macOS 可通过 Homebrew 安装 `postgresql@17` 和 `redis`，确保 `initdb`、`pg_ctl`、`psql`、`redis-server`、`redis-cli` 可在 PATH 中找到。命令在仓库根目录执行。

```bash
npm ci
cp backend/.env.example backend/.env
cp frontend/.env.example frontend/.env.local
make deps-up       # 检查原有 PostgreSQL/Redis 实例
make db-init       # 已迁移的本机数据库可跳过
make dev-backend
```

另开终端运行：

```bash
npm run dev
```

前端地址为 http://127.0.0.1:8766，Go API 为 http://127.0.0.1:8080。Go 启动及每 15 分钟检查到期项目资料，每个项目成功后一天再查；前端访问不会直接请求 GitHub。本机复用原 PostgreSQL 5432 与 Redis 6379，PostgreSQL 中使用独立的 gitdaily 数据库和账号。

`make db-init` 使用 goose 应用版本化表结构，再初始化搜索页灵感弹幕，不预置项目；新数据库的 `projects` 表为空。重复执行不会新增项目，也不会删除或覆盖已有项目与已同步元数据；弹幕初始化按稳定标识去重，保留已有编辑和上下架状态。后续表结构变更使用 `make db-migrate`，弹幕初始化使用 `make db-seed`。不要修改已经执行的迁移。弹幕字段及范围见 [搜索弹幕设计](docs/search-inspirations.md)。

## 配置

Go 从 `backend/.env` 加载配置（工作目录为 backend 时），已有进程环境变量优先。Next.js 使用 `frontend/.env.local`。

| 后端变量 | 默认值或作用 |
| --- | --- |
| `HTTP_ADDR` | `127.0.0.1:8080` |
| `DATABASE_URL` | 本地 PostgreSQL 连接字符串，见示例文件 |
| `REDIS_ADDR` | `127.0.0.1:6379` |
| `REDIS_PASSWORD` | 可选 Redis 密码 |
| `GITHUB_TOKEN` | 可选，推荐配置以提高 GitHub 请求额度 |
| `GITHUB_TOKEN_FILE` | 可选凭据文件，支持原始 token 或 Markdown 中的 token |
| `GITHUB_API_URL` | `https://api.github.com`，测试可配置替代服务 |
| `GITHUB_WEB_PROXY` | 可选，仅用于访问 GitHub Trending 网页；未配置时遵循标准 HTTP 代理环境变量 |
| `SYNC_INTERVAL` | `1h`，Trending 与收藏关系刷新间隔 |
| `PROJECT_POLL_INTERVAL` | `15m`，检查到期项目资料任务 |
| `PROJECT_CHECK_INTERVAL` | `24h`，单项目成功检查周期 |
| `PROJECT_BATCH_SIZE` | `50`，每批上限，范围 1–500 |
| `README_POLL_INTERVAL` | `1h`，README 到期检查频率 |
| `README_CHECK_INTERVAL` | `168h`，成功/无 README 后的检查周期 |
| `README_BATCH_SIZE` | `50`，每批检查上限，范围 1–500 |
| `CACHE_TTL` | `1m`，必须为正时长 |

前端仅配置 `API_BASE_URL`，默认为 `http://127.0.0.1:8080`。GitHub 凭据全部由 Go 持有，不再读取个人电脑的默认 Token 路径。

## GitHub 登录配置

GitHub OAuth App 通过 Authorization Code + PKCE 申请 `public_repo offline_access`，实现站内直接添加、取消公开仓库 Star 和双向同步。`public_repo` 同时包含公开仓库代码及其他公开仓库操作权限，不能视作仅操作 Star 的授权；登录页会明确展示这一点。`offline_access` 让访问令牌 8 小时过期并支持刷新，令牌只在 Go 后端加密保存。GitHub App 与细粒度 PAT 的最小权限验证记录仍保留在 [验证报告](docs/github-star-permission-validation.md)。参见 [GitHub Star API 权限要求](https://docs.github.com/en/rest/activity/starring#star-a-repository-for-the-authenticated-user)。

在 [GitHub Developer settings](https://github.com/settings/developers) 创建 OAuth App，Authorization callback URL 填 `http://127.0.0.1:8766/api/auth/github/callback`。启用 expiring user access tokens；无需开启 Device Flow 或回调通配符。应用会在授权页申请 `public_repo` 和 `offline_access`。

在已有的 `backend/.env` 中追加配置，并删除或留空旧的 `GITHUB_APP_CLIENT_ID` / `GITHUB_APP_CLIENT_SECRET`（它们不再用于登录）；不要覆盖已有数据库和同步 Token：

```dotenv
GITHUB_OAUTH_CLIENT_ID=你的OAuthAppClientID
GITHUB_OAUTH_CLIENT_SECRET=你的OAuthAppClientSecret
GITHUB_TOKEN_ENCRYPTION_KEY=openssl_rand_base64_32
APP_BASE_URL=http://127.0.0.1:8766
GITHUB_OAUTH_CALLBACK_URL=http://127.0.0.1:8766/api/auth/github/callback
AUTH_SESSION_TTL=168h
```

运行 `make db-migrate` 创建 users、user_favorites 和加密 GitHub Token 表，然后重启 Go 和 Next.js。访问导航栏的“登录”或 `/login`。首次登录创建用户，后续按稳定 GitHub ID 更新用户名、昵称和头像；浏览器通过 HttpOnly Cookie 保持登录，退出仅撤销当前设备的会话。收藏需要登录，从 GitHub Star 同步并按 GitHub `starred_at` 倒序展示；网站点击收藏会直接通过独立 Star 服务写回 GitHub。

OAuth Client ID/Secret 同时留空时，公开页面仍可浏览，登录页显示暂未开放。项目同步的 `GITHUB_TOKEN` 与登录凭据独立。Redis 故障时认证返回不可用，已有会话不会因为临时故障被清除；Redis 会话丢失或过期后需重新登录。启用登录时必须配置 `GITHUB_TOKEN_ENCRYPTION_KEY`，可用 `openssl rand -base64 32` 生成。

生产环境创建 OAuth App，配置授权回调，将网站地址与回调替换为 HTTPS 正式域名；APP_BASE_URL 只包含协议、域名和可选端口，不带路径。启用 OAuth App 的 expiring access tokens。HTTPS 自动启用 Secure、__Host- Cookie。登录页面、回调和 API 通过同一个公开域名访问。Next.js `/api/auth/*` rewrites 根据 `API_BASE_URL` 在构建时生成，生产构建前配置正确的 Go 地址，修改后重新构建；OAuth Client Secret 和 `GITHUB_TOKEN_ENCRYPTION_KEY` 只交给 Go，不放入 NEXT_PUBLIC 变量。会话默认 7 天，AUTH_SESSION_TTL 可设置 1m–720h。

接口和会话细节见 [认证模块说明](backend/internal/auth/README.md)。

若后端直连 GitHub 不通，可在 backend/.env 配置 GITHUB_OAUTH_PROXY（HTTP(S)/SOCKS5 代理），重启 Go 后重新发起登录。GITHUB_WEB_PROXY 只用于 Trending，不控制 OAuth；GITHUB_OAUTH_PROXY 留空时遵循标准 HTTP 代理环境变量。网络连接失败会单独提示，并在后端记录脱敏的失败阶段、原因和 HTTP 状态。

登录接口通过 Redis 共享限流：发起登录每来源 10 次/分钟、全站 100 次/分钟，回调独立为每来源 30 次/分钟、全站 300 次/分钟。超限返回 429 和 Retry-After，Redis 故障返回 503。默认按连接来源计数，经 Next.js 访问时共用该代理的预算；生产按客户端 IP 区分时，必须先在公网入口清理转发头、限制代理间访问，再配置 AUTH_TRUSTED_PROXY_CIDRS，不能直接信任 Next.js 转发的客户端请求头。详细配置与测试见认证模块说明。

## 用户序号与网站统计

账号菜单展示“第 xxx 位注册用户”，编号在首次创建账号时保存；后续登录或修改 GitHub 用户名不会改变。已有账号通过 `00007_registration_numbers_and_site_statistics.sql` 按注册时间补号。注册编号与累计注册人数事务更新，并发注册不重号，失败注册不占号；删除账号不会复用编号或减少累计注册人数。

每个页面底部公开展示累计访问次数与注册人数，由每日汇总求和得到。每次打开或刷新网站计一次，Next.js 站内切换页面不重复计数；Redis 保存随机访问 UUID 去重 24 小时，数据库只保存北京时间自然日的新增访问数和注册数，不长期保存访问 UUID 或逐次访问时间。访问从本功能启用后开始累计，无法恢复历史未采集访问；统计的是次数，不是独立人数。不保存访客 IP 或账号关联信息。Redis 不可用时暂停访问计数，已有汇总仍可查询；统计故障不影响浏览，底部提供重试。短期去重及故障边界见统计模块说明。

升级先备份并停止旧 Go，运行 `make db-migrate` 后启动新 Go 并重启 Next.js。00008 会先汇总旧访问记录及注册资料，保留累计值，再删除 site_visits 和 site_counters；无法恢复日期的历史差额计入迁移日。生产环境代理配置同样在构建前设置 `API_BASE_URL`。接口：`GET /api/stats` 查询统计，`POST /api/stats/visits` 上报访问。具体口径、持久化和测试见 [统计模块说明](backend/internal/statistics/README.md)。

## 项目数据接口与同步

顶部浮层使用 `GET /api/v1/site/repository/star` 查询当前用户是否 Star GitDaily，使用 `PUT /api/v1/site/repository/star` 幂等 Star 固定仓库；复用现有会话及用户 OAuth Token，成功后刷新顶部总数，不直接操作站内收藏。错误码及缓存细节见 [站点仓库模块](backend/internal/site/README.md)。

- `GET /api/v1/site/repository`：GitDaily 自身仓库的 Star 数，公开读取；后端按需每 10 分钟刷新，GitHub 失败保留旧值，无成功快照时返回 503。使用独立 Redis 键 `gitdaily:site:v1:repository` 保存快照，不需要新增数据库表或用户授权。导航栏通过 Next.js 同源代理共享数据，首次加载失败显示 `—` 并自动重试。
- `GET /healthz`：进程存活。
- `GET /readyz`：PostgreSQL 和 Redis 依赖检查。
- `GET /api/v1/projects`：项目按 Star 数降序、同分按 id 升序返回，空 Star 值排最后；包含 `unavailable`、`dataAvailable` 和 `syncedAt`。
- `GET/PUT/DELETE /api/v1/me/favorites`：读取、添加或取消当前登录用户收藏；写操作会同步 GitHub Star。
- `POST /api/v1/me/favorites/sync`：读取 GitHub `/user/starred`，导入未知仓库，并删除 GitHub 已取消的收藏。
- `GET /api/v1/trending?period=daily`：GitHub Trending 官网对应周期的前 15 个项目，支持 daily / weekly / monthly，保留官网排序及增长量，不分页；官网不足 15 个时按实际展示。
- `make sync`：只处理一批到期项目资料后退出；部分同步失败时以非零状态退出，已成功的数据仍写入数据库。
- `make render-readmes`：从已保存 README 生成安全且经过赞助/头像墙过滤的 HTML 和媒体，不请求 GitHub。
- `make sync-readmes`：处理一批到期 README，默认最多 50 个；成功或无 README 后七天再查，失败退避，限流暂停。
- `make initialize-readmes`：分批获取尚未尝试的 README，出错/限流停止，可重复执行；普通调度每小时运行。

迁移 00020 将已有 README 均匀分散到未来七天，新导入项目自动建立首次任务。详情页读取已保存 HTML，无 README 时明确提示。原文保留，展示过滤及状态定义见 [README 模块说明](backend/internal/readme/README.md)。
- `GET /api/v1/top100?page=1`：读取 Redis 保存的 GitHub 全站 Star 前 100 当前周榜，无专用榜单表，每页 20 条，项目资料继续关联当前项目表。
- `make sync-top100`：立即从 GitHub 搜索获取并发布完整 Top100；后台每小时检查、满七天才自动更新，失败保留旧榜单，详见 [Top100 说明](docs/top100.md)。
- `make sync-trending`：立即刷新官网三个周期的前 15 个项目，并通过官方仓库 API 补齐、保存项目资料。
- `make import-projects`：按 Star 数降序发现最多 1000 个公开、非 Fork、至少 10000 Star 的仓库，再逐个获取完整详情并入库；需要配置 GitHub Token。

项目元数据在 Go 启动及每 15 分钟按到期计划分批检查，单项目每天更新，只刷新已有项目；手动导入命令与下述官网 Trending 同步负责发现、补齐新项目。项目表为空时元数据任务不请求 GitHub，Trending 可独立获取官网榜单。

Trending 在启动时优先获取官网的三个周期榜单，之后按 SYNC_INTERVAL 更新。每个周期仅保留官网前 15 个，排名及增长量直接来自网页；项目资料通过官方 API 补齐并事务导入，继续保留原有应用 id 与收藏。榜单使用独立 Redis 键和进程内快照，更新失败保留上次成功结果；查询请求不等待 GitHub。页面没有项目分页，尚未获取或最近获取失败时每 30 秒刷新可见页面。GitHub 网页结构改变或连接失败时提示更新失败，不回退为站内项目增长榜。


批量导入的新项目会在完整资料入库后进入中文简介生成队列；`github_description` 保存 GitHub 原始简介。按 GitHub 数字 ID 去重，保留已有 id 及独立保存的中文简介；路径被另一个 GitHub ID 复用时拒绝覆盖。导入与同步共用 PostgreSQL 互斥锁，逐个项目事务写入，每 25 个项目使列表缓存失效。

导入将选中的 GitHub 字段保存在被忽略的 backend/.local/import-high-stars，支持重试和断点续跑。重复执行同一命令会复用这些快照；需要重新搜索和获取最新详情时，指定新的 checkpoint 目录：

```bash
cd backend
go run ./cmd/import-projects -limit 1000 -checkpoint .local/import-high-stars-next
```

也可通过 -query、-workers、-request-interval 调整导入。默认两个详情请求并发、全局请求间隔 300 毫秒；瞬时失败最多尝试四次，限流时按照 GitHub 提供的恢复时间等待。全部详情包含订阅人数与已选定的作者、许可证、克隆地址，不使用不完整的搜索结果填充这些字段。

同步失败时只更新失败状态与尝试时间，保留上次成功的元数据。Redis 故障时查询回退 PostgreSQL。项目缓存使用版本化 key 避免并发请求回填已失效的数据，失效失败时由 TTL 限制旧数据存活时间。多实例同步通过 PostgreSQL advisory lock 互斥。

资料同步批次上限为 10 分钟，优先首次获取，再按到期时间处理；失败自动退避。明确 GitHub 限流时在进程内共享暂停后台 API 同步，不批量标记其他项目失败；已知仓库按 GitHub 数字 ID 获取，改名后保留应用 id。批量导入命令的运行上限为 90 分钟。

项目查询与 GitHub 元数据同步分开执行，收藏同步单独读取用户授权的 GitHub Star 列表。前端保留本地搜索、图标、配色和主题；收藏使用稳定项目标识，按 GitHub starred_at 排序，写回由独立 Star 服务处理。

## 检查与生成

```bash
make check
make build
make generate
```

`make generate` 根据 `docs/openapi.yaml` 生成前端类型。数据库访问通过 GORM 实现，存储模型与查询归属各业务模块的 `persistence_model.go` 和 `queries.go`，不再生成 sqlc 代码。表结构继续由版本化 Goose 迁移管理，HTTP 服务不执行 AutoMigrate。

`npm run typecheck`、`npm run build`、`npm start` 继续可用。Go 测试覆盖上游限流、无效响应、同步失败保留数据、缓存故障回退和同步互斥；可在 backend 执行 `go test -race ./...`。

真实数据库与缓存集成测试通过以下环境变量启用；应使用隔离的测试实例。测试创建独立的临时 PostgreSQL schema，退出后删除，并使用测试 Redis 中的项目缓存命名空间：

```bash
cd backend
TEST_DATABASE_URL='postgres://USER:PASSWORD@127.0.0.1:5432/TEST_DB?sslmode=disable' \
TEST_REDIS_ADDR='127.0.0.1:6379' \
go test -race ./internal/projects -run TestPostgresRedisIntegration -v
```

## 本机数据库与可选部署

`make deps-up` 和 `make deps-status` 检查本机已有 PostgreSQL 5432、Redis 6379，不再创建额外实例。服务由 Homebrew 或你现有的方式管理，必要时使用 `brew services start postgresql@17`、`brew services start redis`。

项目使用 PostgreSQL 的独立 `gitdaily` 数据库与同名账号。首次在新机器配置时，由数据库管理员创建账号和数据库，再运行 `make db-init`；开发连接示例见 `backend/.env.example`。本机升级按 goose 记录应用新增迁移，不覆盖已有项目和关联数据。

Redis 复用默认实例的 DB 0，项目键统一使用 `gitdaily:projects:v6:` 前缀，不清空其他应用的缓存。`make deps-down` 不会停止共享实例，避免影响其他应用。

当前 PostgreSQL 数据由原实例管理，本机目录为 `/opt/homebrew/var/postgresql@17`。原 15432/16379 项目实例已停止，旧数据目录和迁移 dump 保留在被 Git 忽略的 `backend/.local`，仅供回退，不再是运行中的数据库。

Docker 配置作为可选方式保留：`make docker-deps-up` / `make docker-deps-down` 管理 Compose 服务。它们默认也使用 5432/6379；切换运行方式时应先处理端口占用。

```bash
docker build -f deploy/backend.Dockerfile -t gitdaily-api backend
```

镜像运行时配置数据库、Redis 与 GitHub 凭据，迁移由 Go 的 `cmd/db` 命令单独执行。详细设计见 [架构说明](docs/architecture.md)，变更见 [CHANGELOG](CHANGELOG/README.md)。

## GitHub 字段存储

目前保存 23 个选定的顶层 GitHub 字段，并提取 owner.login、owner.avatar_url 和许可证标识/名称到三个独立列，完整映射及列顺序见 [字段约定](docs/database-fields.md)。不保存原始 JSON 或完整嵌套对象。github_name 用于展示名称；中文短介绍保存在 projects.description，GitHub 原始简介保存在 projects.github_description。00024 已移除应用标签，GitHub topics 保留原样。简介生成只使用项目名称、GitHub 原始简介和 topics，不读取 README；后台配置 DeepSeek 后按批处理空简介，已有简介不会覆盖。详见 [项目补充内容](docs/project-enrichments.md)。

字段筛选记录在迁移 `00002_selected_github_fields.sql`，作者与许可证的恢复记录在 `00003_restore_owner_and_license.sql`。已有数据库运行 `make db-migrate` 后执行 `make sync`；Go 与前端应同步更新。前端展示作者头像、许可证和订阅人数，头像失败时回退本地图标。

`00004_simplify_and_reorder_projects.sql` 删除 name、fallback_language、position，通过事务重建 projects 的实际列顺序，保留 32 列及全部保留字段的数据。执行前备份并停止旧后端，完成迁移后启动新版本。API 已移除 name，仅提供 githubName；前端名称缺失时从仓库路径推导。00015 起中文简介从 projects 拆出；00024 删除应用标签表和相关接口字段。


项目资料通过 00021 / 00023 按到期时间每日检查，默认每 15 分钟最多 50 项；已有项目错峰，新项目优先，失败退避、共享 GitHub 限流暂停。Trending 复用未到期资料，收藏关系同步不再重复刷新已有项目。完整规则见 [项目同步说明](backend/internal/projects/README.md)。

## 混合搜索

搜索页已接入真实项目的关键词与语义混合检索。使用 PostgreSQL pgvector 和 SiliconFlow `Qwen/Qwen3-Embedding-4B`（1024 维），配置后运行 `make db-migrate`、`make index-search` 并启动后端；后续内容变化每分钟自动增量索引。模型密钥仅配置在后端，详见 [混合搜索开发与部署](docs/hybrid-search.md)。


全站 Star 前 3000 项可执行 `cd backend && go run ./cmd/import-projects -limit 3000 -query 'is:public fork:true' -skip-existing -checkpoint .local/import-top3000`。程序自动按 Star 区间拆分 GitHub 搜索上限，使用数字 ID 去重，已有完整项目跳过，保留原有业务数据；详见 [导入说明](backend/internal/projects/README.md)。

项目资料、README、简介、搜索的同步生成已统一到 `project_tasks`，共用状态、租约、重试和调度入口。使用 `make project-tasks ARGS="--project owner/repo list"` 查看，触发点、字段和升级步骤见 [项目统一任务](docs/project-tasks.md)。
