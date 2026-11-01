# SQL 查询

`projects.sql` 定义项目列表、分类查询、GitHub 元数据更新和同步失败标记。

`users.sql` 按 GitHub 数字 ID 更新资料、事务锁定注册计数并创建新账号，按内部 UUID 读取；用户名修改保留内部 ID、注册时间和固定注册序号，昵称/头像为空时清除旧值。

`site_statistics.sql` 读取访问与注册累计计数；通过访问 UUID 主键幂等写入访问记录，并在同一 SQL 中增加累计访问次数。

`trending.sql` 定义 Star 历史同步候选、周历史与增长统计覆盖写入、保留已有统计的失败标记，以及增长榜项目与统计关联查询。

根目录执行 `make generate-sql`。sqlc 从 `database/schema` 读取表结构，生成 pgx 查询代码到 `backend/internal/platform/postgres/sqlc`。查询或表结构变更后重新生成，不手工修改生成文件。
