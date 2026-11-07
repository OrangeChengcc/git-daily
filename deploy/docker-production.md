# Docker 生产部署与数据迁移

这套配置在同一台服务器运行 Caddy、Next.js、Go API、PostgreSQL 17（带 pgvector）和 Redis 7。只有 Caddy 发布 80/443 端口，容器之间通过 `web`、`api`、`postgres`、`redis` 服务名访问。服务器需要 Docker Engine 和 Compose 插件；按 [Docker 官方说明](https://docs.docker.com/engine/install/) 安装后，先确认 `docker compose version` 可用。

## 1. 准备配置

把仓库放到服务器，并将域名的 A 记录指向服务器公网 IPv4。如果配置了 AAAA，也要确保 IPv6 能访问该服务器。安全组与防火墙放行 TCP 80/443；UDP 443 用于可选的 HTTP/3。以下命令从仓库根目录开始：

```bash
cp deploy/.env.example deploy/.env
chmod 600 deploy/.env
openssl rand -hex 32
```

编辑 `deploy/.env`：

- `DOMAIN`：正式域名，例如 `gitdaily.example.com`，不带协议、端口或路径。
- `POSTGRES_PASSWORD`：填写上一步生成的十六进制密码，避免连接 URL 中特殊字符需要编码。
- `GITHUB_TOKEN`、OAuth Client ID/Secret、Embedding/Description 密钥：从现有 `backend/.env` 复制需要保留的值。未配置 OAuth 时公开页面仍可用；未配置模型密钥时相关任务不可用。
- `GITHUB_TOKEN_ENCRYPTION_KEY`：**恢复已有数据库时必须保留原值**，否则已有用户的 GitHub Token 无法解密。只有全新数据库才用 `openssl rand -base64 32` 生成新密钥。
- 如果现有 `backend/.env` 调整过任务周期等其他配置，也可将这些配置复制进 `deploy/.env`；不要复制指向本机文件或本机代理的路径。容器的 `127.0.0.1` 指向容器自身。

Compose 会统一设置 `DATABASE_URL`、`REDIS_ADDR`、`APP_BASE_URL`、OAuth 回调和监听地址，不需要逐项替换。GitHub OAuth App 的 Homepage URL 填 `https://你的域名`，Authorization callback URL 填 `https://你的域名/api/auth/github/callback`。如果沿用现有 OAuth App，需要更新它的回调配置；如果创建新的 OAuth App，需要使用它的新 Client ID/Secret。

`.env` 不会提交到 Git，也不会进入构建上下文。不要把服务器上的实际密码填入 `.env.example`。

## 2. 构建镜像，启动数据库

后续命令统一在 `deploy` 目录执行；重新打开终端后也先切到该目录：

```bash
cd deploy
docker compose --env-file .env -f compose.production.yaml config --quiet
docker compose --env-file .env -f compose.production.yaml build api web
docker compose --env-file .env -f compose.production.yaml up -d --wait postgres redis
```

生产镜像在服务器上按服务器架构构建，前端以 Next.js standalone 方式运行。构建和运行时的 `API_BASE_URL` 都是 `http://api:8080`。后端镜像包含 API、数据库迁移程序和全部迁移/种子 SQL。生产 Compose 默认使用 `GOPROXY=https://goproxy.cn,direct` 下载 Go 依赖、阿里云 Alpine 镜像源安装运行库，保留默认的校验和及软件包签名验证；可在 `.env` 中覆盖 `GOPROXY` 和 `ALPINE_REPOSITORY`。服务器只有约 2 GB 内存时，建议将 `build api web` 拆成 `build api` 和 `build web` 依次构建，降低内存峰值。

生产 Compose 使用独立项目名 `gitdaily-production`，不会复用本地开发 Compose 的数据卷。新建卷中的数据库是空库，**不会自动带上开发电脑的数据**。

## 3. 选择恢复已有数据，或初始化空库

### 保留现在的项目数据

在开发电脑上停止本项目 Go 后端，避免备份后继续产生新写入；不要停止共享 PostgreSQL/Redis。使用 PostgreSQL 17 或与源数据库兼容的新版 `pg_dump`，只导出 GitDaily 数据库：

```bash
pg_dump -h 127.0.0.1 -p 5432 -U gitdaily -d gitdaily \
  --format=custom --file="$HOME/gitdaily.dump"
scp "$HOME/gitdaily.dump" 用户名@服务器地址:~/gitdaily.dump
```

导出时按提示输入本机数据库密码。不要复制 macOS 的 PostgreSQL 原始数据目录到 Linux。备份包含迁移记录、项目、用户、收藏、README、描述、统计和搜索索引等数据库内容。

回到服务器的 `deploy` 目录。确认这是刚创建的空数据库，且尚未运行初始化或启动 API，再恢复：

```bash
docker compose --env-file .env -f compose.production.yaml exec -T postgres \
  pg_restore --username=gitdaily --dbname=gitdaily \
  --no-owner --no-privileges --single-transaction --exit-on-error \
  < "$HOME/gitdaily.dump"

docker compose --env-file .env -f compose.production.yaml run --rm migrate
```

恢复和迁移任一步失败时先处理错误，再继续启动服务。已有生产库不要直接覆盖，应先另做备份并安排恢复。

### 从空库开始

如果不需要本机已有数据，跳过导出/恢复，在服务器执行：

```bash
docker compose --env-file .env -f compose.production.yaml run --rm migrate \
  -schema /database/schema -seeds /database/seeds init
```

初始化会应用数据库迁移并写入搜索灵感种子，不导入你本机的项目。

### Redis 的处理

这套部署默认从新的 Redis 开始，榜单和缓存由任务重新生成，所有浏览器需要重新登录。原本开发机使用的 Redis 是共享实例，不要把整个 Redis 实例恢复到这个独立容器中。用户、收藏关系和加密的 GitHub Token 存在 PostgreSQL，不会因为没有迁移 Redis 而删除。本机 HTTP Cookie 也不能直接用于新域名的 HTTPS 会话。

## 4. 启动网站并验证

```bash
docker compose --env-file .env -f compose.production.yaml run --rm --no-deps caddy \
  caddy validate --config /etc/caddy/Caddyfile --adapter caddyfile
docker compose --env-file .env -f compose.production.yaml up -d --wait
docker compose --env-file .env -f compose.production.yaml ps
docker compose --env-file .env -f compose.production.yaml logs --tail=100 caddy api web
curl -fsS https://你的域名/healthz
curl -fsS https://你的域名/readyz
```

Caddy 会申请和续期 HTTPS 证书。首次签发需要 DNS 与公网 80/443 已就绪。随后检查页面、项目详情、搜索和 GitHub 登录/退出；数据库恢复后页面应能看到原有项目。

Caddy 在 Docker 网络中有固定地址，Go 只信任这个代理地址。入口覆盖客户端自带的 `X-Forwarded-For`，登录限流可按真实来源计数。默认网段为 `172.30.66.0/24`，动态分配使用 `172.30.66.128/25`，Caddy 固定使用 `172.30.66.2`。若与服务器现有网络冲突，需同时修改 `.env` 中的 `APP_SUBNET`、`APP_IP_RANGE` 和 `CADDY_IPV4`，固定地址必须在子网内、动态范围外。这套配置假设用户直接连接 Caddy；加 CDN/外层负载均衡时需另配可信代理。

## 5. 更新、备份和停止

更新前先保存数据库备份到容器外：

```bash
umask 077
docker compose --env-file .env -f compose.production.yaml exec -T postgres \
  pg_dump --username=gitdaily --dbname=gitdaily --format=custom \
  > "gitdaily-$(date +%Y%m%d-%H%M%S).dump"
```

将备份移到服务器以外保存，同时妥善保存原来的加密密钥。`*.dump` 已被 Git 忽略。

拉取新代码后构建，停止旧 API，应用迁移，再启动新版本；这段时间网站会短暂不可用：

```bash
docker compose --env-file .env -f compose.production.yaml build api web
docker compose --env-file .env -f compose.production.yaml stop caddy web api
docker compose --env-file .env -f compose.production.yaml run --rm migrate
docker compose --env-file .env -f compose.production.yaml up -d --wait
```

迁移失败时先处理，不要继续执行最后一步。更改 `.env` 后用 `up -d` 重建受影响容器；`restart` 不会重新加载 Compose 环境变量。`POSTGRES_PASSWORD` 只在空卷首次初始化时设置数据库密码，已有库改密码需先在数据库中修改，再更新 `.env`。

```bash
# 停止并移除容器，保留数据库、Redis 和证书卷
docker compose --env-file .env -f compose.production.yaml down
```

不要给 `down` 加 `-v`：它会删除生产数据卷。持久卷能跨容器重建保留数据，但服务器损坏后仍需要外部备份。Redis 使用 AOF、每秒落盘；Caddy 的 `/data` 卷保存证书和 ACME 账号。
