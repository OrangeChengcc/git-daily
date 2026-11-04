# GitHub 仓库字段存储约定

当前保存 21 个推荐顶层字段及 clone_url、ssh_url，共 23 个顶层字段；另按最新要求提取 owner.login、owner.avatar_url 和许可证标识/名称，共 3 个附加列。均使用独立列，不保存原始 JSON 或完整嵌套对象。

## 字段映射

| GitHub 字段 | PostgreSQL projects 列 | API 字段 |
| --- | --- | --- |
| id | github_id | githubId |
| name | github_name | githubName |
| full_name | github_full_name | fullName |
| html_url | html_url | htmlUrl |
| description | github_description | githubDescription |
| homepage | homepage | homepage |
| language | language | language |
| topics | topics | topics |
| stargazers_count | stars | stars |
| forks_count | forks | forks |
| subscribers_count | subscribers_count | subscribersCount |
| open_issues_count | open_issues | openIssues |
| created_at | github_created_at | createdAt |
| updated_at | github_updated_at | updatedAt |
| pushed_at | pushed_at | pushedAt |
| default_branch | default_branch | defaultBranch |
| archived | archived | archived |
| disabled | disabled | disabled |
| visibility | visibility | visibility |
| fork | is_fork | fork |
| is_template | is_template | isTemplate |
| clone_url | clone_url | cloneUrl |
| ssh_url | ssh_url | sshUrl |
| owner.login | owner_login | owner.login |
| owner.avatar_url | owner_avatar_url | owner.avatarUrl |
| license.spdx_id / license.name | license | license |

`open_issues_count` 包含未关闭 Issue 和 PR；订阅人数来自 subscribers_count，不使用 watchers_count。描述、主页、语言、最近推送时间可为空，topics 为空时保存空数组。计数零值与布尔 false 正常保留。

## 项目自身字段

projects 保留应用 id、synced_at、sync_attempted_at 和 sync_failed，共 4 个身份或同步状态字段；加上 26 个 GitHub 来源字段，共 30 列。00015 将中文短介绍移至 project_enrichments.description，应用标签改为 tags / project_tags 多对多关联。

00004 已删除 name、fallback_language、position。github_name 同时作为展示名称；尚未获取名称时，前端从 github_full_name 或 id 提取仓库名。language 为空时接口显示“未指定语言”。项目按 stars 降序排列，空值最后，同分按 id 升序；标签通过 tags.display_order、slug 排序。

project_enrichments.description 保存中文短介绍；projects.github_description 保存仓库作者的原始简介。GitHub 同步不更新应用简介和标签。README AI 总结流程已移除；已有中文简介及其源哈希、生成规则版本与生成时间保留，README 同步不再改写简介，旧精选简介的未知来源保持为空。

应用 id 保持稳定，以兼容浏览器已有收藏；github_id 保存 GitHub 数字身份，github_full_name 保存接口返回的当前仓库路径。前端使用 html_url 构造仓库链接，通过 owner.login 展示作者，并在缺失时回退到 fullName 路径。作者头像仅允许 GitHub 头像域名的 HTTPS URL，加载失败时回退本地图标。

## 不保存的内容

不保存完整 owner 或 license 对象，仅提取上表确认的三个值。organization、custom_properties、parent、source 等对象及其他未选中的字段继续忽略，包括临时凭据、重复计数、API 地址模板、仓库大小和功能开关等。

## Star 历史与增长统计（00005）

新增两张表，均通过 project_id 关联 projects.id；项目名称、头像、简介、总 Star 等继续保存在 projects。项目删除时级联删除其历史与统计。可通过 make sync-stars 手动获取官方历史并计算 1/7/30 日统计。当前 Trending 页面按官网各周期前 15 项展示，排名和增长量来自网页快照，不读取本表进行全库排名；具体数据流见 architecture.md。

### project_star_history

每行保存一个项目在某一周的官方 Star 历史，来源为 `GET /repos/{owner}/{repo}/stargazers/history`。

| 字段 | PostgreSQL 类型 | 含义 |
| --- | --- | --- |
| project_id | text，非空 | 关联项目的稳定应用 id |
| week_start | bigint，非空 | API 的 week，原始 Unix 秒时间戳 |
| weekly_total | bigint，非空 | API 的 total，该周新增 Star 数，不是累计 Star |
| daily_counts | bigint[]，非空 | API 的 days，七个非负整数，按周日到周六排列 |
| fetched_at | timestamptz，非空，默认 now() | 该周数据最近一次成功获取时间 |

联合主键为 (project_id, week_start)。周时间戳与计数非负；daily_counts 必须是一维、从下标 1 开始的七项数组，不允许 NULL 元素。重复同步覆盖该周数据，不做累加。零增长周也应保留，缺失数据不能当作零。

保留数据源的周与日边界；GitHub 不保证它们与 UTC 对齐，不能直接宣称为北京时间自然日统计。项目累计 Star 仍使用 projects.stars。

### project_trending_stats

每个项目最多一行，保存从周历史计算得到的增长量，供后续列表关联查询使用。

| 字段 | PostgreSQL 类型 | 含义 |
| --- | --- | --- |
| project_id | text，主键 | 关联项目的稳定应用 id |
| stars_today | bigint，可空 | 数据源当日新增 Star |
| stars_7d | bigint，可空 | 包含当日在内最近 7 个数据源自然日的新增 Star |
| stars_30d | bigint，可空 | 包含当日在内最近 30 个数据源自然日的新增 Star |
| calculated_at | timestamptz，可空 | 最近一次成功计算时间，尚未计算时为空 |
| sync_attempted_at | timestamptz，可空 | 最近一次历史同步尝试时间 |
| sync_failed | boolean，非空，默认 false | 最近一次同步是否失败 |

三个增长字段只允许非负数或 NULL；NULL 表示尚无可用统计，0 表示确认没有增长，不设置默认零值。后续计算必须确认各窗口的数据完整性；同步失败时保留上次成功数值与 calculated_at，仅更新尝试时间与失败状态。calculated_at 用于判断统计是否过期；旧日期的 stars_today 不能当作今天的数据。

三个增长字段分别建立降序、NULL 最后且带 project_id 的索引。本表不存 rank，统计范围为已收录项目池，不代表 GitHub 官方 Trending 排名。若展示本表统计，周期应标为“今日 / 近 7 天 / 近 30 天”；当前 Trending 页的“今日 / 本周 / 本月”直接对应官网三个周期。

### 00005 本机执行记录（2026-10-31）

- 已应用到本地 PostgreSQL 的 gitdaily 数据库，goose 版本为 5；两张新表均为空，尚未采集 Star 历史。
- 迁移前后逐项比较，现有 1000 个项目及分类数据完全一致；projects 原有字段未改动。
- 备份：backend/.local/backups/gitdaily-before-00005-20261031-221022.dump；核验记录：backend/.local/schema-00005-record.json，均不提交 Git。
- 已在独立 PostgreSQL schema 验证从 00004 升级、重复执行、回滚与重新升级，以及联合主键、外键、计数和数组约束、NULL 默认值、按周覆盖与级联删除；隔离 schema 已清理。
- 已重新生成 sqlc 模型，Go 测试与 vet 通过。此次未接入采集任务或前端榜单数据。

### Trending 官网接入记录（2026-10-31）

- 页面改为读取官网各周期前 15 项，不分页，不从已有项目增长量重排；全库 Star 历史后台任务未启动，历史表保留手动采集能力。
- 已成功获取今日 14 项、本周与本月各 15 项，并逐项与官网顺序比对一致；官网今日不足 15 项，保留实际数量。
- 对榜单项目通过官方仓库 API 补齐资料，新增 14 个项目，项目库共 1014 个；原有稳定 id、分类与中文介绍继续保留。
- 官网榜单保存在独立 Redis 键与进程内快照，失败保留上次成功结果；本地网页抓取使用现有系统代理的地址，配置于被忽略的 backend/.env。
- 已验证周期切换、无分页、收藏跳转、桌面和移动端无横向溢出；Go race 测试（含隔离 PostgreSQL/Redis 集成）、vet、前端类型检查与构建通过。

历史迁移 00002 曾删除 license、owner_login、owner_avatar_url。后续迁移 00003 恢复这三列，并通过 GitHub 同步重新填充，前端恢复头像和许可证展示，同时保留订阅人数。

## 迁移与恢复

使用新增 `database/schema/00002_selected_github_fields.sql`，保留已执行的 00001 历史。新增 10 列、删除 3 列；保留既有精选数据及同步元数据，执行 make sync 填充新增列。

迁移前备份在本机 backend/.local/backups 中，备份不提交 Git。Down 可以恢复旧表结构，但不能恢复已删除字段的原值；如需完整恢复，应使用迁移前 dump，并同时回退应用版本。

当前 Redis 项目缓存为 gitdaily:projects:v5:，避免命中仍包含旧 name 和旧排序的响应。不清空共享 Redis 中其他应用的数据。

## 当前物理列顺序（00015）

以下各组从上到下、组内从左到右排列；数据库管理工具刷新表结构后即可看到实际顺序。

| 分组 | 字段 |
| --- | --- |
| 标识与名称 | id、github_id、github_name、github_full_name |
| 作者 | owner_login、owner_avatar_url |
| GitHub 简介与技术 | github_description、language、topics、license |
| 统计 | stars、forks、subscribers_count、open_issues |
| 仓库状态 | default_branch、visibility、archived、disabled、is_fork、is_template |
| 链接 | html_url、homepage、clone_url、ssh_url |
| GitHub 时间 | github_created_at、github_updated_at、pushed_at |
| 本地同步状态 | synced_at、sync_attempted_at、sync_failed |

00004 在 goose 事务中锁表、复制保留字段并替换表，恢复主键、GitHub ID 唯一约束、分类外键、检查约束及分类索引。github_name 已有值时优先保留，仅在其为空或空字符串时承接旧 name。已有 id、分类、中文简介及其他保留字段保持不变。

迁移未使用 CASCADE，存在未处理的依赖时会整体失败回滚。此迁移针对当前没有额外视图、触发器、自定义授权或其他表引用的项目表；在其他环境执行前需要核对这些对象。Down 恢复三个旧列及必填约束，用当前名称、语言、Star 排序推导旧值；恢复原展示名称、原人工排序或原列顺序需要迁移前备份。

## 00002 历史执行记录（2026-10-31）

- 已应用到原 PostgreSQL 5432 的 gitdaily 数据库，goose 当前版本为 2。
- 升级前后比对确认，除明确删除的三列外，原有字段与 7 个项目记录完全保留，4 个分类保持不变。
- 已执行真实 GitHub 同步，7/7 项目成功，新增身份、链接、状态及订阅人数字段全部回填。
- 备份文件：backend/.local/backups/gitdaily-before-00002-20261031-165138.dump，不提交到 Git。
- 已重启 Go，验证项目 API 不再返回 owner/license，前端页面保留精选文案并显示订阅人数。
- 验证通过：Go race 测试与 vet、旧表升级和真实 PostgreSQL/隔离 Redis 集成测试、前端类型检查与生产构建、生产页面 HTTP 检查。

## 恢复字段的规则

- owner 为 null 或缺失时，两个作者列保存为 NULL，接口不返回 owner。
- license 优先使用非空且非 NOASSERTION 的 SPDX 标识，如 MIT；否则使用 license.name。
- license 为 null 或标识与名称都为空时保存 NULL，页面显示“未标明”。
- 成功同步返回空值时清除旧值；请求失败时继续保留上次成功的元数据。
- 已执行的 00001、00002 保持不变，00003 仅增加三个可空文本列。Down 删除这三个新增列，不改变其他字段。

## 00003 本机执行记录（2026-10-31）

- 已应用到 PostgreSQL 5432 的 gitdaily 数据库，goose 版本为 3。
- 全部既有字段逐项比对保持不变；7 个项目的 owner_login、owner_avatar_url、license 均已从 GitHub 回填。
- 迁移前备份：backend/.local/backups/gitdaily-before-00003-20261031-170100.dump，不提交 Git。
- Go 已重启，接口与前端头像、许可证展示验证通过；原有订阅人数、克隆地址和中文简介保留。
- Go race/vet、真实数据库和隔离 Redis 集成测试、前端类型检查及生产构建通过。

## 00004 本机执行记录（2026-10-31）

- 已应用到 PostgreSQL 5432 的 gitdaily 数据库，goose 版本为 4，projects 实际为 32 列，当时包含 description 和 category；00015 后的顺序见上表。
- 停止旧 Go 服务后备份，迁移后、重新启动同步前逐项比较全部保留字段；7 个项目与 4 个分类一致，主键、唯一约束、外键、检查约束和分类索引均已核对。
- 备份：backend/.local/backups/gitdaily-before-00004-20261031-203854.dump；完整迁移前数据快照位于同目录的同名 .json 文件，均不提交 Git。
- 迁移记录：backend/.local/schema-00004-record.json；旧 Go 可执行文件也保留在备份目录，供回退使用。
- 新 Go 已启动，7/7 项目完成同步；健康检查、API 新字段与排序、前端名称和中文简介展示均验证通过。
- 验证通过：Go race/vet、真实 PostgreSQL 与隔离 Redis 集成测试、全新临时 schema 重复 init/seed 和空表同步、前端类型检查与生产构建。

## 高 Star 项目导入记录（2026-10-31）

- 通过 Go 导入命令搜索 `stars:>=10000 fork:false is:public`，按 Star 数降序取 1000 个不同仓库，并逐仓库获取完整详情；搜索接口仅用于发现，不用于替代完整元数据。
- 新增 993 个，更新原有 7 个，失败 0 个，projects 合计 1000 条，表结构仍为 32 列、goose 版本仍为 4。
- 实际入库 Star 范围 34547–557783，保留其中 25 个归档项目；包含 Linux、Vue、Kubernetes、VS Code、TensorFlow、PyTorch、Go 等项目。
- 新项目 category 为“未分类”，description 为空，github_description 为原始简介；原有 7 条记录的 id、github_id、description、category 不变。categories 原有四条分类保持不变，运行时增加“未分类”。
- 1000 条记录均已逐项核对全部 26 个 GitHub 字段与获取详情一致，包含订阅人数、作者、许可证、HTTPS/SSH 克隆地址。无重复 GitHub ID，所有项目均有成功同步时间。
- API 返回 1000 条、unavailable=false，前端渲染 1000 个项目，排序与原有显示调整保持正常。
- 备份位于 backend/.local/backups/gitdaily-before-high-stars-import-20261031-210009.dump；检查点与结果位于 backend/.local/import-high-stars，summary.json 和 verification.json 保存本次统计及核验结果，均不提交到 Git。
