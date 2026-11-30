# DDD + Clean Architecture 目录参考

本文是一套经典 DDD 与 Clean Architecture 结合的目录参考，不代表当前仓库已经采用的结构。落地时按业务复杂度删减，不为空目录或形式分层付出维护成本。

## 两条轴

- DDD 的战略设计决定最外层边界：`Bounded Context`。
- Clean Architecture 决定依赖方向：外层依赖内层，内层不依赖外层。
- 一个 context 内部再按业务用例（Use Case）组织应用层。

```text
Bounded Context
  └── Clean Architecture Layers
        └── Use Cases
```

依赖方向：

```text
Frameworks & Drivers
        ↓
Interface Adapters
        ↓
Application / Use Cases
        ↓
Domain
```

## 目录骨架

以 Go 后端的 `ordering` 上下文为例：

```text
backend/
├── cmd/
│   ├── api/
│   │   └── main.go
│   └── worker/
│       └── main.go
│
├── internal/
│   ├── bootstrap/
│   │   ├── app.go
│   │   ├── http.go
│   │   └── worker.go
│   │
│   ├── contexts/
│   │   └── ordering/
│   │       ├── domain/
│   │       │   ├── aggregates/
│   │       │   │   └── order/
│   │       │   │       ├── order.go
│   │       │   │       ├── order_line.go
│   │       │   │       ├── order_repository.go
│   │       │   │       └── events.go
│   │       │   ├── valueobjects/
│   │       │   ├── services/
│   │       │   ├── policies/
│   │       │   └── errors/
│   │       │
│   │       ├── application/
│   │       │   ├── usecases/
│   │       │   │   ├── placeorder/
│   │       │   │   │   ├── command.go
│   │       │   │   │   ├── handler.go
│   │       │   │   │   ├── result.go
│   │       │   │   │   ├── ports.go
│   │       │   │   │   └── handler_test.go
│   │       │   │   ├── cancelorder/
│   │       │   │   └── confirmorder/
│   │       │   ├── queries/
│   │       │   │   └── getorder/
│   │       │   └── ports/
│   │       │       ├── unit_of_work.go
│   │       │       └── payment_gateway.go
│   │       │
│   │       ├── adapters/
│   │       │   ├── inbound/
│   │       │   │   ├── http/
│   │       │   │   │   ├── handler.go
│   │       │   │   │   ├── request.go
│   │       │   │   │   └── response.go
│   │       │   │   └── events/
│   │       │   │       └── consumer.go
│   │       │   └── outbound/
│   │       │       ├── postgres/
│   │       │       │   ├── order_repository.go
│   │       │       │   ├── order_model.go
│   │       │       │   └── mapper.go
│   │       │       ├── payment/
│   │       │       └── messaging/
│   │       │
│   │       └── contracts/
│   │           ├── order_view.go
│   │           └── order_created.go
│   │
│   ├── shared/
│   │   └── domain/
│   │       ├── money.go
│   │       └── errors.go
│   │
│   └── platform/
│       ├── postgres/
│       ├── redis/
│       ├── http/
│       ├── config/
│       └── telemetry/
│
├── migrations/
└── tests/
    ├── integration/
    └── e2e/
```

Clean Architecture 教科书中的 `Interface Adapters` 和 `Frameworks & Drivers`，在 Go 工程里通常合并为 `adapters/` 与 `platform/`，避免产生只有转发的空层。

## 层职责

### `domain/`

领域模型和不变量，只依赖语言标准库。

- `aggregates/`：聚合根、实体、聚合内值对象、聚合仓储接口、聚合事件。
- `valueobjects/`：跨聚合共享的值对象。
- `services/`：不属于单个实体的领域服务。
- `policies/`：可独立表达的领域策略。
- `errors/`：领域错误。

仓储接口可以放在聚合旁边，例如 `domain/aggregates/order/order_repository.go`。这里只定义契约，不出现 SQL、ORM 或事务实现。

### `application/usecases/`

一个业务用例一个目录。

```text
placeorder/
  command.go
  handler.go
  result.go
  ports.go
  handler_test.go
```

职责是编排：

- 加载和保存聚合
- 控制事务边界
- 调用领域对象
- 调用外部端口
- 发布领域事件
- 返回用例结果

用例层不解析 HTTP，不写 SQL，不依赖 Gin、GORM、Redis、消息队列 SDK。

### `application/queries/`

查询用例可以直接返回读模型，不必经过聚合。

```text
queries/getorder/
  query.go
  handler.go
  result.go
```

查询端口由查询用例定义，适配器负责实现。

### `adapters/inbound/`

处理外部输入，例如 HTTP、gRPC、CLI、消息消费。

- 解析协议
- 把请求转换成用例输入
- 调用用例
- 把结果转换成协议响应

HTTP DTO 只留在 inbound adapter，不进入领域层。

### `adapters/outbound/`

实现用例或领域定义的端口，例如数据库、外部 API、消息发布。

- `postgres/`：仓储实现、持久化模型、映射。
- `payment/`：支付网关实现。
- `messaging/`：事件发布实现。

适配器只能依赖 domain、application 和 platform，不能依赖另一个适配器。

### `contracts/`

当前 context 对外的发布语言，例如跨 context 的只读模型和事件。

其他 context 只能依赖 `contracts/`，不能依赖当前 context 的 `domain/`、`application/` 或 `adapters/`。

### `shared/`

真正跨 context 的共享内核，例如通用 `Money`、`UserID`。共享内核必须小且稳定；它变大后就是新的耦合中心。

### `platform/`

技术基础能力：数据库连接、Redis、HTTP 框架、配置、日志、追踪。平台层不包含业务规则。

### `bootstrap/`

组合根，只负责把具体实现装配到用例和适配器。

```text
postgresOrderRepository -> placeOrderUseCase -> HTTP handler
```

只有组合根知道接口由哪个实现满足。

## 用例粒度

一个用例对应一个业务动作，而不是一个方法、一个 HTTP 端点或一张表。

合适的粒度示例：

- `listprojects`
- `syncproject`
- `importprojects`
- `placeorder`
- `cancelorder`
- `getorder`

避免以下拆法：

- 每个字段或每张表一个用例。
- `getprojectbyid` 和 `getprojectbypath` 拆成两个业务用例，如果用户目标相同。
- 每个用例复制一套 HTTP、Postgres、Redis 适配器。

用例内部使用业务动词命名，不使用 `Service`、`Manager`、`Helper` 这类无法说明行为的词。

## 端口与仓储

端口由消费方定义，接口只包含当前用例真正需要的方法。

- 聚合仓储接口可放在 `domain/aggregates/<aggregate>/`。
- 外部服务、事务、消息发布端口可放在 `application/ports/` 或具体用例的 `ports.go`。
- 查询端口由查询用例定义。
- 适配器实现端口时，可以同时满足多个小接口。

不要为了统一管理而制造覆盖多个用例的大接口；大接口会让测试替身和改动范围一起膨胀。

## 跨 Context 规则

- context 之间不能直接依赖对方的 domain、application 或 adapters。
- 跨 context 调用只通过对方 `contracts/` 或领域事件。
- 共享内核只放真正稳定、无业务歧义的概念。
- 两个 context 对同一概念有不同含义时，各自建模，不强行共享。

## 请求调用链

```text
POST /orders
  ↓
adapters/inbound/http
  ↓
application/usecases/placeorder
  ↓
domain/aggregates/order
  ↓
domain/aggregates/order/order_repository.go
  ↑
adapters/outbound/postgres/order_repository.go
```

外部服务通过端口反转依赖：

```text
placeorder
  ↓
application/ports.PaymentGateway
  ↑
adapters/outbound/payment/stripe_gateway.go
```

## 测试边界

- `domain/`：纯领域规则单元测试。
- `application/usecases/`：使用假端口测试业务编排和失败路径。
- `adapters/`：数据库、外部 API、协议转换的集成测试。
- `tests/integration/`：跨 context 的业务链路。
- `tests/e2e/`：真实进程和外部依赖的端到端测试。

测试穿过用例端口和公开契约，不依赖内部实现细节。

## 常见反模式

- 所有业务共用一个全局 `domain/`，失去 context 边界。
- 每个 context 都机械创建空的 `domain/`、`services/`、`repositories/`。
- 用例层直接依赖 HTTP 框架、ORM 或 Redis 客户端。
- 一个适配器依赖另一个适配器。
- 为每个用例复制一套数据库访问和 HTTP DTO。
- 把 `shared/` 或 `contracts/` 变成新的公共垃圾场。
- 没有复杂不变量却强行引入 Aggregate、Domain Event、Specification。
- 目录按技术层平均切开，却看不出任何业务用例。

## 落地顺序

宽重构使用 expand–contract：

1. 先选一个 context 作为样板。
2. 把 application 拆成用例目录，保持外部行为不变。
3. 收紧端口，删除跨用例的大接口。
4. 把跨 context 的共享模型移到 `contracts/`。
5. 修正 adapter 之间的依赖。
6. 更新架构检查，最后删除旧目录。

这套结构的目标是让业务用例、依赖方向和测试边界一眼可见；目录数量本身不是目标。
