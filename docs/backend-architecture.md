# 后端架构与模块边界

GitDaily 后端是采用 DDD 限界上下文和整洁架构的 Go 模块化单体。目录先按业务划分，每个业务模块再按用例、领域规则和适配器划分。`bootstrap` 负责把模块装配为一个 API 进程和一组后台任务。

## 代码目录

```text
backend/
├── cmd/                              # API、数据库和运维命令
├── internal/
│   ├── bootstrap/                    # 连接、依赖装配、后台任务与进程生命周期
│   ├── adapters/
│   │   ├── inbound/http/              # Gin 路由和共享 HTTP 展示模型
│   │   └── outbound/github/          # GitHub HTTP 客户端、协议结构和转换
│   ├── contexts/
│   │   ├── catalog/                  # api、projects
│   │   ├── content/                  # readme、description
│   │   ├── discovery/                # daily、trending、top100
│   │   ├── identity/                 # api、auth、stars
│   │   ├── personal_library/         # favorites
│   │   ├── search/                   # search
│   │   ├── analytics/                # statistics
│   │   └── community/                # site
│   ├── process/projecttasks/        # 任务租约、退避、领取与定时入口
│   ├── contracts/github/             # 上游能力使用的 Go 数据和错误
│   ├── config/                       # 配置加载与校验
│   ├── platform/                     # PostgreSQL、Redis、HTTP、限流基础设施
│   └── architecture/                 # Go 包依赖和模型边界检查
└── templates/module/                 # 新模块骨架
```

业务模块按需要创建这些包：

| 位置 | 职责 |
| --- | --- |
| `domain/` | 业务规则和值。Catalog 维护导入身份规则，Daily 维护推荐配额和选取策略。 |
| `application/` | 单次用例、用例输入输出、错误和消费方端口。批处理编排也在这里。 |
| `adapters/http/` | 处理 HTTP 参数、会话、状态码与序列化。调用本模块应用服务。 |
| `adapters/jobs/` | 定时、退避等待、取消与启动顺序。通过函数或端口触发单次用例。 |
| `adapters/postgres/` | SQL、私有 GORM 投影、事务、锁和持久化转换。 |
| `adapters/redis/` | 键、TTL、私有缓存格式和原子操作。 |
| `adapters/upstream/`、`adapters/renderer/` | 外部服务协议或 Markdown/HTML 处理。 |
| 上下文的 `api/` | 面向其他上下文发布的投影和错误。Catalog 与 Identity 已有明确的消费方。 |

例如每日推荐同时有 `domain`、`application`、HTTP、Jobs、PostgreSQL 和 Redis。`stars` 只提供应用服务，`description` 由后台任务调用，统计业务使用应用层组织查询和写入。

## 依赖规则

```mermaid
flowchart LR
    Bootstrap --> Router
    Bootstrap --> Adapter[出站适配器]
    Bootstrap --> Job[任务入口]
    Router --> HTTP[HTTP Handler]
    HTTP --> Application[应用用例与端口]
    Job --> Application
    Adapter --> Application
    Application --> Domain[领域规则]
    Application --> API[公开投影与契约]
    Adapter --> Platform[基础设施]
```

- `domain` 只依赖本模块的领域代码和标准库。`application` 定义端口，由 `bootstrap` 注入适配器。业务数据使用独立 Go 类型，协议标签和表映射放在适配器。
- 模块通过消费方持有的端口协作。Catalog `api` 暴露公开项目投影，Discovery 适配器分别声明所需的 Catalog 操作，由组合根提供实现。Identity `api` 提供当前用户与账号连接错误。Auth 和 Stars 在 Identity 内共享令牌更新契约。
- 多个端点使用相同的 OpenAPI 项目结构，统一由 `adapters/inbound/http/projectview` 转换。Redis 快照和 GitHub JSON 由各自协议的私有类型处理。
- 项目元数据、README、简介、搜索任务通过 `process/projecttasks` 协作。涉及任务推进与业务发布的写入使用同一 PostgreSQL 事务，由业务存储适配器在事务内调用任务存储适配器。暂时保留现有 SQL 的跨表读取和事务触发器，查询规则留在对应业务的 PostgreSQL 适配器。
- README 的渲染、清洗与媒体提取共用同一渲染适配器。应用层通过函数调用渲染，PostgreSQL 适配器使用相同的渲染器版本和 HTML 媒体提取逻辑持久化快照。

## 阅读路径

| 场景 | 路径 |
| --- | --- |
| HTTP 路由 | [router.go](../backend/internal/adapters/inbound/http/router.go) → 各业务 `adapters/http` → `application` |
| 每日推荐 | [Daily](../backend/internal/contexts/discovery/daily/README.md) 的 `adapters/jobs` → `application` → `domain` → `adapters/postgres` |
| GitHub OAuth 与收藏 | [Auth](../backend/internal/contexts/identity/auth/README.md)、[Stars](../backend/internal/contexts/identity/stars/README.md) 和 [Favorites](../backend/internal/contexts/personal_library/favorites/README.md) |
| 元数据、README、简介和搜索后台任务 | [任务装配](../backend/internal/bootstrap/jobs.go) → [任务调度与租约](../backend/internal/process/projecttasks/README.md) → 各模块单次用例 |
| 导入命令及检查点 | [命令实现](../backend/cmd/import-projects) → Catalog PostgreSQL 适配器，GitHub 适配器负责历史检查点格式 |

## 新增用例与验证

在拥有该业务规则的上下文中添加用例，再定义用例需要的输入输出和最小依赖接口。涉及新增 HTTP 契约时同步修改 OpenAPI。复杂 SQL 与存储模型保留在业务适配器中。新增端口的实现与运行配置由 `bootstrap` 组装，可参考[模块骨架](../backend/templates/module/README.md)。

在 `backend/` 中运行：

```sh
go test ./...
go vet ./...
go test -race ./...
```

设置 `TEST_DATABASE_URL` 和 `TEST_REDIS_ADDR` 可启用真实依赖的集成覆盖。测试使用每例独立 PostgreSQL schema 和 Redis Key。架构约束由 [architecture_test.go](../backend/internal/architecture/architecture_test.go) 执行。此轮迁移沿用现有 [OpenAPI](openapi.yaml)、SQL 迁移、Redis 键与载荷、CLI 和调度配置。
