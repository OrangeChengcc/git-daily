# 项目补充内容与标签

00015 将 GitHub 原始数据与应用生成内容分开存储。已有迁移 00001–00014 保持不变。

| 对象 | 职责 |
| --- | --- |
| projects | GitHub 元数据、稳定应用 id、本地同步状态，共 30 列 |
| project_enrichments | 项目中文短介绍，一项目最多一条，可暂时不存在 |
| tags | 共享标签词典，包含稳定 slug、展示名称、aliases、display_order |
| project_tags | 项目与标签的多对多关系，主键为 project_id / tag_id，source 区分 manual、ai、legacy |
| project_catalog | 统一读取视图，合并项目、可选简介和按 display_order / slug 排序的标签名称数组 |

`project_enrichments` 保存 description、generated_at、generator_version、source_hash 和 updated_at。source_hash 是生成输入的 SHA-256；历史 README 摘要生成的简介保留原有内容哈希与提示词版本。旧精选简介无法确认生成来源时，三个生成元数据字段均保持 NULL，不把迁移时间伪装成生成时间。

迁移保留所有非空简介，保留有效分类及其项目关联；“未分类”不作为标签迁入。四个历史分类采用 ai / developer-tools / design / productivity，其余分类采用 legacy- 加名称 MD5 的稳定 slug，原展示名保留。新数据库不预置分类或标签。

原 GitHub topics 继续保存在 projects.topics，应用标签独立管理。项目删除时级联删除补充内容和标签关联，保留共享标签词典；项目重新导入、GitHub 改名或同步不会覆盖补充内容和标签。

README AI 总结及向项目简介发布的流程已移除。已有 project_enrichments 内容和来源信息保留，README 同步、HTML 回填不会改写项目简介。00018 删除历史 project_readme_summaries / project_readme_summary_jobs 表；已有项目简介及生成来源独立保存，不受删除影响。基于 GitHub description 的中文简介生成尚未接入。

API 保持平铺结构，description 来自独立表，tags 为标签名称数组；缺少简介返回空字符串，缺少标签返回 []。旧 category 兼容返回第一个标签或“未分类”，categories 兼容返回标签词典名称列表，二者均在 OpenAPI 标为 deprecated。收藏筛选匹配全部应用标签。标签别名已具备存储结构；搜索页目前仍使用本地示例，本次不接入真实全文/语义搜索或别名扩展。

## 升级与恢复

1. 先构建新 Go 并通过隔离 schema 的迁移与集成测试。
2. 停止旧 Go 写入，使用 pg_dump -Fc 备份整个数据库，保存迁移前项目及关联数据摘要。
3. 运行 make db-migrate。00015 在 goose 事务中短暂锁定 projects / categories，超时自动回滚，不使用 DROP CASCADE。
4. 校验全部项目元数据、原中文简介、有效标签关联、用户收藏及 README/搜索数据均保留，运行 make db-seed 检查初始化兼容性。
5. 启动新 Go；项目缓存改用 gitdaily:projects:v5:，官网榜单缓存改用 gitdaily:trending:official:v2:，避免读取旧结构，不清空共享 Redis。

Down 恢复旧简介列和单分类列。若任一项目已经有多个标签，Down 主动失败并回滚，避免只选一个标签而丢失其他关联。旧结构无法保存标签别名、来源和简介生成元数据；完整恢复应使用迁移前备份并回退应用版本。

验证：设置 TEST_DATABASE_URL 后运行 Go 测试；数据库测试只写临时 schema。涉及缓存的测试另使用隔离 Redis。覆盖旧分类与简介回填、生成来源、空关联、多标签读取、重复升级、降级保护、外键级联、重新导入保留应用内容和 README 更新保留已有简介。

## 本机执行记录（2026-11-03）

已将 127.0.0.1:5432 的 gitdaily 数据库从 14 升级到 15。停止旧 Go 后保存完整备份，再迁移并逐项比较：1,045 个项目的全部保留字段、7 条中文简介、4 个标签和 7 条项目标签关联一致，其余 13 张业务表的行数及内容摘要一致。1,038 个原“未分类”项目没有创建标签关联。连续两次 seed 未修改已有数据。

备份：`backend/.local/backups/gitdaily-before-00015-20261103-105803.dump`；同名 JSON 保存数据快照，同名 `-api` 保存旧 Go 可执行文件。核验记录位于 `backend/.local/schema-00015-record.json`，均不提交 Git。

新 Go 已启动。健康与依赖检查、全部项目简介和标签、7 个原简介项目的详情、三个周期各 15 项 Trending 均通过 HTTP 验证；每日推荐、收藏、Trending 和项目详情页面返回 200。Go race 测试（含临时 PostgreSQL schema 和独立 Redis）、vet、前端类型检查及生产构建通过。
