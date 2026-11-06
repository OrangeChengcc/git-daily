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
├── handler.go            Gin 请求处理
├── request.go            HTTP 请求 DTO 与校验（需要时）
├── response.go           HTTP 响应 DTO（需要时）
├── service.go            业务用例与策略
├── model.go              业务数据和业务状态
├── interfaces.go         存储、缓存和外部能力契约
├── errors.go             业务错误
├── repository.go         GORM 数据访问、转换与事务
├── persistence_model.go  私有表映射、查询参数和结果行
├── queries.go            模块私有的查询实现（需要时）
├── store.go              其他存储适配器（需要时）
├── cache.go              缓存读写（需要时）
├── client.go             外部服务适配器（需要时）
├── scheduler.go          后台调度（需要时）
├── http_interfaces.go    HTTP 身份解析等传输边界接口（需要时）
├── *_test.go             行为测试
└── README.md             业务规则、入口与运维说明
```

存储类型使用未导出名称，例如 `projectRow`、`projectCatalogRow`。GORM 字段仍需导出以支持反射；GORM 标签只允许出现在存储模型文件。复杂模块可按用例拆成 `token_queries.go`、`top100_queries.go` 等文件，查询参数和结果行同样保持模块私有。

一个模块包含多个用例时，添加统一前缀，例如 `top100_handler.go`、`top100_service.go`、`top100_model.go`、`top100_interfaces.go`、`top100_repository.go`、`top100_scheduler.go`。纯函数可按业务含义命名，例如 README 的 `render.go`、`filter.go`。

不要为了凑齐目录增加透传层。纯业务模块可以没有 Handler，纯客户端包可以没有 Service。`config`、`platform`、`github` 和迁移/导入工具分别承担配置、基础设施、上游协议和运维职责。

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
│   ├── projects/                项目、榜单、Star 历史与同步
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

Repository 接收 `*gorm.DB`，通过 `WithContext` 传播超时。各模块的 `persistence_model.go` 保存私有存储模型，`queries.go` / `*_queries.go` 保存本模块查询；简单 CRUD 使用查询构建器，CTE、pgvector、任务领取和条件发布使用 GORM 参数化 SQL。PostgreSQL 的 pgtype 只用于存储值编码，数组使用兼容 `database/sql` 的类型。业务 Model 不携带 GORM 标签。

多步骤写入显式开启 GORM 事务并检查提交错误，单条写入不增加隐式事务。会话 advisory lock 由基础设施固定数据库连接，解锁失败时丢弃连接。GORM 不运行 AutoMigrate，表结构与种子数据仍通过 Goose 单独管理。

## 各层边界

| 层 | 应当包含 | 不应包含 |
| --- | --- | --- |
| Router | 方法、路径、中间件、超时、Handler 映射 | 创建业务服务、业务分支、数据库读取 |
| Handler | 参数和请求格式解析、来源校验、身份上下文、Cookie、HTTP 状态码、JSON/重定向 | 多步骤业务编排、SQL、Redis、直接调用 Repository 或上游客户端 |
| Service | 业务规则、完整操作步骤、权限/状态判断、降级策略、缓存失效策略、并发协调 | `http.Request`、`ResponseWriter`、SQL、数据库驱动类型、Redis 命令和 Key |
| Model | 业务数据、输入、输出、状态 | 数据库连接、HTTP 请求、GORM/pgtype 类型 |
| Interfaces | 调用方需要的能力及业务类型签名 | 具体存储实例、全量 CRUD 框架 |
| Repository / Store | 数据读写、SQL 参数和行转换、事务、存储锁、去重原子操作 | HTTP 状态码、Cookie、页面跳转 |
| Cache | Key、序列化、TTL、缓存协议与故障返回 | 决定最终业务响应 |
| Client | 上游 URL、协议、鉴权、请求和响应转换 | 本站业务流程 |
| Scheduler | 启动时执行、等待间隔、失败退避、取消和循环 | SQL、HTTP 请求解析、业务步骤实现 |

事务内的多次 SQL 可以留在 Repository，例如 Top100 完整发布、首次注册与计数分配。Service 调用这些具有业务含义的原子操作，不接触事务对象。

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

1. `GET /api/v1/top100?page=2` → `projects.Top100Handler.List`。
2. Handler 校验页码 → `Top100Service.List(ctx, 2)`。
3. Service 获取最新已发布的业务快照 `Top100Snapshot`，确定实际页码。
4. `Top100Store.ListTop100Entries` 按固定排名读取 20 条并关联当前项目资料。
5. Service 判断榜单过期和资料可用状态 → Handler 编码 `Top100Response`。

后台路径为 `app/jobs.go` → `top100_scheduler.go` → `Top100Service.Sync` → GitHub / Repository。读取不请求 GitHub；七天更新规则、失败保留旧榜单和事务发布语义保持不变。

### 搜索与索引

`search/handler.go` 调用 `service.go`，由业务层完成关键词/语义融合与降级。`repository.go` 转换 GORM 存储数据为搜索业务模型，`cache.go` 处理查询向量缓存，`embedding.go` 处理外部模型协议。

索引由 `scheduler.go` 调用 `index_service.go`；Repository 在事务中检查任务领取版本和源内容，再发布向量，保持过期任务不能覆盖新内容的约束。

## 新增功能步骤

1. 明确业务动作、输入、成功标准、错误、重复操作和失败后的状态。
2. 对外功能修改 `docs/openapi.yaml`；需要时运行 `make generate-api`。
3. 在 `model.go` 和 `errors.go` 定义业务数据与错误。
4. 在 `interfaces.go` 定义 Service 实际需要的能力。
5. 在 Service 实现用例，并用内存假实现验证业务与故障行为。
6. 实现 Repository/Client，转换外部或存储类型；常规读写使用 GORM，复杂 PostgreSQL 查询可使用参数化 Raw/Exec；存储模型和查询在所属业务模块维护。
7. 实现 Handler，映射 HTTP 输入、结果和错误；在 `server.Handlers` 及 Router 注册。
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

`internal/architecture` 检查以下边界：Service/Scheduler 不导入 HTTP；Handler、Service、Model、业务接口不导入数据库驱动、GORM、Redis；Handler/Service 不直接访问连接池或 GORM 查询对象；业务文件和 HTTP DTO 不引用模块私有存储类型；GORM 标签仅放在存储模型文件；平台不依赖业务模块、不包含表映射；Router 的业务依赖必须是 Handler。

业务行为由原有 Handler、Service、真实 PostgreSQL/Redis 隔离集成测试验证。架构检查只阻止常见的职责回流，不代替业务测试或代码审查。

内部重构不改变 OpenAPI 响应、不引入新的响应包裹、不迁移业务数据。认证 Cookie、来源校验、OAuth 流程消费、旧数据回退、缓存版本、调度频率、多实例锁与关闭顺序都属于必须保留的行为。
