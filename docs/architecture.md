# 架构与数据流

## 当前实现

Next.js 在服务端通过 HTTP 调用 Go，Go 提供项目与分类数据。前端只负责渲染、交互、展示配置和本地收藏。

```text
页面请求 → Next.js → Go /api/v1/projects → Redis
                                            └─ 缓存未命中/不可用 → PostgreSQL

Go 启动/每小时 → GitHub API → PostgreSQL 更新元数据 → Redis 缓存失效
Go 导入命令 → GitHub Search 按 Star 发现仓库 → 逐仓库 GET 完整详情 → PostgreSQL 去重入库
```

Go 查询接口不等待 GitHub。前端不再保存精选清单、分类定义或 GitHub 凭据，项目与分类来自数据库；图标和颜色保留在 `frontend/src/features/projects/presentation.ts`。新仓库没有专属展示配置时使用默认样式。

## 持久化

`database/schema/00001_projects.sql` 创建分类和项目表，`00002_selected_github_fields.sql` 调整为已确认的 23 个顶层 GitHub 字段，00003 恢复三个作者与许可证字段。00004 删除 name、fallback_language、position 并整理实际列顺序，当前共 32 列，字段映射见 [数据库字段约定](database-fields.md)。项目表保存中文短介绍、GitHub 元数据、最近成功同步时间、最近尝试时间和同步失败状态。仓库路径作为主键兼容既有本地收藏；GitHub 数字 ID 作为唯一元数据标识。

展示名称使用 github_name，缺失时前端从仓库路径推导。description 预留给 AI 中文短介绍，github_description 保存原始简介，GitHub 同步不会覆盖前者。项目按 Star 数降序排列，空值最后，同分按 id 升序；分类仍按 categories.position 排列。

`database/seeds/00001_categories.sql` 仅初始化四个分类，不再提供项目预置清单。新数据库的项目表为空，重复初始化不会新增项目，也不会删除或覆盖已有项目及同步结果。表结构由 goose 管理，分类数据单独初始化。查询通过 sqlc 生成 Go 代码，不手工修改生成文件。

## 同步与故障行为

- Go 启动时异步同步一次，之后默认每小时执行；`SYNC_INTERVAL` 可配置，手动使用 `make sync`。
- 定时同步仅更新已有仓库；手动 make import-projects 按 Star 发现和导入最多 1000 个仓库。空表时接口返回空项目列表，定时同步不请求 GitHub。
- 单次 GitHub 请求超时 10 秒，同步轮次上限 30 分钟；顺序处理，优先未尝试或最久未尝试的项目。明确限流时停止本轮，不批量标记未处理项目失败。
- 导入需要配置 GitHub Token，搜索公开、非 Fork、至少 10000 Star 的项目，保留已归档仓库。默认两个并发详情请求、全局 300 毫秒请求间隔；失败重试与限流等待由导入命令处理。
- 搜索结果仅用于发现，入库数据来自逐仓库 GET 的完整元数据；按 GitHub ID 去重，原 id、分类与中文简介保留，新项目统一为“未分类”，description 留空。路径复用冲突拒绝覆盖。
- 搜索页、所选详情字段与导入摘要保存在被忽略的 backend/.local/import-high-stars；同目录重跑可续传，重新获取最新数据时使用新 checkpoint 目录。
- 多实例使用 PostgreSQL advisory lock，持有连接直至该轮结束。进程退出后连接释放锁。
- GitHub 失败时只标记同步失败，不清空已有元数据；接口通过 `unavailable` 提示，仍返回历史成功数据。
- 对已录入但尚未同步的项目，返回数据库中的展示文案，stars 为 null、dataAvailable 为 false。
- Redis 查询缓存默认 1 分钟，每条同步结果写入后推进缓存版本。并发旧查询只能回填旧版本 key；Redis 不可用时回退 PostgreSQL。
- Redis 缓存失效失败时旧值至多保留一个 TTL。PostgreSQL 故障且无缓存命中时返回安全的 503 JSON。
- Next.js 连接 Go 失败时展示服务不可用提示，不再直接访问 GitHub 或伪造项目数据。

## 配置与凭据

Go 加载工作目录的 `.env`，已有进程环境变量优先。GitHub Token 仅来自 `GITHUB_TOKEN` 或显式 `GITHUB_TOKEN_FILE`；已移除个人电脑默认 Token 文件路径。HTTP 请求不跟随上游重定向，避免凭据转发。

本机开发复用原 PostgreSQL 5432 和 Redis 6379。项目数据位于独立 gitdaily 数据库，Redis 使用 DB 0 和项目键前缀。make deps-up/status 仅检查共享服务，deps-down 不停止共享服务。旧项目实例 15432/16379 已停止，旧数据与 dump 保留在 backend/.local 供回退。Go 监听 8080，前端监听 8766。Next.js 使用服务端变量 `API_BASE_URL`，不需要浏览器跨域请求。`/healthz` 检查进程；`/readyz` 检查 PostgreSQL 和 Redis，Redis 故障时 readiness 返回 503，但项目查询仍可从数据库读取。

## 尚未加入

用户登录、跨设备收藏、项目管理后台、AI 中文总结和更大规模的任务队列尚未实现。本地收藏与主题沿用原有 localStorage 行为。项目发现与导入通过手动 Go 命令提供，定时任务仅负责刷新已入库项目。

## 字段范围变更

不保存完整 GitHub 嵌套对象或原始响应。00002 曾删除 owner_login、owner_avatar_url、license 列，新增仓库名称、完整路径、网页地址、订阅人数、状态、HTTPS/SSH 克隆地址。精选名称和中文介绍与 GitHub 原始值分开保存。以上为 00002 的历史范围；00003 已按后续要求恢复 owner_login、owner_avatar_url、license 三列，接口重新提供 owner 和 license，缓存版本为 v3。

00003 从 GitHub owner 对象提取用户名和头像地址，从 license 对象提取 SPDX 标识（无法识别时回退名称），单独存列，不保留其他嵌套属性。成功请求中的 null 会清除旧值，请求失败继续保留历史数据。

00004 合并项目名称、删除项目预置语言和人工排序，并在事务中复制、替换项目表以调整实际列顺序。保留字段逐项复制并恢复约束、索引；已有 github_name 优先，缺失时承接旧 name。当前 API 仅提供 githubName，Redis 缓存版本升级为 v4。AI 中文总结尚未实现。
