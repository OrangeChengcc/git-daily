## 用途

关键词 + 语义搜索、索引文档构建、查询向量缓存和搜索任务消费。

## 关键不变量

- 检索文本只使用仓库名、GitHub 原始简介、语言、GitHub Topics 和 README；不读取应用标签或站内中文简介。
- 当前流水线是 `qwen3-search-v3`；更换 Embedding 模型或流水线版本必须同步调整局部 HNSW 索引定义。
- 00035 后启动和每 24h 全量核对当前文本哈希；只有缺失文档、哈希/模型/流水线版本不一致才入队。
- 模型不可用时保留关键词结果；Redis 查询向量缓存故障不阻止查询。
- 发布索引结果前复查租约令牌和源版本；过期任务不能覆盖更新数据。
- 匿名搜索走公共限流；Embedding 日预算只在查询向量缓存未命中时扣除。
- 所有候选与索引源必须是 `visibility=public`。

## 运维命令

```sh
make index-search
```

## 验证入口

`go test -race ./internal/contexts/search/search`；`TEST_DATABASE_URL` 启用隔离 PostgreSQL/pgvector 集成测试，上游模型用本地模拟服务。
