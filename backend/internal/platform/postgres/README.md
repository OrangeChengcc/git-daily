# PostgreSQL

postgres.go 管理 pgx 连接池。sqlc/ 为生成的查询和表模型，输入来自 database/schema 与 backend/queries。

迁移与种子数据由 Go cmd/db 单独执行，HTTP 服务不自动修改表结构。
