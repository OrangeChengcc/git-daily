# Trending

本包负责官网 Trending 榜单，读取并同步 daily、weekly、monthly 三个榜单。

## 文件阅读地图

| 文件 | 职责 |
| --- | --- |
| `handler.go` | Trending 周期参数、响应和 HTTP 错误 |
| `service.go` | 榜单读取、进程内快照和缓存回退 |
| `model.go` | Catalog 榜单结果类型别名 |
| `interfaces.go` | Trending 上游、存储和缓存接口 |
| `sync_service.go` | 榜单抓取、项目资料复用和发布 |
| `scheduler.go` | 启动同步和周期重试 |

榜单的 PostgreSQL 查询暂由父包 `projects.Repository` 实现；本包只依赖业务接口。HTTP 路径为 `GET /api/v1/trending?period=daily|weekly|monthly`。
