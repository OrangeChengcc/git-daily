# Trending

本包负责官网 Trending 榜单，读取并同步 daily、weekly、monthly 三个榜单。

## 文件阅读地图

| 文件 | 职责 |
| --- | --- |
| `adapters/http/handler.go` | Trending 周期参数、响应和 HTTP 错误 |
| `application/service.go` | 榜单读取、进程内快照、缓存回退与当前项目资料关联 |
| `application/model.go` | Trending 榜单业务结果 |
| `application/interfaces.go` | Trending 上游、Repository 和 Cache 接口 |
| `adapters/postgres/repository.go` | Trending 锁、项目复用和导入委托 |
| `adapters/redis/cache.go` | Trending Redis Key、JSON 记录和缓存转换 |
| `application/sync_service.go` | 榜单抓取、项目资料复用和发布 |
| `adapters/jobs/scheduler.go` | 启动同步和周期重试 |

`adapters/postgres/repository.go` 是 Trending 的存储入口，负责榜单 advisory lock，并把项目 Catalog 操作委托给 `internal/contexts/catalog/projects`。`adapters/redis/cache.go` 保留榜单 Redis wire format 与失效逻辑。HTTP 路径为 `GET /api/v1/trending?period=daily|weekly|monthly`。

榜单快照保留官网顺序、增长量和抓取时间；每次读取按榜单 ID 批量关联 `projects` 当前资料，因此 description 更新立即体现到下一次读取。关联时复制项目切片，避免修改共享快照；数据库暂不可用时保留旧快照并标记 unavailable。简介生成只清理项目列表缓存，不删除 Trending 榜单。

限流由 `UsePause` 注入的进程内 `github.SyncPause` 管理，与资料、README、Top100 共用。暂停不再由 Catalog 或数据库保存。见 [GitHub 共享暂停](../../../adapters/outbound/github/README.md)。
