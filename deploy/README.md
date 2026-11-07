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

完整的生产部署、Caddy HTTPS 和已有数据库迁移步骤见 [Docker 生产部署](./docker-production.md)。`compose.yaml` 仅用于开发依赖；上线使用独立的 `compose.production.yaml`。

backend.Dockerfile 的构建上下文为仓库根目录（包含迁移 SQL），从仓库根目录执行：

```bash
docker build -f deploy/backend.Dockerfile -t gitdaily-api .
```

镜像运行时配置数据库、Redis 和 GitHub 凭据；镜像内 `/app/db` 单独执行迁移，API 不自动执行 schema/seeds。

## 使用 Caddy 上线

仓库提供了 [Caddyfile](./Caddyfile)。推荐的生产拓扑是：Caddy 暴露 80/443，Next.js 监听 `127.0.0.1:8766`，Go API 监听 `127.0.0.1:8080`，PostgreSQL 和 Redis 只监听本机。Caddy 会自动申请和续期 HTTPS 证书。

先准备一个已经解析到服务器的域名，并在云服务器安全组/防火墙放行 TCP 80 和 443。复制配置并替换第一行的域名：

```bash
sudo install -d -m 0755 /etc/caddy
sudo install -m 0644 deploy/Caddyfile /etc/caddy/Caddyfile
sudo editor /etc/caddy/Caddyfile
```

上线前要配置两个服务的生产环境变量。Go 的 `backend/.env` 至少需要把地址改成回环监听，并填写数据库、Redis、GitHub 凭据；启用 GitHub 登录时还要填写 OAuth 配置：

```dotenv
HTTP_ADDR=127.0.0.1:8080
APP_BASE_URL=https://你的域名
GITHUB_OAUTH_CALLBACK_URL=https://你的域名/api/auth/github/callback
# Caddy 与 Go 在同一台机器时，用这两个地址让登录限流按真实客户端 IP 统计。
AUTH_TRUSTED_PROXY_CIDRS=127.0.0.1/32,::1/128
```

`APP_BASE_URL` 必须是不带路径的 HTTPS origin，回调 URL 必须逐字等于它加上 `/api/auth/github/callback`。OAuth App 的 callback URL 也填写这个地址。`GITHUB_TOKEN_ENCRYPTION_KEY` 用 `openssl rand -base64 32` 生成；数据库密码、`GITHUB_OAUTH_CLIENT_SECRET`、GitHub Token、Embedding/Description API Key 只放在服务器的环境文件中，不提交到 Git。

构建前端时让 Next.js 的服务端请求直接访问本机 Go：

```bash
API_BASE_URL=http://127.0.0.1:8080 npm run build
```

然后构建并分别启动 Go 和 Next.js 生产进程（建议交给 systemd、Docker Compose 或其他进程管理器），确认它们只监听回环地址。迁移只执行一次，两个服务在不同终端或由进程管理器启动：

```bash
make db-migrate
make build-backend
cd backend && ./bin/api       # 终端一
# 另开一个终端
npm run start
```

最后检查并加载 Caddy：

```bash
sudo caddy validate --config /etc/caddy/Caddyfile
sudo systemctl reload caddy
curl -fsS https://你的域名/healthz
curl -fsS https://你的域名/readyz
```

`/healthz` 只表示 Go 进程存活，`/readyz` 还会检查 PostgreSQL 和 Redis。Caddy 只代理 `/api/*`、健康检查和页面；数据库、Redis、Go 的 8080 端口以及 Next 的 8766 端口不应对公网开放。修改域名、API_BASE_URL 或 OAuth 地址后需要重新构建前端并重载对应服务。
