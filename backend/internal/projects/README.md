# 项目业务

- handler.go：项目列表 JSON 与 503 错误响应。
- service.go：查询缓存、GitHub 同步和启动/定时调度。
- repository.go：sqlc 数据访问、DTO 转换和同步互斥锁。
- import.go：完整仓库详情的事务导入、GitHub ID 去重和已有业务字段保留。
- cache.go：Redis 版本化缓存与失效。
- model.go：公开接口模型，不包含图标、颜色等前端展示配置。
- official_trending.go：官网各周期前 15 项同步、官方 API 资料补齐、快照缓存与 Trending 查询接口；保留官网顺序，不分页。
- trending.go：独立的 Star 历史日窗口计算和共享接口模型。
- trending_repository.go：周历史与统计的事务写入、同步失败保留数据及独立同步锁。
- trending_sync.go：手动官方 Star 历史同步、限速并发与限流处理；当前不作为页面后台任务启动。

- top100.go：GitHub 全站 Star Top100 周榜采集、跨实例互斥、每七天更新及独立分页接口。
- top100_repository.go：榜单事务发布、GitHub ID 到稳定项目 ID 的关联及实时项目资料读取。详见 [Top100](../../../docs/top100.md)。
