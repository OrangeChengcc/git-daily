# 每日推荐

每日推荐是项目资料 Catalog 上的独立业务，负责按日期读取已发布名单、按 Star 分档选择候选并在北京时间 00:05 发布下一天名单。

## 文件阅读地图

| 文件 | 职责 |
| --- | --- |
| `handler.go` | 日期参数、HTTP 响应和状态码 |
| `service.go` | 日期校验、缓存回源和并发读取 |
| `model.go` | Catalog 业务结果类型别名 |
| `interfaces.go` | 每日存储和缓存能力接口 |
| `sync_service.go` | 候选分档、冷却和发布用例 |
| `scheduler.go` | 00:05 调度与补发 |

数据库查询和每日缓存目前由父包 `projects` 的 Repository、查询和 Redis Cache 实现；Service 只依赖本包接口。单次生成由 `DailyService.GenerateToday` 执行，读取接口不会触发生成。
