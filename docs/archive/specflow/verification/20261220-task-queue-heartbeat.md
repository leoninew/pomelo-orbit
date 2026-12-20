# Verification: 队列心跳短租约引擎与崩溃自愈（20261220-task-queue-heartbeat）

最后修改时间: 2026-12-20 12:20:00

- **审查状态**: Accepted
- **验收人**: `@产品`（Lead，`0SJ0T41HW03P3`）
- **基线**: `develop` @ `e6047d1f`
- **关联文档**:
  - Intent: [20261220-task-queue-heartbeat.md](../intent/20261220-task-queue-heartbeat.md)
  - Plan: [20261220-task-queue-heartbeat.md](../plan/20261220-task-queue-heartbeat.md)
  - Tasks: [T01-backend-task-queue-heartbeat.md](../task/20261220-task-queue-heartbeat/T01-backend-task-queue-heartbeat.md) (`0SK6FAC0G03EP`), [T02-lead-review-and-gates.md](../task/20261220-task-queue-heartbeat/T02-lead-review-and-gates.md) (`0SK6FG19M00MT`)

## 一、逐文件 Diff 审查结论
1. **Schema 迁移 `000071_task_queue_heartbeat`（sqlite / mysql / postgres + `sql/schema/mysql.sql`）**：
   - 三方言字段类型（`DATETIME` / `DATETIME(3)` / `TIMESTAMP`；`TEXT` / `VARCHAR(64|26)`）、存量运行行 `heartbeat_at`/`lease_expires_at` 回填、3 个复合索引 `idx_background_task_{claim,lease,entity}` 及 `.down.sql` 可逆清理全部核验一致；未改动 `000001`–`000070`。
2. **SQLC 与 `taskrepo` / `sqlcommon`**：
   - `sqlcommon.IsUniqueViolation` 统一覆盖 `SQLITE_CONSTRAINT_PRIMARYKEY`，`taskrepo` 已移除直接 `modernc.org/sqlite` 导入。
   - `ClaimNext` 剥离轮询期毒丸清理，写入 `heartbeat_at`/`lease_expires_at` 并清空 `available_at`；`RenewLease` 严格按 `(id, status='running', locked_by, attempts)` 栅栏更新，0 行返回 `ErrStateConflict`；`Fail` 对可重试任务写入有界指数退避 `min(5s << (attempts-1), 60s)`（`shift >= 4` 防溢出）；新增 `ReapExpired` 与 `PruneCompleted`。
   - `dispatch` 入队统一填充 `entity_type`（`deployment`/`pipeline_run`）与 `entity_id`。
3. **Worker 心跳与配置解耦**：
   - `configs/config.yaml` 更新 `lease_duration: 30s`、`heartbeat_interval: 10s`；`Config.Validate` 强制 `0 < heartbeat_interval < lease_duration` 并移除过时的 `lease_duration > execution_timeout` 强耦合。
   - `worker.Worker` 启动先执行 `reapExpired`，独立 Sweeper 按周期执行 `ReapExpired`（`heartbeatInterval`）与 `PruneCompleted`（`1h`，保留 7 天）；任务运行期启动心跳协程，遇 `ErrStateConflict` 或连续续约失败超过 `leaseDeadline` 立即取消 `taskCtx`，并在 `Complete`/`Fail` 前严格等待 `<-hbDone` 避免并发竞态。
4. **Deployment 崩溃自愈对齐 `pipeline_run`**：
   - `worker/handler/deployment` 透传 `item.Attempts` 至 `ExecuteApplication{Deploy,Restart,Stop}`；`execution_control.go` 当 `BeginDeployment == false` 且 `current.Status == running && attempt > 1` 时返回 `errDeploymentInterrupted`（不重放外部副作用），经 `finishDeploymentBounded` 原子落库 `deployment=faulted`（`"Previous deployment execution was interrupted; deploy again"`）并同步收敛 `service.status`。

## 二、Lead 独立复跑全量门禁结果

| 门禁 | 命令 | 结果 |
| --- | --- | --- |
| 静态检查与格式 | `task check`（`vue-tsc` + `eslint` + `prettier --check` + `golangci-lint`） | **PASS**（`0 issues.`，54s） |
| 全量 Go 单测 | `go test -p 4 -count=1 ./cmd/... ./internal/... ./sql` | **PASS**（全绿，43s） |
| 全量前端零警告单测 | `Set-Location web; corepack pnpm test --reporter=default --silent=false --no-color` | **PASS**（**171 files / 551 tests**，**0 warnings**，15.41s） |
| 空白/补丁规范 | `git diff --check` | **PASS**（exit 0） |

## 三、遗留风险与后续模块
- 真实 MySQL / PostgreSQL 外部实例上的 `000071` 上下行迁移需在集成环境冒烟（本机单测已完整覆盖 SQLite 迁移链路与 SQLC 参数契约）。
- **验收结论**：**Accepted**，准予单模块提交至 `develop` 后推进模块 2（`20261220-uow-application-boundary`）。
