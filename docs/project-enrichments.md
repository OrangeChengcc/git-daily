# 项目补充内容

GitHub 原始数据与应用简介独立存储。00015 拆出简介，00024 删除应用标签功能；已执行的历史迁移保持不变。

| 对象 | 职责 |
| --- | --- |
| projects | GitHub 元数据、稳定应用 id、本地同步状态，共 30 列 |
| project_enrichments | 项目中文短介绍，一项目最多一条，可暂时不存在 |
| project_catalog | 统一读取视图，只合并项目与可选简介 |

`project_enrichments` 保存 description 和一个项目级生成任务状态。字段包括 `project_id`、`description`、`status`、`attempts`、`available_at`、`locked_at`、`last_error`、`created_at` 和 `updated_at`。`ready` 同时表示已经存在可用的人工或自动简介；生成器只填充空简介，不覆盖已有内容。项目删除时级联删除简介和任务状态，重新导入、改名或 GitHub 同步不覆盖简介。

README AI 总结和简介发布流程已移除，README 同步只保存原文、HTML 和媒体。00018 删除历史 README 摘要及任务表，现有简介仍保存在独立表。

00026 将 description 任务状态并入 `project_enrichments`，不保存模型版本、提示词版本或输入哈希。后台使用项目名称、GitHub 原始简介和 GitHub Topics 生成 5～10 个字符的中文短简介（至少 2 个汉字，允许保留输入中的 Linux、GitHub、MCP 等必要英文术语，每个汉字或英文字母计为一个字符）；默认每批 20 个项目，任务失败按退避时间重试。新项目完整资料入库或已有项目缺少简介时进入队列，已有简介不会自动覆盖。DeepSeek 凭据只在后端环境变量中配置。

API 保持平铺结构，description 来自独立表，缺少简介时返回空字符串。00024 起项目、搜索和榜单响应不再提供 tags、category，项目列表也不再返回 tags、categories。GitHub 原生 topics 仍参与展示、收藏页匹配和搜索。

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
