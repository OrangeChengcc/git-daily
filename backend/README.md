# 后端

GitDaily 后端按限界上下文组织：HTTP/任务适配器调用 application 用例，PostgreSQL/Redis 实现留在各自适配器中。

## 用途

- 对外接口：`docs/openapi.yaml`
- HTTP 路由：`internal/adapters/inbound/http/router.go`
- 服务装配：`internal/bootstrap/app.go`
- 后台任务装配：`internal/bootstrap/jobs.go`
- 包依赖与模型分层检查：`internal/architecture/architecture_test.go`

## 关键不变量

- 业务按 `internal/contexts/<context>/<module>` 分组；跨上下文通过消费方端口或 `api` 投影交互。
- `application` 不依赖 Gin、GORM、Redis 或 HTTP 结构；协议标签放 HTTP DTO，表标签放私有 persistence model。
- 涉及任务推进和业务发布的写入在 PostgreSQL 同一事务内完成。
- 后台服务通过 `internal/process/projecttasks` 共享任务领取、租约和退避。

## GitHub 与项目资料

- 仓库元数据优先按稳定数字 ID 获取并核对返回 ID；改名或转移后保留应用 ID。按路径获取遇到 301 时，只接受同源、同 API 前缀的 `/repositories/{正整数 ID}`，不向重定向地址转发 Token。
- Trending 网页请求不携带 API Token；标记缺失、重复项目或周期不匹配时拒绝替换已有榜单。
- 资料每天检查一次，成功后 24h 再查；README 七天一次，两套计划独立。连续前两次失败 1h 后重试，第三次起 6h 后重试；404/无权限不自动删除项目。
- 不同数字 ID 的仓库不能覆盖已有项目。超过 1000 项的导入按 Star 区间递归拆分；checkpoint 保存搜索结果、详情和 summary，重跑复用。
- 00031 后简介存 `projects.description`，00033 后无 `project_catalog` 视图；GitHub 原生 Topics 保留。
- 公开读取只返回 `visibility=public`；缓存命中也查当前可见性，数据库故障时不用旧快照冒充公开数据。00041 在项目转非公开时清理 README、简介和搜索衍生内容并撤销任务租约。
- 00032 后 GitHub 暂停只存进程内：资料、README、Trending、Top100 共享一个 `github.Pause`；重启清空，不同进程互不共享。用户 OAuth Star、DeepSeek、Embedding 不接入该暂停。

## README 与搜索

- README 每 7 天检查一次；先取默认分支真实 commit，再取该 commit 的 README，保证相对资源版本固定。只有 commit 成功且 README 返回 404 才判定缺失；网络、权限和限流错误不误判为空。
- 正文 SHA-256、来源 URL、commit/path 和 rendererVersion 全部相同才只更新检查状态。Goldmark GFM 生成 HTML，Bluemonday 清洗；脚本、事件、iframe、内联 SVG、危险 URL 和赞助/头像墙内容会被过滤。
- 修改过滤或渲染规则必须递增 `rendererVersion`；发布 HTML 时锁定并校验当前快照。README 原文完整保存，媒体是 HTTPS 外链，不下载、不代理；00042 已删除媒体外链表。
- 检索文本只使用仓库名、GitHub 原始简介、语言、GitHub Topics 和 README；不读取应用标签或站内中文简介。所有候选与索引源必须是 `visibility=public`。
- 当前流水线是 `qwen3-search-v3`；更换 Embedding 模型或流水线版本必须同步调整局部 HNSW 索引定义。00035 后启动和每 24h 全量核对文本哈希，只有缺失、哈希/模型/流水线版本不一致才入队。
- 模型不可用时保留关键词结果；Redis 查询向量缓存故障不阻止查询。发布索引结果前复查租约令牌和源版本；匿名搜索走公共限流，Embedding 日预算只在查询向量缓存未命中时扣除。

## 认证与任务

- OAuth 固定申请 `public_repo offline_access`；明文 Token 只在后端调用 GitHub 时短暂存在。Access Token 和 Refresh Token 用 AES-GCM 加密保存在 PostgreSQL；不保存邮箱、密码或原始 GitHub 响应。
- Redis 保存一次性 OAuth flow 和会话：flow 10 分钟过期并用 GETDEL 防重放，会话默认 7 天、不自动续期；会话替换用 Lua 先 SET 新会话再 DEL 旧会话。
- Token 刷新通过 singleflight + PostgreSQL 行锁串行化；只有 GitHub 明确 401 才撤销本地 Token。Cookie 为 HttpOnly、SameSite=Lax；生产 HTTPS 自动使用 Secure 和 `__Host-` 前缀。
- 登录与回调按来源和全站分别限流；默认按 TCP 来源，只有配置 `AUTH_TRUSTED_PROXY_CIDRS` 后才解析 XFF。Redis/数据库故障返回 503，不把故障误报为用户退出。
- 项目元数据和内容任务共享 `project_tasks`，负责领取、租约、完成、失败、释放、手动请求和调度。调度状态归该模块，业务输入和结果由 projects、readme、description、search 各自管理。
- River 周期 job 只负责触发执行；批次仍由业务 repository 用 `SKIP LOCKED`、租约和 claim token 领取。数据库触发器在业务事务内请求下游任务，写结果必须用 claim token 校验有效租约。
- 处理中收到的新请求保留到下一批；批次加载失败时释放租约。Description 任务启动时校准一次，此后每 7 天按输入哈希变化重排；`input_hash` 只存当前基线。

## 运维与验证

```sh
make backend-check
make db-migrate
make sync
make index-search
make project-tasks ARGS='-type metadata list'
make project-tasks ARGS='-type readme -project owner/repo request'
make project-tasks ARGS='-type readme run'
cd backend && go run ./cmd/import-projects -limit 3000 -query 'is:public fork:true' \
  -skip-existing -workers 3 -request-interval 300ms \
  -checkpoint .local/import-top3000-20261104
```

`project-tasks run` 只投递 River 批次任务，实际执行由长期运行的 River runtime 负责。真实依赖测试需要 `TEST_DATABASE_URL`、`TEST_REDIS_ADDR`，可选 `TEST_REDIS_PASSWORD`；测试只使用隔离 schema 和 Redis key 前缀。`README_E2E_ADDR` fixture 只在修改渲染/过滤时手动运行。
