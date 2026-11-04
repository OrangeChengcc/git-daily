# SQL 查询

`projects.sql` 定义项目列表、标签查询、GitHub 元数据更新和同步失败标记。

`users.sql` 按 GitHub 数字 ID 更新资料、通过事务 advisory lock 串行分配注册序号、创建新账号并增加当日注册数，按内部 UUID 读取；用户名修改保留内部 ID、注册时间和固定注册序号，昵称/头像为空时清除旧值。

`site_statistics.sql` 累加每日汇总以读取访问与注册总数，通过 UPSERT 增加北京时间当日访问数。UUID 去重由 Go 使用 Redis 完成，SQL 不接收或保存访问 UUID。

`trending.sql` 定义 Star 历史同步候选、周历史与增长统计覆盖写入、保留已有统计的失败标记，以及增长榜项目与统计关联查询。

`favorites.sql` 定义登录用户收藏的幂等增删、按 GitHub `starred_at` 排序、未知 Star 仓库导入和同步后删除远端已取消的收藏。`github_tokens.sql` 只读写后端 AES-GCM 加密后的 GitHub OAuth App 用户 Token。

`readmes.sql` 定义 README 快照、媒体外链、摘要任务领取与重试、摘要发布查询。README 摘要任务按项目和内容 hash 去重，生成结果写入 `project_enrichments` 展示简介，不再更新 `projects`。列表、详情和 Trending 通过 `project_catalog` 视图读取应用简介与多值标签。

`search.sql` 定义搜索文本来源、成功向量写入、任务去重/领取/超时恢复/重试，以及关键词和 pgvector 余弦候选查询；按模型及流水线版本隔离向量空间。详情见 [混合搜索](../../docs/hybrid-search.md)。

`search_inspirations.sql` 定义搜索弹幕的有效展示列表、管理列表与增删改查询。公开查询过滤下架、未开始和已结束的条目，按行、顺序和 id 排列；更新时写入 `updated_at`。查询代码不代表已开放 HTTP 管理接口。

根目录执行 `make generate-sql`。sqlc 从 `database/schema` 读取表结构，生成 pgx 查询代码到 `backend/internal/platform/postgres/sqlc`。查询或表结构变更后重新生成，不手工修改生成文件。

`top100.sql` 定义最新已发布快照、每页 20 条榜单关联查询，以及完整 100 项快照的事务创建和发布校验。
