# 开发服务与部署配置

## 本机共享实例

项目默认复用原有 PostgreSQL 5432 与 Redis 6379。Go 连接 PostgreSQL 内独立的 gitdaily 数据库，Redis 使用 DB 0 和 gitdaily:projects:v4: 键前缀。

```bash
make deps-status
make dev-backend
```

前端另开终端运行 `npm run dev`。当前机器已完成数据库和迁移记录复制，正常开发无需再次初始化。

`local-services.sh` 仅检查共享服务的可达性，`make deps-up` 与 `make deps-status` 都执行检查，不创建实例；`make deps-down` 保持共享实例运行。服务由 Homebrew 或你原有的方式管理。

如服务未启动，可运行 `brew services start postgresql@17` 与 `brew services start redis`。新机器由管理员先创建 gitdaily 数据库与账号，再按 backend/.env.example 配置并执行 make db-init。

`make db-init` 创建表并初始化四个分类，不再插入预置项目；`make db-seed` 也仅初始化分类。已有项目保持不变。新库项目为空，定时同步仅更新已有仓库；配置 GitHub Token 后可手动 make import-projects 从 GitHub 获取高 Star 项目。

00004 会删除项目的 name、fallback_language、position 并重建表以整理实际列顺序。升级时先备份并停止旧后端，运行 make db-migrate，再启动新 Go 与前端版本；API 名称字段改为 githubName。分类表的 position 保留。

旧项目实例 15432/16379 已停止。旧 PostgreSQL 数据和迁移备份保留在 backend/.local，不再用于运行中的后端。

## 可选 Docker

compose.yaml 提供 PostgreSQL 17、Redis 7，通过 make docker-deps-up/down 管理。其默认端口同样为 5432/6379，使用前处理现有服务占用。

backend.Dockerfile 的构建上下文为 backend：

```bash
docker build -f deploy/backend.Dockerfile -t gitdaily-api backend
```

镜像运行时配置数据库、Redis 和 GitHub 凭据；数据库迁移使用 Go cmd/db 单独执行。Compose 不自动执行 schema/seeds。
