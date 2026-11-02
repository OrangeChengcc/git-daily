# GitHub Star 最小权限实测

验证时间：2026-11-02（Asia/Shanghai）。使用真实 GitHub API，版本 `2026-03-10`，无 OAuth `public_repo` 授权。

## 结论与适用范围

在本次账户和仓库组合中，GitHub App 用户令牌与细粒度 PAT 都能读取第三方仓库的 Star 状态，但只有明确纳入仓库授权范围的自有仓库通过了添加、取消 Star 的往返验证。两种令牌对 `spf13/cobra` 和 `octocat/Hello-World` 的 PUT 均返回 403。

因此，当前不能把“细粒度 PAT + Starring 写权限”当作任意公开仓库双向同步的可用替代方案。证据指向目标仓库的授权范围，而非用户令牌失效、误用安装令牌或整个 Starring 写权限未生效。该结论是当前环境的实测结果，不等于 GitHub 对所有 App、账户或后续 API 行为的保证。若需要平台层面的正式解释，可向 GitHub Support 提交下列请求 ID；本次没有发送支持请求。

GitHub 官方明确将 GitHub App 用户访问令牌与细粒度 PAT 列为 Star/Unstar 接口支持的令牌类型，要求同时具有 `Starring: write` 和 `Metadata: read`。这说明接口支持这类令牌，不表示这些令牌自动获得任意目标仓库的写入授权。

## GitHub App 核查

- App：`gitdaily-for-github`，App ID `5574711`。
- `/apps/gitdaily-for-github` 返回的权限只有 `metadata: read`、`starring: write`。
- 本地使用 `ghu_` 类型用户访问令牌，不是 `ghs_` 安装令牌；令牌未过期。
- 使用当前 App 的 Client ID/Secret 调用令牌检查接口返回 200，确认令牌属于当前 App 和登录用户。
- GitHub 的用户授权详情明确显示“View and manage your starred repositories”。
- 安装未暂停，仓库访问方式为 selected，只安装到 `OrangeChengcc/git-daily`，没有扩大安装范围或增加代码权限。
- 对该自有仓库执行 GET 404 → PUT 204 → GET 204 → DELETE 204 → GET 404，验证写权限有效并恢复初始未 Star 状态。

## 细粒度 PAT 对照

创建独立测试令牌，资源所有者为当前用户，过期时间为次日；没有使用或修改已有 PAT。

| 配置 | 自有仓库 `OrangeChengcc/git-daily` | 第三方 `spf13/cobra` | 第三方 `octocat/Hello-World` |
| --- | --- | --- | --- |
| GitHub App：Starring write，Metadata read，安装到自有仓库 | 添加/取消均 204，读回状态正确 | 读取 204，幂等添加 403 | 读取未 Star 状态 404，添加 403 |
| PAT：Starring write，Public repositories，无显式仓库权限 | 未 Star 时取消返回 404；未据此推断具备写权限 | 读取 204，幂等添加 403 | 读取未 Star 状态 404，添加 403 |
| 同一 PAT：Starring write，Metadata read，仅选择自有仓库 | 添加/取消均 204，读回状态正确 | 读取 204，幂等添加 403 | 读取未 Star 状态 404，添加 403 |

两个第三方仓库分别覆盖“已经 Star”和“尚未 Star”的情况，均没有成功改变远端状态。没有取消已有第三方 Star，以免无法恢复原始 Star 时间。

本次没有对失败请求增加 Contents、Administration、其他仓库权限或 OAuth scope。临时 PAT 在验证后删除，并通过 `/user` 返回 401 确认失效；本地临时明文文件也已删除。原 GitHub App 授权和已有 PAT 保留。测试用自有仓库恢复为原始未 Star 状态。

## 可供支持排查的请求

下列 ID 不含令牌或密钥。所有 Star 写请求的 `X-Accepted-GitHub-Permissions` 都是 `starring=write,metadata=read`。

| 令牌与操作 | 状态 | GitHub Request ID |
| --- | --- | --- |
| App，PUT 自有仓库 | 204 | `4759:3DB0F2:E410E9:1557884:6AE8476C` |
| App，DELETE 自有仓库 | 204 | `4759:3DB0F2:E4150B:1557EE7:6AE8476D` |
| App，PUT spf13/cobra | 403，Resource not accessible by integration | `4759:3DB0F2:E40E2A:1557434:6AE8476B` |
| App，PUT octocat/Hello-World | 403，同上 | `4759:3DB0F2:E41AC8:15587C8:6AE84770` |
| PAT（补齐 Metadata），PUT 自有仓库 | 204 | `0FF3:37DB9A:E23A19:1554205:6AE84896` |
| PAT（补齐 Metadata），DELETE 自有仓库 | 204 | `0FF3:37DB9A:E23E95:15548C3:6AE84898` |
| PAT（补齐 Metadata），PUT spf13/cobra | 403，Resource not accessible by personal access token | `0FF3:37DB9A:E2362A:1553BD4:6AE84895` |
| PAT（补齐 Metadata），PUT octocat/Hello-World | 403，同上 | `0FF3:37DB9A:E243E8:155510D:6AE8489A` |

## 当前产品选择（OAuth 切换前的历史记录）

当时的选择是继续使用 GitHub App 读取同步；在 GitHub 完成写操作后再对齐本地，是当时可采用的较小权限方案，跳转交互尚未接入。

OAuth App 的 `public_repo` 是另一个可选方案，但它同时包含公开仓库代码及其他写权限，不能当作 Star 专用权限。当时没有创建 OAuth App、申请该 scope 或切换认证方式；当前代码已按后文方案完成切换，真实凭据授权仍待配置后验证。

## 官方资料

- [添加和取消 Star：支持令牌类型与权限组合](https://docs.github.com/en/rest/activity/starring#star-a-repository-for-the-authenticated-user)
- [GitHub App 用户令牌：用户与 App 资源访问范围的交集](https://docs.github.com/en/apps/creating-github-apps/authenticating-with-a-github-app/generating-a-user-access-token-for-a-github-app)
- [细粒度 PAT：资源所有者、仓库范围与跨所有者写入限制](https://docs.github.com/en/authentication/keeping-your-account-and-data-secure/managing-your-personal-access-tokens)
- [Resource not accessible 错误与所需权限响应头](https://docs.github.com/en/rest/using-the-rest-api/troubleshooting-the-rest-api#resource-not-accessible)
- [OAuth public_repo scope 的实际权限](https://docs.github.com/en/apps/oauth-apps/building-oauth-apps/scopes-for-oauth-apps)

## 再次调研：降低 OAuth 风险的可行设计

本节和上面的实测记录形成于 OAuth App 切换之前；当前实现已经按下述方案接入 OAuth App，但真实 OAuth 凭据授权仍需在 `backend/.env` 中配置后再做线上验证。

2026-11-02 再次检查当前 OAuth scopes、令牌管理 API、OAuth 安全建议与浏览器扩展权限文档。没有找到可将 OAuth `public_repo` 在 GitHub 侧进一步缩为 Star 专用权限、同时满足任意公开仓库双向同步的公开机制。更换 REST/GraphQL、PKCE 或 Device Flow 不会自动缩小令牌权限；此前 GitHub App 和细粒度 PAT 的实测限制仍未解决。没有找到能推翻这次真实请求结果的官方说明；平台对该限制的正式解释仍待 GitHub Support 确认。

一个此前未纳入方案的事实是：当前 GitHub 官方文档支持 OAuth App 使用过期访问令牌。可以通过 App 设置启用，或在单次授权中增加 `offline_access`。GitHub.com 返回的访问令牌有效期为 8 小时，并同时返回可轮换的刷新令牌；授权文档说明刷新令牌会在 6 个月未使用后过期。`offline_access` 控制令牌生命周期，并不会把 `public_repo` 缩成 Star 专用权限。代码层面已接入 OAuth App 的过期令牌和刷新流程；真实 GitHub OAuth App 凭据尚未在当前工作区配置，因此还没有对实际账户做 OAuth 授权回归。

可以考虑两种设计，均不要求每个项目跳转一次：

| 设计 | 用户体验 | 能降低的风险与边界 |
| --- | --- | --- |
| 限时写入会话 | 连接一次后在 8 小时有效期内直接添加/取消 Star；过期后重新连接 | 使用过期访问令牌，收到刷新令牌后不保留；关闭会话时通过 GitHub 撤销令牌。减少长期留存凭据，但有效期内泄露仍可操作用户原本可写的公开仓库，令牌过期也不会撤销此前已实施的操作 |
| 独立 Star 服务 | 刷新令牌轮换维持连接，日常操作无需频繁授权 | OAuth 回调、Client Secret、访问/刷新令牌放在独立服务、独立密钥与存储中；主站只持有内部权限凭据。服务只接受明确的 Star/Unstar 操作和校验后的仓库标识，固定调用 GitHub Star API，不允许任意 URL、路径或 HTTP 方法。主站无法直接取得 GitHub 写令牌，但独立服务或原始令牌泄露时，GitHub 侧仍按 public_repo 授权 |

第二种是工程上的隔离设计建议，不是 GitHub 提供的更窄权限。只把代码拆成模块、放在同一进程或共享密钥的数据库中，不构成上述凭据隔离。仅承诺“不调用代码接口”也不能阻止持有泄露原始令牌的人直接访问 GitHub。

浏览器扩展或本地助手可以改变凭据存放位置，但不会自动消除权限风险。使用 OAuth/PAT 时仍受相同 GitHub 授权约束；若依赖 GitHub 网页登录态和非公开接口，则需要额外网站访问能力、用户安装和兼容维护。Chrome 官方文档说明跨源 `host_permissions` 的 URL 路径会被忽略，因此不能靠把权限路径写成 `/star` 就宣称扩展只有 Star 能力。本轮没有开发或实测这种方案。

官方 OAuth 最佳实践建议网站后端加密令牌、考虑分开存放刷新令牌与访问令牌、使用过期令牌，并使用 OAuth 访问令牌而非要求用户提供 PAT。是否采用上述 OAuth 设计，仍需要用户接受 GitHub 授权页面实际展示的较宽权限；若不能接受原始令牌具备代码写权限，目前不应把它描述成已解决的“安全 Star 专用授权”。

补充资料：

- [OAuth 过期令牌、offline_access 与刷新流程](https://docs.github.com/en/apps/oauth-apps/building-oauth-apps/authorizing-oauth-apps#expiring-access-tokens)
- [OAuth App 安全建议：过期令牌、后端加密与分开保存刷新令牌](https://docs.github.com/en/apps/oauth-apps/building-oauth-apps/best-practices-for-creating-an-oauth-app)
- [OAuth 令牌检查、重置及撤销接口](https://docs.github.com/en/rest/apps/oauth-applications)
- [Chrome 扩展跨源请求与主机权限边界](https://developer.chrome.com/docs/extensions/develop/concepts/network-requests)
