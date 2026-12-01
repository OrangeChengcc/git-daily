# 后端约定

业务代码按限界上下文放在 `internal/contexts`，任务协调在 `internal/scheduling/projecttasks`；`bootstrap` 负责装配，`cmd/*` 只处理参数和进程生命周期。

- 多业务原子写入共用 PostgreSQL 事务；存储锁和复合 SQL 留在 `adapters/postgres`。
- 跨上下文通过消费方端口或 `api` 投影；凭据与令牌操作留在 Identity。
- `adapters/http` 负责协议转换、会话、状态码和输出；`adapters/jobs` 负责时间、取消、等待和启动屏障。
- 包依赖、Router 和模型职责以 `internal/architecture/architecture_test.go` 为准，这里不再复述。
- 后端领域不变量见 `../docs/backend.md`；表结构与迁移见 `../docs/database-schema.md`。
