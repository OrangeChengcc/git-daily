# Trending

本包负责官网 Trending 榜单，读取并同步 daily、weekly、monthly 三个榜单。

## 文件阅读地图

| 文件 | 职责 |
| --- | --- |
| `handler.go` | Trending 周期参数、响应和 HTTP 错误 |
| `service.go` | 榜单读取、进程内快照和缓存回退 |
| `model.go` | Trending 榜单业务结果 |
| `interfaces.go` | Trending 上游、Repository 和 Cache 接口 |
| `repository.go` | Trending 锁、项目复用和导入委托 |
| `cache.go` | Trending Redis Key、JSON 记录和缓存转换 |
| `sync_service.go` | 榜单抓取、项目资料复用和发布 |
| `scheduler.go` | 启动同步和周期重试 |

`repository.go` 是 Trending 的存储入口，负责榜单 advisory lock，并把项目 Catalog 操作委托给 `internal/projects`。`cache.go` 保留榜单 Redis wire format 与失效逻辑。HTTP 路径为 `GET /api/v1/trending?period=daily|weekly|monthly`。

限流由 `UsePause` 注入的进程内 `github.SyncPause` 管理，与资料、README、Top100 共用。暂停不再由 Catalog 或数据库保存。见 [GitHub 共享暂停](../github/README.md)。
