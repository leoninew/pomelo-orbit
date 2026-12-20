# Intent / 意图：pipeline-run-entropy

最后修改时间: 2026-12-17 09:51:00

## Review status / 审查状态

Accepted

## Background and goals / 背景与目标

- 完成 `artifact`、`environment`、`route`、`gateway`、`service`、`application`、`pipeline`、`deployment` 八个领域的熵减收口后，本轮切入剩余体量最大的 CI 执行核心域 **`pipeline_run`**（后端 23 文件 / 3,466 行，前端 4 文件 / 1,225 行，共 4,691 行）。
- 基于真实源码逐文件审计，本轮旨在根治后端执行超时/取消/重领竞态、容器与 SSH SFTP 取消泄露、`created_at` 零值、非 UTC 过滤、`DeletePipelineRun` 误吞 409/400 为 500、超大 `page` 溢出、N+1 查库与重复鉴权、缺失服务端 `search` 过滤，以及死代码/154 行 `stores` 壳层/两大 700+ 行巨石文件与测试缺口；同时根治前端 `PipelineRunDetail.vue` 轮询卸载泄漏、SSE watcher 顺序竞态、快照失败无限 Loading、客户端搜索触发整页重拉、冷加载与切项目残留、`PipelineRunPage.vue` 假分页搜索与竞态，并拆解 842 行巨石页、清理硬编码中文与死 i18n 键、补齐轻量零警告单测。

## Scope / 范围

- **纳入本轮（P0 + P1）**：
  - **P0-1（后端：执行超时、重领、取消与失败日志尾读修复）**：
    - `execution.go:30,105,124-134`：执行超时或锁取消后的 `PipelineRun` 状态检查读取改用有界 `context.WithoutCancel(ctx)`，防止已过期 `ctx` 吞掉阶段错误消息并触发 Worker 误重试；避免 `defer` 重复调 `failRun`。
    - `execution.go:44-47` + SQL/仓储：Worker 崩溃重领（`Attempt > 1`）将 `running` 主运行置 `faulted` 时，同步将残留 `running` 的 `pipeline_stage_run` 置为 `faulted`，防止阶段日志流永久轮询。
    - `executor.go:69-71,193-198,314-319`：`completeStage` 检查 `CompletePipelineStageRun` 的 `updated` 返回值（`!updated` 返回 `false`），并将 `executionCtx` 传入 `forkBuildVersion` 且在分叉前确认 `executionCtx.Err() == nil`，防止为已取消运行创建 CD 分叉版本。
    - `executor.go:167-189`：阶段失败尾读日志与 `error_message` 设安全上限（防止全量读入大日志 OOM/拖垮 SFTP 及超 64KB 触发 MySQL `TEXT` 写失败）；成功路径将 `finished := now()` 移至 `saveArtifacts` 之后。
  - **P0-2（后端：容器/SSH 取消泄露与 `CancelFunc` 安全性）**：
    - `internal/infrastructure/runner/pipeline/docker.go:252-312`：本地 `DockerRunner.RunCommand` 补 `--name` 并在 `ctx.Err() != nil` 时调用 `stopAndRemoveContainer`，消除收集器孤儿容器泄漏。
    - `internal/infrastructure/runner/ssh/pipeline.go:52` 与 `execution.go:76,100`：将受取消监控的 `executionCtx` 传入/绑定到 SSH `pipelineWorkspace`，确保取消时可中断挂起 SFTP 操作。
    - `execution.go:148-177`：`pipelineExecutionContext` 消除无 `sync.Once` 的 `close(done)`（改监听 `monitoredCtx.Done()`），杜绝重复调 `cancel()` panic。
  - **P0-3（后端：`created_at` 零值、UTC 过滤、删错码、分页溢出、事务与服务端 `search`）**：
    - `service.go:325,347`：`createPipelineRun` 为 `run` 设置 `CreatedAt`（UTC），修复 `TriggerPipeline`/`RetryPipelineRun` 返回 `"0001-01-01T00:00:00Z"`。
    - `service.go:680-689`：`parseOptionalRunTime` 补 `.UTC()`；`repository.go:36` 防超大 `page` 致 `int32` offset 溢出。
    - `service.go:395-398` + `target.go`：`DeletePipelineRun` 保留 `runtimeForRun` 返回的 `apperror`（`409 Conflict`/`400 Validation`/`404 NotFound`），不误包为 `500 Internal`；`target.go` 收口原始 `errors.New`/`fmt.Errorf` 为合适 `apperror`；`service.go:460-462` 取消 CAS 失败重读当前状态或返回准确冲突提示；`service.go:169` 补 `projectId == ""` 校验；`executor.go` 补 `logger` nil 防护；`repository.go` 多语句写方法（`CreatePipelineRun`/`DeletePipelineRun`/`CancelPipelineRun`）使用 `tx.RunInTx` 并补齐唯一/外键错误翻译。
    - `sql/query/pipeline_run/pipeline_run.sql` + `repository` + `usecase` + `handler/pipeline_run`：`GET /api/pipeline-run` 补齐可选 `search` 查询参数（过滤 `pipeline_name`/`repository_name`/`repository_ref`/`id`，沿用 `dbmodel.SearchPattern` 与 `CAST(sqlc.narg(...) AS CHAR) IS NULL` 约定）。
  - **P0-4（后端：消除 N+1 与重复鉴权/查库）**：
    - `ListPipelineRuns` (`service.go:350-377,636-679`)：单次请求内按 `SnapshotId` 缓存复用 `PipelineSnapshot`（及已解析 `stages`），减少重复查库与 JSON 反序列化。
    - `WaitPipelineRun` (`wait.go:30-48`)：轮询仅查主运行状态，到达终态或超时后再加载全量详情。
    - `target.go:157,161`：消除每次 `runtimeForRun` 双查 `EnvironmentByProject`。
    - `RetryPipelineRun` (`service.go:229,233,267`)：消除双次 `ensureProjectMembership` 与双查 `Pipeline`。
    - `createPipelineRun` (`service.go:285-347`)：消除重复加载 stages/反序列化/写后回查 `PipelineSnapshot` 与 `VersionBinding`。
  - **P0-5（前端：`PipelineRunDetail.vue` 轮询卸载泄漏、SSE 竞态与无限 Loading 修复）**：
    - `startPolling`：先中止旧 `pollAbort`、使用递增 generation + 绑定 `(projectId, runId)` + `onUnmounted` 守卫；首轮延迟后再拉取避免与 `init()` 重复并发；`pipelineRunApi.{list,get,listOutputs}` 支持可选 `config?: AxiosRequestConfig`（透传 `AbortSignal`）；遇 401/403/404 终态错误停止轮询。
    - SSE watcher 竞态：`stageLogResource` 校验 `run.value?.id === runId.value && currentStageRunResp.value.pipeline_run_id === runId.value`，切路由/切项目前同步清空抽屉与状态；补 `projectStore.activeProjectId` 监听，冷加载无项目静默等待不误踢回 `/pipeline-run`；`resetState` 完整清空搜索词、视图模式与弹窗/错误状态。
    - `fetchRun`/`fetchSnapshot`/`fetchOutputs` 补递增请求序号与卸载守卫；`fetchSnapshot` 与 `fetchOutputs` 失败展示错误状态而非无限 `<AppLoadingState>` 或静默空白；客户端搜索（`handleStageSearch`/`handleArtifactSearch`/`handleOutputSearch`）仅更新过滤词，不再触发重拉。
    - `handleCancel` 直接消费接口返回的 `PipelineRunResp` 并 `stopPolling()`，不再重调 `fetchRun()` 闪白；Busy 弹窗阻止 Esc/遮罩关闭并在关闭时清错；`faulted` 时 Retry/Delete 互斥禁用；Retry/Cancel/Delete 补切路由/卸载守卫；`handleDelete` 仅在 API 成功后停止轮询、关抽屉并跳转。
  - **P0-6（前端：`PipelineRunPage.vue` 竞态、冷加载与服务端搜索对齐）**：
    - `fetchRuns`/`handleDelete` 补递增序号、卸载与 `activeProjectId` 守卫，修复切项目残留删除弹窗、冷加载误弹 `selectProjectRequired` toast、重复 `router.replace` 及错误态残留 `<ListPagination>`。
    - 对齐后端 `GET /api/pipeline-run?search=...`，`pipelineRunApi.list` 传入 `search`，移除仅过滤当页 20 条的假客户端过滤。
  - **P1-1（后端：死代码清理、去掉 154 行 `stores` 壳层、消除值拷贝与拆分巨石）**：
    - 删除零引用 `ListPipelineRunsByPipeline`、导出 `CancelRunningPipelineStageRuns`（保留 SQL 供 `CancelPipelineRun` 内部用）、`ProjectWorkspaceResolver`/`WorkspaceForProject`/`NewWithProjectResolver` 及 `bootstrap/pipeline_workspace.go` 遗留闭包、`ExecutePipelineRunInput.Variables`/`ExecutePayload.Variables`、`ContainerRunner.Run` 无用 `string` 返回值、命令侧 `LogReader.Read`、未使用 `Handler.logger`（保留 `New` 签名）。
    - 删除 154 行 `stores` 转发壳层，向 `Service`/`ExecutionService` 直接注入所需窄仓储接口；`handler/pipeline_run/mapper.go` 改为指针返回消除 Protobuf 值拷贝；`repository.go` 复用 `dbmodel.NullTime` 并修复空字符串命令输出被转 `NULL`（保留空串往返保真）；按职责拆分 `service.go`（733 行）与 `executor.go`（722 行）。
  - **P1-2（后端：测试补齐）**：
    - 新增 `internal/api/http/handler/pipeline_run/handler_test.go`；扩展 `pipeline_run/repository_test.go`（含非 UTC 日期、`search`、分页溢出、取消/重领故障化与开启外键级联测试）；补齐 `usecase` 对 P0-1~P0-4 全部缺陷的单测。
  - **P1-3（前端：拆解 842 行巨石页、i18n 清理与轻量零警告单测）**：
    - 拆解 `PipelineRunDetail.vue` 为纯工具模块（如 `pipelineRunDetail.ts`）+ 确认弹窗/阶段/产出子组件；清理 `PipelineRunPage`/`PipelineRunDetail`/`artifactOutput.ts` 硬编码中文及 `zh-CN`/`en-US` 死键，修正 `pipelineRun.detailTitle` 文案、`<code>` 12px 规范、相对路径导入与按钮 `type="button"`。
    - 新增 `PipelineRunPage.test.ts`、`PipelineRunDetail.test.ts` 并补全 `pipeline_run.test.ts`（覆盖全部 7 个 API 方法与 `search`/`signal`），保持 `artifactOutput.test.ts` 全绿且全量零警告。
- **明确不做（控制边界）**：
  - 严禁修改 `sql/migration/`、`sql/schema/`、`proto/orbit/v1/pipeline_run/*.proto`、`web/src/gen/*`、`web/src/components/ui/`、`web/src/router/`、`web/src/views/{home,pipeline,repository,artifact}/` 及 `D:/SourceCodes/mywork/pomelo-orbit-1216`。
  - 保留全部活契约：10 条 HTTP 路由与 `PipelineRunExecuteTaskReq`、`MutatingUnitOfWork` 跳过 `"/api/pipeline-run/:run_id"`、`PipelineRunOutputResp` 省略旧字段 14–16、MCP `ci_run_tools` 11 项接口、`PipelineRunActivityReader`、`EnsureNoCDConfigurationReferences`、`?repository_id=` URL 契约、`pipelineRunApi` 对 `Home`/`PipelineRunDialog` 的向后兼容，以及 commit `58bc90d9` 全部取消与工作区安全不变量（`--init`、`docker stop --time 5`、`workspaceLocker`、SSH/本地删除顺序与跨节点校验、`Attempt > 1` 不重放）。
  - 不加兼容层与别名兜底；不新开分支，未经授权不执行 `git commit` / `git push`，不启停开发服务器。

## Acceptance criteria / 验收标准

- A01：修复执行超时后过期 `ctx` 读状态丢错/误重试、重领 `Attempt > 1` 残留 `running` 阶段、取消竞态误创建 CD 分叉版本、阶段失败日志有界尾读与 `error_message` 截断、`finished_at` 移至 `saveArtifacts` 后、本地 `RunCommand` 容器泄漏、SSH `pipelineWorkspace` 取消传播与 `pipelineExecutionContext` 重复取消安全；单测覆盖且完整保留 `58bc90d9` 安全不变量。
- A02：修复 `TriggerPipeline`/`RetryPipelineRun` `created_at` 零值、`parseOptionalRunTime` `.UTC()`、`DeletePipelineRun` 保留 409/400 错误码、`target.go` 错误收口、分页 offset 溢出、`repository` 事务/错误翻译、空字符串命令输出往返保真与 `GET /api/pipeline-run?search=...` 服务端过滤；消除 `ListPipelineRuns`/`WaitPipelineRun`/`runtimeForRun`/`RetryPipelineRun`/`createPipelineRun` N+1 与重复查库。
- A03：清理全部 P1-1 死符号、`stores` 转发壳层与 Protobuf 值拷贝；按职责拆分 `service.go` 与 `executor.go`；新增 `handler/pipeline_run/handler_test.go` 并补齐仓储与用例单测；`task sqlc` 刷新且零死符号残留。
- A04：`PipelineRunDetail.vue` 根治轮询卸载泄漏、首轮重复拉取与终态错误无限重试；修复 SSE watcher 顺序竞态、缺失 `activeProjectId` 监听与冷加载误踢回、快照/产出失败无限 Loading、客户端搜索误重拉、`handleCancel` 闪白、Busy 弹窗与 Retry/Delete 互斥及 `handleDelete` 写前改态。
- A05：`PipelineRunPage.vue` 补齐递增序号/卸载/切项目守卫，接入后端 `search` 过滤移除假当页搜索，修复冷加载误弹、双 `router.replace` 与错误态残留分页；`PipelineRunDetail.vue` 完成拆解与 i18n/硬编码/死键清理；补齐 `pipeline_run.test.ts`、`PipelineRunPage.test.ts`、`PipelineRunDetail.test.ts` 轻量零警告单测。
- A06：主目录 `D:/SourceCodes/mywork/pomelo-orbit` 跨端合流后独立复跑 `task check`、`go test -count=1 ./cmd/... ./internal/... ./sql`、全量零警告前端单测与 `git diff --check` 全部通过。

## Workload and decomposition / 工作量与拆分

- 本轮不修改 `.proto` 与 `web/src/gen/*`，`T01`（后端，含 SQL/SQLC/Repository/Runner/Usecase/Handler/Tests）与 `T02`（前端，`web/src/api/pipeline_run/`、`web/src/views/pipeline_run/`、`web/src/i18n/locales/` `pipelineRun.*`）写范围 100% 正交并行实施；合流后由主责执行 `T03` 跨端真实 diff 审查与全量门禁验收。

## Questions and decisions / 未决问题与决定

- **范围与分支确认**：频道 `0SJ0T1CXC0381` `seq: 47` 给出 `pipeline_run` P0 + P1 与控制边界清单；用户在 `seq: 48` 明确确认「采纳建议，不新开分支，记录任务 `$conflua:specflow`，派发工作，统筹验收」。
- **工作区与基线**：直接在主目录 `D:/SourceCodes/mywork/pomelo-orbit` 当前分支 `develop`（基线 `8f8859e8`）实施，不新开分支。

## Risks and review / 风险与审查记录

- **风险**：
  - `pipeline_run` 涉及 commit `58bc90d9` 刚收紧的取消与工作区安全语义（`--init`、`docker stop --time 5`、`workspaceLocker`、SSH/本地删除顺序与跨节点校验、`Attempt > 1` 不重放），`T01` 必须确保所有既有安全单测与集成测试 100% 通过且不削弱任何不变量；
  - `sql/query/pipeline_run/pipeline_run.sql` 新增 `search_pattern` 时必须严格沿用 `CAST(sqlc.narg(search_pattern) AS CHAR) IS NULL` 以通过 `sqlc_parameter_test.go` 跨方言约束；
  - `pipelineRunApi.list`/`trigger` 与 `?repository_id=` 被 `Home.vue`/`PipelineRunDialog.vue`/`RepositoryDetail.vue` 复用，`T02` 必须保持 100% 向后兼容。
- **授权来源**：Conflua 频道 `0SJ0T1CXC0381` `seq: 48`（用户 `0SJ0T1D1C03RM`）。
