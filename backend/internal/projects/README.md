# 项目业务

- handler.go：项目列表 JSON 与 503 错误响应。
- service.go：查询缓存、GitHub 同步和启动/定时调度。
- repository.go：sqlc 数据访问、DTO 转换和同步互斥锁。
- import.go：完整仓库详情的事务导入、GitHub ID 去重和已有业务字段保留。
- cache.go：Redis 版本化缓存与失效。
- model.go：公开接口模型，不包含图标、颜色等前端展示配置。
