# GitHub 集成

客户端读取仓库元数据，设置请求超时与 GitHub API 版本，校验必要字段，处理空值。失败返回可控错误，不记录 Token，不跟随重定向。请求凭据由 Go 配置模块读取。

仓库元数据支持按稳定数字 ID 获取，并核对返回 ID；改名或转移后返回最新 full_name。按路径获取遇到 301 时，仅接受同一配置 API 源、同一 API 前缀下的 /repositories/{正整数 ID}，重新构造数字 ID 请求；拒绝跨源、其他路径、查询参数与再次重定向，不把 Token 转发到 Location 指定的任意地址。

star_history.go 使用官方 stargazers/history 接口（2026-03-10 版本），一次读取最近六周，校验必需字段、每日计数、周总数与排序。缺失或 null 计数不会被默认为零，限流沿用 RateLimitError；仓库详情与搜索保留原有版本。

trending.go 获取 GitHub Trending 官方网页对应周期的前 15 项，保留网页排序及增长量。网页请求不携带 API Token，可单独配置代理；标记缺失、重复项目或周期不匹配时拒绝替换已有榜单。
