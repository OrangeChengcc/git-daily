# PostgreSQL 基础设施

`postgres.go` 负责 GORM 与 `database/sql` 连接池的创建、关闭、健康检查，以及固定连接的会话 advisory lock。`Open` 创建 HTTP 池，`OpenWithMaxOpenConns` 供后台调度器创建独立池；后台任务等待 GitHub 时不会占用 HTTP 池连接。底层使用 PostgreSQL 驱动，解锁失败时丢弃连接，避免持锁会话泄漏。

业务表映射和查询分别在各模块的 `persistence_model.go` 与 `queries.go` / `*_queries.go` 维护，不在本目录集中定义。基础设施不依赖业务模块。

迁移与种子数据继续由 `cmd/db` 和 Goose 单独执行，HTTP 服务不调用 AutoMigrate。基础设施测试覆盖真实连接、取消和锁释放故障，业务存储测试位于对应模块。
