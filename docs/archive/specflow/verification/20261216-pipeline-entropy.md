# Verification / 验证：pipeline-entropy

最后修改时间: 2026-12-16 22:48:00

## Review status / 审查状态

Accepted

## Scope and integration / 范围与集成

- **权威工作区与基线**：`D:/SourceCodes/mywork/pomelo-orbit`，当前分支 `develop`（基线 `4d04d288`，按用户要求不新开分支）。
- **范围与控制边界核对**：
  - 既有文件差异 `21 files changed, 1849 insertions(+), 4461 deletions(-)`（净减 2,612 行）+ 新增 4 个后端拆分文件（`internal/application/pipeline/usecase/{stage_node.go,validation.go}`、`internal/application/pipeline/rule/pipelinevariable/{declarations.go,nested_validation.go}`）+ 新增 20 个前端文件（`pipelineVariables.ts` + 8 个组件 + 11 个轻量单测）+ SpecFlow 记录文档。
  - `sql/migration/`、`sql/schema/`、`proto/`、`web/src/gen/`、`web/src/api/pipeline/{pipeline,pipeline_stage}.ts`、`web/src/router/`、`web/src/components/ui/`、`web/src/views/pipeline_run/`、`web/src/views/repository/`、`internal/application/pipeline_run/` 零变更；保持 `archiveBindings.ts` 与共享组件 `StageViewTabs`/`StageDAGView`/`VariableDeclarationsTable` 对外契约 100% 兼容；未触碰 `D:/SourceCodes/mywork/pomelo-orbit-1216`。
  - 残余符号全仓检索（后端 `ResolvePipelineVariableDeclarations|VariableDeclarationsFromMaps|ResolvePipelineVariablesFromStageDefinitions|ResolvePipelineVariables\(|ResolveTemplatePipelineVariables|stageModelFromValues|pipelineTemplateUpdateStatusConflict|stageTemplateStringPointer`；前端 `showMinimap|@vue-flow/minimap|infoErrors\.applicationId`）：`0 matches`。
- **子任务审查与集成**：
  - `T01`（`0SJ1QB7BC03TP` / `T01-r1-20261216-2232`，`后端开发`）：逐文件核对 SQL/SQLC/Repository/PipelineVariable/Usecase/Handler 与单测真实 diff，确认错误翻译、统一 `dbmodel.SearchPattern`、单次鉴权、请求内 `templateCache` 去重、单轮节点/模板加载、遗留死代码清理与三大千行文件拆分准确，已验收并置 `done`。
  - `T02`（`0SJ1QB82002MX` / `T02-r1-20261216-2232`，`前端开发`）：逐文件核对 5 个页面、共享组件（`StageDAGView`/`StageNode`/`VariableDeclarationsTable`）、新建共享弹窗与拆分组件及 11 份新增轻量单测，确认竞态/卸载泄露/业务校验修复与三大巨石页瘦身（`PipelineDetail` 1,501→765 行、`PipelinePage` 915→558 行、`PipelineStageDetail` 566→374 行），已验收并置 `done`。
  - `T03`（`0SJ1QJ78402A8` / `T03-r1-20261216-2246`，主责 `产品`）：跨端合流后独立复跑全量质量门禁全部通过，已置 `done`。

## Acceptance results / 验收结果

| 验收 ID | 结果 | 证据或未满足原因 |
| --- | --- | --- |
| A01 | 通过 | `pipelinerepo` 补齐 `translateWriteError` / `translateDeleteError`（映射 `ErrDuplicate` / `ErrMissingReference` / `ErrReferenced`）并统一切换至 `dbmodel.SearchPattern(search)`（与全仓仓储一致，对输入做 `TrimSpace` 与模糊模式构造；`repository_test.go` 覆盖）；管道/阶段模板写删路径正确映射为 `KindConflict`/`KindValidation`；`ApplyPipelineStageTemplateUpdate` 补齐 `ErrMissingReference` 映射；`ApplyPipelineTemplateUpdate` 将 `GetOrCreatePipelineSnapshot` 前移至 `UpdateApplicationPipelineWithStagesIfVersion` 之前。 |
| A02 | 通过 | `ImportPipelineStage` 改为单次项目成员鉴权 + 内部 `loadPipelineStageTemplate`；`pipelineStageNodes` 引入请求内 `templateCache` 并在 `ListPipelines` 跨流水线共享；`PipelineStageTemplateUpdatePreview`/`ApplyPipelineStageTemplateUpdate` 通过 `loadStageNodeTarget` 单轮加载目标节点与模板；`InstantiatePipeline`/`UpdatePipeline` 通过 `pipelineDetailOptions` 与 `pipelineValidationOptions` 复用已加载资源；`pipeline_test.go` 单测计数断言覆盖。 |
| A03 | 通过 | 全仓零残留 5 个被 `variableview` 取代的 `pipelinevariable` 遗留导出函数及 4 个私有辅助与 7 个旧单测；`pipeline.sql` 3 条阶段模板查询改 `SELECT pipeline_stage.*`（重跑 `task sqlc`）消除 3 个 `*Row` 包装与 18 参 `stageModelFromValues`；删除 155 行 `stores` 壳层、`Service`/`handler.go` 未使用 `logger` 字段、`pipelineTemplateUpdateStatusConflict`、无意义自赋值与重复 `stageTemplateStringPointer`；三大千行文件完成职责拆分。 |
| A04 | 通过 | 5 个前端页面与弹窗异步加载均具备递增请求序号、`activeProjectId` 核对与 `onUnmounted` 失效守卫；修复 `PipelinePage` `watch(activeProjectId)` 忽略 `null -> id` 导致首次空白及切项目未清状态、`PipelineStagePage`/`PipelineStageDetail` 未捕获 rejection、`PipelineDetail` 阶段模板加载失败误踢回 `/pipeline` 与 `updateOutdatedStages` 切路由越界、3 个详情页缺 `activeProjectId` 监听与未关全弹窗；`StageDAGView.vue` `onBeforeUnmount` 清理 `layoutTimer` 与 `layoutFrame`（`StageDAGView.test.ts` 覆盖）。 |
| A05 | 通过 | `pipelineVariables.ts` 统一 `canPipelineBindApplication`（含 `docker_image` 检查），移除 `openInfoDialog` 抛错；修复 `stageForm.sort_order` 非负整数校验与 `name` 错态；分离字段错误与接口提交错误并补 `role="alert"`/`aria-invalid`/`@input` 清错；`PipelineStageDetail` 弹窗补内联错显与产物重名校验；复用弹窗 `versionForkStrategy` 本地化标签、清空回退与切 `'fixed'` 误报修复；补操作态 `:disabled` 与 `PipelineStagePage` 删末页回退；消除 4 处多余重拉并懒加载 stage templates。 |
| A06 | 通过 | 清理 `StageNode` 死 props/emit 与无条件 `cursor-pointer`、`StageDAGView` 未使用 `showMinimap`/`@vue-flow/minimap`、`PipelineDetail` 死字段 `infoErrors.applicationId`；提取共享 `PipelineEditDialog.vue` 与拆解三大巨石页；新增 11 份轻量单测（pipeline 域 16 files / 40 tests），全量前端 98 files / 348 tests 零警告通过。 |
| A07 | 通过 | 主目录 `D:/SourceCodes/mywork/pomelo-orbit` 独立复跑 `task check`、`go test -count=1 ./cmd/... ./internal/... ./sql`、全量前端单测与 `git diff --check` 全部通过。 |

## Check results / 检查结果

| 命令或检查 | 实际结果或未运行原因 |
| --- | --- |
| `task check`（`D:/SourceCodes/mywork/pomelo-orbit`） | 通过（1m49s，`vue-tsc --noEmit`、`eslint src --cache`、`prettier --check`、`golangci-lint config verify`、`golangci-lint fmt --diff`、`golangci-lint run ./cmd/... ./internal/... ./sql`：`0 issues.`） |
| `go test -count=1 ./cmd/... ./internal/... ./sql` | 通过（23s，全部有测包 `ok`，含 `pipeline/usecase`、`pipelinevariable`、`sqlc/pipeline` 1.820s、`handler/pipeline` 0.887s、`pipeline_run`、`variableview`、`mcp/orbit` 5.108s、`database` 8.226s 等） |
| `cd web && corepack pnpm test --reporter=default --silent=false --no-color` | 通过（`Test Files 98 passed (98)`，`Tests 348 passed (348)`，零警告，7.93s） |
| `git diff --check` | 通过（exit 0） |
| 残余符号全仓检索 | 通过（`0 matches`） |

## Risks and conclusion / 风险与结论

- **结论**：`pipeline-entropy`（`T01`–`T03`）全部验收项 `A01`–`A07` 均已满足，全量质量门禁全绿，前后端代码体量净减且结构清晰，具备提交条件。
- **未执行动作**：按要求未新开分支，未执行 `git commit` / `git push`，等待用户确认后续提交操作。
- **建议提交信息**：
  ```text
  refactor(pipeline): fix error translation, N+1 queries, async races, and split monolith modules

  - Translate write/delete errors in pipelinerepo, standardize SearchPattern, map ErrMissingReference in stage template updates, and snapshot before applying pipeline template updates
  - Deduplicate ImportPipelineStage auth, cache stage templates in pipelineStageNodes/ListPipelines, and reuse loaded repo/stages/references across pipeline writes
  - Remove legacy dead pipelinevariable resolvers, 18-param stageModelFromValues, stores wrapper, and unused loggers; split pipeline/stage_template/runtime into cohesive files with unit/repo tests
  - Guard async races, project/route switches, and StageDAGView unmount timers across pipeline views; fix docker_image bind guard, form validation, and redundant refetches
  - Extract shared PipelineEditDialog, decompose PipelineDetail/PipelinePage/PipelineStageDetail monoliths, and add lightweight unit tests
  ```
