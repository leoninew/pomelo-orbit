# Plan / 计划：pipeline-run-entropy

最后修改时间: 2026-12-17 10:15:00

## Review status / 审查状态

Accepted

## Intent basis / 意图依据

- 意图文档：`docs/intent/20261217-pipeline-run-entropy.md`（`Accepted`）
- 覆盖范围：`pipeline_run` 领域 P0-1 ~ P0-6、P1-1 ~ P1-3 及全部控制边界（对应验收标准 `A01`–`A06`）。

## Technical decisions / 技术设计与决策

1. **执行状态机、取消安全与容器/SSH 清理（P0-1 / P0-2）**
   - `execution.go` 对执行超时或锁取消后的 `PipelineRun` 取消检查使用有界 `context.WithoutCancel(ctx)`，防止已过期 `ctx` 吞掉阶段错误并导致 Worker 误重试；修复 `defer` 重复 `failRun`；`pipelineExecutionContext` 改监听 `monitoredCtx.Done()` 杜绝重复 `cancel()` panic。
   - 重领 `Attempt > 1` 故障化 `running` 运行时，同步故障化残留 `running` 的 `pipeline_stage_run`。
   - `executor.go` 检查 `CompletePipelineStageRun` 的 `updated` 返回值，透传 `executionCtx` 至 `forkBuildVersion` 并在分叉前校验未取消；失败日志尾读改为有界读取并截断 `error_message`；成功路径 `finished_at` 移至 `saveArtifacts` 之后；补 `logger` nil 防护。
   - 本地 `runner/pipeline/docker.go` `RunCommand` 补 `--name` 与取消后 `stopAndRemoveContainer`；`runner/ssh/pipeline.go` 与 `execution.go` 绑定受监控 `executionCtx` 以取消挂起 SFTP。

2. **契约修复、错误收口、事务原子性、服务端搜索与去 N+1（P0-3 / P0-4）**
   - `createPipelineRun` 初始化 `run.CreatedAt`（UTC）；`parseOptionalRunTime` 补 `.UTC()`；`ListPipelineRuns` 防超大 `page` 致 `int32` offset 溢出；`DeletePipelineRun` 保留 `runtimeForRun` 的 `apperror` 错码（409/400/404），收口 `target.go` 原始错误；`CancelPipelineRun` CAS 失败重读准确状态；`EnsureNoCDConfigurationReferences` 补空 `projectId` 校验。
   - `sql/query/pipeline_run/pipeline_run.sql` 的 `CountPipelineRuns`/`ListPipelineRuns` 补齐 `search_pattern`（遵循 `CAST(sqlc.narg(...) AS CHAR) IS NULL` 跨方言规则），HTTP `GET /api/pipeline-run` 透传 `search`。
   - `repository.go` 对 `CreatePipelineRun`/`DeletePipelineRun`/`CancelPipelineRun` 补 `tx.RunInTx` 与唯一/外键错误翻译，复用 `dbmodel.NullTime`，保留空字符串命令输出不转 `NULL`。
   - `ListPipelineRuns` 按 `SnapshotId` 缓存复用快照与解析结果；`WaitPipelineRun` 轮询轻读主状态；`runtimeForRun` 消除双查环境；`RetryPipelineRun` 消除双鉴权与双查 `Pipeline`；`createPipelineRun` 消除重复加载与写后回查。

3. **死代码清理、去除 `stores` 壳层、巨石拆分与测试补齐（P1-1 / P1-2）**
   - 删除零引用 `ListPipelineRunsByPipeline`、导出 `CancelRunningPipelineStageRuns`、`ProjectWorkspaceResolver`/`WorkspaceForProject`/`NewWithProjectResolver` 及 `bootstrap/pipeline_workspace.go` 遗留闭包、`ExecutePipelineRunInput.Variables`/`ExecutePayload.Variables`、`ContainerRunner.Run` 无用 `string` 返回值、命令侧 `LogReader.Read`、未使用 `Handler.logger`（保留 `New` 签名）及 154 行 `stores` 壳层。
   - `handler/pipeline_run/mapper.go` 改为指针返回消除 Protobuf 值拷贝；按职责拆分 `service.go`（733 行）与 `executor.go`（722 行）；新增 `handler_test.go` 并扩展仓储与用例单测。

4. **前端竞态、轮询/SSE 守卫、服务端搜索、巨石页拆解与单测（P0-5 / P0-6 / P1-3）**
   - `pipelineRunApi.{list,get,listOutputs}` 支持 `search`（`list`）与可选 `config?: AxiosRequestConfig`。
   - `PipelineRunDetail.vue` 根治轮询卸载泄漏、首轮重复拉取与终态错误无限重试，修复 SSE watcher 顺序竞态、冷加载误踢回、快照/产出失败无限 Loading、搜索误重拉、`handleCancel` 闪白、Busy 弹窗与互斥禁用及 `handleDelete` 写前改态；拆解为 `pipelineRunDetail.ts` + 专注子组件。
   - `PipelineRunPage.vue` 接入后端 `search`，补齐递增序号/卸载/切项目守卫，修复冷加载误弹、双 `router.replace` 与错误态残留分页；清理硬编码中文及 `zh-CN`/`en-US` 死键；补齐轻量零警告单测。

## Implementation steps / 实施步骤

1. **并行实施阶段（Batch 1）**：`T01`（后端，含 SQL/SQLC/Repository/Runner/Usecase/Handler/Tests）与 `T02`（前端，`web/src/api/pipeline_run/`、`web/src/views/pipeline_run/`、`web/src/i18n/locales/`）写范围 100% 正交，同步派发执行。
2. **跨端审查与全量验证阶段（Batch 2）**：`T01` 与 `T02` 交付后，主责执行 `T03`，逐文件核对真实 diff、检查死符号与控制边界、独立复跑全量门禁并落盘 `docs/verification/20261217-pipeline-run-entropy.md`。

## Tasks and coordination / 子任务与协调

- 方案修订、权威协调根与主责：`r1` / `D:/SourceCodes/mywork/pomelo-orbit`（当前分支 `develop`，基线 `8f8859e8`，按要求不新开分支）/ 主责 `产品`（`0SJ0T41HW03P3`）
- 阶段授权：Conflua 频道 `0SJ0T1CXC0381` `seq: 48`（用户 `0SJ0T1D1C03RM`）

| ID | 任务文档 | 直接前置任务与版本要求 | 预期交付与验收归属 |
| --- | --- | --- | --- |
| T01 | `docs/task/20261217-pipeline-run-entropy/T01-backend-pipeline-run-entropy.md` | 无（基于 `develop` @ `8f8859e8`） | 后端 P0-1~P0-4、P1-1/P1-2 代码/SQLC 生成物与 Go 测试；对应 `A01`–`A03` |
| T02 | `docs/task/20261217-pipeline-run-entropy/T02-frontend-pipeline-run-entropy.md` | 无（基于 `develop` @ `8f8859e8`） | 前端 P0-5/P0-6、P1-3 修复、拆解、i18n 与轻量零警告单测；对应 `A04`–`A05` |
| T03 | `docs/task/20261217-pipeline-run-entropy/T03-integration-review-verification.md` | `T01`（`accepted`）、`T02`（`accepted`） | 跨端真实 diff 核验、全量门禁与 `docs/verification/20261217-pipeline-run-entropy.md`；对应 `A06` |

| ID | 频道任务 ID | 执行状态 | 执行者 | 分配编号 | 工作基线或交付位置 | 审查结论或阻塞 |
| --- | --- | --- | --- | --- | --- | --- |
| T01 | `0SJ6JV3EC02YB` | accepted | 后端开发（`0SJ0T53Y8010Y`） | `T01-r1-20261217-0951` | `D:/SourceCodes/mywork/pomelo-orbit` (`develop` @ `8f8859e8`) | 已逐文件审查真实 diff 并独立跑通全量 Go 测试（33s 全绿），已置 `done` |
| T02 | `0SJ6JV3ZR00PR` | accepted | 前端开发（`0SJ0T6H5401DJ`） | `T02-r1-20261217-0951` | `D:/SourceCodes/mywork/pomelo-orbit` (`develop` @ `8f8859e8`) | 已逐文件审查真实 diff 与新增轻量单测，验收通过并置 `done` |
| T03 | `0SJ6JXFTM022Y` | accepted | 产品（`0SJ0T41HW03P3`） | `T03-r1-20261217-0951` | `D:/SourceCodes/mywork/pomelo-orbit` (`develop` @ `8f8859e8`) | 全量质量门禁与跨端核验全部通过，已落盘验证文档并置 `done` |

- **集成顺序与责任**：`T01` 独占后端文件（含 `sql/query/pipeline_run/`、`internal/`）；`T02` 独占 `web/src/api/pipeline_run/`、`web/src/views/pipeline_run/` 与 `web/src/i18n/locales/{zh-CN,en-US}.ts`（仅 `pipelineRun.*` 区块），不改 `.proto` 与 `web/src/gen/*`。
- **分配历史**：
  - `2026-12-17 09:51`：`T01`（`T01-r1-20261217-0951`）分配给 `后端开发`（`0SJ0T53Y8010Y`），频道任务 `0SJ6JV3EC02YB`，授权依据 `seq: 48`。
  - `2026-12-17 09:51`：`T02`（`T02-r1-20261217-0951`）分配给 `前端开发`（`0SJ0T6H5401DJ`），频道任务 `0SJ6JV3ZR00PR`，授权依据 `seq: 48`。
  - `2026-12-17 09:51`：`T03`（`T03-r1-20261217-0951`）创建为 `todo`，归属主责 `产品`（`0SJ0T41HW03P3`），频道任务 `0SJ6JXFTM022Y`。

## Checks and review / 检查与审查记录

- **验证文档**：`docs/verification/20261217-pipeline-run-entropy.md`（`Accepted`）
- **跨端真实 diff 核验**：既有跟踪文件 `52 files changed, 1639 insertions(+), 2240 deletions(-)`（净减 601 行）+ 新增 7 个后端拆分/测试文件 + 6 个前端文件 + SpecFlow 文档；残余死符号检索在 `pipeline_run` 域 0 残留；严格遵守全部控制边界与 commit `58bc90d9` 安全不变量。
- **全量门禁实跑结果（2026-12-17，均在 `D:/SourceCodes/mywork/pomelo-orbit`）**：
  - `task check`：通过（1m41s，`golangci-lint`: `0 issues.`，`vue-tsc`/`eslint`/`prettier` 全绿）
  - `go test -count=1 ./cmd/... ./internal/... ./sql`：通过（33s，全部有测包 `ok`）
  - `cd web && corepack pnpm test --reporter=default --silent=false --no-color`：通过（`104 files / 364 tests passed`，0 warnings，12.55s）
  - `git diff --check`：通过（exit 0）
