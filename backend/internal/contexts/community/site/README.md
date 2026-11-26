# GitDaily 站点仓库

## 文件阅读地图

按“HTTP 输入输出 → 业务流程 → 数据类型与依赖 → 存储实现”的顺序阅读：

| 文件 | 职责 |
| --- | --- |
| `adapters/http/handler.go` | 公开仓库 HTTP 查询、共用响应及会话解析接口 |
| `adapters/http/star_handler.go` | 用户 Star 查询、写入、来源校验与 HTTP 错误映射 |
| `application/service.go` | 公开仓库查询、新鲜度与故障回退 |
| `application/star_service.go` | 用户 Star 用例及公开缓存失效 |
| `application/model.go` | 业务实体、输入和用例结果，不带 JSON/GORM 标签 |
| `application/interfaces.go` | 业务依赖契约；只使用业务类型 |
| `adapters/redis/cache.go` | 缓存读写、私有 JSON 格式及业务类型转换 |

公开仓库查询与 Star 查询无额外参数；`adapters/http/handler.go` 定义 Star 写入所校验的来源 Header。该模块不使用数据库，因此没有 Repository、表映射和 SQL 查询文件。

固定仓库为 `OrangeChengcc/git-daily`，浏览器不传仓库或用户 ID。公开信息与用户 Star 状态使用独立接口和凭据，不新增数据库表。

- `GET /api/v1/site/repository`：使用服务端 GitHub Token 读取公开 Star 总数，10 分钟新鲜度。Redis 和进程内均保留成功快照，失败返回旧值并标记 unavailable；没有成功快照才返回 503。
- `GET /api/v1/site/repository/star`：解析现有会话，经 stars.Service 获取用户 OAuth Token，调用 GitHub 单仓库 Star 检查。GitHub 204 映射为 starred=true，404 映射为 false，其他失败不冒充未 Star。响应禁止缓存。
- `PUT /api/v1/site/repository/star`：检查配置的 Origin 并拒绝跨站请求，验证会话后复用 stars.Service.Add 幂等 Star。GitHub 返回 204 后才确认成功，不调用收藏接口或导入项目。

会话失效返回 401/login_required；认证依赖故障返回 503/auth_unavailable；来源拒绝返回 403/origin_rejected；GitHub 授权缺失或撤销返回 409/github_reauthorization_required，权限拒绝返回 409/github_permission_required。GitHub 限流返回 429/github_rate_limited 和向上取整的 Retry-After，其余上游故障为 503/github_unavailable。消息均受控，不返回 Token 或 GitHub 原始响应。

成功 Star 后推进 Redis `gitdaily:site:v1:repository:revision` 并更新本实例原子版本，不删除历史快照。其他实例下一次读取会检查版本；Redis 版本查询不持有状态锁，慢查询不会让其他读者逐个排队。刷新由单个请求执行，缓存和 GitHub I/O 均在状态锁外；刷新等待可随请求取消，刷新请求取消不触发故障冷却；旧请求写回旧版本也不能使其重新变新。Redis 故障时本实例仍会刷新，其他实例最多沿用原 10 分钟新鲜度；缓存失效失败不将真实 Star 成功改成失败。刷新失败保留旧数量，不直接将数量加一。GitHub 的公开计数可能存在传播延迟，后续仍按正常周期刷新。

用户 Token 继续由 auth.TokenStore 加密存储，stars.Service 负责有效期、刷新及权限检查。只在 GitHub 明确拒绝访问令牌时撤销本地 Token；网络、限流与权限不足均不撤销。过期的 Refresh Token 或 GitHub 明确返回无效刷新授权会提示重新连接。全量 Star 收藏同步仍按既有规则运行，后续可能将 GitDaily 同步进用户收藏。

验证命令：`go test -race ./internal/contexts/community/site ./internal/adapters/outbound/github ./internal/contexts/identity/stars/... ./internal/contexts/identity/auth`。设置 TEST_REDIS_ADDR 后额外运行隔离 Redis 键测试，覆盖跨实例缓存失效、旧版本回填和重启回退；不修改真实 GitHub Star。

## 分层阅读入口

公开仓库：`handler.go → service.go → RepositorySource / RepositoryCache`，`adapters/redis/cache.go` 处理 Redis 快照与版本。用户 Star：`star_handler.go → star_service.go → RepositoryStars`，成功后由业务层触发公开缓存失效。`application/interfaces.go` 定义业务依赖，`adapters/http/handler.go` 承载 HTTP 会话解析边界与响应结构，`application/model.go` 保存业务快照。

统一格式见 [后端架构规范](../../../../../docs/backend-architecture.md)。

## 模块内的模型与查询

HTTP 输入、响应结构和转换位于 `adapters/http/handler.go` / `adapters/http/star_handler.go`，身份读取保持在 HTTP 边界；本模块不需要数据库存储模型。
