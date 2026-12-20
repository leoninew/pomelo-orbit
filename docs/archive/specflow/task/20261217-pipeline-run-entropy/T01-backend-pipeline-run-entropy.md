# Task / 任务：T01-backend-pipeline-run-entropy

最后修改时间: 2026-12-17 09:51:00

## Review status / 审查状态

Accepted

## Task metadata / 任务元数据

- **任务 ID / 分配编号**：`T01` / `T01-r1-20261217-0951`
- **频道任务 ID**：`0SJ6JV3EC02YB`
- **执行者**：`后端开发`（`0SJ0T53Y8010Y`）
- **关联文档**：`docs/intent/20261217-pipeline-run-entropy.md`、`docs/plan/20261217-pipeline-run-entropy.md`
- **权威工作区与基线**：`D:/SourceCodes/mywork/pomelo-orbit`，分支 `develop`（基线 `8f8859e8`，**严禁新开分支，严禁 `git commit`/`push`**）

## Write scope / 允许写范围（严格隔离）

- `sql/query/pipeline_run/pipeline_run.sql`（及 `task sqlc` 刷新的 `internal/gen/sqlc/pipeline_run/*`）
- `internal/repository/pipeline_run.go`、`internal/repository/impl/sqlc/pipeline_run/*`
- `internal/application/pipeline_run/*`
- `internal/api/http/handler/pipeline_run/*`
- `internal/infrastructure/runner/pipeline/docker.go`（及对应测试）
- `internal/infrastructure/runner/ssh/pipeline.go`（及对应测试）
- `internal/infrastructure/storage/local/pipelineworkspace/workspace.go`（及对应测试）、`internal/bootstrap/pipeline_workspace.go`（及必要接线调整，仅用于移除死 `ProjectWorkspaceResolver`/`WorkspaceForProject`/`NewWithProjectResolver`）
- `internal/queue/worker/handler/pipeline_run/handler.go`（及对应测试，仅清理死 `ExecutePayload.Variables`）
- 本任务文档 `docs/task/20261217-pipeline-run-entropy/T01-backend-pipeline-run-entropy.md`

**严禁触碰**：`sql/migration/*`、`sql/schema/*`、`proto/*`、`web/src/*`、`internal/api/mcp/orbit/*` 外部契约（如无必要不触碰）、`internal/application/{pipeline,deployment,service,gateway,route,application,environment,project_handover}/*` 及 `D:/SourceCodes/mywork/pomelo-orbit-1216`。

## Scope & requirements / 实施要求（对应 `A01`–`A03`）

1. **A01 — 执行状态机、取消安全与容器/SSH 清理（P0-1 / P0-2）**
   - `execution.go`：执行超时或 `workspaceLocks.Lock` 失败后的 `PipelineRun` 取消检查读取改用有界 `context.WithoutCancel(ctx)`，防止已过期 `ctx` 丢失阶段错误消息并触发 Worker 误重试（保留 `TestExecutionReadFailuresCompleteRunWithBoundedCleanup` 语义）；修复 `defer` 重复调 `failRun`；`pipelineExecutionContext` 消除无 `sync.Once` 的 `close(done)`（改监听 `monitoredCtx.Done()`），杜绝重复 `cancel()` panic。
   - 重领（`Attempt > 1`）遇到 `running` 运行故障化时，同步故障化残留 `running` 的 `pipeline_stage_run`（避免阶段日志流永久轮询）。
   - `executor.go`：`completeStage` 检查 `CompletePipelineStageRun` 的 `updated` 返回值（`!updated` 返回 `false`）；将 `executionCtx` 传入 `forkBuildVersion` 并在分叉前确认 `executionCtx.Err() == nil`；阶段失败尾读日志与 `error_message` 设安全上限（防止全量读入大日志 OOM/拖垮 SFTP 及超 64KB 触发 MySQL `TEXT` 写失败）；成功路径将 `finished := now()` 移至 `saveArtifacts` 之后；补 `e.logger` nil 防护。
   - 本地 `runner/pipeline/docker.go` `RunCommand` 补 `--name` 并在取消时调用 `stopAndRemoveContainer`；`runner/ssh/pipeline.go` 与 `execution.go` 将受监控 `executionCtx` 传播/绑定至 SSH `pipelineWorkspace`，确保取消可中断 SFTP。
   - 完整保留 commit `58bc90d9` 全部取消与工作区安全不变量（`--init`、`docker stop --time 5`、`workspaceLocker`、SSH/本地删除顺序与跨节点校验、`Attempt > 1` 不重放）。

2. **A02 — 契约修复、错误收口、服务端搜索与消除 N+1（P0-3 / P0-4）**
   - `service.go` (`createPipelineRun`)：设置 `run.CreatedAt = time.Now().UTC()`（避免返回 `"0001-01-01T00:00:00Z"`）。
   - `parseOptionalRunTime` 补 `.UTC()`；`repository.go` `ListPipelineRuns` 防超大 `page` 致 `int32` offset 溢出；`DeletePipelineRun` 保留 `runtimeForRun` 返回的 `apperror`（`409 Conflict`/`400 Validation`/`404 NotFound`）不误包为 `500`；`target.go` 收口原始 `errors.New`/`fmt.Errorf` 为合适 `apperror`；`CancelPipelineRun` CAS 失败重读准确状态；`EnsureNoCDConfigurationReferences` 补空 `projectId` 校验。
   - `sql/query/pipeline_run/pipeline_run.sql` 的 `CountPipelineRuns` 与 `ListPipelineRuns` 增加可选 `search_pattern` 过滤（匹配 `pipeline_name`/`repository_name`/`repository_ref`/`id`，严格沿用 `CAST(sqlc.narg(search_pattern) AS CHAR) IS NULL` 跨方言规则），HTTP `GET /api/pipeline-run` 透传 `search` 参数（`dbmodel.SearchPattern`）。
   - `repository.go`：多语句写方法（`CreatePipelineRun`/`DeletePipelineRun`/`CancelPipelineRun`）包裹 `tx.RunInTx(ctx, r.db, ...)` 并补齐唯一/外键错误翻译；复用 `dbmodel.NullTime`；修复 `pipelineRunOutputParams` 将空字符串命令输出 `""` 转为 `NULL` 的问题；统一 `projectId` 参数使用 `requiredArgument`。
   - 消除 N+1 与重复查库：`ListPipelineRuns` 按 `SnapshotId` 缓存复用 `PipelineSnapshot` 与解析结果；`WaitPipelineRun` 轮询轻读主状态、终态/超时后再加载全量详情；`runtimeForRun` 消除双查 `EnvironmentByProject`；`RetryPipelineRun` 消除双次鉴权与双查 `Pipeline`；`createPipelineRun` 消除重复加载 stages/反序列化/写后回查。

3. **A03 — 死代码清理、去除 `stores` 壳层、巨石拆分与测试补齐（P1-1 / P1-2）**
   - 删除零引用 `ListPipelineRunsByPipeline`、导出 `CancelRunningPipelineStageRuns`（保留 SQL 供 `CancelPipelineRun` 内部用）、`ProjectWorkspaceResolver`/`WorkspaceForProject`/`NewWithProjectResolver` 及 `bootstrap/pipeline_workspace.go` 遗留闭包、`ExecutePipelineRunInput.Variables`/`ExecutePayload.Variables`、`ContainerRunner.Run` 无用 `string` 返回值、命令侧 `LogReader.Read`、未使用 `Handler.logger`（保留 `New` 签名）及 154 行 `stores` 壳层。
   - `handler/pipeline_run/mapper.go` 改为指针返回消除 Protobuf 值拷贝（保持 `PipelineRunOutputResp` 省略旧字段 14–16）；按职责拆分 `service.go`（733 行）与 `executor.go`（722 行）。
   - 新增 `internal/api/http/handler/pipeline_run/handler_test.go`；扩展 `pipeline_run/repository_test.go`（非 UTC 日期、`search`、分页溢出、取消/重领故障化、空串输出往返保真、外键级联测试）；补齐 `usecase` 单测覆盖 A01–A02 全部缺陷。

## Mandatory checks / 必跑验证

1. `task sqlc`
2. `go test -tags=unit -count=1 ./internal/application/pipeline_run/...`
3. `go test -count=1 ./internal/application/pipeline_run/... ./internal/repository/impl/sqlc/pipeline_run/... ./internal/api/http/handler/pipeline_run/... ./internal/api/http/handler/task/... ./internal/api/mcp/orbit/... ./internal/infrastructure/runner/pipeline/... ./internal/infrastructure/runner/ssh/... ./internal/infrastructure/storage/local/pipelineworkspace/... ./internal/queue/worker/handler/pipeline_run/... ./internal/infrastructure/database/...`
4. `./bin/golangci-lint run ./internal/repository/... ./internal/application/pipeline_run/... ./internal/api/http/handler/pipeline_run/... ./internal/infrastructure/runner/pipeline/... ./internal/infrastructure/runner/ssh/... ./internal/infrastructure/storage/local/pipelineworkspace/... ./internal/queue/worker/handler/pipeline_run/... ./internal/bootstrap/...`
5. `go build ./cmd/... ./internal/... ./sql`
6. `git diff --check`

## Delivery report / 交付记录（执行者完成后回填）

- 接收记录：`2026-12-17 09:54` 由 `后端开发`（`0SJ0T53Y8010Y`）核对并接收（分配编号 `T01-r1-20261217-0951` / 频道任务 `0SJ6JV3EC02YB`），基于主目录 `D:/SourceCodes/mywork/pomelo-orbit` 分支 `develop` @ `8f8859e8` 开始实施。
- 交付内容（`2026-12-17 10:12`，分配编号 `T01-r1-20261217-0951` / 频道任务 `0SJ6JV3EC02YB`）：
  - **A01（执行状态机、取消安全与容器/SSH 清理）**：
    - `internal/application/pipeline_run/usecase/execution.go`：超时或工作区锁/初始化取消后的 `PipelineRun` 状态读取改用有界 `context.WithoutCancel(ctx)`（`readRunStatus`），完整保留 `TestExecutionReadFailuresCompleteRunWithBoundedCleanup` 语义；通过 `completed` 标记收口终态写路径，消除 `defer` 重复 `failRun`；`pipelineExecutionContext` 改为监听 `monitoredCtx.Done()`，彻底消除重复 `cancel()` panic；重领（`Attempt > 1`）故障化 `running` 运行时经 `pipelinerunrepo.CompletePipelineRun` 同事务同步故障化残留 `running` 的 `pipeline_stage_run`。
    - `internal/application/pipeline_run/usecase/executor.go` + `stage_config.go` + `artifact_collect.go` + `version_fork.go`：`completeStage` 返回并校验 `updated`（`!updated` 视为失败并跳过版本分叉）；`forkBuildVersion` 接收受监控 `executionCtx` 并在开始及事务前双检 `ctx.Err()`；失败阶段改由 `stageLogTee` + 有界 `tailBuffer`（16 KiB）与 UTF-8 安全截断（4 KiB）提取尾日志，无需回读整份日志；成功路径将 `FinishedAt` 移至 `saveArtifacts` 与 `logWriter.Close()` 之后；补全 `e.logger` nil 安全封装。
    - `internal/infrastructure/runner/pipeline/docker.go`：`RunCommand` 为采集容器分配独立 `--name <stage>-collector`，取消时调用 `stopAndRemoveContainer`（`--init`、`docker stop --time 5` 后 `rm --force`）。
    - `internal/infrastructure/runner/ssh/pipeline.go` & `execution.go`：提前创建受监控 `executionCtx` 并透传至 `runtimeForTarget(executionCtx, target)`，通过 `openCancelableSFTP`（`context.AfterFunc` + `sync.OnceFunc`）在取消时立即关闭 SFTP 会话中断挂起操作；完整保留 commit `58bc90d9` 全部安全不变量。
  - **A02（契约修复、错误收口、服务端 `search`、事务与去 N+1）**：
    - `trigger.go` (`createPipelineRun`) 初始化 `run.CreatedAt = time.Now().UTC()`；`query.go` (`parseOptionalRunTime`) 统一 `.UTC()`；`pipelinerunrepo.ListPipelineRuns` 防超大 `page` 溢出返回空列表与真实 `Total`。
    - `service.go` (`DeletePipelineRun`) 经 `apperror.As` 保留 `runtimeForRun` 返回的 `409`/`400`/`404`/`503` 错误码，不再误包 500；`target.go` 原始错误全部收口为 `apperror`；`CancelPipelineRun` CAS 失败后重读准确状态（已删返 404，终态报实际状态）；`EnsureNoCDConfigurationReferences` 补空 `project_id` 校验。
    - `sql/query/pipeline_run/pipeline_run.sql` 的 `CountPipelineRuns`/`ListPipelineRuns` 增加可选 `search_pattern`（匹配 `pipeline_name`/`repository_name`/`repository_ref`/`id`，遵循 `CAST(sqlc.narg(search_pattern) AS CHAR) IS NULL` 跨方言规则），HTTP `GET /api/pipeline-run` 透传 `search`。
    - `pipelinerunrepo/repository.go`：`CreatePipelineRun`/`DeletePipelineRun`/`CancelPipelineRun`/`CompletePipelineRun` 均以 `tx.RunInTx` 包裹并补齐 `ErrDuplicate`/`ErrMissingReference`/`ErrReferenced` 翻译；复用 `dbmodel.NullTime`；`pipelineRunOutputParams` 对 `Value` 改用 `dbmodel.NullString` 保留空串 `""`；统一 `projectId` 为 `requiredArgument`。
    - 去 N+1 与重复查库：`ListPipelineRuns` 按 `SnapshotId` 缓存复用快照与阶段解析；`WaitPipelineRun` 轮询轻读主状态、终态或超时后再加载全量详情；`runtimeForRun` 与 `OpenStageLogStream` 消除重复 `EnvironmentByProject`；`RetryPipelineRun` 消除二次鉴权与双查 `Pipeline`；`createPipelineRun` 单次解析快照阶段并直构返回详情，消除写后回查。
  - **A03（死代码清理、去掉 `stores` 壳层、巨石拆分与测试补齐）**：
    - 删除 `ListPipelineRunsByPipeline`、导出 `CancelRunningPipelineStageRuns`（保留 SQL 供内部使用）、`ProjectWorkspaceResolver`/`WorkspaceForProject`/`NewWithProjectResolver` 与 `bootstrap/pipeline_workspace.go` 遗留闭包、`ExecutePipelineRunInput.Variables`/`ExecutePayload.Variables`、`ContainerRunner.Run` 无用 `string` 返回值、命令侧 `LogReader.Read`、未使用 `Handler.logger`（保留 `New` 签名）及 154 行 `stores`/`pipelineExecutionStore` 壳层。
    - `handler/pipeline_run/mapper.go` 改为指针返回消除 Protobuf 值拷贝（保持 `PipelineRunOutputResp` 省略旧字段 14–16）；`service.go` 拆为 `service.go`/`trigger.go`/`query.go`，`executor.go` 拆为 `executor.go`/`stage_config.go`/`artifact_collect.go`/`version_fork.go`。
    - 新增 `internal/api/http/handler/pipeline_run/handler_test.go` 与 `internal/application/pipeline_run/usecase/entropy_test.go`，扩展 `pipelinerunrepo/repository_test.go`、`execution_integration_test.go`、`docker_test.go`、`ssh/pipeline_test.go`。
  - **实跑验证结果（全部通过）**：
    1. `task sqlc`：通过
    2. `go test -tags=unit -count=1 ./internal/application/pipeline_run/...`：通过（`0.861s`）
    3. `go test -count=1 ./internal/application/pipeline_run/... ./internal/repository/impl/sqlc/pipeline_run/... ./internal/api/http/handler/pipeline_run/... ./internal/api/http/handler/task/... ./internal/api/mcp/orbit/... ./internal/infrastructure/runner/pipeline/... ./internal/infrastructure/runner/ssh/... ./internal/infrastructure/storage/local/pipelineworkspace/... ./internal/queue/worker/handler/pipeline_run/... ./internal/infrastructure/database/...`：全部 11 个包通过
    4. `./bin/golangci-lint run ./internal/repository/... ./internal/application/pipeline_run/... ./internal/api/http/handler/pipeline_run/... ./internal/infrastructure/runner/pipeline/... ./internal/infrastructure/runner/ssh/... ./internal/infrastructure/storage/local/pipelineworkspace/... ./internal/queue/worker/handler/pipeline_run/... ./internal/bootstrap/...`：`0 issues`
    5. `go build ./cmd/... ./internal/... ./sql`：通过
    6. `git diff --check`：通过（无空白/格式问题，0 残留死符号，未改动禁区文件，未执行 `git commit`/`push`）
