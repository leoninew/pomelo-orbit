# Task / 任务：T02-frontend-pipeline-run-entropy

最后修改时间: 2026-12-17 10:02:00

## Review status / 审查状态

Accepted

## Task metadata / 任务元数据

- **任务 ID / 分配编号**：`T02` / `T02-r1-20261217-0951`
- **频道任务 ID**：`0SJ6JV3ZR00PR`
- **执行者**：`前端开发`（`0SJ0T6H5401DJ`）
- **关联文档**：`docs/intent/20261217-pipeline-run-entropy.md`、`docs/plan/20261217-pipeline-run-entropy.md`
- **权威工作区与基线**：`D:/SourceCodes/mywork/pomelo-orbit`，分支 `develop`（基线 `8f8859e8`，**严禁新开分支，严禁 `git commit`/`push`**）

## Write scope / 允许写范围（严格隔离）

- `web/src/api/pipeline_run/*`（更新 `pipeline_run.ts` 与补全 `pipeline_run.test.ts`）
- `web/src/views/pipeline_run/*`（含新建纯工具模块、拆分组件与轻量单测）
- `web/src/i18n/locales/zh-CN.ts`、`web/src/i18n/locales/en-US.ts`（**仅限** `pipelineRun.*` 区块：修正 `detailTitle`、补充缺失 key、清理死未用 key，不动其他域）
- 本任务文档 `docs/task/20261217-pipeline-run-entropy/T02-frontend-pipeline-run-entropy.md`

**严禁触碰**：`web/src/gen/*`、`web/src/components/ui/*`、`web/src/router/*`、`web/src/views/{home,pipeline,repository,artifact}/*`、后端文件及 `D:/SourceCodes/mywork/pomelo-orbit-1216`。

## Scope & requirements / 实施要求（对应 `A04`–`A05`）

1. **A04 — `PipelineRunDetail.vue` 轮询泄漏、SSE 竞态、加载状态与操作守卫（P0-5）**
   - `web/src/api/pipeline_run/pipeline_run.ts`：`list` params 补齐可选 `search?: string`，`list`/`get`/`listOutputs` 补齐可选尾参 `config?: AxiosRequestConfig`（100% 兼容 `Home.vue` 与 `PipelineRunDialog.vue`）。
   - `startPolling`：先 `stopPolling()` 中止旧 `pollAbort`，引入递增 `pollGeneration` + 绑定当次 `(projectId, runId)` + `onUnmounted` 守卫；先 `await delayAsync(2000, signal)` 再轮询（消除首轮重复拉取）；透传 `{ signal }` 至 `get`/`listOutputs`；遇 401/403/404 终态错误停止轮询。
   - 修复 SSE watcher 顺序竞态：`stageLogResource` 仅在 `projectStore.activeProjectId && run.value?.id === runId.value && currentStageRunResp.value?.pipeline_run_id === runId.value` 时激活，切路由/切项目前完整重置；补齐 `watch(() => [runId.value, projectStore.activeProjectId])`，冷加载无项目静默等待不误踢回 `/pipeline-run`；`resetState()` 完整清空搜索词、视图模式与取消/删除弹窗及错误状态。
   - `fetchRun`/`fetchSnapshot`/`fetchOutputs` 全量补递增请求序号、`activeProjectId`/`runId` 与卸载守卫；`fetchSnapshot` 与 `fetchOutputs` 失败展示错误态而非无限 `<AppLoadingState>` 或静默空白；客户端搜索（`handleStageSearch`/`handleArtifactSearch`/`handleOutputSearch`）仅更新过滤词，不再触发重拉。
   - `handleCancel` 直接消费接口返回的 `PipelineRunResp` 并 `stopPolling()`，不再重调 `fetchRun()` 闪白；取消/删除弹窗在 Busy 时禁止 Esc/遮罩关闭并在关闭时清错；`faulted` 时 Retry 与 Delete 互斥禁用；Retry/Cancel/Delete 全量补切路由/切项目/卸载守卫；`handleDelete` 仅在 API 成功后停止轮询、关抽屉并跳转。

2. **A05 — `PipelineRunPage.vue` 修复、巨石页拆解、i18n 清理与轻量零警告单测（P0-6 / P1-3）**
   - `PipelineRunPage.vue`：
     - `fetchRuns`/`handleDelete` 补递增序号、卸载与 `activeProjectId` 守卫，修复切项目残留删除弹窗、冷加载无项目误弹 `selectProjectRequired` toast、首次水合与切项目双 `router.replace` 及错误态残留 `<ListPagination>`（保留 `?repository_id=` URL 契约与 `RepositoryDetail.vue` 跳转兼容）。
     - 接入后端 `search` 查询参数（`pipelineRunApi.list(projectId, { ..., search: appliedSearch || undefined })`），移除仅过滤当页 20 条的 `filteredRuns` 与重复的 `searchRuns()`/`handleSearch()`。
   - 拆解 `PipelineRunDetail.vue`（842 行）为纯工具模块（如 `pipelineRunDetail.ts`）+ 专注子组件（如操作确认弹窗、阶段编排卡片、产出/制品卡片），保持可读精炼。
   - 清理 `PipelineRunPage.vue`、`PipelineRunDetail.vue`、`artifactOutput.ts` 硬编码中文（对齐 i18n 并支持英文搜索）与 `zh-CN.ts`/`en-US.ts` 中 `pipelineRun.*` 死未用 key，修正 `pipelineRun.detailTitle` 文案、`<code>` 12px 规范（`.app-code-content` 或普通文本）、相对路径 `../pipeline/archiveBindings`→`@/views/pipeline/archiveBindings`、冗余 `stageStatusTone` 及按钮 `type="button"`。
   - 遵循 `best-practices:frontend-unit-testing` 补齐轻量零警告单测：
     - 扩展 `web/src/api/pipeline_run/pipeline_run.test.ts`（覆盖 `list` 含 `search`/`signal`、`get`、`delete`、`trigger`、`retry`、`cancel`、`listOutputs`）
     - 新增 `web/src/views/pipeline_run/PipelineRunPage.test.ts`
     - 新增 `web/src/views/pipeline_run/PipelineRunDetail.test.ts`
     - 同步更新 `web/src/views/pipeline_run/artifactOutput.test.ts`

## Mandatory checks / 必跑验证

1. `corepack pnpm format`（`web/`）
2. `corepack pnpm lint:fix`（`web/`）
3. `corepack pnpm typecheck`（`web/`）
4. `corepack pnpm test --reporter=default --silent=false --no-color src/api/pipeline_run src/views/pipeline_run`（`web/`，必须零警告）
5. `corepack pnpm test --reporter=default --silent=false --no-color`（`web/`，全量零警告）
6. `git diff --check`（仓库根目录）

## Delivery report / 交付记录（执行者完成后回填）

- **进展与阻塞**：已完成 `T02`（分配编号 `T02-r1-20261217-0951`）全部 `A04`–`A05` 实施与全量零警告前端质量验证，无阻塞项。
- **核心交付**：
  - **A04（`PipelineRunDetail.vue` 轮询泄漏、SSE 竞态、加载状态与操作守卫）**：
    - `web/src/api/pipeline_run/pipeline_run.ts`：`list` params 补齐可选 `search?: string`，`list`/`get`/`listOutputs` 补齐可选尾参 `config?: AxiosRequestConfig`（100% 兼容 `Home.vue` 与 `PipelineRunDialog.vue`）。
    - `startPolling`：先 `stopPolling()` 中止旧 `pollAbort`，递增 `pollGeneration` + 绑定当次 `(projectId, runId)` + `onUnmounted` 守卫；首轮先 `await delayAsync(2000, signal)` 消除重复拉取；向 `get`/`listOutputs` 透传 `{ signal }`；遇 401/403/404 终态错误停止轮询。
    - SSE watcher 顺序竞态修复：`stageLogResource` 仅在 `projectStore.activeProjectId && run.value?.id === runId.value && currentStageRunResp.value?.pipeline_run_id === runId.value` 时激活；补齐 `watch(() => [runId.value, projectStore.activeProjectId])`，冷加载无项目静默等待不误踢回 `/pipeline-run`；`resetState()` 完整清空抽屉、弹窗、错误与操作态，子组件按 `contextKey` 自动清空搜索词与视图模式。
    - `fetchRun`/`fetchSnapshot`/`fetchOutputs` 全量补齐递增请求序号、上下文与卸载守卫；`fetchSnapshot` 与 `fetchOutputs` 失败展示错误态及重试按钮，消除无限 Loading；客户端搜索仅本地过滤不再触发重拉。
    - `handleCancel` 直接消费返回体并 `stopPolling()`（不再重调 `fetchRun()` 闪白）；取消/删除弹窗 Busy 时禁 Esc/遮罩关闭并在关闭时清错；`faulted` 时 Retry 与 Delete 互斥禁用；Retry/Cancel/Delete 全量补切路由/切项目/卸载守卫；`handleDelete` 仅在 API 成功后停止轮询、关抽屉并跳转。
  - **A05（`PipelineRunPage.vue` 修复、巨石页拆解、i18n 清理与轻量零警告单测）**：
    - `web/src/views/pipeline_run/PipelineRunPage.vue`：`fetchRuns`/`handleDelete` 补递增序号、卸载与 `activeProjectId` 守卫，修复切项目残留删除弹窗、冷加载误弹 `selectProjectRequired` toast、首次水合与切项目双 `router.replace` 及错误态残留 `<ListPagination>`（保留 `?repository_id=` URL 契约）；接入后端 `search` 参数并移除仅过滤当页 20 条的 `filteredRuns` 与重复 `searchRuns()`。
    - 拆解 `PipelineRunDetail.vue` 为纯工具模块 `web/src/views/pipeline_run/pipelineRunDetail.ts` 与 3 个专注子组件：`components/PipelineRunActionDialogs.vue`、`components/PipelineRunStagesCard.vue`、`components/PipelineRunOutputsSection.vue`（模板从 446 行减至 208 行）。
    - 清理 `PipelineRunPage.vue`、`PipelineRunDetail.vue`、`artifactOutput.ts` 全部硬编码中文（`artifactOutput.ts` 支持传入本地化 `localStorageLabel` 并兼容 `'local'` / 中英文搜索），清理 `zh-CN.ts`/`en-US.ts` 中 `pipelineRun.*` 死键，修正 `pipelineRun.detailTitle`（`运行详情`/`Pipeline Run Details`）、`<code>` 使用 `.app-code-content`、路径导入 `@/views/pipeline/archiveBindings`、移除冗余 `stageStatusTone` 并为全部 `<button>` 补 `type="button"`。
    - 扩展 `web/src/api/pipeline_run/pipeline_run.test.ts`（覆盖全部 7 个 API 方法及 `search`/`signal`），更新 `web/src/views/pipeline_run/artifactOutput.test.ts`，新增 `web/src/views/pipeline_run/PipelineRunPage.test.ts` 与 `web/src/views/pipeline_run/PipelineRunDetail.test.ts`。
- **工作区、范围与基线证据**：
  - 工作区：`D:/SourceCodes/mywork/pomelo-orbit`，分支 `develop` @ `8f8859e8`（未新开分支，未执行 `git commit`/`git push`）。
  - 变更严格限定在 `web/src/api/pipeline_run/*`、`web/src/views/pipeline_run/*`、`web/src/i18n/locales/{zh-CN,en-US}.ts`（仅 `pipelineRun.*`）及本任务文档；未触碰 `web/src/gen/*`、`web/src/components/ui/*`、`web/src/router/*`、其他业务视图、后端文件及 `pomelo-orbit-1216`。
- **实跑验证结果**：
  - `web/` 下 `corepack pnpm format`：通过（All matched files use Prettier code style）。
  - `web/` 下 `corepack pnpm lint:fix`：通过（0 error、0 warning）。
  - `web/` 下 `corepack pnpm typecheck`：通过（`vue-tsc --noEmit` 0 error）。
  - `web/` 下 `corepack pnpm test --reporter=default --silent=false --no-color src/api/pipeline_run src/views/pipeline_run`：4 passed / 12 passed，零警告、零 stderr。
  - `web/` 下 `corepack pnpm test --reporter=default --silent=false --no-color`：104 passed / 364 passed，零警告、零 stderr。
  - 仓库根目录 `git diff --check`：通过（退出码 0）。
- **风险与未完成项**：无。频道任务 `0SJ6JV3ZR00PR` 保持 `in_progress`，待 `@产品` 验收后置 `done`。
