# Task / 子任务 T02：frontend-pipeline-entropy

最后修改时间: 2026-12-16 22:46:00

## Review status / 审查状态

Accepted

## Parent and scope / 父任务与范围

- **总意图与权威总计划**：`D:/SourceCodes/mywork/pomelo-orbit/docs/intent/20261216-pipeline-entropy.md`、`D:/SourceCodes/mywork/pomelo-orbit/docs/plan/20261216-pipeline-entropy.md`（任务 ID `T02` / 频道任务 `0SJ1QB82002MX`，方案修订 `r1`）
- **交付与验收**：完成 `pipeline` 领域前端 P0-3、P0-4、P1-3 竞态与交互缺陷修复、死代码清理、跨页共享弹窗抽取、三大巨石页拆解与轻量零警告单测补齐；对应验收标准 `A04`–`A06`。
- **工作范围与直接依赖**：
  - **可写文件**：
    - `web/src/views/pipeline/...`（重构 `PipelinePage.vue`、`PipelineDetail.vue`、`PipelineStagePage.vue`、`PipelineStageDetail.vue`、`PipelineSnapshotDetail.vue`，新增 `pipelineVariables.ts`、`components/*` 弹窗/卡片/抽屉及轻量单测；保持 `archiveBindings.ts` 对外导出不变）
    - `web/src/components/pipeline/...`（修复 `StageDAGView.vue` 卸载清理、精简 `StageNode.vue` 死 props/emit 与按需更新 `VariableDeclarationsTable.vue`；**必须保持** `StageViewTabs`、`StageDAGView`、`VariableDeclarationsTable` 被 `pipeline_run`/`repository` 复用的对外 props/emits 100% 兼容）
    - `web/src/api/pipeline/*.test.ts`（仅新增轻量契约单测，不破坏 `pipeline.ts` / `pipeline_stage.ts` 既有导出）
    - 本任务文档 `docs/task/20261216-pipeline-entropy/T02-frontend-pipeline-entropy.md` 的接收与交付章节
  - **禁止修改**：
    - `web/src/gen/*`、`web/src/router/*`、`web/src/components/ui/*`、`web/src/api/pipeline/pipeline.ts`、`web/src/api/pipeline/pipeline_stage.ts`
    - `web/src/views/pipeline_run/*`、`web/src/views/repository/*` 及其他业务域前端文件
    - 后端与数据库任何文件
    - 不新开分支，不执行 `git commit` / `git push`
    - 不触碰 `D:/SourceCodes/mywork/pomelo-orbit-1216` 工作区
- **技术方案与检查**：
  1. **P0-3（修复全页异步竞态、首次挂载空白与卸载泄露）**：
     - `PipelinePage.vue`、`PipelineDetail.vue`、`PipelineStagePage.vue`、`PipelineStageDetail.vue`、`PipelineSnapshotDetail.vue` 及各弹窗异步加载均引入递增请求序号、`activeProjectId` 核对与 `onUnmounted` 失效守卫，丢弃过期响应与过期异常。
     - 修复 `PipelinePage.vue` `watch(() => projectStore.activeProjectId)` 忽略 `null -> id` 导致的首次挂载永远空白，切项目时完整清理编辑/复用/删除临时状态并关闭弹窗；修复 `PipelineStagePage.vue` / `PipelineStageDetail.vue` 未捕获 `execute()` rejection；为 `PipelineDetail`、`PipelineStageDetail`、`PipelineSnapshotDetail` 补齐 `activeProjectId` 监听，切换路由或项目时关闭全部弹窗与抽屉。
     - `PipelineDetail.vue` 将 `loadStageTemplates` 移出 `fetchPipeline()`（避免阶段模板加载失败误踢回 `/pipeline`），并为 `updateOutdatedStages` 循环加入路由/项目/卸载中止守卫（避免切路由后把旧 stage 调到新 pipeline）。
     - 修复 `StageDAGView.vue` `refreshLayout` 中 `setTimeout(150)` 与 `requestAnimationFrame` 缺少 `onBeforeUnmount`/`onUnmounted` 清理导致的卸载后调用 VueFlow `fitView` / `updateNodeData`。
  2. **P0-4（修复真实业务/校验缺陷与消除多余重拉）**：
     - 统一 `canBindApplication` 规则（加入 `docker_image` 产物检查，修复 `PipelineDetail` 放行必 400 的绑定操作），移除 `openInfoDialog` 未捕获的 `selectedProjectId()` 抛错与不可达判断。
     - 修复 `stageForm.sort_order` 清空传 `""` 或负数绕过校验问题（显式校验非负整数），为 `stageForm.name` 补错误边框、`aria-invalid` 与清错逻辑。
     - 分离 `PipelinePage`（创建/编辑）与 `PipelineDetail`（变量/删除）的字段错误与接口提交错误，补齐 `role="alert"`、`aria-invalid`、`@input` 清错及打开删除弹窗清旧错；`PipelineStageDetail` 基础信息与产物弹窗补内联提交错误与产物重名校验。
     - 修复复用弹窗 `versionForkStrategy` `SelectControl` 展示本地化标签（而非裸枚举 `'latest'`/`'fixed'`）、清空回退及切 `'fixed'` 时尚未选版本却立即误报无版本错误。
     - 补全操作中按钮 `:disabled`（含行操作、删除/导入/编辑/变量/更新模板与产物删除）防连点，补齐 `PipelineStagePage` 删除末页最后一条时页码回退（`page > 1` 减 1）。
     - 消除 4 处多余重拉：`?instantiate=` 双查模板、`openEditDialog` 不可绑应用时仍拉应用列表、`changeInstantiationApplication` 无 `docker_image` 时仍拉版本列表、`updateOutdatedStages` 全部成功时仍重拉流水线与阶段模板；`loadStageTemplates` 改为打开“引入阶段”弹窗时懒加载。
  3. **P1-3（清理死代码、共享弹窗抽离、三大巨石页拆解与轻量单测补齐）**：
     - 清理 `StageNode.vue` 未使用 `readonly`/`selected`/`click` emit 及无条件 `cursor-pointer`；清理 `StageDAGView.vue` 未使用 `showMinimap` 与 `@vue-flow/minimap` 静态依赖（保留原有 `nodes`/`edges`/`readonly` 等被 `pipeline_run` 复用的 props/emits）；清理 `PipelineDetail.vue` 死字段 `infoErrors.applicationId` 与内联 `import(...)` 类型注解。
     - 提取跨页共享 `web/src/views/pipeline/components/PipelineEditDialog.vue`（供 `PipelinePage` 与 `PipelineDetail` 复用，唯一真相 `canBindApplication`）。
     - 拆解三大巨石页：
       - `PipelineDetail.vue`（1,501→~300 行）：抽离 `components/PipelineStageNodeDialog.vue`（含阶段模板更新预览或配套 `PipelineStageTemplateUpdateDialog.vue`）、`components/PipelineImagePushCard.vue`、`components/PipelineRunDialog.vue`、`components/PipelineVariableDialog.vue` 与纯逻辑模块 `web/src/views/pipeline/pipelineVariables.ts`。
       - `PipelinePage.vue`（915→~250 行）：复用 `PipelineEditDialog.vue`，抽离 `components/PipelineInstantiateDialog.vue`。
       - `PipelineStageDetail.vue`（566→~220 行）：抽离 `components/StageScriptDrawer.vue`、`components/StageArtifactsCard.vue`（及可选共享 `PipelineStageBasicDialog.vue`）。
     - 按 `best-practices:frontend-unit-testing` 补齐轻量零警告单测：
       - `web/src/api/pipeline/pipeline.test.ts`、`web/src/api/pipeline/pipeline_stage.test.ts`
       - `web/src/views/pipeline/pipelineVariables.test.ts`
       - 关键弹窗/卡片与页面单测：`PipelineEditDialog.test.ts`、`PipelineInstantiateDialog.test.ts`、`PipelineStageNodeDialog.test.ts`、`PipelinePage.test.ts`、`PipelineDetail.test.ts`、`PipelineStagePage.test.ts`、`PipelineStageDetail.test.ts`（确保 `StageViewTabs.test.ts`、`VariableDeclarationsTable.test.ts`、`archiveBindings.test.ts` 全绿）。
     - 严格遵守 `AGENTS.md` 排版与共享组件约束（非代码/命令/日志文字不使用 12px，不散落底层 Reka primitives，表格 ID 列完整展示）。
  - **必跑检查**（在 `D:/SourceCodes/mywork/pomelo-orbit/web` 执行）：
    - `corepack pnpm format`
    - `corepack pnpm lint:fix`
    - `corepack pnpm typecheck`
    - `corepack pnpm test --reporter=default --silent=false --no-color src/api/pipeline src/components/pipeline src/views/pipeline`
    - `corepack pnpm test --reporter=default --silent=false --no-color`
    - `git diff --check`（在项目根目录）

## Handoff and reception / 交接与接收

- **分配与授权**：总计划 `r1` / 分配编号 `T02-r1-20261216-2232` / 执行者 `前端开发`（`0SJ0T6H5401DJ`） / 频道任务 `0SJ1QB82002MX` / 授权依据 Conflua 频道 `0SJ0T1CXC0381` `seq: 30`
- **工作区、基线和前置版本**：主目录 `D:/SourceCodes/mywork/pomelo-orbit`，当前分支 `develop`，基线 `4d04d288`，无前置任务依赖
- **回报位置与渠道**：写回本文件「接收记录」与「Progress and submission / 进展与交付」，并将频道任务 `0SJ1QB82002MX` 更新为 `in_progress`，完成后通过 Conflua `message_publish` 在频道 `0SJ0T1CXC0381` 定向汇报 `@产品`（`0SJ0T41HW03P3`）并引用派发消息
- **接收记录**：已于 2026-12-16 22:34 核对总意图、总计划（`r1`）、任务文档及频道任务 `0SJ1QB82002MX`（已更新为 `in_progress`），确认工作区 `D:/SourceCodes/mywork/pomelo-orbit` 位于 `develop` @ `4d04d288`（无前置依赖，写范围严格限定于 `web/src/views/pipeline/`、`web/src/components/pipeline/`、`web/src/api/pipeline/*.test.ts` 及本任务文档），开始实施。

## Progress and submission / 进展与交付

- 进展与阻塞：已完成 `T02`（分配编号 `T02-r1-20261216-2232`）全部 P0-3、P0-4、P1-3 实施与全量零警告前端质量验证，无阻塞项。
- 交付：
  - **P0-3（全页异步竞态、首次挂载空白与卸载泄露修复）**：
    - 5 个页面（`PipelinePage.vue`、`PipelineDetail.vue`、`PipelineStagePage.vue`、`PipelineStageDetail.vue`、`PipelineSnapshotDetail.vue`）及各弹窗/卡片异步加载均引入递增请求序号、`activeProjectId` 核对与 `onUnmounted` 失效守卫，丢弃过期响应与过期异常。
    - 修复 `PipelinePage.vue` `watch(() => projectStore.activeProjectId)` 忽略 `null -> id` 导致的首次挂载空白，切项目时完整重置弹窗与临时选中状态；修复 `PipelineStagePage.vue` / `PipelineStageDetail.vue` 未捕获 `execute()` rejection；为 `PipelineDetail`、`PipelineStageDetail`、`PipelineSnapshotDetail` 补齐 `activeProjectId` 监听并在切路由/切项目时关闭全部弹窗与抽屉。
    - `PipelineDetail.vue` 将阶段模板加载从 `fetchPipeline()` 中移除（避免阶段模板失败误踢回 `/pipeline`），并为 `updateOutdatedStages` 循环补齐 `projectId`/`pipelineId`/`outdatedUpdateSeq`/`active` 中止守卫。
    - `StageDAGView.vue` 为 `refreshLayout` 的 `setTimeout(150)` 与 `requestAnimationFrame` 补齐 `onBeforeUnmount` 清理与活跃态守卫，防止卸载后调用 `fitView` / `updateNodeData`。
  - **P0-4（业务/校验缺陷修复与多余重拉消除）**：
    - 在 `pipelineVariables.ts` 统一 `canPipelineBindApplication` 真相源（包含 `docker_image` 产物检查），移除 `PipelineDetail` `openInfoDialog` 未捕获的 `selectedProjectId()` 抛错与死判断。
    - 修复 `PipelineStageNodeDialog` `sort_order` 显式非负整数校验（`validateStageSortOrder`）及 `name` 错误边框、`aria-invalid` 与 `@input` 清错。
    - 分离 `PipelinePage`（创建模板）、`PipelineEditDialog`、`PipelineVariableDialog` 与删除弹窗的字段错误与接口提交错误，补齐 `role="alert"`、`aria-invalid` 与 `@input` 清错；`PipelineStageDetail` 基础信息弹窗与 `StageArtifactsCard` 补内联提交错误与产物重名校验。
    - 修复 `PipelineInstantiateDialog` `versionForkStrategy` 使用本地化选项标签（`最新版本`/`固定版本`）、清空回退 `'latest'` 及切 `'fixed'` 尚未选版本时不误报无版本错误。
    - 补全操作中按钮 `:disabled`（含 `VariableDeclarationsTable` 新增向后兼容的可选 `disabled` prop）防连点，补齐 `PipelineStagePage` 删末页最后一条时页码回退（`page > 1` 减 1）。
    - 消除 4 处多余重拉：`?instantiate=` 单次 `pipelineApi.get`、`PipelineEditDialog` 仅在可绑定应用时拉取应用列表、`PipelineInstantiateDialog` 无 `docker_image` 产物时不拉应用版本、`updateOutdatedStages` 全部成功时不重拉流水线详情；阶段模板改为打开引入阶段弹窗时懒加载。
  - **P1-3（死代码清理、共享弹窗抽取、三大巨石页拆解与单测补齐）**：
    - 清理 `StageNode.vue` 未使用 `readonly`/`selected`/`click` emit 及无条件 `cursor-pointer`（仅在存在 `stageRun` 时可点击）；清理 `StageDAGView.vue` 未使用 `showMinimap` 与 `@vue-flow/minimap` 静态依赖；清理 `PipelineDetail.vue` 死字段 `infoErrors.applicationId` 与内联 `import(...)` 类型注解。
    - 新增纯逻辑模块 `web/src/views/pipeline/pipelineVariables.ts` 与 8 个拆分组件：跨页共享 `PipelineEditDialog.vue`，以及 `PipelineInstantiateDialog.vue`、`PipelineStageNodeDialog.vue`、`PipelineImagePushCard.vue`、`PipelineRunDialog.vue`、`PipelineVariableDialog.vue`、`StageScriptDrawer.vue`、`StageArtifactsCard.vue`。
    - 页面行数变化：`PipelineDetail.vue`（1,501→765 行，-49%）、`PipelinePage.vue`（915→558 行，-39%）、`PipelineStageDetail.vue`（566→374 行，-34%）、`PipelineStagePage.vue`（355 行）、`PipelineSnapshotDetail.vue`（201 行）。
    - 新增 11 个轻量零警告单测文件：`web/src/api/pipeline/pipeline.test.ts`、`web/src/api/pipeline/pipeline_stage.test.ts`、`web/src/components/pipeline/StageDAGView.test.ts`、`web/src/views/pipeline/pipelineVariables.test.ts`、`PipelineEditDialog.test.ts`、`PipelineInstantiateDialog.test.ts`、`PipelineStageNodeDialog.test.ts`、`PipelinePage.test.ts`、`PipelineDetail.test.ts`、`PipelineStagePage.test.ts`、`PipelineStageDetail.test.ts`；原有 `StageViewTabs.test.ts`、`VariableDeclarationsTable.test.ts`、`archiveBindings.test.ts` 保持全绿。
- 版本和证据：
  - 工作区与基线：`D:/SourceCodes/mywork/pomelo-orbit`，分支 `develop` @ `4d04d288`（未新开分支，未执行 `git commit`/`git push`）。
  - 变更范围严格限定在 `web/src/views/pipeline/`、`web/src/components/pipeline/`、`web/src/api/pipeline/*.test.ts` 及本任务文档；保持 `archiveBindings.ts`、`web/src/api/pipeline/{pipeline,pipeline_stage}.ts` 及共享组件对外契约 100% 兼容，未触碰 `web/src/gen/*`、`web/src/router/*`、`web/src/components/ui/*`、`web/src/views/pipeline_run/*`、`web/src/views/repository/*`、后端文件及 `pomelo-orbit-1216`。
- 检查和验收：
  - `web/` 下 `corepack pnpm format`：通过（All matched files use Prettier code style）。
  - `web/` 下 `corepack pnpm lint:fix`：通过（0 error、0 warning）。
  - `web/` 下 `corepack pnpm typecheck`：通过（`vue-tsc --noEmit` 0 error）。
  - `web/` 下 `corepack pnpm test --reporter=default --silent=false --no-color src/api/pipeline src/components/pipeline src/views/pipeline`：通过（16 个测试文件、40 个用例全过，零警告、零 stderr）。
  - `web/` 下 `corepack pnpm test --reporter=default --silent=false --no-color`：通过（98 个测试文件、348 个用例全过，零警告、零 stderr）。
  - 根目录 `git diff --check`：通过（退出码 0）。
  - 对应验收标准 `A04`–`A06` 均已满足。
- 风险与未完成项：无。保持频道任务 `0SJ1QB82002MX` 为 `in_progress`，待 `@产品` 审查验收后由主责统一收口。
