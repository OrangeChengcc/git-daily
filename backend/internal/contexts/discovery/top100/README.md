# Top100 榜单

从 GitHub 全站搜索前 100 个公开仓库，每七天用一个 Redis JSON 原子替换当前排名。Redis 仅保存有序项目 ID 与获取时间，项目资料按页从 PostgreSQL 读取，不存在专用榜单表。

## 文件阅读地图

| 文件 | 职责 |
| --- | --- |
| `adapters/http/handler.go` | 页码解析、响应转换和 HTTP 错误 |
| `application/service.go` | Redis 名单分页、资料合并、固定排名和过期标记 |
| `application/model.go` | 排名名单实体和业务结果 |
| `application/interfaces.go` | Top100 Repository、Redis 名单与 GitHub 能力契约 |
| `adapters/postgres/repository.go` | Top100 锁、项目资料关联和导入委托 |
| `application/sync_service.go` | 搜索校验、资料补齐、稳定 ID 解析和名单发布 |
| `adapters/redis/cache.go` | Redis Key、私有 JSON 格式、验证及原子读写 |
| `adapters/jobs/scheduler.go` | 每小时检查和失败退避 |

`adapters/postgres/repository.go` 是 Top100 的存储入口：它持有 Top100 advisory lock，并把项目资料读取、导入和公共同步状态委托给 `internal/contexts/catalog/projects` Catalog。Redis 不设过期时间，失败保留旧名单；丢失后后台重新获取。HTTP 路径仍为 `GET /api/v1/top100?page=N`。完整规则见 [Top100](../../../../../docs/top100.md)。

限流由 `UsePause` 注入的进程内 `github.SyncPause` 管理，与资料、README、Trending 共用。暂停不再由 Catalog 或数据库保存。见 [GitHub 共享暂停](../../../adapters/outbound/github/README.md)。
