# 上线前安全审查与修复（2026-11-08）

本次发现的问题已在代码和生产配置中修复，官方 npm audit 与 Go govulncheck 均无已知漏洞。实际服务器尚未部署；上线前需按 [生产部署文档](../deploy/docker-production.md) 配置新密钥、备份、运行权限脚本与迁移 00041，再重建启动服务。

审查覆盖 Next.js、Go API、OAuth/会话、收藏权限、README、搜索、统计、数据库迁移、Docker/Caddy。P1/P2 是修复优先级，并非 CVSS。此前的复现均在隔离环境或模拟存储/模型上执行，没有发送私有内容到外部模型。

## 修复结果

| 问题 | 修复前证据 | 当前处理 |
| --- | --- | --- |
| P1 非公开项目泄露 | 将 public 项目改为 private，匿名列表/详情仍返回元数据与 README，关键词和索引源仍命中 | 列表、详情、批量目录、搜索候选及模型源严格要求 public；媒体直接请求也校验。缓存命中重新查询可见性，数据库故障不返回旧快照。Trending/Top100 隐藏当前缺失/非公开条目，保留剩余顺序与排名。 |
| P1 匿名搜索消耗模型及数据库资源 | 同一模拟 IP 的 25 个不同查询触发 25 次模型调用 | 可信代理链解析复用登录规则，Redis 原子共享 IP/全局配额；模型缓存未命中另扣 UTC 日预算，最多 1000 次/日。额度不足或预算故障降级关键词，HTTP 限流故障返回 503；超限 429 + Retry-After。数据库检索并发 16，模型并发 4，向量缓存 5000 条、24 小时。 |
| P2 访问统计刷量/无限去重键 | 伪造 Origin 并轮换 UUID，25 次请求均写入模拟统计存储 | GET visit-token 为 UUID 签发 15 分钟凭证，绑定服务端 HttpOnly Cookie；POST 验证签名、Cookie、Origin。签发和上报共享配额，去重最多 50000 条。重试保留 UUID；凭证过期/其他标签初始化 Cookie 时重新签发。 |
| 严重/高危前端依赖告警 | Next.js 16.2.4 及关联依赖 | Next.js 16.4.5，PostCSS 8.5.23、Sharp 0.35.5；锁文件同步。 |
| 后端依赖/工具链告警 | goldmark 1.7.16、x/net 0.61.0、quic-go 0.54.0、本机 Go 1.27.1 等 | Go 1.27.3、Gin 1.12.0、goldmark 1.7.17、x/net 0.62.0、quic-go 0.59.1、修复版 x/crypto；README rendererVersion 升级，旧 HTML 重新渲染。 |
| API 使用数据库超级用户 | API 与初始化管理员共用 gitdaily 账号 | gitdaily_owner 负责迁移，gitdaily_api 仅业务表 DML/序列使用/schema USAGE，API 容器不接收管理员或迁移密码。权限脚本支持恢复旧库与重新授权。 |
| Redis/容器防护不足 | Redis 无密码、服务共用网络、无资源边界 | Redis 密码 + gitdaily:* ACL，拒绝管理/危险命令；internal data 网络仅 API/数据库/Redis/迁移工具接入。Redis 192 MB noeviction，容器有内存、CPU、进程上限。 |
| 浏览器纵深防护不足 | 缺少统一 CSP/frame-ancestors | Next.js 请求 nonce，生产脚本 CSP 无 unsafe-inline/unsafe-eval；限制对象、基址、表单和嵌入，Caddy 添加 HSTS、nosniff、DENY、Referrer/Permissions Policy。 |

README 依赖公告：[GO-2026-5320](https://pkg.go.dev/vuln/GO-2026-5320)、[GO-2026-6860](https://pkg.go.dev/vuln/GO-2026-6860)、[GO-2026-6866](https://pkg.go.dev/vuln/GO-2026-6866)。现有 bluemonday 清洗降低了 XSS 风险；此次未证明完整清洗链可被绕过。API 没有启用 HTTP/3，quic-go 告警不等于已证明公网可利用；依赖仍已升级。

## 数据撤回与迁移

00041 在仓库失去公开状态时删除其 README、媒体、渲染、搜索索引和收藏，撤销非元数据任务租约；从非公开恢复 public 后请求新内容任务。写入触发器与发布事务锁防止旧工作进程把私有内容重新写回。API 启动会确认这些触发器存在。

首次迁移同样清理 private/internal/NULL 可见性的旧资料。这是有意的数据清理，Down 不会恢复被撤回内容，必须先备份。未知仓库在元数据确认 public 后才展示。Star 同步不导入非公开仓库；若 Star 列表明确报告已有仓库 private/internal，会立即撤回公开资格。公开接口不再依赖旧缓存中的可见性。

检测远端可见性变化仍依赖 GitHub 同步，无法在 GitHub 改权限的同一瞬间获知变化；数据库确认变更后撤回生效。历史上已发送给第三方的内容无法用数据库迁移撤销，若曾导入私有资料，应按模型供应商的数据政策处理。

## 已完成验证

- 官方源 `npm audit --registry=https://registry.npmjs.org`：所有级别 0 告警。机器默认 npm 镜像不支持 audit，不使用它的错误响应作为审计结论。
- 前端：66 项测试、`next typegen`、TypeScript、Next.js 16.4.5 生产构建通过。
- 后端：`go test ./... -count=1`、`go vet ./...`、`go test -race ./... -count=1`。全量运行设置了 TEST_DATABASE_URL / TEST_REDIS_ADDR，集成测试使用独立 schema 和 Redis 前缀；包含迁移往返、内容发布、OAuth、收藏和缓存测试。
- 新增回归：private/internal/未知项目列表、详情、媒体、关键词/索引源隔离；public→private 的内容删除和租约撤回、旧任务发布拒绝、恢复 public 后重新调度；目录/每日缓存撤回和数据库故障关闭；付费预算拒绝、检索并发、原子配额共享/容量；向量缓存淘汰、访问去重容量/释放；签名篡改、Cookie 缺失、UUID 轮换、过期和未来凭证。
- Go 源码与本地构建产物扫描无已知漏洞；构建信息确认实际使用 go1.27.3。
- 额外创建了临时 PostgreSQL 17.9 实例执行真实生产权限脚本，迁移账号完成全部迁移及种子；API 角色无超级用户/建库/建角色权限、不能建表、不能读取迁移版本表。实例已停止并清理。
- 额外 Redis 8.6.2 实例使用生产 ACL 配置：正常 PING、拒绝其他命名空间与 CONFIG 管理命令。真实 API 在受限数据库账号 + Redis ACL 下通过 readiness、签名访问与重复去重；20 个搜索请求成功，随后 2 个请求返回 429/Retry-After。该测试未调用付费模型。生产 Compose 使用 Redis 7，完整容器组合仍需重建核验。
- 使用 ego-browser 检查生产页面：Next.js 和主题脚本带 nonce，主题切换及站内导航正常，内联事件处理器被 CSP 拦截。API 未连接浏览器测试所用前端端口，因此该次浏览器验证不覆盖正式登录/外部模型服务。
- Compose 配置、Shell 语法、Git diff 空白检查通过。Docker API 镜像构建已尝试，Docker Hub 连接超时；未生成可验证的生产容器镜像，不能宣称容器扫描或正式站点验证已完成。

## 上线所需操作与剩余边界

新增必填配置：PG_OWNER_PASSWORD、PG_API_PASSWORD、REDIS_PASSWORD（各生成不同的 32 字节十六进制密码）、VISIT_SIGNING_KEY（base64 32 字节）。保留现有数据库密码及 GitHub Token 加密密钥。按照生产部署文档，停止旧 API、备份、重建数据库/Redis 配置、运行权限脚本和迁移、再次授权，再启动网站。

限流采用固定窗口，边界可能有两倍突发；IPv6 按 /64 分组，共享出口用户会共享配额。签名凭证和限流控制统计写入成本，不能证明访问来自真实人类。Redis 应保持持久化；若运营者清空或丢失配额数据，限额会从新状态计数。noeviction 避免逐出会话，但内存耗尽会拒绝新写入，应观察内存与 503 错误。

nonce 使 HTML 动态渲染。公开缓存读取增加一次当前可见性查询，数据库故障时返回不可用，优先保证撤回有效。未连接正式服务器，未验证其 DNS、防火墙、CDN、证书、历史数据、实际镜像或第三方账户设置；这些按部署文档在上线环境核验。

还检查了参数化 SQL、收藏按会话用户取数、OAuth state/PKCE/一次性流程、会话哈希与 TTL、Secure/HttpOnly/SameSite Cookie、GitHub Token AES-GCM、写操作 Origin、重定向限制和错误脱敏；此次未确认 SQL 注入、跨用户收藏修改、Token 明文返回或开放重定向。以上是本次范围内的审查结果，不是对所有未知漏洞的保证。
