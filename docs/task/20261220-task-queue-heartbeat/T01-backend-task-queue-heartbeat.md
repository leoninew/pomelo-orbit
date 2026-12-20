# Task T01: 队列心跳短租约引擎与崩溃自愈（Schema `000071`）

最后修改时间: 2026-12-20 12:10:00

- **状态**: Accepted
- **负责人**: `@后端开发` (`0SJ0T53Y8010Y`)
- **Conflua 任务 ID**: `0SK6FAC0G03EP`
- **分配编号**: `M1-T01-r1-20261220-1210`
- **计划参考**: [20261220-task-queue-heartbeat.md](../../plan/20261220-task-queue-heartbeat.md)

## 写文件范围（严格边界，禁止触碰 `web/`、`proto/`、历史迁移 `000001`–`000070`）
- `sql/migration/{sqlite,mysql,postgres}/000071_task_queue_heartbeat.{up,down}.sql`（新增）
- `sql/schema/mysql.sql`（同步 `background_task` 5 列）
- `sql/query/task/task.sql` 及 `task sqlc` 生成的 `internal/gen/sqlc/task/**`
- `internal/repository/impl/sqlcommon/{errors.go,errors_test.go}`
- `internal/repository/impl/sqlc/task/{repository.go,repository_test.go}`
- `internal/queue/task/**`
- `internal/queue/dispatch/**`
- `internal/queue/worker/**`
- `internal/application/deployment/usecase/{service.go,deployment_execution.go,execution_control.go,*_test.go}`（透传 `attempt` 与 `attempt > 1` 崩溃自愈）
- `internal/config/{config.go,config_test.go,validation_test.go}`、`configs/config.yaml`
- `internal/bootstrap/{app.go,*_test.go}`（透传 `HeartbeatInterval`）
- 如测试夹具因 `WorkerConfig.HeartbeatInterval` 或 `ExecuteApplication*` 新签名受影响，仅同步更新对应测试文件
- 本任务文档交付回填：`docs/task/20261220-task-queue-heartbeat/T01-backend-task-queue-heartbeat.md`

## 明确禁止修改
- `web/`、`proto/`、`sql/migration/**/000001_*`–`000070_*`、`docs/intent/`、`docs/plan/`、`docs/verification/`
- 不要新开 git 分支，不要 `git commit` 或 `git push`
- 不改动 `000067_environment_multi_access` 的 `target_node_id` 节点路由不变量
- 不添加兼容层或新旧逻辑并存（例如移除过时的 `lease_duration > execution_timeout` 校验，直接采用心跳短租约设计）

## 实施清单（A01–A04）
详见 [20261220-task-queue-heartbeat.md](../../plan/20261220-task-queue-heartbeat.md)：
1. **A01**：三方言 `000071_task_queue_heartbeat.{up,down}.sql` + `sql/schema/mysql.sql` + `sql/query/task/task.sql` + 运行 `task sqlc`。
2. **A02**：`sqlcommon.IsUniqueViolation` 纳入 `SQLITE_CONSTRAINT_PRIMARYKEY` 并清理 `taskrepo` 直接依赖；`taskrepo` 实现 `RenewLease`、`ReapExpired`、`PruneCompleted`、`Fail` 指数退避 `available_at` 与纯认领 `ClaimNext`；`tasksvc`/`dispatch` 写入 `entity_type`/`entity_id`。
3. **A03**：`WorkerConfig` 新增 `HeartbeatInterval`（`configs/config.yaml` 设为 `lease_duration: 30s`、`heartbeat_interval: 10s`），解除 `lease_duration > execution_timeout` 耦合；`worker.Worker` 新增独立 Sweeper 协程 + 运行期栅栏心跳续约协程（遇 `ErrStateConflict` 或超租约持续续约失败立即取消 `taskCtx`，并在 `Complete`/`Fail` 前严格等待心跳退出）。
4. **A04**：将 `item.Attempts` 透传至 `deployment` 执行层，`BeginDeployment == false` 且 `deployment.Status == running && attempt > 1` 时优雅落 `faulted` 并收敛 `service.status`（不重放外部副作用）；补齐上述 6 组单测。

## 必跑自验命令
1. `task sqlc`
2. `task check`
3. `go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`
4. `git diff --check`

## 交付记录（由执行者回填）
- **状态**: 已完成自验，保持 `in_progress` 待 `@产品` 验收。
- **基线 / 分配编号**: `develop` @ `e6047d1f` / `M1-T01-r1-20261220-1210` / Conflua 任务 `0SK6FAC0G03EP`
- **关键变更**:
  - **A01（Schema `000071` + SQLC）**: 新增三方言 `000071_task_queue_heartbeat.{up,down}.sql`（为 `background_task` 增加 `heartbeat_at`/`lease_expires_at`/`available_at`/`entity_type`/`entity_id`、存量 `running` 行回填、3 个复合索引 `idx_background_task_{claim,lease,entity}` 及可逆回滚），同步 `sql/schema/mysql.sql`；更新 `sql/query/task/task.sql`（`EnqueueTask`、`TaskToClaim`、`ClaimTask`、`RenewTaskLease :execrows`、`FailExpiredTasks :execrows`、`CompleteTask :execrows`、`FailTask :execrows`、`PruneCompletedTasks :execrows`、`FindTaskById`）并执行 `task sqlc`（其余包 `internal/gen/sqlc/*/models.go` 的 `BackgroundTask` 结构体由 `task sqlc` 自动同步）。
  - **A02（`sqlcommon` + `taskrepo` + `tasksvc`/`dispatch`）**: `sqlcommon.IsUniqueViolation` 纳入 `sqlite3.SQLITE_CONSTRAINT_PRIMARYKEY`，移除 `taskrepo` 对 `modernc.org/sqlite` 的直接导入与冗余 `isUniqueOrPrimaryKeyViolation`；`taskrepo` 实现纯认领 `ClaimNext`、`RenewLease`（0 行返 `repository.ErrStateConflict`）、`ReapExpired`、`PruneCompleted` 及 `Fail` 指数退避 `retryDelay(attempts) = min(5s << (attempts-1), 60s)`；`tasksvc` 增加 `EntityType`/`EntityId` 与 `EnqueueEntity`，`dispatch` 为 `pipeline_run` 与 `deployment` 写入实体标识。
  - **A03（Worker 心跳 + 独立 Sweeper + 配置解耦）**: `configs/config.yaml` 调整 `worker.lease_duration: 30s`、`worker.heartbeat_interval: 10s`；`WorkerConfig` 新增 `HeartbeatInterval`，`Config.Validate` 校验 `0 < heartbeat_interval < lease_duration` 并移除过时的 `lease_duration > {pipeline_run,deployment}.execution_timeout` 耦合校验；`bootstrap/app.go` 在 `RunWorker` 与 `Serve` 透传 `HeartbeatInterval`；`worker.Worker` 启动前先 `ReapExpired` 并运行独立 Sweeper（按 `heartbeatInterval` 周期 `ReapExpired`、按 `1h` 周期 `PruneCompleted`），执行期启用栅栏心跳续约协程（遇 `ErrStateConflict` 或超 `leaseDeadline` 立即取消 `taskCtx`），`Complete`/`Fail` 前严格等待 `stopHB(); <-hbDone`。
  - **A04（Deployment 崩溃自愈 + 单测）**: `worker/handler/deployment` 透传 `item.Attempts` 至 `ExecuteApplication{Deploy,Restart,Stop}`；`execution_control.go` 在 `BeginDeployment == false` 且 `deployment.Status == running && attempt > 1` 时直接以 `errDeploymentInterrupted` 交由 `finishDeploymentBounded` 原子落 `faulted`（文案 `"Previous deployment execution was interrupted; deploy again"`）并收敛 `service.status`，不重放外部副作用；完成 `sqlcommon`、`taskrepo`、`worker`、`tasksvc`、`dispatch`、`worker/handler/deployment`、`deployment/usecase`、`config` 全部单测新增与更新。
- **验证修正**: 首次 `task check` 检出 `staticcheck ST1005`（`errDeploymentInterrupted` 文案首字母大写）；拆分为 `deploymentInterruptedMessage` 常量保留精确落库文案、`errDeploymentInterrupted = errors.New("deployment execution interrupted")`，并复跑通过。
- **实跑证据**:
  - `task sqlc`: exit 0（`./bin/sqlc generate`）
  - `go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`: exit 0（48s，全绿）
  - `task check`: 前端 `typecheck` / `lint` / `format` 及 `golangci-lint config verify` / `fmt --diff` 全部通过；修正 ST1005 后复跑 `./bin/golangci-lint run ./cmd/... ./internal/... ./sql` 输出 `0 issues.`（exit 0）
  - `go test -count=1 ./internal/application/deployment/usecase`: exit 0（`ok ... 0.906s`）
  - `git diff --check`: exit 0（无输出）
- **边界核对**: 未修改 `web/`、`proto/`、历史迁移 `000001`–`000070`、`docs/{intent,plan,verification}/`，未新建分支，未执行 `git commit`/`push`。
