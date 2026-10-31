# 未发布

## 当前版本概览（2026-10-31）

- Next.js、React、TypeScript 前端与 Go API 分离；PostgreSQL 持久化项目，Redis 缓存列表，支持分别启动开发。
- projects 保留 32 列，以 github_name 展示名称，中文短介绍与 GitHub 原始简介分开保存；删除项目预置语言、人工排序和初始化清单，仅保留分类初始化。
- Go 提供查询、定时同步及高 Star 仓库发现与批量导入，支持完整元数据、去重、断点续传和限流处理。本机已获取 1000 个项目，运行数据与备份不纳入 Git。
- 前端支持搜索、分类、主题、本地收藏和详情展开，移除默认分支展示、简化更新时间文案，修复相对时间跨分钟引起的 hydration 报错。
- 保留四个版本化迁移、OpenAPI 契约及生成类型，补充数据持久化、缓存、导入与同步测试，并验证前端构建和浏览器交互。

## 工程结构

- 前端统一放在 `frontend`，Go 后端统一放在 `backend`。
- 表结构及版本化变更 SQL 统一放在 `database/schema`，初始化数据放在 `database/seeds`。
- 接口契约放在 `docs/openapi.yaml`，后端镜像定义放在 `deploy/backend.Dockerfile`。
- 更新 npm workspace、Next.js 构建根路径和 Makefile；原有前端命令及端口保持可用。
- 将 GitHub 数据请求、元数据同步与缓存迁至 Go，前端通过 Go API 查询。

## 数据与接口

- 增加 PostgreSQL 分类、项目和同步状态表，使用 goose 迁移及可重复执行的七个精选项目初始化数据。
- 增加 pgx/sqlc 查询、Redis 版本化缓存、启动和每小时同步；失败时保留上次成功元数据。
- 增加 `/api/v1/projects`、`/readyz` 以及 Go 单次同步和数据库初始化命令。
- 精选项目和分类来自数据库，前端仅保留展示配置、本地筛选、主题和收藏；移除前端 GitHub 凭据及个人电脑默认文件路径。
- 根据 OpenAPI 生成 TypeScript 类型，补充上游异常、数据保留、缓存回退及互斥的测试。

## 本机开发

- 默认使用本机 PostgreSQL、Redis，通过 deploy/local-services.sh 管理项目独立实例，无需 Docker。
- 项目 PostgreSQL/Redis 使用 15432/16379 端口，数据保存在被忽略的 backend/.local。
- 前后端分别启动；Compose 命令保留为 docker-deps-up/down 可选入口。

## 共享实例迁移

- 将 15432 实例中的完整 gitdaily 数据库复制到原 PostgreSQL 5432，创建独立 gitdaily 账号，校验全部项目、分类与迁移记录一致。
- 后端改为连接原 Redis 6379，按项目键前缀重建缓存。
- 停止 15432/16379 旧实例，保留原数据目录与迁移 dump。
- 本机依赖脚本改为检查共享实例，项目命令不再启停共享服务。

## GitHub 字段范围调整（2026-10-31）

- 新增 goose 迁移 00002，按确认范围保存 21 个核心顶层字段及 clone_url、ssh_url，共 23 个字段，不保存原始 JSON。
- 新增 github_name、github_full_name、html_url、subscribers_count、disabled、visibility、is_fork、is_template、clone_url、ssh_url 共 10 列。
- 删除 license、owner_login、owner_avatar_url，不再解析或保存 GitHub 嵌套对象。
- 精选展示名称、中文简介、分类、排序、收藏标识与同步状态保持独立，原数据保留。
- 更新 Go 客户端、sqlc 查询及生成代码、项目 DTO、OpenAPI 和前端类型；移除头像和许可证展示，增加订阅人数展示。
- Redis 项目缓存升级至 v2，防止旧响应字段继续返回。
- 增加旧表升级、完整字段往返、零值/空值、排除字段及历史数据保留验证。
- 完整字段映射与回退说明见 docs/database-fields.md。
- 本机 gitdaily 数据库已应用 00002，7 个项目全部完成新字段同步，4 个分类保留；迁移前 dump 已保存，接口与前端验证通过。

## 恢复作者与许可证（2026-10-31）

- 新增 goose 迁移 00003，恢复 owner_login、owner_avatar_url、license 三列；原有 23 个顶层字段继续保存。
- Go 解析并持久化指定作者信息，许可证优先保存 SPDX 标识，无法识别时使用名称；空许可证保存 NULL。
- API 恢复 owner.login、owner.avatarUrl 和 license，重新生成 sqlc 与 TypeScript 类型。
- 前端恢复作者头像和许可证展示，保留本地图标回退、订阅人数与已有交互。
- Redis 缓存升级为 v3，避免旧缓存缺少新字段。
- 补充旧版本升级、数据往返、许可证回退及成功同步 null 清除旧值的验证。
- 本机数据库已应用 00003，7/7 项目回填三个字段，已备份并重启后端，接口及页面验证通过。

## 移除项目初始化数据（2026-10-31）

- 删除七个预置项目的 INSERT，`00001_catalog.sql` 改为仅包含分类的 `00001_categories.sql`。
- `make db-init` / `make db-seed` 不再创建项目，保留四个分类的幂等初始化；已有项目与同步元数据不受影响，表结构迁移保持不变。
- 集成测试使用独立的测试项目，验证分类初始化可重复执行且项目表保持为空，以及重新初始化不影响已有同步数据。
- 明确当前定时同步仅更新已有仓库，尚未实现项目发现与导入；新库空项目列表不会触发 GitHub 请求。

## 精简项目字段与整理列顺序（2026-10-31）

- 新增迁移 00004，删除 projects.name、fallback_language、position；保留 github_name 作为项目名称，以及 id、category、中文短介绍 description 和原始简介 github_description。
- 迁移优先保留已有 github_name，仅在为空时承接旧 name；在事务中复制保留字段、替换表，恢复主键、GitHub ID 唯一约束、分类外键、检查约束与分类索引。
- 32 个字段按标识与名称、作者、简介与分类、统计、仓库状态、链接、GitHub 时间、本地同步状态分组排列，实际数据库列顺序同步调整。
- 项目默认按 Star 数降序、同分按 id 升序，空 Star 值最后；分类表 position 保留。
- API 删除 name，前端改用 githubName，名称缺失时从仓库路径推导；语言为空时显示“未指定语言”。Redis 缓存升级为 v4。
- description 预留给后续 AI 中文短介绍，GitHub 同步不会覆盖；本次不加入 AI 总结功能。
- 补充保留字段逐项比对、名称合并、物理列顺序、无旧必填字段的新项目插入、排序与回退重升级验证。
- 本机已备份并应用 00004，核对 7 个项目、4 个分类的保留字段及全部约束、索引；新 Go 已启动，7/7 项目同步成功，API 和前端验证通过。
- Go race/vet、真实数据库与隔离 Redis 集成测试、全新临时 schema 初始化及空表同步、前端类型检查和生产构建通过。

## 高 Star 项目导入（2026-10-31）

- 新增 Go cmd/import-projects 与 make import-projects，按 Star 降序搜索公开、非 Fork、至少 10000 Star 的项目，最多导入 1000 个；再逐仓库 GET 完整详情，保存既定的 GitHub 字段。
- 以 GitHub 数字 ID 去重，仓库改名后保留原应用 id、分类与中文简介，拒绝不同 GitHub ID 复用旧路径时覆盖旧项目。新项目归为“未分类”，中文短介绍留空，等待后续 AI 总结。
- 添加受控并发、请求间隔、失败重试、限流等待和断点续传，检查点仅保存选定字段并位于被忽略的 backend/.local；重复运行同一检查点不会新增重复项目。
- 导入与同步共用 PostgreSQL advisory lock，每个项目独立事务，部分成功可保留并重试；批量推进 Redis 缓存版本。
- 将同步轮次上限从 2 分钟提高到 30 分钟，优先处理最久未尝试的项目；明确限流时停止本轮，使用当前 github_full_name 获取改名仓库。
- GitHub Token 通过本机 backend/.env 中显式配置的 GITHUB_TOKEN_FILE 读取，不将 Token 写入源码或提交到 Git。
- 本机实际导入完成：发现 1000 个不同仓库，新增 993、更新原有 7、失败 0，数据库合计 1000 个项目；Star 范围为 34547–557783，包含 25 个已归档项目。
- 新增项目统一“未分类”，中文短介绍为空；原有 7 个项目的 id、GitHub ID、中文简介和分类逐项核对保持不变。
- 逐项核对全部 1000 个项目的 26 个 GitHub 字段与详情检查点一致，API 与前端均返回/展示 1000 个项目。Go race/vet 与真实 PostgreSQL、隔离 Redis 集成测试通过。
- 导入前备份位于 backend/.local/backups/gitdaily-before-high-stars-import-20261031-210009.dump，结果与核验记录位于 backend/.local/import-high-stars/summary.json、verification.json，均被 Git 忽略。

## 修复相对时间 hydration 报错（2026-10-31）

- 修复项目卡片渲染时直接读取 Date.now()，导致服务端与浏览器跨过分钟边界后出现 12m/13m 文本不一致的问题。
- 页面将同一个服务端时间快照传给客户端列表与卡片，保证首次渲染一致；浏览器挂载后统一校时，每分钟更新一次，并在卸载时清理定时器。
- 类型检查与生产构建通过；浏览器时钟提前两分钟的回归检查无 hydration 错误，1000 个项目、分类筛选及详情展开验证正常。
