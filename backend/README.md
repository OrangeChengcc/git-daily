# 后端阅读入口

后端使用 Gin + GORM，按业务模块组织，每个模块使用相同的职责划分：

```text
HTTP 请求 → Router → Handler → Service → Repository / Store / Cache / Client
后台任务 → Scheduler ──────────→ Service
单次命令 ──────────────────────→ Service
```

## 先从哪里看

| 想了解的内容 | 入口 |
| --- | --- |
| 对外接口约定 | `../docs/openapi.yaml` |
| HTTP 路由及超时 | `internal/server/router.go` |
| 配置、连接、服务和 Handler 如何组装 | `internal/app/app.go` |
| 哪些后台任务会启动、启动顺序和关闭方式 | `internal/app/jobs.go` |
| HTTP Server 生命周期 | `internal/app/server.go` |
| 命令参数和信号 | `cmd/api/main.go` |
| 分层职责、新增模块步骤、测试规则 | `../docs/backend-architecture.md` |
| 可复制的模块骨架 | `templates/module/README.md` |

存储模型在各模块的 `persistence_model.go`，查询在 `queries.go` / `*_queries.go`；`platform` 只负责连接与基础设施。数据库结构继续由 Goose 管理。

## 业务模块

| 模块 | HTTP 入口 | 业务入口 | 存储 / 外部依赖 | 调度入口 |
| --- | --- | --- | --- | --- |
| 用户认证 `auth` | `handler.go` | `service.go` | `repository.go`、`store.go`、`token_repository.go`、`github.go` | 无 |
| 项目资料 `projects` | `handler.go` | `service.go` | `repository.go`、`sync_repository.go`、`cache.go` | `scheduler.go` |
| 官网 Trending `projects` | `trending_handler.go` | `trending_service.go` | `trending_repository.go`、`trending_cache.go`、GitHub 客户端 | `trending_scheduler.go` |
| Top100 `projects` | `top100_handler.go` | `top100_service.go` | `top100_repository.go`、GitHub 客户端 | `top100_scheduler.go` |
| Star 历史 `projects` | 无 | `star_history_service.go`、`star_history_sync_service.go` | `trending_repository.go`、GitHub 客户端 | 由单次命令触发 |
| 用户收藏 `favorites` | `handler.go` | `service.go`、`sync_service.go` | `repository.go`、项目写入接口、Star 服务 | `scheduler.go` |
| 项目详情 / README `readme` | `handler.go` | `service.go`、`sync_service.go` | `repository.go`、项目读取接口、GitHub 客户端 | `scheduler.go` |
| 搜索 `search` | `handler.go` | `service.go`、`index_service.go` | `repository.go`、`cache.go`、`embedding.go` | `scheduler.go` |
| 站点仓库 `site` | `handler.go`、`star_handler.go` | `service.go`、`star_service.go` | `cache.go`、GitHub 仓库接口、Star 服务 | 公开总数按请求检查新鲜度 |
| 用户 GitHub Star `stars` | 无 | `service.go` | 认证 Token 接口、GitHub Star 客户端 | 由调用方触发 |
| 网站统计 `statistics` | `handler.go` | `service.go` | `repository.go` | 无 |

项目模块有多个业务用例，因此采用 `top100_service.go` 这样的前缀命名；它们仍然遵守相同的分层规则。存储与外部客户端不必同时存在，纯内部业务也不需要 HTTP Handler。

## 检查

在 `backend` 目录运行：

```sh
go test ./...
go vet ./...
go test -race ./...
```

设置 `TEST_DATABASE_URL`、`TEST_REDIS_ADDR`（以及需要时的 `TEST_REDIS_PASSWORD`）可启用现有隔离集成测试。它们创建独立 schema 和带唯一前缀的 Redis Key；不迁移业务库、不清空 Redis。浏览器 README 测试夹具需额外显式启用，不属于默认测试运行。
