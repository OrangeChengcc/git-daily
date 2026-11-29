# 后端约定

业务代码按限界上下文放在 `internal/contexts`，项目任务协调位于 `internal/process/projecttasks`。

- `bootstrap` 装配服务、适配器和配置；`cmd/*` 处理参数和进程生命周期。
- `application` 定义用例、端口和数据，不依赖 Gin、GORM、Redis 或协议结构；`domain` 只依赖本模块领域代码和标准库。
- 跨上下文通过消费方端口或 `api` 投影交互；凭据与令牌操作留在 Identity。
- 多业务原子写入共用 PostgreSQL 事务；存储锁和复合 SQL 留在 `adapters/postgres`。
- `adapters/http` 处理协议转换、会话、状态码和输出；`adapters/jobs` 调用单次业务操作并负责时间、取消、等待和启动屏障。
- 包依赖、Router 和模型职责由 `internal/architecture/architecture_test.go` 检查。
