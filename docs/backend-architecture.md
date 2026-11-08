# 后端分层架构与模块格式

## 目标与依赖方向

后端按业务模块组织，模块内部按职责分文件。阅读一项功能时，从接口入口进入业务用例，再按需要查看存储和外部调用。

```mermaid
flowchart TD
    Main[cmd/api：参数、配置、信号] --> App[internal/app：依赖组装]
    App --> Router[server/router.go]
    App --> Jobs[app/jobs.go]
    Router --> Handler[模块 Handler：HTTP 适配]
    Jobs --> Scheduler[模块 Scheduler：时机和重试]
    Handler --> Service[模块 Service：业务用例]
    Scheduler --> Service
    Service --> Ports[模块 interfaces.go：依赖契约]
    Ports --> Repository[Repository / Store / Cache]
    Ports --> Client[外部客户端或其他模块 Service]
    Repository --> Storage[PostgreSQL / Redis]
    Client --> Upstream[GitHub / Embedding API]
```

图中接口与实现的连接表示运行时调用。代码依赖方向是 Service 依赖接口、具体适配器实现接口，由 `internal/app` 创建实例并注入。Go 使用隐式接口实现，无需注册表或 DI 框架。

同一模块保持同一个 Go package，降低导航与导入成本。文件边界通过架构测试约束；这不是将每层拆成独立 Go package 的严格 Clean Architecture。需要强制编译级隔离时，可在实际复杂度增加后再拆包。

## 模块目录

```text
internal/<业务模块>/
├── handler.go            HTTP 输入输出、解析、身份接口与响应转换
├── service.go            业务用例与策略
├── model.go              业务实体、输入和用例结果
├── interfaces.go         存储、缓存和外部能力契约
├── errors.go             业务错误
├── repository.go         数据访问、转换、事务与简单 SQL
├── persistence_model.go  私有表映射、查询参数和结果投影
├── queries.go            复杂查询实现（需要时）
├── store.go              Redis 等存储、私有记录与转换（需要时）
├── cache.go              缓存读写、私有格式与转换（需要时）
├── client.go             上游协议、私有载荷与转换（需要时）
├── scheduler.go          后台调度（需要时）
├── *_test.go             行为测试
└── README.md             业务规则、文件地图与运维说明
```

项目模块的独立业务使用子包：

```text
internal/
├── projects/            项目资料 Catalog、导入、同步和公共 Project 模型
├── daily/               每日推荐及其 Repository/Cache
├── trending/            官网 Trending 及其 Repository/Cache
├── top100/              Top100 榜单及其 Repository/Redis Store
└── description/         中文简介生成任务及其 Repository/Client
```

子包通过根包的业务模型和 Catalog 能力协作；项目资料的 GORM 映射只定义在 `projects`；00031 起直接读取项目表，00033 删除 `project_catalog` 兼容视图，业务包的 Repository 负责各自锁、名单和任务存储。

HTTP 业务模块统一从 `handler.go` 阅读 HTTP 输入、输出、解析和转换。请求包括 Body、Query、Path、Header 和 Cookie；无 Body 不代表没有输入。完全无参数的接口直接调用 Service，不创建空结构。纯内部业务模块（如 `stars`）没有 HTTP 入口，因此不创建 HTTP DTO；没有数据库的 `site` 不创建表映射和 Repository。模块 README 的文件阅读地图列出实际存在的职责。

## 数据结构的职责边界

| 数据 | 定义位置 | 使用方 | 序列化规则 |
| --- | --- | --- | --- |
| HTTP 输入与响应 | `handler.go`、`*_handler.go` | HTTP 边界 | 对外字段使用 JSON 标签，路径/查询/请求头由请求解析函数提取 |
| 业务实体与用例结果 | `model.go`、对应前缀文件 | Service、接口和适配器 | 不携带 JSON、GORM 标签 |
| 数据库存储与查询投影 | `*_persistence_model.go` | Repository、queries | 私有类型，按需使用 GORM 标签与驱动类型 |
| Redis 存储记录 | 对应 `cache.go` / `store.go` | Cache、Redis Store | 私有 JSON 格式，适配器完成与业务模型的转换 |
| 上游协议载荷 | 对应客户端文件，例如 `auth/github.go` | Client | 私有协议字段，Client 转为业务模型 |

请求链路为 `Request → Handler → Service → 业务结果 → Handler/响应转换函数 → Response → JSON`。`Service`、`Repository`、`Cache` 和 `Scheduler` 不引用 HTTP DTO；HTTP 响应字段也不嵌入业务实体，项目详情、榜单和搜索统一使用显式 `ProjectResponse`。同名字段可以重复定义，以便业务、协议和缓存独立演进。

`statistics` 的 `Totals` 是业务结果，Handler 内的 `TotalsResponse` 是 HTTP 返回，`totalsCacheRecord` 是 Redis 格式；三者保留独立类型，缓存记录与转换就近放在 `cache.go`。`projects` 的 `ListResult`、`top100.Top100Result`、`trending.TrendingResult` 与对应的 Response 分离；`site.RepositorySnapshot` 是业务快照，`RepositoryResponse` 是 HTTP 输出。不要用 Response 名称表示 Service 结果。

存储类型使用未导出名称，例如 `projectRow`、`projectCatalogRow`。GORM 字段仍需导出以支持反射；GORM 标签只允许出现在存储模型文件。复杂模块可按用例拆成 `token_queries.go`、`daily_queries.go` 等文件，查询参数和结果行同样保持模块私有。

读取与后台同步流程分别放在 `service.go` 和 `sync_service.go`；项目模块的 Daily、Trending、Top100 已进入各自子包，子包内使用统一的 `handler.go`、`service.go`、`model.go`、`interfaces.go` 和 `scheduler.go`。

一个模块包含多个真正独立的业务时，优先创建业务子包；只有同一业务内的复杂用例才使用前缀文件。项目模块的目录示例见 `backend/internal/projects/README.md`。纯函数可按业务含义命名，例如 README 的 `render.go`、`filter.go`。

不要为了凑齐目录增加透传层。纯业务模块可以没有 Handler，纯客户端包可以没有 Service。`config`、`platform`、`github` 和迁移/导入工具分别承担配置、基础设施、上游协议和运维职责。

同一职责的数据定义与实现就近维护：业务结果合入 `model.go`，缓存私有格式合入对应缓存文件，OAuth 载荷合入客户端，HTTP 身份接口合入 Handler。文件合并保留独立类型和转换，避免协议字段进入业务模型。项目资料 Catalog 保留在 `internal/projects` 根包；Daily、Trending、Top100、Description 按业务拆到直属包。各业务包维护自己的存储适配器；只有项目资料的公共 Catalog 继续由 `projects` 提供。

`statistics` 的 SQL 直接放在 `repository.go`，不再增加私有查询对象；复杂模块仍保留独立查询文件。统计模块的九个实现文件为 `handler.go`、`service.go`、`model.go`、`interfaces.go`、`errors.go`、`repository.go`、`persistence_model.go`、`cache.go`、`deduplicator.go`。

## 基础设施与模块归属

```text
backend/
├── cmd/                         进程入口与运维命令
├── internal/
│   ├── app/                     依赖组装、HTTP 生命周期、后台任务
│   ├── config/                  配置加载与校验
│   ├── server/                  Gin 路由注册
│   ├── httpx/                   共享 HTTP 中间件
│   ├── platform/
│   │   ├── postgres/            GORM 连接池、健康检查、会话锁
│   │   └── redis/               Redis 连接
│   ├── auth/                    用户与加密 Token
│   ├── projects/                项目、榜单与同步
│   ├── favorites/               收藏与 GitHub 收藏同步
│   ├── readme/                  README、媒体、渲染与同步
│   ├── search/                  检索、向量索引、搜索灵感
│   ├── site/                    站点仓库资料与 Star 入口
│   ├── stars/                   用户 GitHub Star 能力
│   ├── statistics/              网站统计
│   ├── architecture/            自动检查分层与依赖边界
│   └── testutil/                测试适配器与隔离数据库夹具
└── templates/module/            新业务模块骨架
```

`platform` 不依赖业务模块，不保存业务表映射或业务查询。认证 Token、搜索灵感等存储测试位于对应模块；基础设施测试只验证连接、取消、锁及故障恢复。

模块之间通过业务模型和能力接口协作。例如 `search.ProjectReader` 由 `projects.Repository.ProjectsByIDs` 实现，在 App 和 CLI 组装时注入，搜索 Service 保留排序，不读取或导入项目私有存储模型。搜索来源等跨表投影可以在当前模块 Repository 内定义；关联查询不需要共享 GORM 模型。

## Gin 与 GORM 的使用边界

Router 使用 Gin，Handler 接收 `*gin.Context`；调用 Service 时只传 `c.Request.Context()` 和业务参数。`internal/httpx` 统一维护路由行为、请求 ID 和超时，认证来源与代理信任规则继续由 HTTP 边界处理。

Repository 接收 `*gorm.DB`，通过 `WithContext` 传播超时。各模块的 `persistence_model.go` 保存私有表映射、查询参数和结果行；简单查询就近放在 `repository.go`，复杂查询放在模块内 `queries.go` / `*_queries.go`；简单 CRUD 使用查询构建器，CTE、pgvector、任务领取和条件发布使用 GORM 参数化 SQL。PostgreSQL 的 pgtype 只用于存储值编码，数组使用兼容 `database/sql` 的类型。业务 Model 不携带 JSON 或 GORM 标签。

多步骤写入显式开启 GORM 事务并检查提交错误，单条写入不增加隐式事务。会话 advisory lock 由基础设施固定数据库连接，解锁失败时丢弃连接。GORM 不运行 AutoMigrate，表结构与种子数据仍通过 Goose 单独管理。

## 各层边界

| 层 | 应当包含 | 不应包含 |
| --- | --- | --- |
| Router | 方法、路径、中间件、超时、Handler 映射 | 创建业务服务、业务分支、数据库读取 |
| Handler | 参数和请求格式解析、来源校验、身份上下文、Cookie、HTTP 状态码、JSON/重定向 | 多步骤业务编排、SQL、Redis、直接调用 Repository 或上游客户端 |
| Service | 业务规则、完整操作步骤、权限/状态判断、降级策略、缓存失效策略、并发协调 | `http.Request`、`ResponseWriter`、SQL、数据库驱动类型、Redis 命令和 Key |
| Model | 业务实体、输入、用例结果和业务状态 | JSON/GORM 标签、HTTP DTO、数据库驱动类型 |
| Request / Response（位于 Handler 文件） | HTTP 输入、对外字段、业务结果到 DTO 的转换 | 存储模型、SQL、业务流程 |
| Interfaces | 调用方需要的能力及业务类型签名 | 具体存储实例、全量 CRUD 框架 |
| Repository / Store | 数据读写、SQL 参数和行转换、事务、存储锁、去重原子操作 | HTTP 状态码、Cookie、页面跳转 |
| Cache | Key、序列化、TTL、缓存协议与故障返回 | 决定最终业务响应 |
| Client | 上游 URL、协议、鉴权、请求和响应转换 | 本站业务流程 |
| Scheduler | 启动时执行、等待间隔、失败退避、取消和循环 | SQL、HTTP 请求解析、业务步骤实现 |

事务内的多次 SQL 可以留在 Repository，例如每日推荐完整发布、首次注册与计数分配。Service 调用这些具有业务含义的原子操作，不接触事务对象。

基础设施故障与业务不存在必须区分。Repository 将数据库“无记录”转换成模块业务错误；Handler 再将业务错误映射成 HTTP 状态。暂时故障不能误报为未登录或空数据。限流、权限等上游错误可由 Service/Handler 使用明确的类型判断。

身份读取的跨模块协作仍需要 HTTP Cookie 适配，因此收藏和站点 Star 的 Handler 依赖 `CurrentUserResolver`。其 Service 只接收已经解析出的 `userID`，不会调用另一个模块的 Handler。

## 实际阅读路径

### 完成 GitHub 登录

1. `server/router.go` 挂载 `auth.Handler.RegisterRoutes()`。
2. `auth/handler.go` 的 `Callback` 提取授权参数和 Cookie。
3. `auth/service.go` 的 `CompleteLogin` 消费流程、获取授权、保存用户与 Token、替换会话。
4. `auth/interfaces.go` 定义 `Users`、`Store`、`OAuth`、`TokenStore` 等依赖。
5. `repository.go`、`store.go`、`token_repository.go`、`github.go` 实现这些能力。
6. Service 返回 `LoginResult`；Handler 根据是否已消费流程清理 Cookie，并设置新会话 Cookie、跳转页面。

流程消费状态单独返回，确保拒绝、过期和上游失败时保留原有 Cookie 安全语义。Token 不进入前端响应。

### 查询 Top100 第 2 页

1. `GET /api/v1/top100?page=2` → `top100.Handler.List`。
2. `top100/handler.go` 解析并校验页码 → Handler 调用 `Top100Service.List(ctx, 2)`。
3. Service 通过 `BoardStore.Load` 从 Redis 读取有序项目 ID 和获取时间，截取当前页 20 个 ID。
4. 通过 `Store.ProjectRecordsByIDs` 读取当前项目资料，再按 Redis 名单顺序合并并计算 rank，不读取榜单表。
5. Service 返回 `top100.Top100Result` → Handler 转换并编码 `Top100Response`。

后台路径为 `app/jobs.go` → `top100/scheduler.go` → `Top100Service.Sync` → GitHub / Repository。读取不请求 GitHub；七天更新和失败保留旧榜单保持不变，完整名单通过单次 Redis SET 原子发布且不设 TTL。

Trending 读取沿用进程内/Redis 榜单顺序、增长量和抓取时间，并通过 Catalog 批量关联当前项目资料，避免快照中的旧 description 遮蔽新生成内容。简介生成只失效项目列表缓存，不删除 Trending 榜单；资料回源失败时返回旧快照并标记 unavailable。

### 每日推荐

`daily/handler.go` 解析日期，`service.go` 校验范围、读取版本化缓存并合并同日期回源，`daily/repository.go` 读取固定名单并通过 Catalog 关联当前项目资料。`sync_service.go` 组织分档抽取，通过 Repository 发布方法在事务与互斥锁内读取候选、判断冷却并整批发布；`scheduler.go` 和单次 CLI 复用同一生成用例，读取接口不触发生成。规则见 [每日推荐](daily-recommendations.md)。

### 搜索与索引

`search/handler.go` 调用 `service.go`，请求由 `handler.go` 解析，业务层完成关键词/语义融合与降级后返回 `SearchResult`，Handler 转为 `SearchResponse`。`repository.go` 转换 GORM 存储数据为搜索业务模型，`cache.go` 处理查询向量缓存，`embedding.go` 处理外部模型协议。

索引由 `projecttasks/scheduler.go` 调用 `search/index_service.go`；Repository 在事务中检查任务领取版本和源内容，再发布向量，保持过期任务不能覆盖新内容的约束。

## 新增功能步骤

1. 明确业务动作、输入、成功标准、错误、重复操作和失败后的状态。
2. 对外功能修改 `docs/openapi.yaml`；需要时运行 `make generate-api`。
3. 在 `model.go`（复杂用例可用 `*_model.go`）定义业务实体、输入和结果，不带协议标签；在 `errors.go` 定义业务错误。
4. 在 `interfaces.go` 定义 Service 实际需要的能力。
5. 在 Service 实现用例，并用内存假实现验证业务与故障行为。
6. 实现 Repository/Client，转换外部或存储类型；常规读写使用 GORM，复杂 PostgreSQL 查询可使用参数化 Raw/Exec；存储模型和查询在所属业务模块维护。
7. 在 `handler.go`（复杂模块为对应 `*_handler.go`）定义输入结构、解析、对外结构和转换；Handler 映射 HTTP 输入、结果和错误；在 `server.Handlers` 及 Router 注册。
8. 在 `internal/app/app.go` 组装依赖。后台任务在模块 `scheduler.go` 实现，再加入 `app/jobs.go`。
9. 更新模块 README，说明接口、单次执行、调度、缓存、故障和测试。

可复制骨架位于 `backend/templates/module/`。模板中的数据库表只是示例，需要根据功能添加 Goose 迁移和 GORM 查询。

## 验证与兼容边界

```sh
cd backend
go test ./...
go vet ./...
go test -race ./...
```

`internal/architecture` 检查以下边界：Service/Scheduler 不导入 HTTP；Handler、Service、Model、业务接口不导入数据库驱动、GORM、Redis；Handler/Service 不直接访问连接池或 GORM 查询对象；业务文件和 HTTP DTO 不引用模块私有存储类型；业务模型不携带 JSON 标签；Service/接口/适配器不引用 HTTP DTO；响应结构不嵌入业务实体；HTTP 模块统一从 Handler 阅读 HTTP 输入输出；GORM 标签仅放在存储模型文件；平台不依赖业务模块、不包含表映射；Router 的业务依赖必须是 Handler。

业务行为由原有 Handler、Service、真实 PostgreSQL/Redis 隔离集成测试验证。架构检查只阻止常见的职责回流，不代替业务测试或代码审查。

内部重构不改变 OpenAPI 响应、不引入新的响应包裹、不迁移业务数据。认证 Cookie、来源校验、OAuth 流程消费、旧数据回退、缓存版本、调度频率、多实例锁与关闭顺序都属于必须保留的行为。

## 推荐阅读顺序

1. 模块 `README.md`：确认业务、接口、文件职责和无须实现的层。
2. `handler.go`：确认输入来源、校验、响应字段与 HTTP 处理。
3. `service.go` → `model.go` → `interfaces.go`：理解业务流程和依赖契约。
4. `repository.go` → `*_persistence_model.go` → `queries.go`：追踪数据库数据及事务；项目榜单和每日推荐的业务入口分别进入 `top100`、`trending`、`daily`。
5. `cache.go` / `store.go`：查看缓存、会话存储协议与转换；在客户端文件中查看上游协议与转换。
6. 回到 `handler.go`：确认业务结果如何变成对外 JSON。
7. 后台链路单独阅读对应子包的 `scheduler.go` → `sync_service.go`，避免将页面读取与同步流程混在一起。

## 项目任务统一调度

`internal/projecttasks` 是项目任务业务模块，统一 metadata/readme/description/search 的持久状态、领取租约、退避和调度。`app/jobs.go` 配置各类型通道，四个原业务模块保留单批 Service 和结果发布 Repository。触发规则由 00030 数据库迁移维护，源写入与请求下游处于同一事务。模块不放入 platform，也不提供 HTTP DTO。详见 [项目统一任务](project-tasks.md)。

资料、README、Trending、Top100 的 GitHub 限流协调由 `github.SyncPause` 业务契约承担，`app.configureGitHubPause` 向客户端和四个服务注入同一个进程内实例。Store/Repository 不再读写暂停，任务状态与跨实例互斥保持原有实现。

共享安全适配器：`httpx/client_identity.go` 解析可信代理链，`httpx/rate_limit.go` 在 HTTP 用例执行前检查配额；`ratelimit/cache.go` 封装 Redis 原子共享配额并实现搜索模型预算端口。应用层只依赖相应接口，组装位于 `app/app.go`。
