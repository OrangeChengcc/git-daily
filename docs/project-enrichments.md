# 项目补充内容

00031 将中文短简介合并回 `projects.description`，删除 `project_enrichments`；00033 删除无业务依赖的 `project_catalog` 兼容视图。GitHub 原始简介与站内简介仍是不同字段；任务调度独立保存于 `project_tasks`。

| 对象 | 职责 |
| --- | --- |
| `projects.description` | 站内中文短简介，NOT NULL，默认空字符串 |
| `projects.github_description` | GitHub 原始简介，按上游资料更新 |
| `project_tasks`（description） | 简介生成状态、重试、调度与领取租约 |

不再保存简介独立的创建、更新时间、模型或提示词版本。生成器只填充空简介；重新导入、改名或 GitHub 同步不覆盖非空简介。简介任务使用 `project_tasks.input_hash` 保存当前名称、GitHub description、topics 的哈希；新项目立即入队，已有项目每 7 天校准，哈希变化后重新生成。生成发布前再次校验输入，清空简介会在完整资料存在时重新入队。

README AI 总结和简介发布流程已移除，README 同步只保存原文、HTML 和媒体。00018 删除历史 README 摘要及任务表，现有简介在 00031 后保存在项目表。

00026 曾将 description 任务并入 `project_enrichments`；00030 将其调度迁至统一任务表，详见 [项目统一任务](project-tasks.md)。后台使用项目名称、GitHub 原始简介和 GitHub Topics 生成 5～10 个字符的中文短简介（至少 2 个汉字，允许保留输入中的 Linux、GitHub、MCP 等必要英文术语，每个汉字或英文字母计为一个字符）；默认每批 30 个项目，任务失败按退避时间重试。新项目完整资料入库或已有项目缺少简介时进入队列，已有简介不会自动覆盖。DeepSeek 凭据只在后端环境变量中配置。

API 保持平铺结构，description 来自独立表，缺少简介时返回空字符串。00024 起项目、搜索和榜单响应不再提供 tags、category，项目列表也不再返回 tags、categories。GitHub 原生 topics 仍参与展示、收藏页匹配和搜索。

## 合并简介存储（00031）

先停止旧后端并完整备份，再运行 `make db-migrate` 和新版后端。迁移逐字复制已有简介，未有简介的项目使用空字符串；合并时停用内容触发器，保留统一任务的状态、下一次执行时间、租约及请求序号，不触发重新生成或向量化。项目原有字段、README、收藏和搜索文档保持不变。

Down 将当前简介重新拆回独立表，简介本身保留，独立时间戳重新生成。原行是否存在以及原创建、更新时间已不保留，需要完整恢复时使用升级前备份和旧后端。历史迁移不修改。

## 移除应用标签（00024）

升级前停止旧后端并完整备份数据库，然后运行 make db-migrate。迁移重建 project_catalog 视图，删除 tags、project_tags；projects、project_enrichments、收藏、README 和榜单数据均不修改。不使用 DROP CASCADE，遇到额外依赖会整体失败回滚。

旧搜索文档、向量与任务快照含有已删除的标签和别名，因此同时清理。搜索文本改为仓库名、原始简介、站内简介、语言、GitHub Topics 与 README，流水线升级为 qwen3-search-v2。配置 Embedding 密钥时后台自动重建；没有向量时使用关键词搜索，也可运行 make index-search 手动重建。

项目 Redis 缓存改用 gitdaily:projects:v6:，官网榜单缓存改用 gitdaily:trending:official:v3:，不清空共享 Redis 的其他内容。Down 只恢复上一版标签表和视图的空结构，不恢复被删除的标签、关联或搜索缓存；完整恢复使用升级前备份及对应应用版本。

验证覆盖旧简介与来源迁移、删除标签后保留项目和原生 Topics、搜索索引失效、重复升级、结构回滚及简介外键级联。Go 数据库测试只写临时 schema，缓存测试使用隔离 Redis。

## 本机执行记录（2026-11-03）

已将 127.0.0.1:5432 的 gitdaily 数据库从 14 升级到 15。停止旧 Go 后保存完整备份，再迁移并逐项比较：1,045 个项目的全部保留字段、7 条中文简介、4 个标签和 7 条项目标签关联一致，其余 13 张业务表的行数及内容摘要一致。1,038 个原“未分类”项目没有创建标签关联。连续两次 seed 未修改已有数据。

备份：`backend/.local/backups/gitdaily-before-00015-20261103-105803.dump`；同名 JSON 保存数据快照，同名 `-api` 保存旧 Go 可执行文件。核验记录位于 `backend/.local/schema-00015-record.json`，均不提交 Git。

新 Go 已启动。健康与依赖检查、全部项目简介和标签、7 个原简介项目的详情、三个周期各 15 项 Trending 均通过 HTTP 验证；每日推荐、收藏、Trending 和项目详情页面返回 200。Go race 测试（含临时 PostgreSQL schema 和独立 Redis）、vet、前端类型检查及生产构建通过。

## 移除标签执行记录（2026-11-05）

本机 gitdaily 已从 23 升级到 24，tags / project_tags 已删除，4 个标签和 7 条关联在完整备份中保留。迁移前停止旧 Go，逐表比较 18 张保留业务表的行数与内容摘要一致，包含 3,040 个项目和 7 条中文简介；GitHub Topics、收藏、README、榜单及同步计划均未修改。

备份为 `backend/.local/backups/gitdaily-before-00024-20261105-210908.dump`；同名 JSON 为保留数据校验摘要，同名 `-api` 为旧后端程序；核验记录位于 `backend/.local/schema-00024-record.json`，均不提交 Git。旧搜索文档 2,912 条及任务 3,443 条已失效清理，新版后台正在按 v2 重建。

新 Go 已启动；项目列表、7 个简介项目的详情、Top100、搜索均验证不含 tags/category/categories。Trending 上游暂时连接失败，已有三个周期榜单缓存已去除旧字段后迁到 v3，保留历史榜单并显示原有更新失败状态。每日推荐、收藏、搜索、Trending 和项目详情页面均返回 200。

Go race 测试（含隔离 PostgreSQL schema 和独立 Redis）、架构测试、vet、前端 56 项测试、类型检查和生产构建通过。

## 合并简介执行记录（2026-11-07）

本机 gitdaily 已从 30 升级到 31。迁移前停止后端并备份，合并后核对 3,041 个项目的原字段和简介一致，27 条非空简介逐字保留；其余 13 张业务表（含全部 12,164 条任务状态、README、收藏及搜索文档）行数与内容摘要一致。project_enrichments 已删除，projects.description 为 NOT NULL DEFAULT ''。新版后端已启动，项目列表及全部 27 个有简介项目的详情接口均核对通过。

备份：`backend/.local/backups/gitdaily-before-00031-20261107-120703.dump`；同名 JSON 保存迁移前数据摘要和全部简介，同名 `-api` 保存旧程序；核验记录为 `backend/.local/schema-00031-record.json`，均不提交 Git。

全量 Go 竞态测试（隔离数据库 schema）、go vet、迁移回退重升及 API 类型生成通过。本次未调用真实简介生成 API。

## 删除兼容视图执行记录（2026-11-07）

本机已在线删除 project_catalog，服务未重启。删除事务中核对全部 15 张 public 表的行数与内容摘要一致，包含 3,041 个项目、27 条非空简介和 12,164 条任务；健康、依赖检查、项目列表与详情接口均验证通过。完整备份为 `backend/.local/backups/gitdaily-before-drop-project-catalog-20261107-121423.dump`，核验记录为 `backend/.local/drop-project-catalog-record.json`。

新增 00033 提供可重复执行的部署迁移。执行时工作区另有未执行的 00032 迁移，本次只执行视图删除 SQL，不执行其他待迁移，也不跳过中间版本写入 goose 记录；本机 goose 版本保持 31，后续按正常迁移顺序执行时 00033 的 DROP VIEW IF EXISTS 安全通过。
