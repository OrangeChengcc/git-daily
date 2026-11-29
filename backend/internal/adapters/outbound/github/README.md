## 用途

GitHub API 客户端、Trending 网页抓取、后台 GitHub 限流暂停。

## 关键不变量

- 仓库元数据优先按稳定数字 ID 获取并核对返回 ID；改名或转移后保留应用 ID。
- 按路径获取遇到 301 时，只接受同源、同 API 前缀的 `/repositories/{正整数 ID}`；不转发 Token 到重定向地址。
- Trending 网页请求不携带 API Token；标记缺失、重复项目或周期不匹配时拒绝替换已有榜单。
- 00032 后暂停只存进程内：资料、README、Trending、Top100 共享一个 `github.Pause`；重启清空，不同进程互不共享。
- 用户 OAuth Star、DeepSeek、Embedding 不接入后台 GitHub 暂停。

## 验证入口

`pause_test.go` 和隔离 schema 集成测试覆盖暂停并发、重定向安全和四模块共享暂停。
