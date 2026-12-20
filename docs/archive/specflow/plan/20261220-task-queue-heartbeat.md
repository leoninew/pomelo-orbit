# Plan: 队列心跳短租约引擎与崩溃自愈（20261220-task-queue-heartbeat）

最后修改时间: 2026-12-20 12:10:00

- **审查状态**: Accepted
- **关联意图**: [20261220-task-queue-heartbeat.md](../intent/20261220-task-queue-heartbeat.md)
- **协作分工**:
  - **T01（`@后端开发` / `0SJ0T53Y8010Y`，Conflua 任务 `0SK6FAC0G03EP`，模型 `antigravity + gemini-helium (high)`）**: Schema `000071`、SQLC、`sqlcommon`、`taskrepo`、`queue/{task,worker,dispatch}`、`config`、`bootstrap`、`deployment` 崩溃自愈及全层单测。
  - **T02（`@产品` / `0SJ0T41HW03P3`，依赖 T01）**: 逐文件审阅真实 diff、独立复跑全量门禁、落盘验证文档并单域提交至 `develop`。

## 技术决策与实施细节（A01–A04）

### A01 — Schema 迁移 `000071_task_queue_heartbeat` 与 SQLC 更新
1. **三方言迁移**（`sql/migration/{sqlite,mysql,postgres}/000071_task_queue_heartbeat.{up,down}.sql`）与 `sql/schema/mysql.sql` 同步更新：
   - 为 `background_task` 新增 5 列：
     - `heartbeat_at`（SQLite `DATETIME`, MySQL `DATETIME(3)`, PG `TIMESTAMP`）
     - `lease_expires_at`（SQLite `DATETIME`, MySQL `DATETIME(3)`, PG `TIMESTAMP`）
     - `available_at`（SQLite `DATETIME`, MySQL `DATETIME(3)`, PG `TIMESTAMP`）
     - `entity_type`（SQLite/PG `TEXT NOT NULL DEFAULT ''`, MySQL `VARCHAR(64) NOT NULL DEFAULT ''`）
     - `entity_id`（SQLite/PG `TEXT NOT NULL DEFAULT ''`, MySQL `VARCHAR(26) NOT NULL DEFAULT ''`）
   - `.up.sql` 回填存量运行行：`UPDATE background_task SET heartbeat_at = COALESCE(locked_at, updated_at), lease_expires_at = updated_at WHERE status = 'running' AND lease_expires_at IS NULL;`
   - 新增 3 个索引：
     - `idx_background_task_claim` on `background_task(status, target_node_id, available_at, created_at, id)`
     - `idx_background_task_lease` on `background_task(status, lease_expires_at)`
     - `idx_background_task_entity` on `background_task(entity_type, entity_id)`
   - `.down.sql` 先删除上述 3 个索引再 `ALTER TABLE background_task DROP COLUMN ...`（按 `000070` 既有风格，确保 SQLite / MySQL / PG 全部可逆）。
2. **`sql/query/task/task.sql` + `task sqlc`**：
   - `EnqueueTask` 写入 `available_at`、`entity_type`、`entity_id`。
   - `TaskToClaim` / `ClaimTask`：
     - pending 条件：`status = sqlc.arg(pending_status) AND attempts < max_attempts AND (available_at IS NULL OR available_at <= sqlc.arg(now))`
     - expired running 条件：`status = sqlc.arg(running_status) AND lease_expires_at IS NOT NULL AND lease_expires_at <= sqlc.arg(now) AND attempts <= max_attempts`
     - `ClaimTask` 同步写入 `heartbeat_at = sqlc.arg(heartbeat_at)`、`lease_expires_at = sqlc.arg(lease_expires_at)`、`available_at = NULL`。
   - 新增 `RenewTaskLease :execrows`：带 `id` + `status = running` + `locked_by` + `attempts` 栅栏更新 `heartbeat_at`、`lease_expires_at`、`updated_at`。
   - `FailExpiredTasks :execrows`：按 `lease_expires_at IS NOT NULL AND lease_expires_at <= sqlc.arg(now) AND attempts > max_attempts` 收割并清空 `locked_by`/`locked_at`/`heartbeat_at`/`lease_expires_at`。
   - `CompleteTask :execrows` 与 `FailTask :execrows`：清空 `heartbeat_at`/`lease_expires_at`；`FailTask` 在重试回 `pending` 分支写入 `available_at = sqlc.arg(retry_available_at)`。
   - 新增 `PruneCompletedTasks :execrows`：清理 `status IN (sqlc.arg(succeeded_status), sqlc.arg(failed_status)) AND finished_at IS NOT NULL AND finished_at < sqlc.arg(cutoff)`。
   - `FindTaskById` 返回新增 5 列。

### A02 — `sqlcommon` 统一、`taskrepo` 与 `tasksvc` / `dispatch`
1. **`internal/repository/impl/sqlcommon/errors.go`**：`IsUniqueViolation` 同时识别 `sqlite3.SQLITE_CONSTRAINT_UNIQUE` 与 `sqlite3.SQLITE_CONSTRAINT_PRIMARYKEY`（补充 `sqlcommon/errors_test.go` 断言）；移除 `internal/repository/impl/sqlc/task/repository.go` 中冗余的 `modernc.org/sqlite` 直接导入与重复 `translateWriteError`。
2. **`internal/repository/impl/sqlc/task/repository.go`**：
   - `Enqueue` 支持写入 `entityType`、`entityId`（规范 trim，默认空串）与 `available_at = now`。
   - `ClaimNext` 改为纯认领事务（不再在每次轮询中执行 `FailExpiredTasks`），写入 `heartbeat_at = attemptNow`、`lease_expires_at = attemptNow.Add(lockTimeout)`。
   - 新增 `RenewLease(ctx, taskId, lockedBy string, attempts int, leaseDuration time.Duration) error`（0 行返回 `repository.ErrStateConflict`）。
   - 新增 `ReapExpired(ctx, nodeId string) (int64, error)` 调用 `FailExpiredTasks`。
   - 新增 `PruneCompleted(ctx, olderThan time.Duration) (int64, error)` 调用 `PruneCompletedTasks`。
   - `Fail` 对可重试任务应用有界指数退避 `retryDelay(attempts) = min(5s << (attempts-1), 60s)` 计算 `retry_available_at`（终态时置 `NULL`）。
3. **`internal/queue/task/{model.go,service.go}` & `internal/queue/dispatch/dispatch.go`**：
   - `Task` 模型补充 `HeartbeatAt *time.Time`、`LeaseExpiresAt *time.Time`、`AvailableAt *time.Time`、`EntityType string`、`EntityId string`。
   - `CreateInput` 补充 `EntityType`、`EntityId`；新增 `EnqueueEntity(ctx, taskType, entityType, entityId, payload)`（或扩展 `EnqueueTyped` 保持内部整洁无兼容层），`PipelineRunDispatcher` 写入 `entity_type="pipeline_run"`/`entity_id=PipelineRunId`，`DeploymentDispatcher` 写入 `entity_type="deployment"`/`entity_id=DeploymentId`。

### A03 — Worker 心跳续约、独立 Sweeper 与配置解耦
1. **`internal/config/config.go` & `configs/config.yaml`**：
   - `WorkerConfig` 新增 `HeartbeatInterval time.Duration`（`mapstructure:"heartbeat_interval" yaml:"heartbeat_interval"`）。
   - `configs/config.yaml` 将 `worker.lease_duration` 调整为 `30s`，新增 `worker.heartbeat_interval: 10s`。
   - `Config.Validate()`：校验 `worker.heartbeat_interval > 0` 且 `worker.heartbeat_interval < worker.lease_duration`；**删除** `worker.lease_duration <= pipeline_run.execution_timeout` 与 `worker.lease_duration <= deployment.execution_timeout` 两条过时耦合校验。
   - 同步更新 `internal/config/{config_test.go,validation_test.go}` 与 `internal/bootstrap/app.go`（透传 `HeartbeatInterval`）。
2. **`internal/queue/worker/worker.go`**：
   - `worker.Repository` 新增 `RenewLease`、`ReapExpired`、`PruneCompleted`。
   - `worker.Config` 新增 `HeartbeatInterval time.Duration`（以及可选 `CompletedRetention time.Duration`，默认 `7 * 24 * time.Hour`；`New` 中未显式设置测试值时校验 `HeartbeatInterval > 0 && HeartbeatInterval < LeaseDuration`）。
   - `Worker.Run(ctx)`：
     - 启动前执行一次 `ReapExpired`，再并行拉起 `concurrency` 个 slot 与 1 个轻量 sweeper 协程（按 `heartbeatInterval` 周期调用 `ReapExpired`，按 `1h` 周期调用 `PruneCompleted`）。
   - `Worker.runOnce(ctx, slot)`：
     - 认领任务后创建可取消子上下文 `taskCtx, cancelTask := context.WithCancel(ctx)`；
     - 启动独立心跳协程按 `heartbeatInterval` 调用 `repo.RenewLease(hbCtx, task.Id, w.workerId, task.Attempts, w.leaseDuration)`：
       - 若返回 `repository.ErrStateConflict`：立即记录错误并调用 `cancelTask()` 阻断脑裂执行；
       - 若连续失败直至超过租约到期时间（`time.Now().After(leaseDeadline)`）：记录错误并调用 `cancelTask()`；
       - 成功后推进本地 `leaseDeadline = now.Add(w.leaseDuration)`。
     - `executeHandler` 返回后先停止并等待心跳协程退出（`stopHeartbeat(); <-heartbeatDone`），再以有界 `WithoutCancel` 上下文调用 `Complete` / `Fail`。

### A04 — Deployment 崩溃自愈对齐 `pipeline_run` 与全层单测
1. **`internal/queue/worker/handler/deployment/handler.go` & `internal/application/deployment/usecase/{service.go,execution_control.go}`**：
   - 将 `item.Attempts` 透传到部署执行（`ExecuteApplicationDeploy`/`Restart`/`Stop` 增 `attempt int` 参数，同步更新 `worker/handler/deployment`、`deployment/usecase` 及测试）。
   - 在 `execution_control.go` 中，当 `BeginDeployment` 返回 `false` 时加载当前 `deployment`：
     - 若 `deployment.Status == status.WorkStatusRunning && attempt > 1`：判定为上次 Worker 崩溃中断的重领恢复，不再跳过，直接返回中断错误交由 `finishDeploymentBounded` 将 `deployment` 落终态 `faulted`（文案 `"Previous deployment execution was interrupted; deploy again"`）并同步收敛 `service.status`（若仍是 `current_deployment_id`）。
     - 否则保持既有 `errDeploymentSkipped` 语义（已取消/已被取代/已终态）。
2. **全层单测**：
   - `internal/repository/impl/sqlcommon/errors_test.go`：验证 `SQLITE_CONSTRAINT_PRIMARYKEY` 识别。
   - `internal/repository/impl/sqlc/task/repository_test.go`：覆盖 `000071` 新列持久化、心跳续约延长租约与防窃取、失锁 `ErrStateConflict`、到期重领、`ReapExpired` 毒丸收割、`Fail` 退避 `available_at` 门禁、`PruneCompleted` 清理。
   - `internal/queue/worker/worker_test.go`：覆盖长任务心跳保活、失锁 `ErrStateConflict` 立即取消 `taskCtx`、连续心跳失败超时取消、Sweeper 定期收割与停机收敛。
   - `internal/queue/dispatch/dispatch_test.go` & `internal/queue/task/service_test.go`：验证 `entity_type`/`entity_id` 写入。
   - `internal/application/deployment/usecase/execution_control_test.go`（或对应单测）& `internal/queue/worker/handler/deployment/handler_test.go`：验证 `attempt > 1` 重领中断部署时正确落 `faulted` 并更新服务态，不重放外部执行。
   - `internal/config/{config_test.go,validation_test.go}`：验证 `lease_duration=30s` / `heartbeat_interval=10s` 新规则与非法 `heartbeat_interval >= lease_duration` 拦截。
