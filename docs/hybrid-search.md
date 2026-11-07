# 项目混合搜索

搜索页现在读取 Go 接口和真实项目数据。语义检索使用 SiliconFlow `Qwen/Qwen3-Embedding-4B`，项目与查询统一使用 1024 维向量，存入 PostgreSQL pgvector；查询向量额外使用 Qwen3 的英文检索任务说明。当前规模使用精确余弦检索，不引入近似向量索引的召回损失。

## 本机与部署

后端本地 `.env` 配置如下，密钥只在 Go 进程中读取：

```dotenv
EMBEDDING_API_URL=https://api.siliconflow.cn/v1
EMBEDDING_API_KEY=your-key
EMBEDDING_MODEL=Qwen/Qwen3-Embedding-4B
```

应用 `00022_hybrid_search.sql` 前需要安装兼容当前 PostgreSQL 主版本的 pgvector。迁移启用 `public.vector` 扩展并把原 JSON 数组转换为 `vector(1024)`；若迁移账号没有创建扩展的权限，先由数据库管理员执行 `CREATE EXTENSION vector WITH SCHEMA public`。Compose 的数据库镜像改为 `pgvector/pgvector:pg17`。升级前保存数据库备份；已有 JSON 向量若维度不为 1024，迁移会报错并回滚，需先规划旧索引重建。

```sh
make db-migrate
make index-search
make dev-backend
make dev-frontend
```

`make index-search` 提供 30 分钟上限的初次建索引或增量补齐命令。后台服务在密钥配置后每分钟检查索引；无密钥时公开搜索仍可使用关键词检索。模型标识和维度目前固定配套，切换模型需要修改配置校验、维度迁移、流水线版本并重新索引，禁止混用不同向量空间。

## 索引内容与任务

索引读取 `projects` 的仓库名、原始简介、站内简介、语言、GitHub Topics，以及已保存的 README。去除代码块、HTML 标签、链接地址等噪声；README 最多使用清理后前 4500 个字符，总搜索文本限制 6000 个字符。暂不等待 README 抓取，缺失时仍可用元数据生成索引。内容哈希只包含搜索文本，Star、访问量、收藏数变化不会触发重新向量化。归档或禁用项目不参与索引生成与查询。

00030 起索引任务为 `project_tasks` 中每项目一条 search 记录，业务文档仍保存在 `project_search_documents`。内容变更在数据库写入事务中入队，最早约 30 秒后处理并合并连续请求；每批最多 16 项，成功批次间隔一秒。启动及手动 `index-search` 会比对全部当前文本，其余时间只消费到期任务。领取时读取最新输入，哈希、模型和流水线与成功文档相同就跳过 API 调用。

领取租约为 35 分钟，正常退出主动释放，崩溃后超时重领。失败按 1/2/4/8/16/32 分钟重试，保留成功文档。发布事务校验领取令牌及当前内容哈希，失效 worker 无法覆盖结果，处理中收到的新请求会继续排队。任务状态不再保存输入快照；完整状态与运维入口见 [项目统一任务](project-tasks.md)。

## 检索与排序

`GET /api/v1/search?q=...` 接受 1–120 个字符，首尾及重复空白统一处理。无效参数返回 400，数据库错误返回脱敏的 503。成功响应：

```json
{
  "query": "我想做浏览器自动化",
  "mode": "hybrid",
  "degraded": false,
  "indexedProjects": 1025,
  "projects": [
    { "id": "microsoft/playwright", "score": 0.0164, "matchType": "semantic" }
  ]
}
```

上例项目字段仅展示片段；实际返回完整 Project 字段。`indexedProjects` 为当前模型和流水线已索引且可展示的项目数，不是结果总数。

关键词召回结合项目名/仓库名的精确、前缀与子串匹配，简介、GitHub Topics 匹配，以及 PostgreSQL `simple` 全文检索。该词法配置不提供中文分词，中文自然语言主要由语义召回覆盖。向量召回按余弦相似度排序，当前最低相似度 0.52；这是经过样例校验的起始阈值，仍需随着项目和查询样本调整。

两路各取最多 60 项，用加权 RRF 合并：语义权重 1、关键词权重 0.6、常数 60，精确项目名/仓库名额外优先，最终返回最多 20 个去重项目。`score` 是排序值，不是匹配概率。Star 只作为关键词同分候选的辅助排序。前端保持后端顺序，不按站内推荐数重新排列。

用户查询向量按模型、流水线版本和问题的 SHA-256 缓存在 Redis 24 小时；Redis 每次操作最多等待 150 毫秒，故障不阻断搜索。未命中缓存时单个服务最多允许四个并行查询向量请求，查询模型调用最多等待六秒。模型失败、容量已满或索引为空时返回 `mode=keyword, degraded=true` 并显示降级提示。关键词和语义均无匹配时返回空数组，前端展示无结果状态。

## 前端与灵感

浏览器通过 Next.js 同源代理访问 `/api/v1/search`。请求随查询变化取消，迟到响应被忽略；支持同词重搜、清空、失败重试、链接直达与浏览器前进/后退。

搜索页通过 `GET /api/v1/search/inspirations` 读取数据库已上架且在展示时段内的灵感。后台仍未提供 HTTP 管理接口；配置可由数据库维护。浮动坐标和动画保留在前端，20 条默认内容使用各自独立的位置。

## 验证

```sh
cd backend
TEST_DATABASE_URL=postgres://... go test -v ./internal/search
# 隔离 schema，验证真实 pgvector/迁移/任务竞争和 HTTP 输入边界。
go test ./...
go vet ./...
```

另外执行前端 `npm run typecheck`、`npm run build`，用浏览器验证自然语言搜索、精确项目名、无结果、错误重试、清空、数据库灵感点击和历史导航。真实模型样例包括浏览器自动化、自托管知识库和本地大模型；检索范围仅为站内项目库。

00024 移除应用标签后，搜索文档不再含标签和别名。流水线使用 `qwen3-search-v2`；迁移清理原文档、向量与任务，配置模型后由后台重新构建，重建期间使用关键词检索。GitHub Topics 继续参与搜索。
