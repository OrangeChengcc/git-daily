# GitHub 集成

客户端读取仓库元数据，设置请求超时与 GitHub API 版本，校验必要字段，处理空值。失败返回可控错误，不记录 Token，不跟随重定向。请求凭据由 Go 配置模块读取。

仓库元数据支持按稳定数字 ID 获取，并核对返回 ID；改名或转移后返回最新 full_name。按路径获取遇到 301 时，仅接受同一配置 API 源、同一 API 前缀下的 /repositories/{正整数 ID}，重新构造数字 ID 请求；拒绝跨源、其他路径、查询参数与再次重定向，不把 Token 转发到 Location 指定的任意地址。

trending.go 获取 GitHub Trending 官方网页对应周期的前 15 项，保留网页排序及增长量。网页请求不携带 API Token，可单独配置代理；标记缺失、重复项目或周期不匹配时拒绝替换已有榜单。

## 进程内共享暂停（00032）

`pause.go` 的 `Pause` 使用互斥锁保存暂停截止时间，并发更新只延长、不缩短；缺失或已过期的 RetryAt 回退到一分钟。`interfaces.go` 的 `SyncPause` 是业务依赖契约。`app.configureGitHubPause` 创建一个实例，通过 `UsePause` 注入后台 GitHub 客户端及资料、README、Trending、Top100 四个同步服务。各模块在批次开始检查，客户端在每个 HTTP 请求前也会检查，包括 README 内部的多次请求；任何模块遇到限流都会延长同一暂停。已发出的请求允许结束，未处理任务释放回队列，限流不计为单项目失败。

00032 删除 github_api_sync_control 和 readme_sync_control，暂停不再存数据库。进程重启后为空；不同进程、CLI 和实例互不共享。用户 OAuth 的 Star/收藏、DeepSeek、Embedding 不接入这份后台 GitHub 暂停。任务到期、失败次数等仍保存在 project_tasks。Down 只恢复两张空暂停状态表，不恢复原暂停时间。

`pause_test.go` 覆盖并发与截止时间不缩短；`../app/pause_integration_test.go` 使用隔离 schema 和本地 GitHub 模拟服务验证四模块共享暂停及状态重建。

本机已于 2026-11-07 应用 00032 并重启新版后端；移除两张暂停表前后，12 张保留表的行数与内容摘要一致，包含全部项目与任务状态。备份为 `backend/.local/backups/gitdaily-before-00032-20261107-122254.dump`，同名 JSON 和旧后端程序供恢复使用，核验记录为 `backend/.local/schema-00032-record.json`。全量隔离数据库竞态测试、go vet、readiness、项目列表与详情 HTTP 检查通过，测试未调用真实上游 API。
