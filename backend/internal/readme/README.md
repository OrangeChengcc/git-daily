# README 与项目详情

先执行 `make db-migrate`，迁移 00012 创建 README 文本、摘要、外链和任务四张表。

`GET /api/v1/projects/{owner}/{repo}` 返回 `project`、可空的 `readme` 与 `summary`。路径接受稳定项目 ID 和当前 GitHub 路径，不区分大小写；未知项目返回 404，数据库故障返回 503。README 尚未同步时返回 null，不伪造项目内容。摘要只在哈希匹配当前 README 时返回，`ready` 才含文本；不暴露模型配置、令牌或任务错误信息。

详情页由 Next.js 服务端通过 `API_BASE_URL` 请求 Go，读取不经过项目列表缓存，也不触发 AI。README 以 GFM 渲染，清理脚本、事件属性、iframe、内联 SVG 和不安全 URL，保留常见 HTML 与媒体。浏览器直接请求 HTTPS 图片、动图、视频，本站不代理和保存媒体文件；第三方外链失效时可打开 GitHub 原文。

同步器先解析默认分支最新的真实 commit，再按该 commit 获取 README。README API 的 `sha` 是 blob 标识，不能用作媒体文件的版本。源码链接固定到 commit；相对文件链接按 README 所在目录解析，`/assets/...` 按仓库根目录解析。尚未同步的项目优先按 Star 数获取；同步随服务启动执行，后续间隔由 `SYNC_INTERVAL` 控制。

`AI_API_KEY` 未配置时只保存 README 与待处理任务。配置后后台生成摘要，更新 `project_enrichments.description`，同时记录源 README 哈希、生成规则版本和生成时间；当前实现每轮最多处理两个摘要任务。摘要发布在事务内锁定 README 并校验哈希，防止同步期间发布旧版本摘要。页面区分 pending、processing、ready 和 failed，不将 GitHub 原始介绍冒充 AI 总结。

验证：

```sh
cd backend
# 使用独立临时 schema，不写入现有项目或用户数据。
TEST_DATABASE_URL=postgres://... go test ./internal/readme -run TestProjectDetailPostgresIntegration -v
```

```sh
npm run test:detail --workspace=@gitdaily/web
```
