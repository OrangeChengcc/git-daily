# 后端阅读入口

GitDaily 后端按 DDD 限界上下文组织，使用整洁架构划分应用用例、领域规则与适配器。Gin、GORM 和外部客户端位于适配器或基础设施包。

| 想了解的内容 | 入口 |
| --- | --- |
| 对外接口 | [OpenAPI](../docs/openapi.yaml) |
| HTTP 路由和超时 | [router.go](internal/adapters/inbound/http/router.go) |
| 连接、服务、Handler 和端口如何组装 | [app.go](internal/bootstrap/app.go) |
| 后台任务、启动顺序和关闭方式 | [jobs.go](internal/bootstrap/jobs.go) |
| API 命令参数、信号与进程生命周期 | [cmd/api](cmd/api)、[server.go](internal/bootstrap/server.go) |
| 架构与依赖检查 | [后端架构](../docs/backend-architecture.md)、[架构测试](internal/architecture/architecture_test.go) |
| 新模块骨架 | [模块模板](templates/module/README.md) |

## 业务入口

| 上下文 | 模块 |
| --- | --- |
| Catalog | [项目资料](internal/contexts/catalog/projects/README.md)、[公开读投影](internal/contexts/catalog/api) |
| Content | [README](internal/contexts/content/readme/README.md)、[中文简介](internal/contexts/content/description/README.md) |
| Discovery | [每日推荐](internal/contexts/discovery/daily/README.md)、[Trending](internal/contexts/discovery/trending/README.md)、[Top100](internal/contexts/discovery/top100/README.md) |
| Identity | [登录](internal/contexts/identity/auth/README.md)、[GitHub Star](internal/contexts/identity/stars/README.md)、[身份契约](internal/contexts/identity/api) |
| Personal Library | [用户收藏](internal/contexts/personal_library/favorites/README.md) |
| Search | [项目搜索](internal/contexts/search/search/README.md) |
| Analytics | [网站统计](internal/contexts/analytics/statistics/README.md) |
| Community | [GitDaily 站点仓库](internal/contexts/community/site/README.md) |
| 项目任务 | [领取、退避和调度](internal/process/projecttasks/README.md)、[CLI 操作](../docs/project-tasks.md) |

追踪请求时从模块的 `adapters/http` 进入 `application`，再看用例调用的端口及其适配器。追踪后台任务时先读 `bootstrap/jobs.go`，再跟随任务入口到单次用例。模块 README 记录具体文件。

## 检查

在 `backend/` 内运行：

```sh
go test ./...
go vet ./...
go test -race ./...
```

`TEST_DATABASE_URL` 和 `TEST_REDIS_ADDR` 启用真实依赖测试，需要时设置 `TEST_REDIS_PASSWORD`。数据库测试创建隔离 schema，Redis 测试使用隔离 Key。README 浏览器测试夹具需通过 `README_E2E_ADDR` 单独启动。
