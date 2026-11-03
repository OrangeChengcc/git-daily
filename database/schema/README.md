# 表结构与版本迁移

`00001_projects.sql` 定义分类表和项目表，包含 goose Up/Down。后续变更新增版本化文件，不修改已执行迁移。

在仓库根目录执行 `make db-migrate`，或 `make db-init` 同时应用迁移与必要初始数据。sqlc 读取同一目录生成查询代码。

`00016_top100_snapshots.sql` 新增榜单版本表 `top100_snapshots` 和排名关联表 `top100_entries`。仅保存来源、时间、数量和项目排名，所有展示资料继续关联现有项目。包含名次范围、唯一约束、外键及最新已发布快照索引；迁移创建空表，周榜同步和页面接口后续接入。字段、发布规则和回退说明见 [Top100 榜单存储](../../docs/top100.md)。

`00006_users.sql` 新增 GitHub 登录用户表，内部 UUID 主键，github_id 唯一；保存用户名、可空昵称/头像、注册/更新/最近登录时间，不保存密码或 OAuth Token。会话与一次性 OAuth 流程存 Redis。迁移不修改项目表；Down 删除用户表及账号资料。

`00007_registration_numbers_and_site_statistics.sql` 为已有用户按 created_at、id 补充唯一正整数 registration_number，再新增 site_counters 累计注册/访问计数和 site_visits 随机访问 ID、服务端时间记录。新注册使用事务分配序号，重复登录不占号。Down 丢弃序号及统计历史，回退前先备份。

`00008_daily_site_statistics.sql` 将统计迁移到 site_daily_statistics，每个北京时间自然日一行，仅保存 statistic_date、new_visits、new_registrations。旧访问按 visited_at 汇总，旧账号按 created_at 汇总；因账号删除等无法恢复日期的累计差额计入迁移日，以保留累计值与注册序号。完成后删除 site_visits、site_counters，UUID 仅在 Redis 短期去重。升级前备份并停止旧 Go，迁移后启动新 Go。Down 只能恢复累计值和空的 site_visits，无法还原逐次记录或每日分布；原有历史迁移不修改。

`00009_user_favorites.sql` 新增 user_favorites 关系表。每个登录用户对同一项目最多有一条收藏记录，项目编号引用 projects.id；新增时保存 created_at，收藏接口按该时间倒序返回。重复收藏和重复取消保持幂等，用户或项目删除时级联清理关系。

`00012_project_readmes_and_summaries.sql` 新增 README 当前快照、摘要、媒体外链和可重试摘要任务表。README 原文限制为 1 MiB，媒体只保存从 Markdown/HTML 中解析出的 HTTPS 外链，不下载图片、动图或视频。摘要任务按 README SHA-256 去重，AI 生成成功后写入项目简介（00015 起存放于 project_enrichments）；AI 未配置时保留待处理任务。

`00013_project_search.sql` 新增项目搜索文档和可重试的语义索引任务。搜索文档把项目简介、Topics 和 README 摘要整理为 `search_text`，并按内容哈希、Embedding 模型和流水线版本生成任务。当前开发环境未安装 pgvector，`embedding` 暂存为 JSON 数组；安装 pgvector 后可转换为 `vector(D)` 并建立向量索引。项目元数据和 README 仍从原表关联读取，不在搜索表重复保存。

`00014_search_inspirations.sql` 新增 `search_inspirations`，保存搜索页弹幕的展示文案、实际搜索词、所在行、顺序、高亮、上下架状态和可选展示时段。默认内容在独立 seed 中初始化；重复 seed 不覆盖运营编辑。字段及查询规则见 [搜索弹幕设计](../../docs/search-inspirations.md)。

`00010_github_app_tokens.sql` 新增 user_github_tokens，保存 GitHub App 用户授权后的加密 Access Token、Refresh Token、过期时间和撤销状态。`00011_github_favorite_sync.sql` 为收藏记录增加 GitHub starred_at 和最近同步时间，并按 starred_at 优先排序。明文 Token 只在 Go 进程内短暂存在，密钥由 GITHUB_TOKEN_ENCRYPTION_KEY 提供。

`00002_selected_github_fields.sql` 按确认范围新增 10 个顶层字段列，删除旧 owner/license 列。GitHub 字段总共保留 23 个，映射见 docs/database-fields.md。新增字段由同步任务填充，未同步前可为空。

迁移前先备份。00002 的 Down 只恢复旧列结构，无法找回删除的值；完整回退需使用备份并回退应用版本。

`00003_restore_owner_and_license.sql` 按最新要求加回 owner_login、owner_avatar_url、license 三个可空文本列。运行 make sync 重新填充。00001/00002 历史迁移保持不变。

`00004_simplify_and_reorder_projects.sql` 删除项目的 name、fallback_language、position，github_name 作为唯一存储的项目名称。description 保留给中文短介绍，GitHub 同步继续仅写 github_description；id 和 category 保持不变。分类表的 position 保留。

PostgreSQL 无法直接调整实际列顺序，因此 00004 在事务中锁表、复制数据、替换表并恢复约束和索引。当前已核对项目表没有入站外键、视图、触发器、自定义授权；其他环境如增加了这些对象，需要先处理其迁移。DROP 不使用 CASCADE，依赖冲突会导致事务回滚。

执行前备份并停止旧后端；迁移后更新 Go 与前端版本。Down 重建旧必填字段，但原展示名称、预置语言、人工排序和物理列顺序需从迁移前备份恢复。完整列顺序见 docs/database-fields.md。

`00005_project_star_history_and_trending_stats.sql` 新增项目 Star 周历史表与增长统计表，关联现有 projects.id，不修改项目字段或已有记录。周历史保留 GitHub 官方 stargazers/history 接口的 week、total、days；增长统计保存今日、近 7 天、近 30 天三个窗口和独立同步状态。迁移仅创建空表，数据可由 make sync-stars 填充。当前 Trending 页面通过 Go API 读取官网各周期前 15 项的独立快照，不从这两张表进行全库排名。Down 删除两张新增表及其中的数据。

`00015_project_enrichments_and_tags.sql` 将非空中文简介及可确认的生成来源迁到 `project_enrichments`，有效分类迁到 `tags` / `project_tags`，原“未分类”转换为空标签集合。删除 projects.description、projects.category 和 categories，保留项目主键、GitHub 元数据与全部既有关联。`project_catalog` 视图提供可选简介和多值标签的统一读取。已有多标签项目时 Down 主动失败，避免静默丢失标签；完整恢复使用升级前备份。详见 [项目补充内容与标签](../../docs/project-enrichments.md)。
