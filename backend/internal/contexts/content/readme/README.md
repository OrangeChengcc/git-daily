## 用途

README 抓取、状态管理、安全渲染和项目详情响应。

## 关键不变量

- 每 7 天检查一次；先取默认分支真实 commit，再取该 commit 的 README，保证相对资源版本固定。
- 只有 commit 成功且 README 返回 404 才判定缺失；网络、权限和限流错误不误判为空。
- 正文 SHA-256、来源 URL、commit/path 和 rendererVersion 全部相同才只更新检查状态，不重写原文/HTML。
- Goldmark GFM 生成 HTML，Bluemonday 清洗；脚本、事件、iframe、内联 SVG、危险 URL 和赞助/头像墙内容会被过滤。
- 修改过滤或渲染规则必须递增 `rendererVersion`；发布 HTML 时锁定并校验当前快照，避免覆盖并发同步。
- README 原文完整保存；媒体是 HTTPS 外链，不下载、不代理。
- 00042 删除媒体外链表；00041 在项目转非公开时清理衍生内容并撤销任务租约。

## 运维命令

```sh
make db-migrate
make render-readmes
make sync-readmes
make initialize-readmes
```

README_E2E_ADDR fixture 用于浏览器回归；日常不需要。

## 验证入口

Postgres 集成测试覆盖同步周期、内容幂等、失败退避、共享锁、渲染过滤和 HTTP 详情；浏览器 fixture 只在修改渲染/过滤时手动运行。
