# SQL 查询

`projects.sql` 定义项目列表、分类查询、GitHub 元数据更新和同步失败标记。

根目录执行 `make generate-sql`。sqlc 从 `database/schema` 读取表结构，生成 pgx 查询代码到 `backend/internal/platform/postgres/sqlc`。查询或表结构变更后重新生成，不手工修改生成文件。
