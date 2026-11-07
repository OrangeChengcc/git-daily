# 项目统一任务

00030 将项目资料、README、中文简介和搜索索引的调度状态统一到 `project_tasks`。业务内容继续保存在 `projects`（含 description）、`project_readmes` / 渲染与媒体表、`project_search_documents`，任务表只保存当前执行状态，没有执行历史或简介版本管理。

## 任务与触发点

| 类型 | 触发与执行 | 成功后 |
| --- | --- | --- |
| `metadata` | 所有新增项目立即入队；默认每 15 分钟领取最多 50 项 | 24 小时后再检查，完整导入可推进同一计划 |
| `readme` | 所有新增项目立即入队；默认每小时领取最多 50 项 | 7 天后再检查，确认不存在也算成功 |
| `description` | 新项目立即入队；已有项目每 7 天计算名称、GitHub description、topics 的输入 hash，变化后重新入队；简介被清空时立即入队 | 成功后记录 `input_hash`，不保存历史或模型版本 |
| `search` | 启动时及每 24 小时扫描当前搜索文本，对比成功文档的哈希、模型和流水线版本；缺少向量或存在差异才入队 | 相同内容跳过；任务失败独立退避重试 |

Star 数变化不影响搜索内容哈希。README 的 commit、资源链接、检查时间改变但正文未变，也不单独请求重新向量化。归档或禁用项目的搜索任务标为 skipped，恢复可用后由下一轮扫描核对。

数据库触发器继续维护新增项目的四类任务状态以及资料、README、简介的原有计划；description 对已有项目的 GitHub 输入变化由每 7 天校准发现；00035 起不再因项目或 README 内容变化请求搜索任务。导入、Trending、Top100 和收藏新增项目均由每日搜索扫描覆盖。收藏带来的预览仍先等待完整资料检查，再生成简介。已有项目在迁移时回填任务，不需要逐个重新导入。

README 和简介独立执行，搜索不等待二者完成；README 到齐后由下一轮扫描发现变化，站内中文简介不参与向量生成，也不触发搜索任务。简介输入始终是名称、GitHub description、topics，不使用 README。输入 hash 只保存最近基线，不是版本历史。默认每批 30 个项目，生成 5～10 个字符且至少 2 个汉字，允许必要英文字母术语；实测 40 条耗时更长，50 条存在漏返回风险，因此保留 30 条作为吞吐与完整度的平衡。未配置 `DESCRIPTION_API_KEY` 时保留待处理任务并关闭生成 worker；搜索同理依赖 `EMBEDDING_API_KEY`。

## 当前状态模型

每个项目固定四条任务，主键为 `(project_id, task_type)`。

| 字段 | 含义 |
| --- | --- |
| `project_id` / `task_type` | 稳定项目 ID、任务类型 |
| `status` | pending / processing / ready / failed / skipped |
| `next_run_at` | 下次可执行时间；NULL 表示无计划，ready 也可以有下一次周期检查 |
| `failure_count` | 连续失败次数，成功清零 |
| `last_attempted_at` / `last_succeeded_at` | 最近尝试 / 成功检查时间 |
| `last_error` | 最近失败原因，最多 1000 个字符 |
| `last_result` | 最近业务结果；README 的 missing 与临时执行失败分开保存 |
| `lease_until` / `claim_token` | 领取租约及防止旧 worker 写回的令牌 |
| `requested_seq` / `claimed_seq` | 请求与领取序号，确保处理中收到的新请求不会丢失 |
| `input_hash` | description 最近一次校准/成功生成对应的输入 hash；只保存当前值 |
| `created_at` / `updated_at` | 创建与更新时间 |

序号只用于并发控制，不是简介内容版本。未完整获取资料的 description 暂为 ready 且无下次执行时间，等待完整资料触发；已有简介也为 ready 且无计划。

领取使用 `FOR UPDATE SKIP LOCKED`，租约 35 分钟，覆盖最长 30 分钟 README 批次。正常退出会立即释放未完成领取；进程崩溃后自动回收过期租约。写业务结果和完成任务处于同一事务，必须校验当前有效领取。处理中收到的新请求在结束后回到 pending；搜索发布前还会核对当前源内容哈希，简介发布前核对请求序号，避免发布已过期的结果。

资料和 README 连续前两次失败 1 小时后重试，第三次起 6 小时；简介和搜索按 1/2/4/8/16/32 分钟退避，不设永久失败上限。失败保留最后成功内容。00032 起 GitHub 限流由进程内共享 `github.Pause` 管理，资料、README、Trending、Top100 共用，限流不增加单项目失败次数。两张 control 表删除；重启清空暂停，不同进程互不共享，任务持久化保持独立。

统一 Scheduler 为四类任务各开独立执行通道，保留各自容量、超时和轮询间隔。搜索与简介成功后每秒继续下一批；资料仍等待首次 Trending 刷新结束。README HTML 回填继续随 README 通道执行，也可单独运行渲染命令。

## 查看与手动执行

在仓库根目录使用，参数放在命令之前：

```sh
make project-tasks ARGS="--project owner/repo list"
make project-tasks ARGS="--type description list"
make project-tasks ARGS="--type readme --project owner/repo request"
make project-tasks ARGS="--type readme run"
```

`list` 查看状态、失败次数、最近成功、下次执行、结果与错误；`request` 只排队，不请求外部 API；`run` 执行该类型的一批到期任务。运行指定项目时先 request，再 run；run 仍按全局队列优先级领取，不保证只处理该项目。手动 request 也不会覆盖非空简介。

原有 `make sync`、`sync-readmes`、`initialize-readmes`、`generate-descriptions`、`index-search` 保留。`index-search` 会先全量比对当前文本和已成功文档，再分批补齐；统一 `search run` 只处理已到期的一批。正常后台启动时做一次搜索校准，之后每 24 小时扫描一次；每分钟仅检查任务队列以处理待执行任务和失败重试，不会每分钟全量扫描或重新生成向量。每日间隔从本进程最近一次成功扫描完成时起算，重启会再核对一次。

00031 起简介内容迁入 `projects.description`，enrichment 表删除；简介生成仍随项目表写入触发，搜索改由每日扫描安排。详见 [简介存储](project-enrichments.md)。

## 升级与回退

先停止旧后端并完整备份数据库，再执行 `make db-migrate`，最后启动新版后端。00030 事务内迁移原资料 / README 调度、简介任务和未完成搜索请求，删除 `project_sync_state`、`project_readme_sync_state`、`project_search_index_jobs` 及 enrichment 的任务字段。已有项目资料、简介、README、HTML、媒体与搜索向量保留。

Down 可恢复旧调度结构和简介任务字段，但不重建已经完成的搜索任务历史；旧搜索刷新器会按当前业务源和保留文档补齐工作。完整回退到升级前状态应使用备份和对应后端版本，禁止旧代码连接新版结构。

代码入口为 `backend/internal/projecttasks`、`backend/internal/app/jobs.go` 和 `backend/cmd/project-tasks`。隔离 schema 集成测试覆盖迁移回退重升、事务触发、租约回收、并发领取、过期写入、新请求保留和业务发布，不调用真实模型 API。

## 本机执行记录（2026-11-07）

本机 gitdaily 已从 29 升级到 30，停止旧后端后备份，逐表核对 14 张业务表行数与内容摘要一致，资料和 README 的下一次检查、成功时间及连续失败次数保留。3,041 个项目生成 12,164 条任务，27 条非空简介保留，3,014 条简介任务等待密钥配置。新版后端已启动，项目列表、详情、媒体、搜索灵感与健康接口验证通过，统一 CLI 可查询。

备份：`backend/.local/backups/gitdaily-before-00030-20261107-114847.dump`；同名 JSON 保存业务数据摘要和原同步计划，同名 `-api` 保存旧程序。核验记录为 `backend/.local/schema-00030-record.json`，均不提交 Git。当前没有 DESCRIPTION_API_KEY，本次未调用真实简介生成 API。

Description worker 启动时执行一次输入校准，之后每 7 天执行；新项目仍由 projects 触发器立即排队。输入变化在校准时通过 `project_tasks.input_hash` 判断，生成发布前再次计算并校验，避免旧输入覆盖新输入。
