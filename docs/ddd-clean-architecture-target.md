# GitDaily 的 DDD 与整洁架构重塑方案

> **已落地（2026-11-26）**。下文记录迁移前的设计与分阶段方案，实际目录、装配和包依赖见[后端架构](backend-architecture.md)与[后端阅读入口](../backend/README.md)。

## 实施结果

- 八个限界上下文与 `projecttasks` 支持模块已迁入实际 Go 包。模块使用 `application` 和必要的 `adapters` 子包，Catalog 导入与 Daily 推荐规则在 `domain` 中。
- `bootstrap` 组装接口与实现，HTTP 和后台循环分别放入入口适配器。Catalog 与 Identity 提供面向上下文消费方的公开投影及错误。
- 项目任务发布沿用同库事务，Redis 与 GitHub 检查点通过各自适配器维持兼容。公开接口、配置和存储契约沿用迁移前的版本。
- 目录按职责选用 `adapters/http`、`adapters/jobs`、`adapters/postgres` 等具体包名。当前用例集中在各模块的 `application`，以文件区分读取、同步与索引。


## 1. 目标

GitDaily 当前已经具备比较清晰的业务模块、服务层、Repository、缓存和外部客户端边界。下一步采用 DDD 与整洁架构时，重点应该放在业务边界和依赖方向上。

目录名称本身不会自动形成 DDD。重塑后的代码需要满足以下目标。

- 用限界上下文表达不同业务语言和业务规则
- 用聚合和值对象保护业务不变量
- 用应用层表达用例和流程编排
- 用领域层保存稳定的业务规则
- 用端口隔离数据库、缓存、HTTP、GitHub 和模型服务
- 用适配器连接外部系统
- 让 HTTP 请求、定时任务和 CLI 复用同一组应用用例
- 让每个上下文拥有自己的模型，减少跨模块共享实体
- 保持模块可以独立测试，并尽量集中变化和故障影响

## 2. 重塑后的整体定位

GitDaily 适合采用以下架构组合。

```text
Monorepo
└── 前后端分离
    ├── Next.js 前端
    │   └── App Router + Feature-based Architecture
    └── Go 后端
        └── 按限界上下文组织的模块化单体
            ├── DDD 领域模型
            ├── 应用层用例
            ├── 端口与适配器
            └── 统一组合根
```

后端继续部署为一个 Go 应用。DDD 的目标是形成清晰的业务边界和依赖方向，当前阶段不需要把每个上下文拆成独立服务。

## 3. 推荐的目标目录

```text
backend/
├── cmd/
│   ├── api/
│   ├── db/
│   ├── import-projects/
│   ├── index-search/
│   └── project-tasks/
│
├── internal/
│   ├── bootstrap/
│   │   ├── api.go
│   │   ├── dependencies.go
│   │   ├── handlers.go
│   │   ├── jobs.go
│   │   └── health.go
│   │
│   ├── contexts/
│   │   ├── catalog/
│   │   ├── content/
│   │   ├── discovery/
│   │   ├── identity/
│   │   ├── personal_library/
│   │   ├── search/
│   │   └── analytics/
│   │
│   ├── process/
│   │   └── project_tasks/
│   │
│   ├── platform/
│   │   ├── http/
│   │   ├── postgres/
│   │   ├── redis/
│   │   ├── clock/
│   │   └── logging/
│   │
│   └── shared/
│       ├── ids/
│       ├── pagination/
│       └── errors/
│
├── templates/
└── migrations/
```

`contexts` 表示业务上下文。`platform` 表示技术基础设施。`bootstrap` 是组合根，负责创建对象并注入依赖。`process` 负责跨上下文的任务租约和调度流程。

`shared` 需要保持很小。它适合放置 ID、时间、分页等稳定的技术或基础类型。业务实体、HTTP 响应、GORM 模型和 GitHub 协议类型不应该放到 `shared`。

## 4. 一个上下文内部的目标结构

以 `catalog` 为例。

```text
internal/contexts/catalog/
├── domain/
│   ├── project.go
│   ├── project_id.go
│   ├── repository_path.go
│   ├── project_repository.go
│   ├── project_policy.go
│   ├── sync_state.go
│   └── errors.go
│
├── application/
│   ├── commands/
│   │   ├── synchronize_project.go
│   │   └── import_project.go
│   ├── queries/
│   │   ├── list_projects.go
│   │   └── get_project.go
│   ├── ports/
│   │   ├── project_store.go
│   │   ├── project_cache.go
│   │   └── github_repository_source.go
│   ├── dto.go
│   └── errors.go
│
└── adapters/
    ├── inbound/
    │   ├── http/
    │   │   ├── handler.go
    │   │   └── dto.go
    │   └── jobs/
    │       └── scheduler.go
    │
    └── outbound/
        ├── postgres/
        │   ├── repository.go
        │   ├── persistence_model.go
        │   └── queries.go
        ├── redis/
        │   └── cache.go
        └── github/
            └── client.go
```

这个结构表达了四种不同职责。

### 领域层

领域层保存业务对象、值对象、聚合、领域服务、领域事件和领域错误。

领域层不依赖 Gin、GORM、Redis、PostgreSQL、GitHub SDK 或 HTTP DTO。

### 应用层

应用层表达用户能够执行的用例，例如列出项目、读取项目、同步项目和导入项目。

应用层负责以下工作。

- 接收用例输入
- 加载聚合或业务数据
- 调用领域行为
- 调用端口保存结果
- 处理事务边界
- 发布需要异步处理的任务
- 返回应用层结果

应用层不负责解析 HTTP 参数，也不应该直接拼接 SQL。

### 入站适配器

入站适配器把外部调用转换为应用层用例调用。

当前的 HTTP Handler、定时任务 Scheduler 和 CLI 都属于入站适配器。

```text
HTTP Handler   ─┐
Scheduler      ─┼──→ Application Use Case
CLI Command    ─┘
```

### 出站适配器

出站适配器实现应用层或领域层定义的端口。

PostgreSQL Repository、Redis Cache、GitHub Client、Embedding Client 和描述生成客户端都属于出站适配器。

## 5. 推荐的限界上下文

### Catalog 上下文

对应当前的 `projects`。

主要语言包括项目、仓库路径、GitHub 项目 ID、项目资料、同步状态和项目目录。

可能的聚合和值对象包括：

- `Project` 聚合根
- `ProjectID`
- `RepositoryPath`
- `GitHubRepositoryID`
- `ProjectDescription`
- `ProjectSyncState`

Catalog 负责项目资料的权威来源。其他上下文需要项目资料时，通过 Catalog 暴露的查询端口或防腐层获取数据。

### Content 上下文

对应当前的 `readme` 和 `description`。

主要语言包括 README 文档、渲染结果、媒体资源、中文简介、内容版本和内容同步状态。

README 内容和项目元数据存在关联，但两者属于不同的变化原因和业务规则。Content 上下文可以保存自己的项目引用和内容快照，不需要直接使用 Catalog 的 `Project` 聚合。

### Discovery 上下文

对应当前的 `daily`、`trending` 和 `top100`。

主要语言包括趋势榜单、榜单快照、每日推荐、候选项目、排名和发布版本。

这个上下文可以继续包含三个内部模块。

```text
contexts/discovery/
├── domain/
├── application/
│   ├── daily/
│   ├── trending/
│   └── top100/
└── adapters/
```

如果三个业务的语言和规则继续明显分化，也可以保留为三个独立上下文。当前阶段先放在 Discovery 下面，能够减少重复的项目读取适配代码。

### Identity 上下文

对应当前的 `auth` 和一部分 `stars`。

主要语言包括用户、登录会话、GitHub OAuth 连接、访问令牌、授权状态和权限。

用户会话属于 Identity。收藏和站点 Star 只接收已经解析出的用户 ID 和授权结果，不应该自己解析 Cookie 或操作 OAuth 流程。

### Personal Library 上下文

对应当前的 `favorites`。

主要语言包括收藏、收藏列表、用户项目库、收藏同步和收藏状态。

收藏业务可以引用 `UserID` 和 `ProjectID`，但不应该直接依赖 Identity 的数据库模型或 Catalog 的 GORM 模型。

### Search 上下文

对应当前的 `search`。

主要语言包括搜索查询、搜索结果、搜索文档、向量、关键词匹配、语义匹配和索引任务。

Search 可以从 Catalog 获取需要建立索引的项目数据。Search 不应该把 Catalog 的 `Project` 聚合当作自己的领域模型。

### Analytics 上下文

对应当前的 `statistics`。

主要语言包括访问、访问令牌、去重窗口和统计计数。

Analytics 的访问记录和其他业务没有强聚合关系，应该保持独立。

### Process Orchestration 支持上下文

对应当前的 `projecttasks`。

它保存任务类型、任务租约、领取版本、失败退避和任务状态。这些内容具有独立的运行语义，不应直接塞进 `platform`。

它可以作为一个支持上下文或进程管理器，负责调度 Catalog、Content 和 Search 的应用用例。

```text
Project Task Process
    ├── Catalog Synchronize Use Case
    ├── Content Synchronize Use Case
    ├── Description Generate Use Case
    └── Search Index Use Case
```

任务调度器只负责何时执行、如何领取、如何重试和如何取消。具体业务仍由各上下文的应用层负责。

## 6. 上下文之间如何协作

当前多个模块直接引用 `projects.Project`。这在模块化单体阶段可以工作，但完整采用 DDD 后，跨上下文应该减少共享实体。

推荐的调用方式是定义面向调用方的深接口。

```go
type ProjectCatalog interface {
    FindSummaries(ctx context.Context, ids []ProjectID) ([]ProjectSummary, error)
    FindByPath(ctx context.Context, path RepositoryPath) (ProjectSummary, error)
}
```

调用方只需要知道 `ProjectSummary` 和查询约束。它不需要知道 Catalog 的 Repository、GORM 模型、缓存结构和同步状态实现。

Search 可以拥有自己的模型。

```go
type SearchProject struct {
    ID          string
    Repository  string
    Name        string
    Description string
    ReadmeText  string
}
```

Discovery 也可以拥有自己的模型。

```go
type DiscoverableProject struct {
    ID          string
    Repository  string
    DisplayName string
    Stars       int64
}
```

两者可以来自同一个 Catalog，但它们的模型不需要完全相同。转换逻辑放在调用方适配器或应用层端口实现中。

### 推荐的上下文关系

```text
Identity ─────────────→ Personal Library
Catalog ──────────────→ Content
Catalog ──────────────→ Discovery
Catalog ──────────────→ Search
Content ──────────────→ Search
Process Orchestration ─→ 各上下文应用用例
```

箭头表示调用方需要上游能力。跨上下文传递时使用明确的查询结果、命令或事件。

不建议共享以下内容。

- GORM persistence model
- HTTP Request 和 Response
- Redis 缓存结构
- GitHub API 响应结构
- 一个上下文的聚合实体
- 一个上下文的 Repository 实例

## 7. 依赖方向

目标依赖方向如下。

```text
                ┌─────────────────────┐
                │       Bootstrap      │
                │    组合根和装配层     │
                └──────────┬──────────┘
                           │
              ┌────────────┴────────────┐
              │                         │
       入站适配器                 出站适配器
      HTTP / Jobs / CLI          DB / Redis / GitHub
              │                         │
              └────────────┬────────────┘
                           ↓
                    Application Layer
                           ↓
                      Domain Layer
```

代码依赖应该满足以下规则。

```text
adapters  → application → domain
bootstrap → adapters + application + platform
platform  → third-party libraries
 domain   → standard library and very small shared primitives
```

领域层不能导入以下内容。

- Gin
- `net/http` 的传输处理代码
- GORM
- Redis 客户端
- PostgreSQL 驱动
- GitHub Client
- JSON 响应 DTO
- 外部模型服务协议

应用层可以依赖领域层和端口。出站适配器实现这些端口。入站适配器只负责输入转换和输出转换。

## 8. 当前文件到目标结构的映射

| 当前文件 | 目标位置 | 迁移后的职责 |
| --- | --- | --- |
| `handler.go` | `adapters/inbound/http` | HTTP 输入输出和 DTO 转换 |
| `service.go` | `application/commands` 或 `application/queries` | 一个或多个具体用例 |
| `sync_service.go` | `application/commands` | 同步用例和业务流程 |
| `model.go` | `domain` 或 `application/dto.go` | 领域模型或用例返回结果 |
| `interfaces.go` | `domain` 或 `application/ports` | 领域端口和应用端口 |
| `errors.go` | `domain/errors.go` 或 `application/errors.go` | 领域错误和用例错误 |
| `repository.go` | `adapters/outbound/postgres` | 数据库适配器 |
| `persistence_model.go` | `adapters/outbound/postgres` | GORM 映射模型 |
| `queries.go` | `adapters/outbound/postgres` | 查询实现 |
| `cache.go` | `adapters/outbound/redis` | 缓存适配器 |
| `client.go` | `adapters/outbound` | 外部系统适配器 |
| `scheduler.go` | `adapters/inbound/jobs` | 定时任务入口和执行时机 |
| `internal/bootstrap/app.go` | `internal/bootstrap` | 依赖装配和进程启动 |
| `internal/adapters/inbound/http/router.go` | `adapters/inbound/http` 或 `bootstrap` | 路由注册和 HTTP 组合 |
| `internal/platform` | `internal/platform` | 连接、锁、日志和通用技术能力 |

这个映射不要求一次完成。当前文件可以先留在原模块中，通过逐步建立目标包迁移。

## 9. 领域模型应该放什么

DDD 重塑的重点是把真正的业务规则放入聚合和值对象，而不是把所有结构体都放进 `domain`。

### Catalog 示例

```go
type Project struct {
    id          ProjectID
    path        RepositoryPath
    description ProjectDescription
    syncState   SyncState
}

func (p Project) CanRefresh(now time.Time) bool {
    return p.syncState.CanRefresh(now)
}

func (p *Project) MarkSyncSucceeded(at time.Time, metadata ProjectMetadata) {
    p.description = metadata.Description
    p.syncState = p.syncState.MarkSucceeded(at)
}
```

字段可以保持私有。外部通过方法读取状态或执行领域行为。数据库映射由 PostgreSQL 适配器完成。

### Value Object 示例

```go
type RepositoryPath string

type ProjectID int64

type UserID string
```

值对象适合承载格式验证、标准化和相等性规则。它们的数量需要由实际规则驱动，避免为每个字段创建没有行为的包装类型。

### Domain Service 示例

当规则同时涉及多个实体，或者不属于某个聚合时，可以使用领域服务。

```go
type RecommendationPolicy struct {
    // 候选筛选、重复排除和冷却规则
}
```

同步流程、数据库事务、HTTP 超时和 Redis 失效仍然属于应用层或适配器的职责。

## 10. 应用层用例的形状

应用层应该暴露少量深接口，让 HTTP、Scheduler 和 CLI 使用同一套用例。

```go
type SynchronizeProject struct {
    catalog ProjectRepository
    source  ProjectSource
    clock   Clock
}

func (uc SynchronizeProject) Execute(ctx context.Context, id ProjectID) (SyncResult, error) {
    // 加载聚合
    // 校验是否到期
    // 从外部来源获取资料
    // 执行聚合行为
    // 保存聚合
    // 返回结果
}
```

调用方不需要知道同步的退避判断、数据转换、事务和缓存失效细节。

```text
HTTP Handler ───────┐
Scheduler ──────────┼──→ SynchronizeProject.Execute
CLI Command ────────┘
```

应用层接口需要表达完整的错误语义、幂等要求、超时约束和状态变化。接口越小，测试和调用方需要理解的内容越少。

## 11. 哪些模块不应该强行做复杂 DDD

Search、Analytics、缓存适配器和部分导入命令可能主要是查询、转换和外部系统编排。它们可以使用整洁架构的依赖方向，而不必人为创建大量聚合和领域服务。

建议采用不同复杂度。

| 模块 | 建议 |
| --- | --- |
| Catalog | 完整领域模型，Project 作为核心聚合 |
| Identity | 用户、会话和 OAuth 连接使用聚合和值对象 |
| Personal Library | 收藏状态和幂等规则进入领域层 |
| Content | 文档版本、渲染状态和同步状态进入领域层 |
| Discovery | 榜单快照和每日发布规则进入领域层 |
| Search | 以应用用例、索引端口和查询模型为主 |
| Analytics | 以应用用例和存储端口为主 |
| Process Orchestration | 以任务租约、重试和流程状态为主 |

统一的目录形式不等于统一的领域复杂度。每个上下文都应该拥有足够深的接口和实现，避免大量只有一层透传的包装。

## 12. 迁移顺序

推荐使用增量迁移，保持 HTTP 路径、响应字段、缓存语义、调度频率和数据库结构不变。

### 第一步，建立上下文地图

先记录以下内容。

- 每个上下文负责的业务语言
- 每个上下文拥有的数据
- 每个上下文对外提供的用例
- 哪些调用是同步查询
- 哪些调用是命令
- 哪些流程通过任务调度触发
- 哪些数据属于上下文内部模型

建议把这张地图补充到 `docs` 中，并维护一份术语表。

### 第二步，先建立应用端口

从当前 `projects`、`readme`、`search` 和 `favorites` 之间的直接类型依赖开始收敛。

例如先定义：

```go
type ProjectCatalog interface {
    FindSummaries(ctx context.Context, ids []ProjectID) ([]ProjectSummary, error)
}
```

然后让 `daily`、`trending`、`top100`、`search` 逐步依赖这个端口。

### 第三步，迁移 Catalog

Catalog 是最多模块依赖的上下文。迁移时建议先保留旧的 `projects` 包作为兼容门面，让其他模块暂时通过门面调用新的 Catalog 应用层。

```text
旧 projects 包
    ↓ 兼容门面
新的 catalog application
    ↓
新的 catalog adapters
```

这样可以减少一次性修改所有调用方的风险。

### 第四步，迁移 Identity 和 Personal Library

先把 Cookie、OAuth、Session 和 GitHub Token 相关逻辑收拢到 Identity。

Favorites 只接收 `UserID`，通过端口读取和修改收藏。Handler 负责把会话转换成 `UserID`。

### 第五步，迁移 Content 和 Discovery

README、简介、Trending、Top100 和每日推荐可以在 Catalog 端口稳定后继续迁移。

Discovery 内部应区分读取用例和发布用例。

```text
读取榜单   → Query Use Case
生成榜单   → Command Use Case
发布快照   → Domain/Application Operation
```

读取接口不应该隐式触发昂贵的外部同步。

### 第六步，迁移 Search 和 Analytics

Search 重点是隔离索引端口和搜索查询模型。Analytics 重点是隔离访问记录、去重和统计存储。

### 第七步，整理 Process Orchestration

最后再整理 `projecttasks`。它需要等各上下文的应用用例稳定后，才能清楚地定义任务调度和流程编排接口。

## 13. 测试结构

目标测试结构应该和依赖方向一致。

```text
contexts/catalog/
├── domain/
│   └── *_test.go
├── application/
│   └── *_test.go
└── adapters/
    ├── inbound/http/*_test.go
    └── outbound/postgres/*_integration_test.go
```

推荐的测试层次如下。

### 领域测试

使用纯内存对象测试不变量、值对象验证、状态转换和领域规则。测试不启动数据库、Redis 或 HTTP 服务。

### 应用层测试

使用内存适配器或测试替身验证用例流程、幂等行为、错误处理和端口调用顺序。

### 适配器测试

使用真实 PostgreSQL、Redis 或外部协议测试适配器的数据转换、事务、锁和缓存语义。

### HTTP 测试

验证请求解析、认证边界、状态码、响应字段和错误映射。HTTP 测试不应该重新验证全部领域规则。

### 架构测试

继续保留当前的架构测试，并增加以下检查。

- Domain 不依赖 Application 和 Adapters
- 上下文不引用其他上下文的持久化类型
- HTTP DTO 不进入 Domain 和 Application
- 外部协议模型不进入 Domain
- Bootstrap 是唯一的跨上下文装配位置
- Context 内部实现不会被其他上下文直接引用

## 14. 推荐保留的现有设计

以下设计已经符合目标方向，可以继续保留。

- `internal/bootstrap` 作为组合根
- `internal/adapters/inbound/http/router.go` 只负责路由和 Handler 注册
- 每个业务模块拥有自己的业务模型和 Repository
- `persistence_model.go` 隔离 GORM 类型
- HTTP DTO 放在 Handler 边界
- Scheduler 调用 Service 或应用用例
- CLI 复用后台业务方法
- `platform` 只维护连接和通用技术基础设施
- 架构约束通过自动化测试维护

重塑重点在于进一步明确上下文和端口。部署方式、数据库、Redis、Next.js 和 Go 的技术选型都可以保持不变。

## 15. 最终判断

重塑后最适合 GitDaily 的目标架构可以概括为：

> 一个按限界上下文组织的 Go 模块化单体。每个上下文内部使用领域层、应用层和适配器层。HTTP、后台任务和 CLI 作为入站适配器，数据库、Redis、GitHub 和模型服务作为出站适配器。所有依赖由 Bootstrap 统一装配。

这个目标架构保留了当前项目已经形成的业务模块化优势，同时进一步解决跨模块共享实体、外部依赖泄漏和用例入口分散的问题。
