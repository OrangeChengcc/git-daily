# 项目业务

统一分层规则见 [后端架构规范](../../../docs/backend-architecture.md)。Handler 只调用 Service，Service 通过业务接口访问存储、缓存与 GitHub。

- handler.go：项目列表 JSON 与 503 错误响应。
- service.go：项目查询、缓存降级与 GitHub 同步业务；scheduler.go：启动与周期调度。
- repository.go：GORM 数据访问、DTO 转换和同步互斥锁。
- import.go：完整仓库详情的事务导入、GitHub ID 去重和已有业务字段保留。
- cache.go：Redis 版本化缓存与失效。
- model.go：公开接口模型，不包含图标、颜色等前端展示配置。

已有 GitHub 数字 ID 的项目按 ID 同步元数据，避免仓库改名、转移或旧路径被其他仓库复用时同步失败或覆盖身份；缺少 ID 才按当前路径获取。成功后更新 github_full_name、链接及同步状态，保留稳定应用 id、收藏和中文简介，失效列表缓存。后续 README 同步从保存的最新路径获取内容。
- trending_handler.go / trending_service.go：Trending HTTP 入口与官网各周期前 15 项查询、同步；trending_scheduler.go：调度；trending_cache.go：Redis 快照。保留官网顺序，不分页。
- star_history_service.go / star_history_model.go：独立的 Star 历史日窗口计算与业务模型。
- trending_repository.go：周历史与统计的事务写入、同步失败保留数据及独立同步锁。
- star_history_sync_service.go：手动官方 Star 历史同步、限速并发与限流处理；当前不作为页面后台任务启动。

- top100_handler.go / top100_service.go：Top100 分页 HTTP 入口与周榜业务；top100_scheduler.go：每七天刷新检查；top100_model.go / top100_interfaces.go：数据和依赖契约。
- top100_repository.go：榜单事务发布、GitHub ID 到稳定项目 ID 的关联及实时项目资料读取。详见 [Top100](../../../docs/top100.md)。


## 项目资料按天同步（00021 / 00023）

项目资料与 README 使用独立计划：资料每天检查一次，README 七天一次。默认配置：

| 配置 | 默认 | 作用 |
|---|---|---|
| PROJECT_POLL_INTERVAL | 15m | 后台检查到期任务的间隔 |
| PROJECT_CHECK_INTERVAL | 24h | 一次完整成功检查后的间隔 |
| PROJECT_BATCH_SIZE | 50 | 每批上限（1–500） |

迁移回填 `project_sync_state`，已有成功项目均匀散列到未来 24 小时；未同步或失败项目立即到期。新增项目由触发器创建首次任务。数据库按 `(next_check_at, project_id)` 索引筛选，首次未尝试项目优先，再按到期时间处理，Go 不再全量读取并排序用于同步。单 worker 顺序处理，相邻项目间隔 300ms，每批超时 10 分钟，并使用现有跨实例数据库互斥锁。

完整获取成功后，从完成时刻起 24 小时再查；只有选定资料或失败标记变化才写 projects，其余仅更新同步状态。`project_sync_state.last_checked_at` 记录最近成功检查，`last_attempted_at` 包括失败，`failure_count` 连续失败后重置；`projects.synced_at` 保留最近一次资料发布的时间，正文不变时不更新。每批有公开资料/失败状态变化才统一失效一次列表缓存，重复失败不反复清缓存。

连续前两次失败一小时后重试，第三次起六小时后重试，保留最后成功数据；404 和无权限也不自动删除项目。限流不计入单项目失败。`github_api_sync_control` 记录使用后台 GitHub 凭据的共享暂停时间，项目资料、README、Trending、Top100 都会遵守；不与使用用户 OAuth 凭据的收藏关系请求混用。旧 `readme_sync_control` 同步保存暂停值，便于回退。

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

数据库测试使用独立临时 schema，项目列表 Redis 测试使用独立 Key 前缀并清理，不访问运行服务的缓存。覆盖 3000 项错峰、迁移回退/重升、批次上限、时间推进、原始行 xmin 不变、内容/失败变化才清缓存、跨实例暂停、互斥、仓库转移及 Trending/收藏协作。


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

00024 删除应用标签表及相关模型、查询和接口字段。`project_catalog` 只关联 GitHub 项目与独立简介；GitHub 原生 Topics 保留。项目缓存使用 v6，官网榜单缓存使用 v3。

## 模块内的模型与查询

项目、项目视图、榜单和 Star 历史的私有存储类型位于 `persistence_model.go`，查询分别位于 `queries.go`、`top100_queries.go` 和 `trending_queries.go`。`ProjectsByIDs` 只返回业务 `Project`，供搜索通过接口读取。
