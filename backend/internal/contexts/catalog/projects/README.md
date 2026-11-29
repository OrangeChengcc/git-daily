## 用途

项目资料读取、批量同步、导入，以及公开项目详情的资料来源。

## 关键不变量

- 资料每天检查一次，成功后 24h 再查；README 七天一次，两套计划独立。
- 连续前两次失败 1h 后重试，第三次起 6h 后重试；404/无权限不自动删除项目。
- 仓库改名或转移时按 GitHub 数字 ID 获取，保留应用 ID、收藏和中文简介；不同数字 ID 的仓库不能覆盖已有项目。
- 00032 后 GitHub 暂停存进程内，资料、README、Trending、Top100 共享；重启清空。
- 超过 1000 项的导入按 Star 区间递归拆分；checkpoint 保存搜索结果、详情和 summary，重跑复用。
- 00031 后简介存 `projects.description`，00033 后无 `project_catalog` 视图；GitHub 原生 Topics 保留。
- 公开读取只返回 `visibility=public`；缓存命中也查当前可见性，数据库故障时不用旧快照冒充公开数据。
- 00041 在项目转非公开时清理 README、简介和搜索衍生内容并撤销任务租约。

## 运维命令

```sh
make sync
cd backend && go run ./cmd/import-projects -limit 3000 -query 'is:public fork:true' \
  -skip-existing -workers 3 -request-interval 300ms \
  -checkpoint .local/import-top3000-20261104
```

## 验证入口

`adapters/postgres/repository_integration_test.go` 覆盖迁移、仓库转移、缓存失效、导入和并发；相关 README/favorites 集成测试覆盖跨模块协作。
