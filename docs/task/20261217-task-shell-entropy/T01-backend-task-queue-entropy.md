# Task T01: `task` / `queue` 后端熵减与安全加固

- **状态**: Accepted
- **负责人**: `@后端开发` (`0SJ0T53Y8010Y`)
- **Conflua 任务 ID**: `0SJ8JAEA401V4`
- **分配编号**: `T01-r1-20261217-1430`
- **计划参考**: [20261217-task-shell-entropy.md](../../plan/20261217-task-shell-entropy.md)

## 写文件范围（严格边界，禁止触碰前端业务源码 `web/src/views|components|api|router|i18n|stores`）
- 删除：`internal/api/http/routes/task.go`、`internal/api/http/handler/task/**`、`proto/orbit/v1/task/task.proto`、`internal/gen/proto/orbit/v1/task/**`、`web/src/gen/proto/orbit/v1/task/**`（通过 `task proto` 清理并验证生成物）
- `internal/api/http/routes/routes.go` & `internal/api/http/routes/*_test.go`
- `internal/bootstrap/http.go`（仅移除 `applicationServices.TaskService` 与 `routes.Dependencies.TaskService`）、`internal/bootstrap/runtime.go`（`httpServer.Shutdown` 有界超时）
- `internal/common/constant/status.go`（仅删除零引用 `TaskCanceled`）
- `internal/config/config.go` & `internal/config/validation_test.go`（仅补 `worker.lease_duration > deployment.execution_timeout`）
- `sqlc.yaml`（仅在 `task` 段加 `omit_unused_structs: true`）
- `sql/query/task/task.sql` & 生成物 `internal/gen/sqlc/task/**`（运行 `task sqlc`）
- `internal/repository/impl/sqlc/task/{repository.go,repository_test.go}`
- `internal/queue/task/{model.go,service.go,service_test.go}`
- `internal/queue/dispatch/{dispatch.go,dispatch_test.go}`
- `internal/queue/worker/{worker.go,worker_test.go}`
- `internal/queue/worker/handler/deployment/{handler.go,handler_test.go}`
- `internal/queue/worker/handler/pipeline_run/{handler.go,handler_test.go}`
- 本任务文档回填：`docs/task/20261217-task-shell-entropy/T01-backend-task-queue-entropy.md`

## 明确禁止修改
- `sql/migration/`、`sql/schema/`、`web/src/{views,components,api,router,i18n,stores,utils,composables}/`、`docs/intent/`、`docs/plan/`、`docs/verification/`
- 不要新开 git 分支，不要 `git commit` 或 `git push`
- 严禁在 `Worker` 的 `router.Handle` 外层开 DB 事务；保持 `taskrepo.q(ctx)` 沿用调用方 UoW；保持 `pipeline_run` `Attempt > 1` 恢复测试全绿与跨方言 SQL 规范（`sqlc_parameter_test.go`）

## 实施清单（A01–A03）
1. **A01 — 移除未鉴权 `/api/background/*` + Worker 崩溃与停机持久化**：
   - 删除 `routes/task.go`、`handler/task/`、`proto/orbit/v1/task/` 及对应 Go/TS proto 生成物并跑 `task proto`；清理 `routes/routes.go`、`bootstrap/http.go` 无用 `TaskService` 暴露及 `status.go` 死常量 `TaskCanceled`；在 `routes` 单测验证 `/api/background/task` 返回 404。
   - `queue/worker/worker.go`：`executeHandler` 补 `defer recover()` 记录堆栈并返回错误；`Complete`/`Fail` 使用 `context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)`；`Run` 校验 `repo`/`router`/`pollInterval`/`leaseDuration` 并处理 `logger == nil`；`runSlot` 遇 `ctx.Err() != nil` 静默退出。
   - `bootstrap/runtime.go`：`httpServer.Shutdown` 加有界超时（`15 * time.Second`）。
2. **A02 — 租约栅栏、有界重领与毒丸收割 + SQLC/仓储/配置加固**：
   - `sqlc.yaml`（`task` 段加 `omit_unused_structs: true`）与 `sql/query/task/task.sql`：
     - `CompleteTask`/`FailTask` 改 `:execrows` 并加 `AND locked_by = sqlc.arg(locked_by) AND attempts = sqlc.arg(attempts)`；
     - `TaskToClaim`/`ClaimTask` 限制重领为 `(status = pending AND attempts < max_attempts) OR (status = running AND locked_at IS NOT NULL AND locked_at < lock_cutoff AND attempts <= max_attempts)`；
     - 新增 `FailExpiredTasks :execrows` 将 `status = running AND locked_at IS NOT NULL AND locked_at < lock_cutoff AND attempts > max_attempts` 且节点匹配任务收割为 `failed`。
     - 运行 `task sqlc`。
   - `taskrepo/repository.go`：补编译期接口断言；`ClaimNext` 先收割过期毒丸，在 `tx.RunInTx` 内执行 `TaskToClaim` + `ClaimTask`（乐观锁 `rows == 0` 最多重试 3 次）+ 事务内 `FindTaskById`；`Complete`/`Fail` 传 `lockedBy`/`attempts` 并在 `rows == 0` 返 `repository.ErrStateConflict`；`Fail` 对 `error_message` 做 UTF-8 安全 16 KiB 截断；`Enqueue` 翻译唯一/主键冲突为 `repository.ErrDuplicate`；`FindById` 走 `sqlcommon.TranslateError`。
   - `queue/task/service.go`：`Create` 校 `len(input.Id) <= 26`、映射 `ErrDuplicate -> KindConflict`、直接构造返回省去写后回查；`FindById` 校空 `id` 并映射 `ErrNotFound -> KindNotFound`。
   - `queue/worker/handler/{deployment,pipeline_run}/handler.go`：共享 `dispatch` payload 结构并 `strings.TrimSpace` 校验必填字段。
   - `config/config.go`：`Config.Validate()` 补 `c.Worker.LeaseDuration <= c.Deployment.ExecutionTimeout` 校验。
3. **A03 — 全层单测补齐**：
   - 扩展 `taskrepo/repository_test.go`、`queue/task/service_test.go`、`queue/worker/worker_test.go`、`queue/worker/handler/{deployment,pipeline_run}/handler_test.go`、`config/validation_test.go` 与 `routes/*_test.go`。

## 必跑自验命令
1. `task sqlc` & `task proto`
2. `go test -tags=unit -count=1 ./internal/queue/... ./internal/config/...`
3. `go test -count=1 ./internal/queue/... ./internal/repository/impl/sqlc/task/... ./internal/api/http/routes/... ./internal/bootstrap/... ./internal/config/... ./internal/infrastructure/database/... ./internal/application/deployment/... ./internal/application/pipeline_run/...`
4. `./bin/golangci-lint run ./internal/queue/... ./internal/repository/impl/sqlc/task/... ./internal/api/http/routes/... ./internal/bootstrap/... ./internal/config/...`
5. `go build ./cmd/... ./internal/... ./sql` & `git diff --check`

## 交付回填区
### 接收记录
- 接收时间：2026-12-17
- 承接人：`@后端开发` (`0SJ0T53Y8010Y`)
- 分配编号：`T01-r1-20261217-1430` / 频道任务 `0SJ8JAEA401V4`
- 核对基线：`D:/SourceCodes/mywork/pomelo-orbit`，分支 `develop` @ `e5c1248f`（不新开分支，不提交/推送）
- 计划状态：已将频道任务置为 `in_progress`，按 `A01`–`A03` 实施并跑全 5 项必跑自验命令。

### 交付记录与实跑证据
- **交付时间**：2026-12-17
- **改动清单**：
  - **A01 — 移除未鉴权 `/api/background/*` 与 Worker 崩溃/停机加固**：
    - 删除 `internal/api/http/routes/task.go`、`internal/api/http/handler/task/{handler.go,mapper.go,task_mapper_test.go}`、`proto/orbit/v1/task/task.proto`、`internal/gen/proto/orbit/v1/task/task.pb.go`、`web/src/gen/proto/orbit/v1/task/task.ts`（并运行 `task proto` 验证生成物无残留）。
    - 清理 `internal/api/http/routes/routes.go` 与 `internal/bootstrap/http.go` 中不再使用的 `TaskService` 路由暴露（保留 `newApplicationServices` 内部 `taskService` 供 `PipelineRunDispatcher`/`DeploymentDispatcher` 注入）；删除 `internal/common/constant/status.go` 中零引用死常量 `TaskCanceled`。
    - `internal/queue/worker/worker.go`：新增 `executeHandler` `defer recover()` 记录 panic 与堆栈并转为失败错误；`Complete`/`Fail` 改为 `context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)` 并在租约丢失（`repository.ErrStateConflict`）时显式记录告警；`New` 对 `logger == nil` 回落 `slog.Default()`；`Run` 校验 `repo`/`router`/`pollInterval`/`leaseDuration`/`concurrency`；`runSlot` 遇 `ctx.Err() != nil` 静默退出。
    - `internal/bootstrap/runtime.go`：`httpServer.Shutdown` 改为 15 秒有界超时（`httpShutdownTimeout = 15 * time.Second`）。
  - **A02 — 租约栅栏、有界重领、过期毒丸收割与 SQLC/仓储/配置加固**：
    - `sqlc.yaml` 仅在 `task` 段启用 `omit_unused_structs: true`；`sql/query/task/task.sql` 将 `CompleteTask`/`FailTask` 改为 `:execrows` 并附加 `AND locked_by = sqlc.arg(locked_by) AND attempts = sqlc.arg(attempts)`，`TaskToClaim`/`ClaimTask` 约束 `(status = pending AND attempts < max_attempts) OR (status = running AND locked_at IS NOT NULL AND locked_at < lock_cutoff AND attempts <= max_attempts)`（按 `created_at ASC, id ASC` 排序），新增 `FailExpiredTasks :execrows` 收割 `attempts > max_attempts` 过期运行态毒丸；运行 `task sqlc` 刷新 `internal/gen/sqlc/task/**`。
    - `internal/repository/impl/sqlc/task/repository.go`：补编译期断言 `_ tasksvc.Repository = Repository{}` 与 `_ worker.Repository = Repository{}`；`ClaimNext` 在单次 `tx.RunInTx` 内先执行 `FailExpiredTasks` 收割过期毒丸，再执行 `TaskToClaim` + `ClaimTask`（`rows == 0` 最多乐观锁重试 3 次）+ 事务内 `FindTaskById`；`Complete`/`Fail` 接收 `lockedBy`/`attempts` 并在 `rows == 0` 返 `repository.ErrStateConflict`；`Fail` 按 UTF-8 边界安全截断 `error_message` 至 16 KiB；`Enqueue` 翻译唯一/主键冲突为 `repository.ErrDuplicate`；`FindById` 经 `sqlcommon.TranslateError` 映射 `repository.ErrNotFound`。
    - `internal/queue/task/service.go`：`Create` 校验自定义 `len(id) <= 26`、映射 `ErrDuplicate -> ErrTaskAlreadyExists (KindConflict)` 并直接构造返回 `*Task` 省去写后回查；`FindById` 拒绝空 `id` 并映射 `ErrNotFound -> ErrTaskNotFound (KindNotFound)`。
    - `internal/queue/dispatch/dispatch.go` 与 `internal/queue/worker/handler/{deployment,pipeline_run}/handler.go`：导出并复用 `PipelineRunExecutePayload` / `Deployment{Deploy,Restart,Stop}Payload`，并在 handler 内 `strings.TrimSpace` 校验和透传必填 ID。
    - `internal/config/config.go`：`Config.Validate()` 新增 `worker.lease_duration > deployment.execution_timeout` 校验。
  - **A03 — 全层单测补齐**：
    - 扩展 `internal/repository/impl/sqlc/task/repository_test.go`（活跃租约保护、过期有界重领、毒丸收割、租约栅栏 `ErrStateConflict`、`ErrDuplicate`/`ErrNotFound`、16 KiB UTF-8 安全截断、FIFO、`PRAGMA foreign_keys = ON`）。
    - 扩展 `internal/queue/task/service_test.go`、`internal/queue/worker/worker_test.go`、`internal/queue/worker/handler/{deployment,pipeline_run}/handler_test.go`、`internal/config/validation_test.go`，新增 `internal/api/http/routes/routes_test.go` 验证 6 个 `/api/background/*` 路径均返回 404。
- **必跑自验实跑结果**：
  1. `task sqlc; task proto`：exit 0，SQLC 与 Go/TS Proto 生成物刷新无残留。
  2. `go test -tags=unit -count=1 ./internal/queue/... ./internal/config/...`：exit 0，6/6 包全绿（`dispatch`、`task`、`worker`、`handler/deployment`、`handler/pipeline_run`、`config`）。
  3. `go test -count=1 ./internal/queue/... ./internal/repository/impl/sqlc/task/... ./internal/api/http/routes/... ./internal/bootstrap/... ./internal/config/... ./internal/infrastructure/database/... ./internal/application/deployment/... ./internal/application/pipeline_run/...`：exit 0，13/13 测试包全绿（含跨方言 `sqlc_parameter_test.go` 与 `pipeline_run` `Attempt > 1` 恢复测试）。
  4. `./bin/golangci-lint run ./internal/queue/... ./internal/repository/impl/sqlc/task/... ./internal/api/http/routes/... ./internal/bootstrap/... ./internal/config/...`：exit 0，`0 issues.`。
  5. `go build ./cmd/... ./internal/... ./sql` & `git diff --check`：exit 0，无格式/空白告警。
- **任务状态**：频道任务 `0SJ8JAEA401V4` 保持 `in_progress`，已向 `@产品` 定向回报等待验收。
