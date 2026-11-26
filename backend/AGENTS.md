# 后端架构约定

业务代码按限界上下文放在 `internal/contexts`，项目任务协调位于 `internal/process/projecttasks`。架构说明见 `../docs/backend-architecture.md`，新模块骨架见 `templates/module/README.md`。

- `bootstrap` 装配应用服务、适配器和运行配置。`cmd/*` 处理参数和进程生命周期，运维命令可以直接组装所需的基础设施。
- `application` 组织用例、定义消费方端口和用例数据。使用 `context.Context` 与业务参数，业务数据省略 JSON/GORM 标签。`domain` 放有独立业务意义的规则和值，依赖本模块领域代码与标准库。
- 跨上下文使用消费方端口与已发布的 `api` 投影。凭据与令牌操作留在 Identity 内。Catalog 等存储实现由组合根接入。多业务原子写入需要共用任务事务时，在 PostgreSQL 适配器中使用同一事务。
- `adapters/http` 处理输入、会话、Cookie、状态码和输出。Router 接收 Handler。HTTP DTO 与应用类型分别定义，共用项目响应从 `adapters/inbound/http/projectview` 映射。`adapters/jobs` 调用应用层的单次操作并负责时间、取消、等待和启动屏障。
- `adapters/postgres` 保存私有 GORM 行、复合 SQL、事务和锁。`adapters/redis` 管理键、私有 JSON 与转换。外部协议的私有结构在相关客户端内转换。`platform` 提供连接、HTTP 与限流等通用能力。
- 保持既有 OpenAPI、CLI、数据库迁移、缓存和后台调度契约，除非任务明确要求修改。调整模块时同步更新其 README。
- 验证 `go test ./...`、`go vet ./...`。并发、同步和存储边界修改应启用隔离 PostgreSQL、Redis 并运行竞态测试。包依赖、Router 和模型职责由 `internal/architecture/architecture_test.go` 检查。
