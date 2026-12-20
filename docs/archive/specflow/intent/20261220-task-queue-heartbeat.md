# Intent: 队列心跳短租约引擎与崩溃自愈（20261220-task-queue-heartbeat）

最后修改时间: 2026-12-20 12:10:00

- **审查状态**: Accepted
- **工作区 / 基线**: `D:/SourceCodes/mywork/pomelo-orbit`，分支 `develop` @ `e6047d1f`（工作树干净）
- **背景与核心问题**:
  1. **Worker 崩溃锁死 65 分钟**：`background_task` 缺少租约到期时间与心跳续约机制，配置被迫强约束 `worker.lease_duration (1h5m) > execution_timeout (1h)`。任意 Worker 进程 OOM/崩溃后，正在执行的部署或流水线任务至少僵死 **65 分钟**才能被回收。
  2. **部署任务崩溃重领后永久卡 `running`**：`pipeline_run/usecase/execution.go` 已对 `run.Status == running && attempt > 1` 优雅标记 `faulted`，但 `deployment/usecase/execution_control.go` 既未接收 `attempt`，遇 `BeginDeployment == false` 时直接返回 `errDeploymentSkipped` 跳过收尾，导致 Worker 崩溃后的部署记录**永久停留在 `running`** 且锁住服务状态。
  3. **高频无谓扫描与缺少退避/实体索引**：每个并发槽位每 1s `ClaimNext` 都先执行 `UPDATE FailExpiredTasks`，可重试失败立即回到 `pending` 引发热循环，且终态行永不清理；`background_task` 缺少 `entity_type`/`entity_id` 索引列；`taskrepo` 仍直接导入 `modernc.org/sqlite` 补漏 `SQLITE_CONSTRAINT_PRIMARYKEY`。

## 目标与验收标准
1. **Schema 演进（`000071_task_queue_heartbeat`）**：在 SQLite / MySQL / PostgreSQL 同步为 `background_task` 新增 `heartbeat_at`、`lease_expires_at`、`available_at`、`entity_type`、`entity_id` 及对应复合索引，安全回填存量运行态行并提供可逆 `.down.sql`。
2. **短租约 + 栅栏心跳续约**：默认 `worker.lease_duration = 30s`、`worker.heartbeat_interval = 10s`，彻底解除 `lease_duration > execution_timeout` 的配置耦合；任务运行期间后台协程按 `heartbeat_interval` 带 `(id, status='running', locked_by, attempts)` 栅栏续约；续约遇 `ErrStateConflict`（失锁）或持续续约失败超过租约窗口时，立即取消任务 `ctx` 终止脑裂执行。
3. **独立 Sweeper、退避重试与终态清理**：将过期毒丸收割与终态历史任务清理（默认 7 天保留期）从 `ClaimNext` 热路径抽离为 `Worker.Run` 内的独立轻量 Sweeper（启动先跑一次 + 周期执行）；可重试 `FailTask` 写入指数退避 `available_at`（如 `5s * 2^(attempts-1)`，上限 `60s`）。
4. **Deployment 崩溃自愈对齐 `pipeline_run`**：将 `task.Attempts` 传入部署执行器；当 `BeginDeployment` 返回 `false` 且当前部署仍处于 `running` 且 `attempt > 1` 时，自动将其标记 `faulted`（提示上次执行被中断）并同步收敛 `service.status`（防止重放外部副作用且杜绝永久卡死）。
5. **实体元信息与 `sqlcommon` 统一**：`dispatch` 入队时填充 `entity_type`（`deployment` / `pipeline_run`）与 `entity_id`；将 `SQLITE_CONSTRAINT_PRIMARYKEY` 收敛进 `sqlcommon.IsUniqueViolation`，移除 `taskrepo` 对 `modernc.org/sqlite` 的直接导入。

## 控制边界与保护不变量
- 严格保留 `000067_environment_multi_access` 的 `target_node_id` 按节点访问绑定语义（本模块不改动环境访问路由不变量）。
- 严格保留 `attempts <= max_attempts` 的单次崩溃自愈重领语义（`max_attempts=1` 时崩溃后允许第 2 次自愈认领把中断实体标 `faulted`，若第 2 次也崩溃则 `attempts > max_attempts` 由 Sweeper 立即标 `failed`）。
- 严格保持三方言（SQLite / MySQL / PostgreSQL）迁移与 SQLC 查询兼容，不动历史迁移 `000001`–`000070`。
- 不引入任何外部队列中间件，不触碰前端 `web/` 与 `proto/`。
