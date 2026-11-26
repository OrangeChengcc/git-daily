# 搜索页灵感弹幕

`search_inspirations` 保存搜索页漂浮弹幕的运营内容。一条记录对应一个可点击的灵感入口，不关联某个项目：点击后用 `search_query` 搜索项目库。

| 字段 | 类型 | 规则与用途 |
| --- | --- | --- |
| `id` | bigserial | 主键；接口、编辑和前端列表使用的稳定编号 |
| `slug` | text | 唯一内容标识，1–64 个小写字母、数字或连字符，首位为字母；初始化按此去重 |
| `label` | text | 展示文案，1–60 个字符，不能全为空格 |
| `search_query` | text | 点击后提交的搜索词或自然语言需求，1–120 个字符，不能全为空格 |
| `lane` | smallint | 所在行，从 1 开始；当前页面使用 1–4 行 |
| `position` | integer | 行内顺序，从 0 开始；同分按 `id` 升序 |
| `is_highlighted` | boolean | 是否高亮；默认 false |
| `is_enabled` | boolean | 是否上架；默认 true，关闭后不参与展示或随机灵感 |
| `starts_at` | timestamptz | 开始展示时间，包含该时刻；空值表示立即生效 |
| `ends_at` | timestamptz | 停止展示时间，不包含该时刻；空值表示长期展示 |
| `created_at` | timestamptz | 创建时间 |
| `updated_at` | timestamptz | 最近编辑时间，由更新查询写入 |

开始、结束时间同时存在时要求结束晚于开始。时间以绝对时刻保存，编辑端可用 Asia/Shanghai 展示和录入。公开查询只返回已上架且在展示时段内的记录，按 `lane, position, id` 升序；部分索引覆盖上架内容的排序。

文案和搜索词独立，例如 `label = '让浏览器帮我干活'`、`search_query = '浏览器自动化工具'`。不同弹幕可以指向同一搜索词，文案和行内排序均不设唯一约束。动画速度、暂停状态、无缝滚动所需的重复副本继续由前端处理，数据库只保存一份原始内容。

## 迁移与初始化

`00014_search_inspirations.sql` 只创建表、约束和索引；Down 删除该表及弹幕配置。`00002_search_inspirations.sql` 保存现有四行共 20 条弹幕，包括原有搜索词和 4 条高亮配置，按 `slug` 使用 `ON CONFLICT DO NOTHING`。重复执行不会覆盖编辑、排序、排期或上下架状态；永久停用默认内容时应下架，直接删除后再次初始化会补回默认条目。

```sh
make db-migrate
make db-seed
```

`backend/internal/contexts/search/search/adapters/postgres/inspiration_queries.go` 提供公开展示查询，以及供未来管理功能调用的列表、创建、更新和删除查询。公开接口 `GET /api/v1/search/inspirations` 与前端数据源已接入；管理后台及 HTTP 写入接口尚未开放。动画位置由前端配置，内容来自数据库。
