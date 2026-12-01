# 表结构与版本迁移

`database/schema/` 按 goose 版本号存放迁移文件。新库按版本升序执行全部 Up；回退按版本降序执行 Down。已执行的历史迁移不修改，只新增更高版本。

命令在仓库根目录执行：

```sh
make db-migrate  # 只应用结构迁移
make db-init     # 应用结构迁移并执行 database/schema/seeds/ 中的初始化 SQL
```

当前 `database/schema/seeds/` 没有业务种子数据；新库项目表为空。GORM 行类型与查询在业务模块自己的 `persistence_model.go` 和 `queries.go` 中维护。

## 迁移说明

`00001_projects.sql` 定义分类表和项目表，包含 goose Up/Down。后续变更新增版本化文件，不修改已执行迁移。

`00002_selected_github_fields.sql` 按确认范围新增 10 个顶层字段列，删除旧 owner/license 列。该版本共保留 23 个 GitHub 顶层字段，当前列映射见 [Catalog 持久化模型](../backend/internal/contexts/catalog/adapters/outbound/postgres/persistence_model.go)。新增字段由同步任务填充，未同步前可为空。

`00003_restore_owner_and_license.sql` 按最新要求加回 owner_login、owner_avatar_url、license 三个可空文本列。运行 make sync 重新填充。00001/00002 历史迁移保持不变。

`00004_simplify_and_reorder_projects.sql` 删除项目的 name、fallback_language、position，github_name 作为唯一存储的项目名称。description 保留给中文短介绍，GitHub 同步继续仅写 github_description；id 和 category 保持不变。分类表的 position 保留。

`00005_project_star_history_and_trending_stats.sql` 曾新增项目 Star 周历史表与增长统计表；这些表已由 `00029_drop_star_history.sql` 删除。历史迁移保留以保证 goose 按顺序执行。

`00006_users.sql` 新增 GitHub 登录用户表，内部 UUID 主键，github_id 唯一；保存用户名、可空昵称/头像、注册/更新/最近登录时间，不保存密码或 OAuth Token。会话与一次性 OAuth 流程存 Redis。迁移不修改项目表；Down 删除用户表及账号资料。

`00007_registration_numbers_and_site_statistics.sql` 为已有用户按 created_at、id 补充唯一正整数 registration_number，再新增 site_counters 累计注册/访问计数和 site_visits 随机访问 ID、服务端时间记录。新注册使用事务分配序号，重复登录不占号。Down 丢弃序号及统计历史，回退前先备份。

`00008_daily_site_statistics.sql` 将统计迁移到 site_daily_statistics，每个北京时间自然日一行，仅保存 statistic_date、new_visits、new_registrations。旧访问按 visited_at 汇总，旧账号按 created_at 汇总；因账号删除等无法恢复日期的累计差额计入迁移日，以保留累计值与注册序号。完成后删除 site_visits、site_counters，UUID 仅在 Redis 短期去重。升级前备份并停止旧 Go，迁移后启动新 Go。Down 只能恢复累计值和空的 site_visits，无法还原逐次记录或每日分布；原有历史迁移不修改。

`00009_user_favorites.sql` 新增 user_favorites 关系表。每个登录用户对同一项目最多有一条收藏记录，项目编号引用 projects.id；新增时保存 created_at，收藏接口按该时间倒序返回。重复收藏和重复取消保持幂等，用户或项目删除时级联清理关系。

`00010_github_app_tokens.sql` 新增 user_github_tokens，保存 GitHub App 用户授权后的加密 Access Token、Refresh Token、过期时间和撤销状态。明文 Token 只在 Go 进程内短暂存在，密钥由 GITHUB_TOKEN_ENCRYPTION_KEY 提供。

`00011_github_favorite_sync.sql` 为收藏记录增加 GitHub starred_at 和最近同步时间，并按 starred_at 优先排序。

`00012_project_readmes_and_summaries.sql` 新增 README 当前快照、摘要、媒体外链和可重试摘要任务表。README 原文限制为 1 MiB，媒体只保存从 Markdown/HTML 中解析出的 HTTPS 外链，不下载图片、动图或视频。摘要任务按 README SHA-256 去重，AI 生成成功后写入项目简介（00015 起存放于 project_enrichments）；AI 未配置时保留待处理任务。这是历史结构，00018 会删除两张摘要表，00042 会删除媒体外链表。

`00013_project_search.sql` 新增项目搜索文档和可重试的语义索引任务。搜索文档把项目简介、Topics 和 README 摘要整理为 `search_text`，并按内容哈希、Embedding 模型和流水线版本生成任务。这是历史结构：`embedding` 最初暂存为 JSON 数组，00022 转换为固定 1024 维 pgvector。项目元数据和 README 仍从原表关联读取，不在搜索表重复保存。

`00014_search_inspirations.sql` 恢复历史搜索灵感表结构，供旧版本边界的迁移测试使用；正文历史数据仍需升级前备份。

`00015_project_enrichments_and_tags.sql` 将非空中文简介及可确认的生成来源迁到 `project_enrichments`，有效分类迁到 `tags` / `project_tags`，原“未分类”转换为空标签集合。删除 projects.description、projects.category 和 categories，保留项目主键、GitHub 元数据与全部既有关联。`project_catalog` 视图提供可选简介和多值标签的统一读取。已有多标签项目时 Down 主动失败，避免静默丢失标签；完整恢复使用升级前备份。详见 [迁移 SQL](../database/schema/00015_project_enrichments_and_tags.sql)。

`00016_top100_snapshots.sql` 新增榜单版本表 `top100_snapshots` 和排名关联表 `top100_entries`。仅保存来源、时间、数量和项目排名，所有展示资料继续关联现有项目。包含名次范围、唯一约束、外键及最新已发布快照索引；迁移创建空表；后续由 00027 简化，00028 删除专用表并改存 Redis。字段和回退见 [迁移 SQL](../database/schema/00016_top100_snapshots.sql)。

`00017_project_readme_renders.sql` 新增 `project_readme_renders`，保存安全 HTML 片段、来源正文哈希、来源 URL、渲染器版本及生成时间。原文和 AI 数据不变；升级后由服务启动和周期任务从已有原文补齐 HTML。Down 仅删除可再生成的 HTML，保留 README 原文及摘要。

`00018_drop_readme_summaries.sql` 删除已停用的 `project_readme_summaries` 和 `project_readme_summary_jobs`，不修改项目简介、README 原文和 HTML。删除前应备份数据库；Down 仅重建空表与索引，历史摘要和任务需从备份恢复。00012 / 00015 等历史迁移保留，确保新建数据库按原顺序升级。

`00019_project_readme_sync_state.sql` 新增独立 README 同步状态表，不向 `projects` 添加字段。`project_id` 为主键并引用项目，删除项目时级联清理；`next_check_at` 默认为当前时间，通过 `(next_check_at, project_id)` 索引查询到期项目；`last_checked_at` 记录最近成功检查时间（内容未变也算成功），首次成功前为空；`failure_count` 为非负连续失败次数，默认 0。迁移仅创建空表，不回填现有项目，也不接入七天轮换或失败重试调度；Down 仅删除该状态表。

`00020_readme_sync_schedule.sql` 为状态表增加 pending/ready/missing/failed 状态，回填已有项目的七天错峰计划，未获取项目立即到期；保留已存在的检查时间。新增项目触发器覆盖所有导入路径，`readme_sync_control` 持久化限流恢复时间。Down 移除状态列、触发器和暂停表，保留原始 README、HTML 及检查时间。升级前先备份并停止旧后端，业务实现见 `backend/internal/contexts/readme`。

`00021_project_sync_schedule.sql` 新增项目资料每日同步状态、到期索引、新项目触发器及初版项目限流记录；成功项目回填到未来 24 小时，失败/未同步项目立即到期。Down 保留项目、README、用户及收藏。

`00022_hybrid_search.sql` 启用 public.vector 扩展，将搜索文档的 JSON 向量转换为固定 1024 维 pgvector，新增关键词全文索引、索引任务输入快照及超时任务查询索引。Down 恢复 JSON 数组，保留共享扩展。部署前需要安装 pgvector。

`00023_shared_github_sync_pause.sql` 将初版项目限流表升级为 `github_api_sync_control`，合并旧 README 暂停值，项目资料、README、Trending、Top100 共用。Down 保留暂停值并恢复旧表名；原调度时间不重置。升级前先备份并停止旧后端，业务实现见 `backend/internal/contexts/catalog`。

`00024_drop_project_tags.sql` 删除 `tags`、`project_tags`，重建只关联项目与简介的 `project_catalog`。清理含旧标签的搜索文档、向量和任务，应用随后按当前流水线校准重建。项目元数据、简介、GitHub Topics、收藏、README 和榜单保留。Down 仅恢复空标签表及旧视图，删除的数据需要升级前备份。

`00025_daily_recommendations.sql` 保存每日发布的固定项目名单与顺序，使用北京时间日期、连续位置和稳定 `projects.id`。主键及唯一约束防止当期位置或项目重复，项目删除受限，项目/日期索引用于 30 天冷却。生成锁与事务发布由推荐 Repository 维护。Down 只删除推荐历史，不修改项目及收藏。业务实现见 `backend/internal/contexts/discovery/application/usecases/generatedaily`。

`00026_project_description_jobs.sql` 将项目简介与单项目生成任务合并到 `project_enrichments`。删除历史生成版本字段，新增 pending/processing/ready/failed/skipped 状态、重试次数、可领取时间、锁定时间和错误信息。任务只填充空简介，项目名称、GitHub 原始简介和 Topics 由 Go worker 批量提交给配置的 DeepSeek API；不保存 README、原始模型响应或生成历史。

`00027_simplify_top100.sql` 保留最新已发布 Top100 的排名和原获取时间，删除历史榜单及快照表，`top100_entries` 仅保留 `rank`、`project_id`、`fetched_at`。排名为主键、项目唯一；Down 只恢复当前榜单的快照结构，历史需从备份恢复。

`00028_top100_redis.sql` 删除 `top100_entries`，Top100 当前排名改存 Redis。若需保留榜单，请先导出有序项目 ID 与原获取时间至 Redis 并验证，再升级数据库。Down 只恢复空表，当前榜单实现见 `backend/internal/contexts/discovery/adapters/outbound/redis/top100`。

`00029_drop_star_history.sql` 删除已停用的 `project_star_history` 与 `project_trending_stats`，并移除 Star History 手动同步能力。迁移 Down 只重建空表，历史数据需要从备份恢复。

`00030_unify_project_tasks.sql` 将 metadata/readme/description/search 四类调度迁至 `project_tasks`，业务内容保持独立。迁移旧到期计划、失败与待执行请求后移除三张旧任务状态表及 enrichment 任务字段。数据库触发器在源内容事务中请求下游任务，支持租约令牌、请求合并和失败重试。升级前备份并停止旧后端；完整字段和回退限制见 [迁移 SQL](../database/schema/00030_unify_project_tasks.sql)。

`00031_merge_project_description.sql` 将 enrichment 的 description 逐字迁入 projects.description（NOT NULL DEFAULT ''），移除独立简介表及时间戳，重建项目生成/搜索触发器并保留全部任务状态。project_catalog 成为项目表的兼容视图。Down 保留当前简介并恢复独立表，原时间戳不能恢复；升级前完整备份。

`00032_drop_github_pause_controls.sql` 删除 github_api_sync_control 与 readme_sync_control，暂停由四类 GitHub 同步服务共用进程内实例。任务状态和业务内容不修改；重启清空暂停，独立进程互不共享。Down 恢复两张初始为空的暂停状态表，不恢复原截止时间。

`00033_drop_project_catalog.sql` 删除已无业务依赖的 project_catalog 兼容视图；业务代码和当前测试直接读取 projects，历史迁移定义保留。Up 可重复执行，不使用 CASCADE；Down 恢复直接读取 projects 的旧视图。

`00034_search_without_local_description.sql` 将站内中文简介与向量索引解耦，仅更改任务触发条件，保留简介生成逻辑、搜索文档及任务租约。应用流水线升级为 v3，由启动校准或 `make index-search` 重建向量；简介继续用于展示与关键词匹配。Down 恢复旧触发条件，配合旧代码重新校准索引。

`00035_daily_search_reconciliation.sql` 停止项目和 README 内容变更时自动排队搜索索引，保留新项目的 search 状态、现有文档、待执行任务、失败退避及有效租约。新版后台启动及每 24 小时重新计算当前搜索文本哈希，只为新增、变化或模型/流水线版本过期的文档排队；归档/禁用仍使任务失效。Down 恢复 00034 的项目和 README 搜索触发器。迁移后需启动新版后端，单独迁移不会启用每日扫描。

`00036_search_keyword_vector.sql` 新增自动生成的 `search_vector` 全文检索列与 GIN 索引，替换旧表达式索引，已有文本自动回填检索词。搜索文本、向量、内容哈希及任务保持不变，无需重新调用 Embedding。Down 恢复旧索引并删除生成列。

`00037_description_input_hash.sql` 为 description 任务增加当前输入 hash。

`00038_description_weekly_reconcile.sql` 停止已有项目 GitHub 字段更新时的即时生成，由后台每 7 天校准，新增项目仍立即入队。

`00039_project_path_indexes.sql` 新增 `lower(id)`、`lower(github_full_name)` 和 `lower(COALESCE(NULLIF(github_full_name, ''), id))` 三个非唯一表达式索引，分别匹配详情的稳定 ID/当前路径查询及可复用项目路径查询。不改变大小写匹配、稳定 ID 优先级或现有数据；Down 只删除新增索引。迁移在事务内建立索引，锁等待最多 5 秒，执行 `make db-migrate` 后生效。

`00040_search_performance_indexes.sql` 为项目 ID、名称、GitHub 简介和站内简介的关键词包含匹配增加预计算的小写搜索列和 `pg_trgm` GIN 索引，并为当前 1024 维 Qwen3 搜索流水线增加局部 HNSW 向量索引；Topics 继续由查询中的小数组回退匹配。项目元数据、搜索文本和向量内容不变，关键词排序规则保持原样；Down 删除索引与可重建的搜索列，不删除共享扩展。Embedding 模型或流水线版本变化时需同步调整局部 HNSW 索引。

`00041_public_catalog_boundary.sql` 为公开项目内容增加可见性边界，项目转为非公开时清理 README、简介和搜索等衍生内容并撤销任务租约；Down 只恢复结构，不恢复被清理的数据。

`00042_drop_readme_media.sql` 删除未使用的 README 媒体外链表；Down 只恢复空表和公开内容触发器。

`00043_drop_search_inspirations.sql` 删除已停用的搜索灵感表，Down 仅恢复空表结构。

`00044_fix_public_content_boundary.sql` 修正 00041 的可见性清理函数，移除对已在 00042 删除的 `project_readme_media` 的引用；Down 恢复旧函数定义，配合 00042 Down 的表结构回退。
