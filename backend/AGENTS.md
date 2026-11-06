# 后端架构约定

本目录采用按业务模块组织的分层架构。完整说明见 `../docs/backend-architecture.md`；新增模块起点见 `templates/module/README.md`。

- `cmd/*` 解析命令参数、加载配置和建立进程生命周期。API 的依赖组装在 `internal/app/app.go`，后台任务启动清单在 `internal/app/jobs.go`。
- `internal/server/router.go` 只注册 HTTP Handler 和路由中间件，不接收 Service 或 Repository。
- `handler.go` / `*_handler.go` 处理 HTTP 参数、请求格式、身份上下文、Cookie、状态码和响应。Handler 调用 Service，不直接访问 Repository、SQL、Redis 或外部客户端。跨模块的身份读取通过 `http_interfaces.go` 中的 HTTP 边界接口完成。
- `service.go` / `*_service.go` 组织业务用例。只接收 `context.Context` 和业务参数，返回业务数据及错误；不导入 HTTP 框架、数据库驱动、GORM 或 Redis。Service 依赖 `interfaces.go` 中的存储、缓存和外部能力接口。
- `model.go` / `*_model.go`（不含存储模型文件）保存业务数据结构；`interfaces.go` / `*_interfaces.go` 保存业务依赖契约；`errors.go` 保存可供调用方判断的业务错误。不要将存储驱动类型放入这些文件。
- `persistence_model.go` / `*_persistence_model.go` 保存模块私有的 GORM 表映射、查询参数和结果行；GORM 字段保持导出，类型不导出。`queries.go` / `*_queries.go` 保存模块私有查询，不把业务查询放进 `platform`。
- `request.go` / `response.go` 保存 HTTP DTO，复杂时按用例拆分，不引用存储类型。
- `repository.go` / `*_repository.go`、`store.go`、`cache.go` / `*_cache.go` 处理 SQL、事务、锁、Redis Key、存储类型转换。多步骤原子写入封装成有业务含义的 Repository 方法。
- `scheduler.go` / `*_scheduler.go` 只处理执行时机、循环、取消和重试等待，调用 Service 的单次业务方法。CLI 单次执行也复用这些方法。
- 先修改接口契约再同步调整调用方；内部重构保持现有 HTTP 路径、字段、状态码、Cookie、安全校验、缓存失效和后台调度语义。
- 保留原有行为测试；新增或改变业务边界时补充有实际意义的 Service/Handler 测试。运行 `go test ./...`、`go vet ./...`；认证、同步、缓存等并发改动运行竞态测试。集成测试只使用独立数据库 schema 和独立 Redis Key。
- 架构约束由 `internal/architecture/architecture_test.go` 自动检查。调整模块职责时同步维护模块 README 和架构说明。
- 数据库迁移、批量导入等运维命令可以直接使用基础设施；不要为了形式增加没有业务职责的透传 Service。

- `platform` 仅维护数据库/Redis 连接、健康检查和通用存储锁，不依赖业务模块、不保存业务表映射。跨模块通过业务接口和业务模型协作，禁止导出私有 GORM 行类型。
