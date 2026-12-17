# Verification / 验证：pipeline-run-entropy

最后修改时间: 2026-12-17 10:15:00

## Review status / 审查状态

Accepted

## Scope and integration / 范围与集成

- **权威工作区与基线**：`D:/SourceCodes/mywork/pomelo-orbit`，当前分支 `develop`（基线 `8f8859e8`，按用户要求不新开分支）。
- **范围与控制边界核对**：
  - 既有跟踪文件差异 `52 files changed, 1639 insertions(+), 2240 deletions(-)`（净减 601 行）+ 新增 7 个后端拆分/测试文件（`handler_test.go`、`artifact_collect.go`、`entropy_test.go`、`query.go`、`stage_config.go`、`trigger.go`、`version_fork.go`）+ 新增 6 个前端文件（`pipelineRunDetail.ts`、`PipelineRunActionDialogs.vue`、`PipelineRunStagesCard.vue`、`PipelineRunOutputsSection.vue`、`PipelineRunPage.test.ts`、`PipelineRunDetail.test.ts`）+ SpecFlow 文档。
  - `sql/migration/`、`sql/schema/`、`proto/`、`web/src/gen/`、`web/src/components/ui/`、`web/src/router/`、`web/src/views/{home,pipeline,repository,artifact}/` 及 `D:/SourceCodes/mywork/pomelo-orbit-1216` 零变更；保留全部 10 条 HTTP 路由与 `PipelineRunExecuteTaskReq`、MCP `ci_run_tools` 11 项接口、`PipelineRunActivityReader`、`EnsureNoCDConfigurationReferences`、`?repository_id=` URL 契约、`pipelineRunApi` 对 `Home`/`PipelineRunDialog` 兼容，以及 commit `58bc90d9` 全部取消与工作区安全不变量。
  - 残余死符号全仓检索（`ListPipelineRunsByPipeline`、`ProjectWorkspaceResolver`、`WorkspaceForProject`、`NewWithProjectResolver`、`filterTemplate`、`loadTemplatesFailed`）：`pipeline_run` 域 **0 残留**。
- **子任务审查与集成**：
  - `T01`（`0SJ6JV3EC02YB` / `T01-r1-20261217-0951`，`后端开发`）：逐文件核对 SQL/SQLC/Repository/Runner/Usecase/Handler/Bootstrap/Worker 与测试真实 diff，确认超时/重领/取消状态机、本地采集容器与 SSH SFTP 取消清理、`created_at`/UTC/Delete 错码/服务端 `search`/去 N+1、死代码与 154 行 `stores` 壳层清理、巨石拆分及测试补齐，已验收并置 `done`。
  - `T02`（`0SJ6JV3ZR00PR` / `T02-r1-20261217-0951`，`前端开发`）：逐文件核对 `pipeline_run.ts`、`PipelineRunPage.vue`、`PipelineRunDetail.vue`、`artifactOutput.ts`、i18n 与新建模块/子组件/单测，确认轮询卸载泄漏、SSE watcher 顺序竞态、快照/产出错误态、服务端 `search`、842 行巨石页拆解、硬编码/死键清理及轻量零警告单测，已验收并置 `done`。
  - `T03`（`0SJ6JXFTM022Y` / `T03-r1-20261217-0951`，主责 `产品`）：跨端合流后独立复跑全量质量门禁全部通过，已置 `done`。

## Acceptance results / 验收结果

| 验收 ID | 结果 | 证据或未满足原因 |
| --- | --- | --- |
| A01 | 通过 | `execution.go` 超时/锁取消状态读取改用有界 `context.WithoutCancel(ctx)`、消除 `defer` 重复 `failRun` 与重复 `cancel()` panic；重领 `Attempt > 1` 故障化 `running` 主运行时同事务故障化残留 `running` 阶段；`executor.go` 检查 `CompletePipelineStageRun` `updated` 并向 `forkBuildVersion` 双检透传 `executionCtx`；失败日志改用有界 `tailBuffer`（16 KiB）+ UTF-8 安全截断（4 KiB），`FinishedAt` 移至 `saveArtifacts` 后；本地 `RunCommand` 补 `--name` + 取消清理，SSH 透传 `executionCtx` 中断挂起 SFTP；完整保留 commit `58bc90d9` 安全不变量。 |
| A02 | 通过 | `createPipelineRun` 初始化 UTC `CreatedAt`；`parseOptionalRunTime` 补 `.UTC()`；`ListPipelineRuns` 防超大 `page` offset 溢出；`DeletePipelineRun` 保留 `runtimeForRun` `409`/`400`/`404`/`503` 错码并收口 `target.go` 原始错误；`CancelPipelineRun` CAS 失败重读准确状态；`EnsureNoCDConfigurationReferences` 补空 `project_id` 校验；`pipeline_run.sql` 增 `search_pattern`（遵循 `CAST(sqlc.narg(...) AS CHAR) IS NULL`）且 `pipelinerunrepo` 补 `tx.RunInTx`/错误翻译/空串输出保真；消除 `ListPipelineRuns`/`WaitPipelineRun`/`runtimeForRun`/`RetryPipelineRun`/`createPipelineRun` N+1 与重复查库。 |
| A03 | 通过 | 删除零引用 `ListPipelineRunsByPipeline`、导出 `CancelRunningPipelineStageRuns`、`ProjectWorkspaceResolver`/`WorkspaceForProject`/`NewWithProjectResolver` 及 `bootstrap/pipeline_workspace.go` 遗留闭包、`ExecutePipelineRunInput.Variables`/`ExecutePayload.Variables`、`ContainerRunner.Run` 无用 `string` 返回值、命令侧 `LogReader.Read`、未用 `Handler.logger` 及 154 行 `stores` 壳层；`mapper.go` 改为指针返回；`service.go` 拆为 `service.go`/`trigger.go`/`query.go`，`executor.go` 拆为 `executor.go`/`stage_config.go`/`artifact_collect.go`/`version_fork.go`；新增 `handler_test.go` 与 `entropy_test.go` 并扩展仓储与 runner 测试。 |
| A04 | 通过 | `PipelineRunDetail.vue` `startPolling` 先中止旧 `pollAbort`、按 generation + `(projectId, runId)` + `onUnmounted` 守卫、首轮延迟后再轮询、透传 `AbortSignal` 并在 401/403/404 停止；`stageLogResource` 核对 `run.id`/`stageRun.pipeline_run_id` 根治 SSE watcher 顺序竞态；补 `activeProjectId` 监听与冷加载保护；`fetchSnapshot`/`fetchOutputs` 失败展示错误态及重试；客户端搜索不再重拉；`handleCancel` 消费返回体并 `stopPolling`；Busy 弹窗禁关、Retry/Delete 互斥、`handleDelete` 成功后改态。 |
| A05 | 通过 | `PipelineRunPage.vue` 补递增序号/卸载/切项目守卫、切项目清弹窗、冷加载静默等待、错误态隐藏分页并接入后端 `search`；`PipelineRunDetail.vue` 拆为 `pipelineRunDetail.ts` + 3 个子组件；清理全部硬编码中文与 `pipelineRun.*` 死 i18n 键并修正 `detailTitle`/`.app-code-content`/`type="button"`；补齐 `pipeline_run.test.ts`、`PipelineRunPage.test.ts`、`PipelineRunDetail.test.ts`，全量前端 104 files / 364 tests 零警告通过。 |
| A06 | 通过 | 主目录 `D:/SourceCodes/mywork/pomelo-orbit` 独立复跑 `task check`、`go test -count=1 ./cmd/... ./internal/... ./sql`、全量前端单测与 `git diff --check` 全部通过。 |

## Check results / 检查结果

| 命令或检查 | 实际结果或未运行原因 |
| --- | --- |
| `task check`（`D:/SourceCodes/mywork/pomelo-orbit`） | 通过（1m41s，`vue-tsc --noEmit`、`eslint src --cache`、`prettier --check`、`golangci-lint config verify`、`golangci-lint fmt --diff`、`golangci-lint run ./cmd/... ./internal/... ./sql`：`0 issues.`） |
| `go test -count=1 ./cmd/... ./internal/... ./sql` | 通过（33s，全部有测包 `ok`，含 `handler/pipeline_run` 1.027s、`pipelinerunrepo` 1.960s、`runner/pipeline` 6.903s、`runner/ssh` 7.181s、`pipelineworkspace` 0.991s、`worker/handler/pipeline_run` 0.708s、`mcp/orbit` 9.478s、`database` 12.214s、`e2e` 1.848s 等） |
| `cd web && corepack pnpm test --reporter=default --silent=false --no-color` | 通过（`Test Files 104 passed (104)`，`Tests 364 passed (364)`，零警告，12.55s） |
| `git diff --check` | 通过（exit 0） |
| 残余死符号检索 | 通过（`pipeline_run` 域 0 残留） |

## Risks and conclusion / 风险与结论

- **结论**：`pipeline-run-entropy`（`T01`–`T03`）全部验收项 `A01`–`A06` 均已满足，全量质量门禁全绿，具备提交条件。
- **未执行动作**：按要求未新开分支，未执行 `git commit` / `git push`，等待用户确认后续提交操作。
- **建议提交信息**：
  ```text
  refactor(pipeline_run): harden execution cancellation, add server search, fix polling/SSE races, and split monoliths

  - Guard post-timeout status reads with bounded WithoutCancel, fault stale running stage runs on Attempt > 1, block version fork on canceled stages, bound failure log tailing, and cancel local collector containers and SSH SFTP on abort
  - Initialize UTC created_at on trigger/retry, normalize UTC date filters, preserve DeletePipelineRun apperror codes, add server-side search and pagination overflow guards, wrap multi-write repo ops in tx.RunInTx, and deduplicate N+1 queries
  - Remove dead workspace/query/variable/logger symbols and 154-line stores wrapper, return proto pointers in mapper, split service.go and executor.go, and add handler/repo/usecase tests
  - Fix PipelineRunDetail polling leak, SSE watcher race, snapshot/output error states, cancel flash, and PipelineRunPage search/races; decompose PipelineRunDetail into cohesive components, clean i18n, and add lightweight unit tests
  ```
