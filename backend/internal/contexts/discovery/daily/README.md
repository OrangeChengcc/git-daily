# 每日推荐

每日推荐是项目资料 Catalog 上的独立业务，负责按日期读取已发布名单、按 Star 分档选择候选并在北京时间 00:05 发布下一天名单。

## 文件阅读地图

| 文件 | 职责 |
| --- | --- |
| `adapters/http/handler.go` | 日期参数、HTTP 响应和状态码 |
| `application/service.go` | 日期校验、缓存回源和并发读取 |
| `application/model.go` | 每日推荐业务结果、项目类型和依赖别名 |
| `application/interfaces.go` | 每日存储和缓存能力接口 |
| `application/sync_service.go` | 候选分档、冷却和发布用例 |
| `adapters/jobs/scheduler.go` | 00:05 调度与补发 |

`adapters/postgres/repository.go`、`adapters/postgres/persistence_model.go`、`adapters/postgres/queries.go` 和 `adapters/redis/cache.go` 都属于本包：Repository 负责每日名单表、候选查询、发布事务和项目资料关联，Cache 负责每日推荐 Redis Key 与 JSON。项目资料本身仍由 `internal/contexts/catalog/projects` Catalog 提供。单次生成由 `DailyService.GenerateToday` 执行，读取接口不会触发生成。

发布事务使用独立 advisory lock（714203507），与 README HTML 重渲染锁（714203505）分开，两个后台任务不会因锁编号相同而互相等待。

公开读取只返回 visibility=public 的项目；缓存命中也查询当前可见性，数据库故障时不会返回未经验证的旧快照。README/媒体与模型输入同样受此边界约束，迁移 00041 在可见性变更时清理衍生内容并撤销任务租约。
