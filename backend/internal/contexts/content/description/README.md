# 项目中文简介

Description 是项目资料的独立后台业务，负责处理统一队列中的空简介任务、调用生成器并安全写回 `projects.description`。

| 文件 | 职责 |
| --- | --- |
| `application/description_service.go` | 批处理、校验、重试和租约释放 |
| `adapters/postgres/description_repository.go` | 委托 projecttasks 领取、校验并事务发布简介 |
| `adapters/postgres/description_persistence_model.go` | 私有 GORM 行模型 |
| `adapters/upstream/description_client.go` | 生成 API 请求、响应解析和协议校验 |
| `application/description_interfaces.go` | Repository、Generator、Cache 失效契约 |
| `application/description_model.go` | DescriptionJob 等业务输入 |

该包没有 HTTP Handler；生成任务由后台 Scheduler 调用。生成成功后通过 Cache invalidator 让项目列表和榜单缓存回源。

任务由数据库触发器创建，`project_tasks` 记录 description 状态；00031 起 `projects.description` 保存简介，enrichment 表和简介独立时间戳移除。资料变化导致请求序号更新时，放弃旧生成结果再排队。非空简介始终保留，不读 README。装配见 `../../../bootstrap/jobs.go`，共享调度见 `../../../process/projecttasks/adapters/jobs/scheduler.go`，规则与 CLI 见 [项目统一任务](../../../process/projecttasks/README.md)。

写入时先锁定项目行，再校验任务租约与请求序号，与资料及人工编辑保持相同锁顺序，避免输入更新与生成发布互相等待。UPDATE 仅修改空的 description，GitHub 资料写入不更新站内简介。
