# 后端约定

- 多业务原子写入共用 PostgreSQL 事务；存储锁和复合 SQL 留在 `adapters/postgres`。
- 跨上下文通过消费方端口或 `api` 投影；凭据与令牌操作留在 Identity。
- `adapters/http` 负责协议转换、会话、状态码和输出；`adapters/jobs` 负责时间、取消、等待和启动屏障。
