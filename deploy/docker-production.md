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
- `POSTGRES_PASSWORD`：数据库引导管理员密码，只供 PostgreSQL 容器使用。
- `PG_OWNER_PASSWORD`、`PG_API_PASSWORD`、`REDIS_PASSWORD`：分别执行 `openssl rand -hex 32` 生成不同的密码。API 只接收受限账号密码，不接收管理员或迁移账号密码。
- `VISIT_SIGNING_KEY`：用 `openssl rand -base64 32` 生成，所有 API 实例保持一致；用于签发访问统计凭证。
- `GITHUB_TOKEN`、OAuth Client ID/Secret、Embedding/Description 密钥：从现有 `backend/.env` 复制需要保留的值。未配置 OAuth 时公开页面仍可用；未配置模型密钥时相关任务不可用。
- `GITHUB_TOKEN_ENCRYPTION_KEY`：**恢复已有数据库时必须保留原值**，否则已有用户的 GitHub Token 无法解密。只有全新数据库才用 `openssl rand -base64 32` 生成新密钥。
- 如果现有 `backend/.env` 调整过任务周期等其他配置，也可将这些配置复制进 `deploy/.env`；不要复制指向本机文件或本机代理的路径。容器的 `127.0.0.1` 指向容器自身。

Compose 会统一设置 `DATABASE_URL`、`REDIS_ADDR`、`APP_BASE_URL`、OAuth 回调和监听地址，不需要逐项替换。生产环境通过 Compose 的 `environment` 白名单传入配置，新增环境选项时也需要加入该白名单。GitHub OAuth App 的 Homepage URL 填 `https://你的域名`，Authorization callback URL 填 `https://你的域名/api/auth/github/callback`。如果沿用现有 OAuth App，需要更新它的回调配置；如果创建新的 OAuth App，需要使用它的新 Client ID/Secret。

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

# 恢复的表可能属于旧管理员：先移交给迁移账号并应用权限。
docker compose --env-file .env -f compose.production.yaml exec -T postgres \
  sh /scripts/provision-database.sh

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

迁移完成后重新应用现有对象授权，收回 API 对迁移版本表的权限（空库初始化、恢复和升级均执行）：

```bash
docker compose --env-file .env -f compose.production.yaml exec -T postgres \
  sh /scripts/provision-database.sh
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

本次升级新增必填的三个服务密码和访问签名密钥。保留原有 `POSTGRES_PASSWORD` 和 GitHub 加密密钥，补齐新配置。旧数据库容器必须重建以加载权限脚本和新环境变量；它的数据卷保持原样。Redis 重建会启用新密码，API 必须一起更新。

拉取新代码后构建，停止旧 API，配置受限账号并应用迁移，再启动新版本；这段时间网站会短暂不可用：

```bash
docker compose --env-file .env -f compose.production.yaml build api web
docker compose --env-file .env -f compose.production.yaml stop caddy web api
docker compose --env-file .env -f compose.production.yaml up -d --wait postgres redis
docker compose --env-file .env -f compose.production.yaml exec -T postgres \
  sh /scripts/provision-database.sh
docker compose --env-file .env -f compose.production.yaml run --rm migrate
# 旧库或首次迁移后确认现有对象权限，并收回迁移版本表的 API 权限。
docker compose --env-file .env -f compose.production.yaml exec -T postgres \
  sh /scripts/provision-database.sh
docker compose --env-file .env -f compose.production.yaml up -d --wait
```

迁移失败时先处理，不要继续执行最后一步。更改 `.env` 后用 `up -d` 重建受影响容器；`restart` 不会重新加载 Compose 环境变量。`POSTGRES_PASSWORD` 只在空卷首次初始化时设置数据库密码，已有库改密码需先在数据库中修改，再更新 `.env`。

```bash
# 停止并移除容器，保留数据库、Redis 和证书卷
docker compose --env-file .env -f compose.production.yaml down
```

不要给 `down` 加 `-v`：它会删除生产数据卷。持久卷能跨容器重建保留数据，但服务器损坏后仍需要外部备份。Redis 使用 AOF、每秒落盘；Caddy 的 `/data` 卷保存证书和 ACME 账号。


## 安全边界与上线验证

- `gitdaily_owner` 拥有业务对象并运行迁移；`gitdaily_api` 只有表 DML、序列使用和 schema USAGE，没有超级用户、建库、建角色或 schema CREATE 权限。引导管理员仅用于扩展安装、账号配置和备份恢复。`provision-database.sh` 只能在本套独立 PostgreSQL 容器运行，不能对共享数据库服务执行，它会为固定的应用账号设置密码，并转移 public schema 中的业务表、序列、视图和函数。
- Caddy、Web 在 edge 网络，PostgreSQL、Redis 在 internal data 网络；只有 API 跨两个网络。数据服务不发布宿主机端口。Redis ACL 限于 `gitdaily:*`，拒绝管理员和危险命令，使用 192 MB `noeviction` 上限，避免缓存逐出登录会话；内存满时相关写操作会失败关闭，需要关注错误率和容量。
- 匿名 API 配额由 Redis 在实例间共享：普通 API 每 IP 120 次/分钟、全局 3000；搜索 20/120；访问凭证签发和上报共享 20/600（一次文档访问通常消耗两次）；收藏写入 10/120。IPv6 按 /64 合并，只信任配置中的 Caddy 地址。超限 429 携带 `Retry-After`，Redis 故障 503；健康探针不受限。固定窗口切换附近可能出现两倍瞬时突发。
- 匿名搜索未命中向量缓存时每天 UTC 最多调用模型 1000 次，达到预算或预算服务不可用时降级关键词检索；这是调用次数上限，实际金额仍由模型供应商计价。数据库检索最多并发 16，模型最多并发 4；后台索引由受信任任务调度，不计入匿名查询预算。查询向量最多 5000 条、24 小时过期，访问去重最多 50000 条、24 小时过期。
- 迁移 00041 会清除非公开/未知可见性的 README、媒体、渲染、搜索索引和收藏关系，并撤销内容任务租约。该清理无法用 Down 恢复，升级前必须备份。未知仓库会隐藏，等待元数据同步确认 public 后才展示。已发送到第三方模型的历史内容无法通过代码撤回；若以前导入过私有仓库，应按供应商策略处理历史数据。
- Next.js 为 HTML 每次请求生成 CSP nonce，因此页面使用动态渲染；Caddy 添加 HSTS 等响应头。上线后检查主题、站内导航、详情、搜索、访问统计、GitHub 登录/退出，并检查浏览器 CSP 报错。

```bash
# 不输出真实密码的配置校验
docker compose --env-file .env -f compose.production.yaml config --quiet
# API 应是 f|f|f（没有超管/建库/建角色权限）
docker compose --env-file .env -f compose.production.yaml exec -T postgres \
  psql -U gitdaily -d gitdaily -Atc "SELECT rolsuper,rolcreatedb,rolcreaterole FROM pg_roles WHERE rolname='gitdaily_api'"
# 应为 f：API 不可在 public schema 创建对象
docker compose --env-file .env -f compose.production.yaml exec -T postgres \
  psql -U gitdaily -d gitdaily -Atc "SELECT has_schema_privilege('gitdaily_api','public','CREATE')"
curl -I https://你的域名/login
```
