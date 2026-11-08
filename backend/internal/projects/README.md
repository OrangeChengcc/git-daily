# 项目业务

## 目录阅读地图

`projects` 根包是项目资料 Catalog，负责项目列表、导入、资料同步和公共 `Project` 业务模型。独立业务位于 `internal` 直属包：

```text
internal/
├── projects/      项目资料 Catalog、共享 Project 模型和存储
├── daily/         每日推荐
├── trending/      官网 Trending
└── top100/        Top100 榜单
```


每个子包按 Handler → Service → Model/Interfaces → Repository/Cache 阅读。Daily、Trending、Top100 的业务 Repository、Redis Cache 和每日持久化模型已经下沉到各自直属包；根包只提供项目资料 Catalog、公共项目模型和共享项目同步存储能力。

- `handler.go`：项目列表 HTTP 输入输出和公共项目响应。
- `service.go` / `sync_service.go`：项目资料读取、导入和定时同步。
- `repository.go` / `sync_repository.go`：项目资料、同步状态、事务和互斥锁。
- `cache.go`：项目列表 Redis 版本缓存。
- `internal/daily/`：日期校验、每日名单读取、发布 Repository、每日 Cache、分档选择和 00:05 调度。
- `internal/trending/`：官网榜单读取、Repository、Redis Cache、同步和调度。
- `internal/top100/`：Top100 Repository、Redis 排名、分页资料合并、每周抓取和调度。
- `internal/description/`：中文简介任务 Repository、生成 Client 和后台 Service。

统一分层规则见 [后端架构规范](../../../docs/backend-architecture.md)。

## 项目资料按天同步（00021 / 00023）

项目资料与 README 使用独立计划：资料每天检查一次，README 七天一次。默认配置：

| 配置 | 默认 | 作用 |
|---|---|---|
| PROJECT_POLL_INTERVAL | 15m | 后台检查到期任务的间隔 |
| PROJECT_CHECK_INTERVAL | 24h | 一次完整成功检查后的间隔 |
| PROJECT_BATCH_SIZE | 50 | 每批上限（1–500） |

00021 迁移回填旧同步状态，00030 将其保留迁至 `project_tasks`（metadata），已有成功项目均匀散列到未来 24 小时；未同步或失败项目立即到期。新增项目由触发器创建首次任务。数据库按 `(task_type, next_run_at, project_id)` 索引筛选，首次未尝试项目优先，再按到期时间处理，Go 不再全量读取并排序用于同步。单 worker 顺序处理，相邻项目间隔 300ms，每批超时 10 分钟，并使用现有跨实例数据库互斥锁。

完整获取成功后，从完成时刻起 24 小时再查；只有选定资料或失败标记变化才写 projects，其余仅更新同步状态。`project_tasks.last_succeeded_at` 记录最近成功检查，`last_attempted_at` 包括失败，`failure_count` 连续失败后重置；`projects.synced_at` 保留最近一次资料发布的时间，正文不变时不更新。每批有公开资料/失败状态变化才统一失效一次列表缓存，重复失败不反复清缓存。

连续前两次失败一小时后重试，第三次起六小时后重试，保留最后成功数据；404 和无权限也不自动删除项目。限流不计入单项目失败。00032 起使用进程内共享 `github.Pause` 保存后台 GitHub 暂停时间，资料、README、Trending、Top100 共用；两张 control 表删除。重启清空暂停，不同实例或 CLI 进程互不共享，不与用户 OAuth 收藏请求混用。

各入口协作：

- 手动完整导入、Trending 或 Top100 新项目完整获取，事务内保存资料并推进同一份每日计划。
- Trending 每小时抓取榜单时，对尚未到检查时间的已有项目直接复用保存资料，包括失败退避期间的旧数据；过期/新增才获取完整仓库详情。榜单增长量和排名仍以网页为准。
- 用户收藏同步对已有 GitHub ID 只维护关系，不覆盖项目资料；新项目可用 Star 列表内容填充一次预览，但不标记完整获取成功，仍立即到期。迟到的预览不会覆盖完整资料。
- 已知数字 ID 的项目始终按 ID 获取，仓库改名/转移后保留应用 ID、收藏和中文简介；同名但不同 GitHub ID 的仓库拒绝覆盖。

`make sync` 现在只处理一批到期项目，重启也不会全库重抓。3000 项稳定运行约每天 3000 次仓库请求，每天批次容量 4800 项，为新增与重试保留余量；实际完成时间受批次积压和限流影响。批量导入脚本支持最多 10000 项：超过 1000 项自动按 Star 区间递归拆分，每个查询不超过 GitHub 的 1000 条可分页上限。

验证命令：

```sh
cd backend
TEST_DATABASE_URL=postgres://... TEST_REDIS_ADDR=127.0.0.1:16380 go test -race ./internal/projects ./internal/favorites ./internal/readme
```

数据库测试使用独立临时 schema，项目列表 Redis 测试使用独立 Key 前缀并清理，不访问运行服务的缓存。覆盖 3000 项错峰、迁移回退/重升、批次上限、时间推进、原始行 xmin 不变、内容/失败变化才清缓存、进程内共享暂停、跨实例互斥、仓库转移及 Trending/收藏协作。


## 获取全站 Star 前 3000 项

```sh
cd backend
go run ./cmd/import-projects -limit 3000 -query 'is:public fork:true' \
  -skip-existing -workers 3 -request-interval 300ms \
  -checkpoint .local/import-top3000-20261104
```

包含公开 Fork 与已归档项目。超过 1000 项时查询不要手填 `stars:`，程序自动拆分互不重叠的区间，从高到低分页、按 GitHub ID 去重，再按 Star 降序选取；同分按数字 ID 排序。单个 Star 值命中超过 1000 项时停止并明确报错，避免静默漏取。搜索间隔 4 秒，详情请求共用限速；限流按恢复时间等待，整个导入上限 90 分钟。

`-skip-existing` 对已有完整资料直接复用，不额外请求详情；未收录仓库按数字 ID 获取完整元数据后事务导入。跨实例元数据互斥与数据库 GitHub ID 唯一约束继续生效，已有项目不会重复插入，保留收藏和简介，新增项目自动得到资料及 README 调度。数据库可能超过 3000 项，因为已有不在榜单中的收藏/Trending 项目保留。

搜索页、最终 `selection-3000.json`、完整详情与 `summary.json` 保存在 checkpoint，重跑复用；获取最新排名请换新目录。GitHub 搜索在多次请求之间会变化，记录代表采集期间的排名，不是一个原子时间点的全站快照。

00024 删除应用标签表及相关模型、查询和接口字段。00024 时 `project_catalog` 关联 GitHub 项目与独立简介；00031 后它直接读取项目表，00033 删除该兼容视图；GitHub 原生 Topics 保留。项目缓存使用 v6，官网榜单缓存使用 v3。

## 项目中文简介生成（00026）

00031 起 `projects.description` 保存中文短简介，enrichment 表删除；任务状态使用 `project_tasks`（description）。后台只处理 `description` 为空的项目，使用项目名称、`github_description` 和 GitHub `topics`，不读取 README。DeepSeek 生成要求为 5～10 个字符的中文短语（至少 2 个汉字），允许保留输入中的必要英文术语，如 Linux、GitHub、MCP；每个汉字或英文字母计为一个字符。服务端校验长度、字符集及空白/标点后才写入。

默认使用 `DESCRIPTION_API_URL`、`DESCRIPTION_API_KEY`、`DESCRIPTION_MODEL`、`DESCRIPTION_POLL_INTERVAL=5m` 和 `DESCRIPTION_BATCH_SIZE=30`。批次失败按 1/2/4/8/16/32 分钟退避，租约 35 分钟，正常停止主动释放未完成任务，崩溃后到期回收。生成结果只写入空简介，已有人工简介保留；成功后失效项目列表缓存，搜索向量由启动及每日扫描按当前搜索文本核对，不因简介写入立即排队。

启动后台 API 时自动运行；也可配置密钥后执行 `make generate-descriptions` 处理一批任务。没有 `DESCRIPTION_API_KEY` 时生成器保持关闭，项目读取和其他后台任务继续运行。

## 模块内的模型与查询

项目资料 Catalog 的私有 GORM 类型由根包 `persistence_model.go` 维护，项目同步查询位于 `queries.go`。每日推荐的表模型和查询位于 `internal/daily`；中文简介任务模型位于 `internal/description`；Trending 和 Top100 没有自己的业务表，Repository 通过 Catalog 读取项目资料，Top100 排名存于 `top100/cache.go` 的 Redis JSON。业务用例、业务结果和缓存格式都归属各自直属包。`ProjectsByIDs` 只返回业务 `Project`，供搜索通过接口读取。

项目资料、README、简介和搜索使用 [统一任务框架](../../../docs/project-tasks.md)，调度入口为 `internal/projecttasks/scheduler.go`，业务依旧通过各模块单批 Service 执行。

00031 合并简介存储后，项目列表/详情、搜索、榜单和每日推荐均直接读取 projects。GitHub 写入字段清单不包含 description，简介生成只更新空值。项目表不保存简介的独立时间戳，完整迁移与恢复步骤见 [简介存储](../../../docs/project-enrichments.md)。

公开读取只返回 visibility=public 的项目；缓存命中也查询当前可见性，数据库故障时不会返回未经验证的旧快照。README/媒体与模型输入同样受此边界约束，迁移 00041 在可见性变更时清理衍生内容并撤销任务租约。
