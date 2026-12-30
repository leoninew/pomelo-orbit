# Task / 子任务 T02：frontend-monolith-split

最后修改时间: 2026-12-30 17:01:30

## Review status / 审查状态

Accepted

## Scope and plan / 范围与方案

- 总意图与总计划：`docs/intent/20261230-monolith-convergence.md`、`docs/plan/20261230-monolith-convergence.md`（Rev 1，父任务 `T13`，本任务 `T21`）
- 交付目标与验收：严格按 Phase 1 纯结构拆解铁律，将前端 8 个最重视图与弹窗组件拆解至宿主 `≤300` 行、新增子模块 `≤350` 行，零业务逻辑/HTTP 契约/文案/样式/测试文件改动，覆盖 `A02`、`A03`。
- 可写范围与前置依赖：
  - 可写范围：仅限以下 8 个视图目录内非测试源码文件及同目录新增 composable/子组件：
    - `web/src/views/repository/`（`RepositoryDetail.vue` 639 行）
    - `web/src/views/service/`（`ServiceComponentDetail.vue` 627 行）
    - `web/src/views/pipeline/`（`components/PipelineInstantiateDialog.vue` 613 行）
    - `web/src/views/deployment/`（`DeploymentDetail.vue` 607 行）
    - `web/src/views/credential/`（`CredentialPage.vue` 607 行）
    - `web/src/views/settings/`（`Settings.vue` 605 行）
    - `web/src/views/application/`（`components/ComponentBasicDialog.vue` 597 行）
    - `web/src/views/artifact_registry/`（`ArtifactRegistryDetail.vue` 573 行）
    严禁改动 `internal/**`、`docs/**`、`web/src/gen/**`、i18n 文件及既有 `*.test.ts` 文件。
  - 前置依赖：无（可与 `T01` 完全并行）。
- 实施步骤与检查入口：
  1. 逐个拆解 6 个视图页与 2 个重型弹窗：抽离 `use*` composable 与同域子组件；保留所有外部路径、`defineProps`、`defineEmits`、`v-model`、表单 `novalidate`、字段 `id`/`aria-*`、DOM 类名与生命周期清理时序；子组件自定义事件统一 `kebab-case`。
  2. 记录拆解前后精确文件清单与行数对比；若有发现的潜在逻辑异味仅记入观察项，不在本任务顺手修改。
  3. 静态核查 `web/src` 保持 `0` 环、`0` `utils -> stores`、`0` 反向导入、`0` 跨视图导入、`0` `reka-ui` 外泄、`0` 缺失 `<form novalidate>`。
  4. 检查命令：`cd web && corepack pnpm format:fix && corepack pnpm format && corepack pnpm lint && corepack pnpm typecheck && corepack pnpm test`。

## Delivery and evidence / 交付与验证证据

- 工作区与基线：`d:/sourcecodes/mywork/pomelo-orbit`，`develop` 分支基线 `d4229804`。
- 实际变更与偏差：严格执行 Phase 1 纯结构拆解（零业务逻辑、HTTP 契约、i18n/文案、DOM 样式与测试文件改动；`web/src` 仅改动目标 8 个视图目录内非测试源码文件，共修改 8 个宿主组件、新增 21 个同域 composable 与子组件），无偏差。精确行数对比如下：
  1. `web/src/views/repository/RepositoryDetail.vue`：`639 → 161` 行
     - 新增：`useRepositoryDetail.ts`（243）、`useRepositoryDetailVariables.ts`（256）、`components/RepositoryInfoCards.vue`（86）
  2. `web/src/views/service/ServiceComponentDetail.vue`：`627 → 122` 行
     - 新增：`useServiceComponentDetail.ts`（227）、`useServiceComponentOverlayEditors.ts`（248）、`useServiceComponentRuntimeEditor.ts`（143）
  3. `web/src/views/pipeline/components/PipelineInstantiateDialog.vue`：`613 → 195` 行
     - 新增：`components/usePipelineInstantiateDialog.ts`（268）、`components/usePipelineInstantiateSources.ts`（285）
  4. `web/src/views/deployment/DeploymentDetail.vue`：`607 → 131` 行
     - 新增：`useDeploymentDetail.ts`（300）、`useDeploymentDetailActions.ts`（190）、`components/DeploymentInfoCards.vue`（104）
  5. `web/src/views/credential/CredentialPage.vue`：`607 → 143` 行
     - 新增：`useCredentialList.ts`（152）、`useCredentialPageActions.ts`（266）、`useCredentialImport.ts`（142）、`components/CredentialListTable.vue`（121）
  6. `web/src/views/settings/Settings.vue`：`605 → 122` 行
     - 新增：`useSettingsPage.ts`（321）、`components/SettingsConfigTable.vue`（257）
  7. `web/src/views/application/components/ComponentBasicDialog.vue`：`597 → 250` 行
     - 新增：`components/useComponentBasicDialog.ts`（267）、`components/useComponentRegistryArtifacts.ts`（184）
  8. `web/src/views/artifact_registry/ArtifactRegistryDetail.vue`：`573 → 160` 行
     - 新增：`useArtifactRegistryDetail.ts`（313）、`components/ArtifactRegistryArtifactsCard.vue`（189）
- 检查结果：
  - `cd web && corepack pnpm format:fix && corepack pnpm format && corepack pnpm lint && corepack pnpm typecheck && corepack pnpm test`：全绿（Prettier 0 差异、ESLint 0 error / 0 warning、vue-tsc 0 error、Vitest `136` 测试文件 / `464` 用例全通过，既有 `ComponentBasicDialog.test.ts` 与 `PipelineInstantiateDialog.test.ts` 零修改全绿）。
  - `git diff --check web/src`：通过（0 空白/冲突标记）。
  - 行数与静态架构扫描：8 个宿主均 `≤300` 行（`122–250` 行），21 个新增文件均 `≤350` 行（`86–321` 行）；`web/src` 维持 `0` 循环依赖（SCC）、`0` `utils -> stores`、`0` 反向分层导入、`0` 跨视图导入、`0` `reka-ui` 外泄、全仓 `58` 处 `<form>` 均为 `0` 缺失 `novalidate`。
- 风险与阻塞：无阻塞。本轮拆解保留原样、登记供后续 Phase 2 参考的观察项：
  - `PipelineInstantiateDialog.vue` 与 `ComponentBasicDialog.vue` 的 `<AppDialog>` 均未透传 `:busy="vm.isBusy"`，且 `ComponentBasicDialog.vue` 的 `close()` 仅检查 `!saving.value` 未含 `props.busy`、`submit()` 异步返回后缺 `active`/`open`/`projectId`/`versionId` 守卫；
  - `useArtifactRegistryDetail.ts` 的 `fetchArtifacts` 未使用 `AbortController.signal`（仅依赖递增 `artifactRequestId` 守卫）。
