# 项目中文简介

Description 是项目资料的独立后台业务，负责为缺少中文简介的项目创建任务、调用生成器并安全写回 `project_enrichments`。

| 文件 | 职责 |
| --- | --- |
| `description_service.go` | 批处理、校验、重试和调度调用 |
| `description_repository.go` | 任务表读写、领取和状态更新 |
| `description_persistence_model.go` | 私有 GORM 行模型 |
| `description_client.go` | 生成 API 请求、响应解析和协议校验 |
| `description_interfaces.go` | Repository、Generator、Cache 失效契约 |
| `description_model.go` | DescriptionJob 等业务输入 |

该包没有 HTTP Handler；生成任务由后台 Scheduler 调用。生成成功后通过 Cache invalidator 让项目列表和榜单缓存回源。
