# 简历指标测量

本文记录两个简历点的离线测量口径与结果。调度实验写入临时 schema；搜索实验只读本地数据快照。结果不是线上流量统计。

## 调度

Baseline 与 Variant 使用同一套 River worker，只改变队列划分，并保持总 worker 数一致。

### 14 队列吞吐

- Baseline：1 个队列，14 个 worker。
- Variant：14 个队列，每队列 1 个 worker。
- 负载：414 个任务。readme 14 个 × 300ms，metadata 200 个 × 10ms，description 100 个 × 40ms，search 100 个 × 80ms。

| 指标 | 单队列 | 14 队列 | 变化 |
|---|---:|---:|---:|
| 吞吐 | 237.39 jobs/s | 48.85 jobs/s | -79.4% |
| 总耗时 | 1.744s | 8.474s | +385.9% |

各类型 P95 排队等待：

| 类型 | 单队列 | 14 队列 |
|---|---:|---:|
| metadata | 606ms | 3.449s |
| readme | 15.6ms | 3.669s |
| description | 957ms | 4.202s |
| search | 1.539s | 7.968s |

结论：每队列 1 个 worker 是隔离与限流配置，不是吞吐优化配置。该结果不支持“整体吞吐提升 X%”。

### 长任务突发下的短任务等待

- Baseline：1 个队列，4 个 worker。
- Variant：4 个队列，每队列 1 个 worker。
- 负载：4 个 readme × 1s，10 个 metadata × 10ms，20 个 description × 40ms，20 个 search × 80ms。

| 指标 | 单队列 | 4 队列 | 变化 |
|---|---:|---:|---:|
| metadata P95 排队等待 | 1.050s | 138ms | -86.8% |
| 整体吞吐 | 31.46 jobs/s | 13.43 jobs/s | -57.3% |

结论：队列隔离降低短任务等待，但会牺牲长任务吞吐。简历应写“短任务 P95 等待下降”，不要写“整体吞吐提升”。

### 重复入队

两组实验均使用 1000 个唯一任务：

- River 唯一任务键：10 个并发 dispatcher，共 10,000 次插入尝试；实际 1000 行，9000 次重复尝试被跳过，重复行 0。
- 业务入口 `EnqueueDue`：对同一批 1000 个 due metadata 任务重复调度 10 次；实际 `river_job` 1000 行，重复行 0。

重复入队率按“实际重复 job 行数 / 应入队唯一 job 数”计算，结果 **0/1000 = 0%**。

该指标只说明测试窗口内没有重复入队。执行仍是 at-least-once，租约过期后可能重新执行，依赖 `claim_token` fencing 避免重复副作用。

## 搜索

数据快照：3058 个项目，其中 2929 个公开可用；2929 条 `Qwen/Qwen3-Embedding-4B` 向量，流水线 `qwen3-search-v3`。查询集离线构造，不使用线上日志。

查询集 N=150：

- 50 条 Top 项目仓库名，作为精确匹配对照。
- 50 条中文分类查询。
- 50 条英文自然语言改写。

A 组强制走关键词路径，B 组走 hybrid；同一查询集、同一索引快照，关闭查询向量缓存。B 组全部为 hybrid，降级 0 条。

| 查询集 | N | 关键词无结果 | Hybrid 无结果 | 绝对变化 |
|---|---:|---:|---:|---:|
| 全部 | 150 | 13（8.7%） | 0（0.0%） | -8.7pp |
| 精确名称对照 | 50 | 0（0.0%） | 0（0.0%） | 0 |
| 中文语义 | 50 | 4（8.0%） | 0（0.0%） | -8.0pp |
| 英文语义 | 50 | 9（18.0%） | 0（0.0%） | -18.0pp |

“无结果”定义为返回项目数为 0。该指标只衡量是否有结果，不衡量 Top1 相关性；8.7%→0% 不是线上无结果率。

## 简历可用写法

调度：

> 重复入队率 0%（1000 个任务、10 次重复调度，9000 次重复尝试被唯一任务键拦截）；长任务突发时，短任务 P95 排队等待由 1.05s 降至 138ms（-86.8%）。

搜索：

> 离线回放 150 条查询（50 条精确名称、50 条中文语义、50 条英文自然语言），无结果率由 8.7% 降至 0%（N=150；语义子集 N=100 由 13% 降至 0%）。

## 复现

```bash
cd backend
set -a; source .env; set +a
export TEST_DATABASE_URL="$DATABASE_URL"

RESUME_METRICS=1 go test -run TestResumeScheduler -v ./internal/scheduling/projecttasks/adapters/river
RESUME_METRICS=1 go test -run TestResumeDuplicateEnqueue -v ./internal/scheduling/projecttasks/adapters/river
RESUME_METRICS=1 go test -run TestResumeSearchMetrics -v ./internal/contexts/search/application/searchprojects
```

`TEST_DATABASE_URL` 必须指向可丢弃的测试库；调度实验会创建并删除临时 schema。搜索实验只读 `DATABASE_URL`，但会调用配置的 embedding API。
