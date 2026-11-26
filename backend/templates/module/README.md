# 新增业务模块模板

模板演示按 ID 查询记录，包含应用用例、Gin 入口和 PostgreSQL 适配器。示例表 `example_records` 和路由由使用方按实际业务添加。

在 `backend/` 执行以下命令，将模块骨架生成到尚不存在的目录。

```sh
python3 - <<'PY'
from pathlib import Path

context, module = "personal_library", "bookmarks"
root = Path("templates/module")
target = Path("internal/contexts") / context / module
target.mkdir(parents=True)
for source in root.rglob("*.go.tmpl"):
    destination = target / source.relative_to(root).with_suffix("")
    destination.parent.mkdir(parents=True, exist_ok=True)
    text = source.read_text().replace("__CONTEXT__", context).replace("__MODULE__", module)
    destination.write_text(text)
PY
gofmt -w internal/contexts/personal_library/bookmarks
go test ./internal/contexts/personal_library/bookmarks/...
```

1. 在 `application` 修改用例、消费方端口及输入输出。有业务规则需要单独建模时加入 `domain`，有跨上下文查询需求时定义公开投影。
2. 在 `adapters/postgres` 更新查询和私有行映射，在 `database/schema` 按需添加 Goose 迁移。多步骤原子写入放在同一个事务内。
3. 在 `adapters/http` 定义协议字段、参数转换和错误映射。同步更新 OpenAPI，写接口在 HTTP 边界处理来源和身份。
4. 在 `internal/bootstrap/app.go` 组装适配器与用例，在 `internal/adapters/inbound/http/router.go` 注册 Handler。定时任务通过 `adapters/jobs` 调用单次用例，再在 `internal/bootstrap/jobs.go` 接入生命周期。
5. 添加用例测试和必要的隔离集成测试，运行全量测试以检查包依赖。模块 README 记录用例和适配器的入口。

[后端架构](../../../docs/backend-architecture.md) · [协作约定](../../AGENTS.md)
