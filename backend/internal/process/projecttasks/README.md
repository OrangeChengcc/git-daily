## 用途

项目元数据和内容任务共享 `project_tasks`，负责领取、租约、完成、失败、释放、手动请求和调度。

## 关键不变量

- 调度状态归本模块，业务输入和结果由 projects、readme、description、search 各自管理。
- River 周期 job 只负责触发执行；批次仍由业务 repository 用 `SKIP LOCKED`、租约和 claim token 领取。
- 数据库触发器在业务事务内请求下游任务；写结果必须用 claim token 校验有效租约。
- 处理中收到的新请求保留到下一批；批次加载失败时释放租约。
- Description 任务启动时校准一次，此后每 7 天按输入哈希变化重排；`input_hash` 只存当前基线。

## 运维命令

```sh
make project-tasks ARGS='-type metadata list'
make project-tasks ARGS='-type readme -project owner/repo request'
make project-tasks ARGS='-type readme run'
```

## 验证入口

`repository_integration_test.go` 覆盖隔离 schema 中的迁移、触发器和并发；`scheduler_test.go` 覆盖调度独立性、重试、取消和退避。
