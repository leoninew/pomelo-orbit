# Intent / 意图：pipeline-entropy

最后修改时间: 2026-12-16 22:32:00

## Review status / 审查状态

Accepted

## Background and goals / 背景与目标

- 完成 `artifact`、`environment`、`route`、`gateway`、`service`、`application` 六个领域的熵减收口后，本轮切入 CI 流水线定义与模板编排核心域 **`pipeline`**（后端 13 文件 / 4,943 行 / 7 测，前端 10 文件 / 4,014 行 / 仅 3 测，合计 8,957 行），并与近期 `pipeline_run` 改造写范围完全隔离。
- 基于真实源码摸底，本轮旨在消除后端仓储缺失 `ErrDuplicate`/`ErrReferenced` 翻译与 LIKE 未转义、`ImportPipelineStage` 重复鉴权、`pipelineStageNodes` 逐阶段查模板 N+1、`InstantiatePipeline`/`UpdatePipeline`/`ApplyPipelineStageTemplateUpdate` 多轮重复查库、~150 行被 `variableview` 取代的遗留变量解析死代码、18 参行映射、155 行转发壳层与三大千行巨石文件；同时修复前端 5 页异步竞态、首次挂载空白、卸载定时器/rAF 泄露、`canBindApplication` 漏检 `docker_image`、多处表单/校验/重拉缺陷，清理死代码，抽离跨页共享弹窗，拆解 1,501 / 915 / 566 行三大巨石页并补齐轻量零警告单测。

## Scope / 范围

- **纳入本轮（P0 + P1）**：
  - **P0-1（后端：错误翻译、模糊搜索转义与更新健壮性）**：
    - `pipelinerepo` 补齐 `translateWriteError`（唯一冲突→`repository.ErrDuplicate`、外键缺失→`repository.ErrMissingReference`）与 `translateDeleteError`（外键删除冲突→`repository.ErrReferenced`），并在管道/阶段模板写删路径映射为 `KindConflict`/`KindValidation` 而非 500。
    - `pipelinerepo.ListPipelines` 与 `ListPipelineStageTemplates` 改用 `dbmodel.SearchPattern(search)`，修复未 trim 与 `%`/`_` 通配符未转义问题。
    - `ApplyPipelineStageTemplateUpdate` 补齐 `repository.ErrMissingReference` 映射（对齐 `UpdatePipelineStageNode`）；`ApplyPipelineTemplateUpdate` 将 `GetOrCreatePipelineSnapshot` 前移至 `UpdateApplicationPipelineWithStagesIfVersion` 之前（对齐 `InstantiatePipeline`）。
  - **P0-2（后端：消除重复鉴权与 N+1/多轮查库）**：
    - `ImportPipelineStage` 消除先调 `loadPipelineForUser` 再调 `pipelineStageTemplateForUser` 产生的双次 `Project()` + `IsProjectMember()` 鉴权查询。
    - `pipelineStageNodes` 引入单次请求内 `templateById` 缓存复用（`ListPipelines` 跨流水线共享），消除同模板阶段重复查询与 `ListPipelines` N+1 放大；消除 `PipelineStageTemplateUpdatePreview` / `ApplyPipelineStageTemplateUpdate` 加载全量阶段/模板后再重复查 `PipelineStageTemplate` 与 `Stages` 的 2–3 轮冗余查库。
    - `InstantiatePipeline` 与 `UpdatePipeline` 复用已加载的 `repo` / `stages` / `references` 与 `fixedVersion`，消除重复查库。
  - **P0-3（前端：修复全页异步竞态、首次挂载空白与卸载泄露）**：
    - 5 个页面（`PipelinePage`/`PipelineDetail`/`PipelineStagePage`/`PipelineStageDetail`/`PipelineSnapshotDetail`）及弹窗异步加载全部引入递增请求序号、`activeProjectId` 核对与 `onUnmounted` 失效守卫；修复 `PipelineStagePage`/`PipelineStageDetail` 未捕获 rejection、`PipelineDetail` 加载 stage templates 失败误踢回 `/pipeline` 及 `updateOutdatedStages` 切路由仍用旧 stage 调新 pipeline。
    - 修复 `PipelinePage` `watch(activeProjectId)` 忽略 `null -> id` 致首次挂载永远空白；为 3 个详情页补 `activeProjectId` 监听；切路由/切项目关闭并重置全部打开中的弹窗/抽屉。
    - 修复 `StageDAGView.vue` `refreshLayout` 中 `setTimeout(150)` + `requestAnimationFrame` 缺失 `onUnmounted` 清理导致的卸载后调用 VueFlow `fitView` / `updateNodeData`。
  - **P0-4（前端：修复真实业务/校验 Bug 与消除多余重拉）**：
    - 修复 `PipelineDetail.vue` `canBindApplication` 漏检 `docker_image` 产物（后端必拒 400）及 `openInfoDialog` 未捕获 `selectedProjectId()` 抛错；修复 `stageForm.sort_order` 清空传 `""`/负数绕过校验与 `stageForm.name` 缺失错误态与清错。
    - 分离 `PipelinePage`（创建/编辑）与 `PipelineDetail`（变量/删除）的字段错误与接口提交错误并补齐 `role="alert"` / `aria-invalid` / `@input` 清错；`PipelineStageDetail` 弹窗补内联提交错误与产物重名校验；修复复用弹窗 `versionForkStrategy` 枚举裸显（`latest`/`fixed`）、清空回退与切换 `'fixed'` 误报无版本；补全操作态 `:disabled` 防止连点与 `PipelineStagePage` 删末页最后一条回退页码。
    - 消除 4 处多余重拉：`?instantiate=` 双查模板、`openEditDialog` 不可绑应用仍拉应用列表、`changeInstantiationApplication` 无 `docker_image` 仍拉版本、`updateOutdatedStages` 成功仍重拉详情，并将 `loadStageTemplates` 改为打开“引入阶段”弹窗时懒加载。
  - **P1-1（后端：清理遗留死代码、18 参映射与转发壳层）**：
    - 删除 `pipelinevariable/runtime.go` 被 `variableview` 取代、零生产调用的 ~150 行遗留函数（`ResolvePipelineVariableDeclarations`、`VariableDeclarationsFromMaps`、`ResolvePipelineVariablesFromStageDefinitions`、`ResolvePipelineVariables`、`ResolveTemplatePipelineVariables` 及私有辅助和仅维持它们的 7 个旧单测）。
    - `sql/query/pipeline/pipeline.sql` 3 条阶段模板查询改为 `SELECT pipeline_stage.*`（重跑 `task sqlc`），消除 `pipelinerepo` 3 个冗余 `*Row` 包装与 18 参 `stageModelFromValues`。
    - 删除 `pipeline.go` 155 行纯转发壳层 `stores`、`Service` 与 `handler/pipeline/handler.go` 未使用的 `logger` 字段（保留 `New` 签名）、`template_update.go` 死常量 `pipelineTemplateUpdateStatusConflict`、无意义自赋值及重复 `stageTemplateStringPointer`/`stringPtr`。
  - **P1-2（后端：拆分三大千行巨石与补齐单测）**：
    - 拆解 `usecase/pipeline.go`（1,181 行→`pipeline.go`+`validation.go`）、`usecase/stage_template.go`（1,060 行→`stage_template.go`+`stage_node.go`）、`pipelinevariable/runtime.go`（拆为 `runtime.go`+`nested_validation.go`+`declarations.go`）。
    - 补齐 `ErrDuplicate`/`ErrReferenced`、`SearchPattern`、`ImportPipelineStage` 单次鉴权、`pipelineStageNodes` 模板去重缓存与 `ApplyPipelineStageTemplateUpdate` `ErrMissingReference` 单测。
  - **P1-3（前端：清理死代码、抽离共享弹窗、拆解三大巨石页与补齐单测）**：
    - 清理 `StageNode.vue` 未使用 props/emit（`readonly`/`selected`/`click`）与无条件 `cursor-pointer`、`StageDAGView.vue` 未使用 `showMinimap` 静态依赖、`PipelineDetail.vue` 死字段 `infoErrors.applicationId`。
    - 提取共享 `PipelineEditDialog.vue`，拆解 `PipelineDetail.vue`（1,501→~300 行：抽离 `PipelineStageNodeDialog`/`PipelineImagePushCard`/`PipelineRunDialog`/`PipelineVariableDialog` + 纯逻辑 `pipelineVariables.ts`）、`PipelinePage.vue`（915→~250 行：抽离 `PipelineInstantiateDialog`）、`PipelineStageDetail.vue`（566→~220 行：抽离 `StageScriptDrawer`/`StageArtifactsCard`）。
    - 按 `best-practices:frontend-unit-testing` 补齐 API 契约、`pipelineVariables.ts` 及各核心页面/弹窗轻量零警告单测。
- **明确不做（控制边界）**：
  - 严禁修改 `sql/migration/`、`sql/schema/` 及 `proto/orbit/v1/pipeline/*.proto`（本轮不动 `.proto`，前后端写范围 100% 正交）。
  - 保留全部 `/api/pipeline`、`/api/pipeline-stage` HTTP 路由、MCP `ci_pipeline_tools.go` 契约、`web/src/api/pipeline/*` 既有导出、`archiveBindings.ts` 导出（被 `PipelineRunDetail.vue` 复用）、以及共享组件 `StageViewTabs`/`StageDAGView`/`VariableDeclarationsTable` 的对外 props/emits（被 `pipeline_run`/`repository` 复用）。
  - 不触碰 `internal/application/pipeline_run/`、`web/src/components/ui/`、`web/src/views/pipeline_run/`、`web/src/views/repository/` 及 `D:/SourceCodes/mywork/pomelo-orbit-1216`。
  - 不加兼容层与别名兜底；不新开分支，未经授权不执行 `git commit` / `git push`，不启停开发服务器。

## Acceptance criteria / 验收标准

- A01：`pipelinerepo` 补齐 `ErrDuplicate`/`ErrReferenced`/`ErrMissingReference` 翻译与 `dbmodel.SearchPattern` 转义；用例写删路径正确映射为业务错误而非 500；`ApplyPipelineStageTemplateUpdate` 映射 `ErrMissingReference`；`ApplyPipelineTemplateUpdate` 先创建/获取模板快照再推进应用流水线；仓储与用例测试覆盖。
- A02：`ImportPipelineStage` 消除重复鉴权（单测断言 `Project`/`IsProjectMember` 仅 1 次）；`pipelineStageNodes` 实现模板去重缓存（单测断言重复模板仅查 1 次）；`PipelineStageTemplateUpdatePreview`/`ApplyPipelineStageTemplateUpdate`/`InstantiatePipeline`/`UpdatePipeline` 消除多余重复查库。
- A03：全仓零残留被取代的 5 个 `pipelinevariable` 遗留导出函数、`stageModelFromValues`、`stores` 壳层、`pipelineTemplateUpdateStatusConflict`、`stageTemplateStringPointer` 及未使用 `logger` 字段；`task sqlc` 刷新生成产物；三大千行文件完成职责拆分。
- A04：5 个前端页面与弹窗异步加载全部具备递增请求序号、`activeProjectId` 核对与 `onUnmounted` 守卫；修复 `PipelinePage` `null -> id` 首次加载空白、详情页缺 `activeProjectId` 监听、切路由未关全弹窗、`updateOutdatedStages` 切路由越界及 `StageDAGView` 卸载定时器/rAF 泄露。
- A05：修复 `PipelineDetail` `canBindApplication` 漏检 `docker_image`、`openInfoDialog` 抛错、`sort_order` 校验、字段与提交错误分离、产物重名校验、复用弹窗 fork strategy 文案/状态缺陷、操作态 `:disabled` 与删末页回退；消除 4 处多余重拉并懒加载 stage templates。
- A06：清理 `StageNode`/`StageDAGView`/`PipelineDetail` 死代码，抽离共享 `PipelineEditDialog` 与拆解三大巨石页（保持 `archiveBindings.ts`、`web/src/api/pipeline/*` 及共享组件对外契约兼容）；补齐轻量零警告单测，全量前端单测零警告通过。
- A07：主目录 `D:/SourceCodes/mywork/pomelo-orbit` 全量门禁 `task check`、`go test -count=1 ./cmd/... ./internal/... ./sql`、前端 `format`/`lint:fix`/`typecheck`/`test` 与 `git diff --check` 全部通过。

## Workload and decomposition / 工作量与拆分

- 后端（SQLC/Repository/Rule/Usecase/Handler 与 Go 测试）与前端（`web/src/views/pipeline/`、`web/src/components/pipeline/` 与轻量单测）写范围 100% 正交（本轮不动 `.proto` 与 `web/src/gen/`），拆分为 `T01`（后端）与 `T02`（前端）并行执行，完成后由主责执行 `T03` 跨端真实 diff 审查与全量门禁验收。

## Questions and decisions / 未决问题与决定

- **范围与分支确认**：频道 `0SJ0T1CXC0381` `seq: 29` 给出 `pipeline` P0 + P1 与控制边界清单；用户在 `seq: 30` 明确确认「采纳建议，不新开分支，记录任务 `$conflua:specflow`，派发工作，统筹验收」。
- **目标分支与基线**：直接在主目录 `D:/SourceCodes/mywork/pomelo-orbit` 当前分支 `develop`（基线 `4d04d288`）实施，不新开分支。

## Risks and review / 风险与审查记录

- **风险**：
  - `StageViewTabs`/`StageDAGView`/`VariableDeclarationsTable` 与 `archiveBindings.ts` 被 `pipeline_run`/`repository` 复用，`T02` 必须保持其对外 props/emits 与导出签名 100% 兼容；
  - `pipelinevariable` 删除遗留函数时需确认 `internal/application/variableview/` 与 `internal/application/pipeline_run/` 编译与测试全绿；
  - `StageDAGView.vue` 移除 `showMinimap` 静态依赖前需确认无任何跨模块调用传入该 prop。
- **授权来源**：Conflua 频道 `0SJ0T1CXC0381` `seq: 30`（用户 `0SJ0T1D1C03RM`）。
