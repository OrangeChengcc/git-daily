# 新增业务模块模板

模板演示按 ID 读取业务记录。它提供可以编译的分层骨架，不创建数据库表，也不自动注册路由。`example_records` 是示例表，不能直接用于生产查询。

## 使用

在 `backend` 目录执行，使用尚不存在的模块名替换 `bookmarks`：

```sh
python3 - <<'PY'
from pathlib import Path

module = "bookmarks"
target = Path("internal") / module
target.mkdir()  # 已有模块会报错，避免覆盖业务文件
for source in Path("templates/module").glob("*.go.tmpl"):
    destination = target / source.name.removesuffix(".tmpl")
    destination.write_text(source.read_text().replace("__MODULE__", module))
PY
gofmt -w internal/bookmarks
go test ./internal/bookmarks
```

## 落地顺序

1. 按业务修改 `model.go`、`errors.go` 和 `interfaces.go`，在 `service.go` 定义用例。业务模型不带 JSON/GORM 标签，业务实体、输入和结果统一放在 `model.go`，通过类型名区分。模板的 `Record` 需要改成实际业务名称。
2. 添加版本化 Goose 迁移，在本模块的 `persistence_model.go` 定义私有 GORM 存储模型，把 `repository.go` 的示例查询替换为实际实现，并将存储类型转换为业务模型。多步骤原子操作在 Repository 内完成。
3. 更新 OpenAPI，按契约修改 `handler.go` 中的请求和响应 DTO。输入定义、解析、输出定义和业务结果转换统一放在 Handler 文件；复杂数据库查询添加本模块的 `queries.go`。写操作需要来源校验；身份在 HTTP 边界解析，再把用户 ID 传给 Service。
4. 在 `server.Handlers` 增加 Handler，在 `server/router.go` 注册路由和超时。
5. 在 `internal/app/app.go` 依次创建 Repository → Service → Handler，并注入 Router。
6. 如果需要后台任务，添加 `scheduler.go`：只负责循环、等待与取消，调用 Service 的单次方法。在 `app/jobs.go` 注册，并纳入取消和等待退出。CLI 也调用相同单次方法。
7. 添加业务测试、HTTP 契约测试和必要的隔离集成测试。在 `internal/architecture/architecture_test.go` 的模块列表中登记新模块。
8. 添加模块 README，写明业务、接口入口、Service 方法、存储/上游、调度、缓存失效、故障行为和测试命令。

Redis Key 和命令放入 `cache.go` / `store.go`，外部协议放入客户端；Service 通过业务接口调用。文件按需要增加，不要求每个模块都具备全部适配器。

完整规则见 [后端架构规范](../../../docs/backend-architecture.md) 和 [后端协作约定](../../AGENTS.md)。

跨模块协作通过业务接口注入，不导出 GORM 行类型。`platform` 只提供连接与基础设施，业务表、查询与存储测试放在所属模块。

## 固定阅读顺序

`handler.go` → `service.go` → `model.go` → `interfaces.go` → `repository.go` → `persistence_model.go`；Handler 文件同时包含 HTTP 输入输出。

每个 HTTP 模块将请求和响应 DTO 放在 `handler.go`。无 Body 的接口可有 Query、Path、Header 或 Cookie 输入；完全无参数的接口直接调用 Service，不创建空请求结构。Service、Repository、Cache 和 Scheduler 不引用 HTTP DTO；缓存 JSON 私有结构放在对应 `cache.go` / `store.go`，上游协议私有结构放在对应客户端文件，表和查询投影用 `*_persistence_model.go`。
