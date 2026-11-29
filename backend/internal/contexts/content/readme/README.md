# README 同步与项目详情

## 文件阅读地图

按“HTTP 输入输出 → 业务流程 → 数据类型与依赖 → 存储实现”的顺序阅读：

| 文件 | 职责 |
| --- | --- |
| `adapters/http/handler.go` | 项目详情与媒体的 HTTP 输入输出、解析与响应转换 |
| `application/service.go` | 业务用例、规则和依赖协调 |
| `application/model.go` | 业务实体、输入和用例结果，不带 JSON/GORM 标签 |
| `application/interfaces.go` | 业务依赖契约；只使用业务类型 |
| `adapters/postgres/repository.go` | 数据库访问、存储类型转换和事务 |
| `adapters/postgres/persistence_model.go` | 私有 GORM 表映射、查询参数与结果投影 |
| `adapters/postgres/queries.go` | 模块私有 SQL/GORM 查询实现 |
| `application/errors.go` | 业务错误分类 |
| `../../../process/projecttasks/adapters/jobs/scheduler.go`、`../../../bootstrap/jobs.go` | 统一调度和通道装配 |

迁移 00017 创建预渲染 HTML 表；00018 移除历史 AI 摘要流程；00019 创建独立同步状态表；00020 接入调度、状态回填、新项目触发器和共享限流暂停。

## 调度

- `README_POLL_INTERVAL=1h`：启动时检查一次，以后每小时处理到期任务。
- `README_CHECK_INTERVAL=168h`：获取成功或明确无 README 后，从本次完成时间起七天再检查。
- `README_BATCH_SIZE=50`：每批最多 50 个，单 worker，以 300ms 间隔发起项目检查。新项目首次获取优先，其余按到期时间和 ID 排序。
- 迁移将已有快照均匀散列到未来七天；未获取项目立即到期。所有项目新增路径（导入、收藏、Trending）由数据库触发器创建首次任务。
- PostgreSQL 使用 `(task_type, next_run_at, project_id)` 索引选择到期任务，不扫描全部项目到 Go 内存。数据库 advisory lock 防止多个实例重复同步。
- 连续前两次失败一小时后重试，第三次起六小时后重试；成功后清零。网络失败保留上次成功内容。
- 00032 起 GitHub 限流由进程内共享 `github.Pause` 记录，资料、README、Trending、Top100 共用；两张 control 表删除。重启清空暂停，不同进程互不共享；到时间后在下一轮调度恢复。

00030 起状态来自 `project_tasks` 的 readme 记录。`last_succeeded_at` 包括正文未变和确认无 README；`last_result=missing` 独立于执行状态，失败时仍保留最近的业务结果。对外 `readmeStatus` 继续使用 `pending / ready / missing / failed`，`failure_count` 记录连续失败次数。详见 [项目统一任务](../../../process/projecttasks/README.md)。

每次先获取默认分支真实 commit，再获取对应 README，通常两个 GitHub 请求，保证相对资源固定在同一版本。只有 commit 获取成功且 README 接口返回 404 才判定没有 README；仓库不存在、无权限、网络错误及限流不会误判为空。

比较正文 SHA-256、来源 URL（commit 与路径）、渲染器版本。全部相同只更新检查状态，不重写原文、HTML 或媒体；变化时在事务中一起发布。原文不变但 commit 变化仍会更新资源链接。失败和缺失都不会删除原始快照；缺失状态会隐藏旧内容与媒体，直到重新获取成功。

## 预渲染与过滤

Go 使用 Goldmark GFM 生成 HTML，通过 Bluemonday 清理脚本、事件、iframe、内联 SVG 和危险 URL，然后过滤展示内容。HTML 片段存 PostgreSQL，不需要对象存储或本地 HTML 文件。原始 Markdown 完整保留，便于重新渲染。

过滤规则采用保守匹配：

- 移除明确的 Sponsors、Backers、Supporters、Support us、Donate、Contributors 及对应中文标题章节，到下一个同级或更高标题结束。
- 移除 contrib.rocks 贡献者图片、OpenCollective 赞助墙、图片形式的赞助入口。
- 移除没有说明文字且至少三个 GitHub/Gravatar 头像组成的独立头像墙。
- 保留技术 Support、Contributing、Acknowledgements、项目 Logo、单个作者头像及正文中的普通链接。非标准赞助标题可能保留，需要以样例扩展规则，避免误删正文。

媒体记录从最终安全 HTML 提取，已过滤头像不会继续出现在媒体接口中。图片、动图和视频由浏览器直接加载 HTTPS 外链，本站不下载或代理。相对链接按 README 路径解析并固定到 commit；图片懒加载，视频保留控件且不预加载，锚点加 `user-content-` 前缀。

`make render-readmes` 从已有原文重新生成当前渲染器版本的 HTML 与媒体，不请求 GitHub。启动及周期任务也先补齐缺失/过期 HTML。修改过滤或渲染规则时递增 `rendererVersion`；发布回填结果时锁定并校验当前快照，避免覆盖并发同步后的内容。

## API 与运维

`GET /api/v1/projects/{owner}/{repo}` 返回项目、可空的 `readme` 和 `readmeStatus`；未知项目 404，数据库故障 503。默认请求保留原始 `content`，包括空正文；`?readme=html` 在 SQL 中跳过原文并从响应中省略 `content`，HTML 尚未回填时仍返回 `html: null`。详情页使用此模式直接读取保存的 HTML，不等待 GitHub 或实时解析 Markdown。确认没有 README 时展示“该项目暂无 README”；等待首次同步与获取失败分别展示对应提示。

```sh
make db-migrate          # 先升级数据库，再启动新后端
make render-readmes     # 已有原文重新过滤，不请求 GitHub
make sync-readmes       # 只处理一批到期项目
make initialize-readmes # 分批获取尚未尝试的项目，最多运行 30 分钟；出错/限流停止，可重复运行
```

3000 个项目稳定轮换时，平均每天约 429 次检查、858 次 GitHub 请求（不含首次获取、重试及其他模块）。首次导入可以执行初始化命令加快回填；否则按每小时 50 个逐批完成。新项目进入队列不代表立即发起网络请求。

## 验证

```sh
cd backend
# 使用独立临时 schema，不写现有项目或用户数据。
TEST_DATABASE_URL=postgres://... go test -race ./internal/contexts/content/readme ./internal/adapters/outbound/github ./cmd/db
```

集成测试覆盖 3000 项目错峰、迁移回滚重升、导入任务、批次上限、七天周期、内容幂等、失败退避、共享锁、进程内共享限流、缺失后恢复、原文保留及 HTTP 详情和媒体返回。过滤测试覆盖标题层级/HTML 包装、技术文档保留与媒体一致性。

浏览器回归可启动隔离数据夹具：

```sh
# 终端一：真实 GitHub 客户端连接本机模拟上游，写入临时 PostgreSQL schema。
cd backend
README_E2E_ADDR=127.0.0.1:18080 TEST_DATABASE_URL=postgres://... \
  go test ./internal/contexts/content/readme/... -run '^TestReadmeBrowserFixture$' -v -timeout 16m
# 终端二：前端构建后指向夹具（API_BASE_URL 同时用于构建时代理和运行时 SSR）。
cd frontend
API_BASE_URL=http://127.0.0.1:18080 npm run build
API_BASE_URL=http://127.0.0.1:18080 ../node_modules/.bin/next start --hostname 127.0.0.1 --port 8767
```

打开 `/projects/demo/ready` 检查 Logo、Support、Contributing、视频控件与赞助/头像墙过滤，打开 `missing / failed / pending` 检查三种空状态。视频为示例外链，只检查控件和不预加载，不验证视频播放。结束后 `curl -X POST http://127.0.0.1:18080/__e2e/stop` 自动清理临时 schema；夹具最长运行 15 分钟。

## 分层阅读入口

`adapters/http/handler.go` 适配详情与媒体 HTTP；`application/service.go` 组织查询，`application/sync_service.go` 处理同步、初始化和重渲染用例，`../../../process/projecttasks/adapters/jobs/scheduler.go` 统一决定启动及周期执行时机。`application/interfaces.go` 定义存储、项目读取与 GitHub 能力，`application/model.go` 与 `application/errors.go` 定义业务结果和错误。`adapters/postgres/repository.go` 负责 GORM、事务、存储锁和行转换，Service 不接触 GORM 或连接池。

统一格式见 [后端架构规范](../../../../../docs/backend-architecture.md)。

## 模块内的模型与查询

README、媒体、渲染和同步状态的私有行类型位于 `adapters/postgres/persistence_model.go`，SQL/GORM 查询位于 `adapters/postgres/queries.go`，业务实体、用例结果位于 `application/model.go`，HTTP 输入输出和转换位于 `adapters/http/handler.go`。

公开读取只返回 visibility=public 的项目；缓存命中也查询当前可见性，数据库故障时不会返回未经验证的旧快照。README/媒体与模型输入同样受此边界约束，迁移 00041 在可见性变更时清理衍生内容并撤销任务租约。
