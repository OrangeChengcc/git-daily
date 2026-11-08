# 从开发电脑运行只读压测

安装 k6 后，在仓库根目录运行。请求经过公网 HTTPS；脚本声明 gzip，模拟正常客户端传输。每个虚拟用户一轮请求后等待 1 秒。

```sh
mkdir -p backend/.local/loadtest
k6 run -e PROFILE=saved -e VUS=1 -e DURATION=10s \
  -e SUMMARY_PATH=backend/.local/loadtest/saved.json tools/loadtest/read-only.js
```

`PROFILE=saved` 测收藏页面 HTML，`browse` 测推荐页面、推荐接口及收藏页面，`favorites` 测经过身份验证的收藏项目资料接口。后者需要 `SESSION_FILE` 指向本地受保护的 JSON 文件，结构为 `token`、`expectedFavorites`、`projectIds`。会话应短期有效，测试结束后撤销，不能提交到 Git。`BASE_URL` 可指定独立测试环境。

依次用 5、10、20 个 VU，每档 20～30 秒，上一档没有错误且服务器资源正常后再提高。错误率达到 1% 或 P95 超过 5 秒会提前停止；业务内容检查失败也会使测试失败。不要并发运行多个档位。

脚本仅 GET，不包含 OAuth 授权、Star 写入、GitHub 同步、访问量写入或模型搜索。它不会执行页面 JavaScript，不表示浏览器完成绘制的耗时。`saved` 的 HTML 耗时、`favorites` 的资料读取耗时以及真实浏览器体验应分别判断。

结果保留请求数、请求率、P95、错误率、传输量和收藏 HTML 解压后的字符数。接收数据包括 HTTP/TLS 开销；虚拟用户数不等于网站同时在线人数，也不能将短时测试结果外推为最大容量。测试时另行观察服务器 CPU、内存、网络传输和 PostgreSQL 活跃连接。

容量探索时，先跑一档单用户内容校验，再逐档提高 VU，并在临界档位持续运行。可设置 `DAILY_DATE=YYYY-MM-DD` 固定推荐数据日期，避免跨日发布改变工作负载；会话文件的可选字段 `dailyProject` 可以指定推荐项目全名，验证推荐 HTML 确实包含数据。`browse` 携带会话时会额外读取收藏资料，并校验收藏数量和项目 ID。

分别观察 `daily_html_ms`、`daily_api_ms`、`saved_html_ms` 和 `favorite_projects_ms` 的 P95。各项 P95 不超过 2 秒可作为本项目这类浏览负载的容量参考；脚本内 5 秒阈值用于停止严重退化的测试。每档结束后检查错误率和服务器资源，发现吞吐量停止增长而延迟继续增加时停止加压，再降低负载确认恢复。该负载不下载静态资源，不代表搜索、写入、多账户或长时间稳定性容量。
