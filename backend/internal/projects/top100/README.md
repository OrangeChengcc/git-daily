# Top100 榜单

从 GitHub 全站搜索前 100 个公开仓库，每七天用一个 Redis JSON 原子替换当前排名。Redis 仅保存有序项目 ID 与获取时间，项目资料按页从 PostgreSQL 读取，不存在专用榜单表。

## 文件阅读地图

| 文件 | 职责 |
| --- | --- |
| `handler.go` | 页码解析、响应转换和 HTTP 错误 |
| `service.go` | Redis 名单分页、资料合并、固定排名和过期标记 |
| `model.go` | 排名名单实体和 Catalog 结果类型别名 |
| `interfaces.go` | 项目存储、Redis 名单与 GitHub 能力契约 |
| `sync_service.go` | 搜索校验、资料补齐、稳定 ID 解析和名单发布 |
| `cache.go` | Redis Key、私有 JSON 格式、验证及原子读写 |
| `scheduler.go` | 每小时检查和失败退避 |

父包 `projects.Repository` 只提供项目资料读取、导入和同步锁。Redis 不设过期时间，失败保留旧名单；丢失后后台重新获取。HTTP 路径仍为 `GET /api/v1/top100?page=N`。完整规则见 [Top100](../../../../docs/top100.md)。
