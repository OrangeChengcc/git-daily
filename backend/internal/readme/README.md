# README 与项目详情

先执行 `make db-migrate`，迁移 00012 创建 README 文本、摘要、外链和任务四张表；00017 创建 `project_readme_renders` 保存预渲染 HTML。

`GET /api/v1/projects/{owner}/{repo}` 返回 `project` 和可空的 `readme`。路径接受稳定项目 ID 和当前 GitHub 路径，不区分大小写；未知项目返回 404，数据库故障返回 503。README 尚未同步时返回 null，不伪造项目内容。接口不再返回 README AI 总结字段。

详情页由 Next.js 服务端通过 `API_BASE_URL` 请求 Go，读取不经过项目列表缓存，也不触发渲染、GitHub 或 AI。README 在同步时由 Go 使用 Goldmark（GFM）转换成 HTML，再通过 Bluemonday 白名单清理脚本、事件属性、iframe、内联 SVG 和不安全 URL，保留表格、任务列表、折叠内容及图片、视频。前端直接展示 `readme.html`，不再包含 Markdown 解析依赖，也不向客户端组件传递原文。

HTML 作为片段存 PostgreSQL，不生成本地 `.html` 文件，不需要对象存储。渲染记录保存正文哈希、来源 URL（包含 commit 和 README 路径）、渲染器版本与时间；详情查询只返回全部匹配的结果，等待回填时 `html` 为 null。原始 Markdown 继续保留在 `readme.content`，供重新渲染和兼容 API 使用。

图片、动图和视频仍由浏览器直接请求 HTTPS 外链，本站不代理和下载媒体；图片设置懒加载，视频保留播放控件且不预加载。相对链接在生成 HTML 时按 README 所在目录解析，根路径按仓库根目录解析，媒体地址固定到真实 commit。标题与自定义锚点带 `user-content-` 前缀；外链带 `noopener noreferrer`，移除未校验的 srcset。

升级后运行 `make render-readmes`，从数据库已有原文回填 HTML，不请求 GitHub 或 AI；服务启动和周期任务也会先回填缺失或渲染版本过期的结果。修改渲染规则时递增 `rendererVersion`。新 README 的原文、HTML 和媒体在同一事务保存；回填发布时锁定并核对当前哈希、来源，拒绝覆盖更新后的快照。正文不变但 commit 改变时也更新 HTML 链接和 fetched_at。

同步器先解析默认分支最新的真实 commit，再按该 commit 获取 README。README API 的 `sha` 是 blob 标识，不能用作媒体文件的版本。源码链接固定到 commit；相对文件链接按 README 所在目录解析，`/assets/...` 按仓库根目录解析。尚未同步的项目优先按 Star 数获取；同步随服务启动执行，后续间隔由 `SYNC_INTERVAL` 控制。

README AI 总结、任务创建/处理及向项目简介发布的代码已移除。已有项目简介保留；00018 删除历史摘要表和任务表，README 同步和 HTML 回填不修改项目简介。基于 GitHub description 的中文简介生成尚未接入，也不再读取 AI 配置。

00019 新增独立的 `project_readme_sync_state` 表，预留下一次检查时间、最近成功检查时间和连续失败次数。迁移创建空表，当前同步器尚未读写该表，七天交错同步后续接入；现有同步行为不变。

验证：

```sh
cd backend
# 使用独立临时 schema，不写入现有项目或用户数据。
TEST_DATABASE_URL=postgres://... go test ./internal/readme -run TestProjectDetailPostgresIntegration -v
```

渲染与 URL 安全测试：`cd backend && go test ./internal/readme -run TestRenderHTML -v`。同一 PostgreSQL 配置下运行 `go test -race ./internal/readme -run 'Test.*PostgresIntegration' -v` 可验证迁移、回填、幂等、过期渲染拒绝发布、commit 更新、已有简介保留、废弃摘要表移除及迁移回滚/重新升级。
