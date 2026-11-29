# 后端

GitDaily 后端按限界上下文组织：HTTP/任务适配器调用 application 用例，PostgreSQL/Redis 实现留在各自适配器中。

## 用途

- 对外接口：`docs/openapi.yaml`
- HTTP 路由：`internal/adapters/inbound/http/router.go`
- 服务装配：`internal/bootstrap/app.go`
- 后台任务装配：`internal/bootstrap/jobs.go`
- 包依赖与模型分层检查：`internal/architecture/architecture_test.go`

## 关键不变量

- 业务按 `internal/contexts/<context>/<module>` 分组；跨上下文通过消费方端口或 `api` 投影交互。
- `application` 不依赖 Gin、GORM、Redis 或 HTTP 结构；协议标签放 HTTP DTO，表标签放私有 persistence model。
- 涉及任务推进和业务发布的写入在 PostgreSQL 同一事务内完成。
- 后台服务通过 `internal/process/projecttasks` 共享任务领取、租约和退避。

## 运维与验证

```sh
make backend-check
```

真实依赖测试需要 `TEST_DATABASE_URL`、`TEST_REDIS_ADDR`，可选 `TEST_REDIS_PASSWORD`。测试只使用隔离 schema 和 Redis key 前缀。
