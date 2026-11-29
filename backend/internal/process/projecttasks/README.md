# 项目统一任务

| 文件 | 职责 |
| --- | --- |
| `application/model.go`、`application/interfaces.go` | 任务类型、领取与完成结果、释放契约 |
| `adapters/postgres/repository.go` | 持久化领取、租约校验、完成、失败、释放、手动请求和查询 |
| `adapters/postgres/persistence_model.go` | 私有数据库投影 |
| `application/service.go` | 共享退避及批次加载失败后的租约释放 |
| `adapters/jobs/scheduler.go` | 各类型的独立通道、取消、启动屏障和连续批处理 |
| `adapters/river/metadata.go` | 定期将到期的资料检查投递给 River，协调单项目执行与限流延后 |
| `repository_integration_test.go` | 隔离 schema 中的迁移、触发器与并发验证 |
| `scheduler_test.go` | 调度独立性、准备重试、连续处理、取消与退避 |

调度状态归本模块，业务输入和结果由 projects / readme / description / search 各自管理。`internal/bootstrap/jobs.go` 装配统一 Scheduler，资料后台通道投递 River 任务，手动资料命令直接执行一批。两条入口共用业务处理和写回逻辑。数据库触发器在业务事务内请求下游，写结果时以 claim token 校验有效租约，处理中收到的新请求保留到下一批。

表结构与回退见 [00030 迁移](../../../../database/schema/00030_unify_project_tasks.sql)。

Description 任务启动时校准一次，此后每 7 天计算 `github_name`、`github_description`、`topics` 的 SHA-256 输入哈希。哈希变化才重新排队；新项目仍由数据库触发器立即入队。`project_tasks.input_hash` 只保存当前基线，不记录历史或模型版本。

## 手动操作

在仓库根目录运行以下命令。

```sh
make project-tasks ARGS='-type metadata list'
make project-tasks ARGS='-type readme -project owner/repo request'
make project-tasks ARGS='-type readme run'
```

`list` 可按类型和项目筛选。`request` 为指定项目和类型安排任务。`run` 按类型处理一批到期任务。
