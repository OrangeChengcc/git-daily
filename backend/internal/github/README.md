# GitHub 集成

客户端读取仓库元数据，设置请求超时与 GitHub API 版本，校验必要字段，处理空值。失败返回可控错误，不记录 Token，不跟随重定向。请求凭据由 Go 配置模块读取。

star_history.go 使用官方 stargazers/history 接口（2026-03-10 版本），一次读取最近六周，校验必需字段、每日计数、周总数与排序。缺失或 null 计数不会被默认为零，限流沿用 RateLimitError；仓库详情与搜索保留原有版本。

trending.go 获取 GitHub Trending 官方网页对应周期的前 15 项，保留网页排序及增长量。网页请求不携带 API Token，可单独配置代理；标记缺失、重复项目或周期不匹配时拒绝替换已有榜单。
