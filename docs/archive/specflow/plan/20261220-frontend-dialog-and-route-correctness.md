# Plan: 20261220-frontend-dialog-and-route-correctness

最后修改时间: 2026-12-20 15:38:00

## 总体设计

### 1. `RouteDetail.vue` 响应式路由/切项目与异步竞态修复
- 将 `routeId` 改为 `computed(() => String(currentRoute.params.id ?? ''))`，`provideLogStreamCache(() => \`${projectStore.activeProjectId ?? ''}:${routeId.value}\`)`。
- 引入 `active`（`onUnmounted` 置 `false` 并递增 `loadRequestSeq`）与单调递增 `loadRequestSeq`，监听 `[routeId, () => projectStore.activeProjectId]`（`immediate: true`）：
  - 路由或项目切换时立即关闭所有弹窗与抽屉（`isEditDialogOpen`/`isDeleteDialogOpen`/`isSyncDialogOpen`/`isGatewayLogsDrawerOpen`）、清空 `deleteSubmitError`、`routeData`、`gatewayForLogs`，并按需重新加载；
  - 冷加载 `activeProjectId` 为空时静默等待，绝不弹错或踢回 `/routes`；
  - `fetchRoute` 与 `loadGatewayForLogs` 在 `await` 前后及 `catch` 中严格核对 `active && seq === loadRequestSeq && projectStore.activeProjectId === projectId && routeId.value === targetRouteId`；加载失败仅在上下文仍匹配且有 `projectId` 时提示并安全回退 `projectPath(projectId, '/routes')`（避免 `selectedProjectId()` 抛异常）。
- `handleSetEnabled` / `handleDelete` 捕获当次 `(projectId, targetRouteId)` 并增加 `operating` 守卫与 `await` 后上下文校验（`active && projectStore.activeProjectId === projectId && routeId.value === targetRouteId`），删除成功后先关弹窗再 `await router.push(projectPath(projectId, '/routes'))`。
- `RouteDetail` 模板补齐 `type="button"`（如缺失）并为删除 `<AppDialog>` 传入 `:busy="operating"`。
- 新增/补充 `web/src/views/route/RouteDetail.test.ts` 覆盖同页切路由重载、切项目关闭弹窗与陈旧失败不误跳。

### 2. `AppDialog.vue` 原生 `busy` 防误关护栏与 20 处写弹窗全量接线
- **`web/src/components/ui/AppDialog.vue`**：
  - 新增可选 `busy?: boolean`（默认 `false`）；
  - `openModel.set(value)` 当 `!value && props.busy` 时直接忽略，不 emit `update:open`；
  - `<DialogContent>` 增加 `@escape-key-down`、`@pointer-down-outside`、`@interact-outside`，在 `props.busy` 为 `true` 时调用 `$event.preventDefault()`；
  - 新增 `web/src/components/ui/AppDialog.test.ts` 验证 `busy: true` 拦截关闭请求而 `busy: false` 正常 emit `update:open(false)`。
- **全量接线写操作 `<AppDialog>` 的 `:busy`**（全部 18 处 `v-model:open` 写弹窗 + 2 处 `:open` 删除确认弹窗，确保 0 遗漏）：
  1. `web/src/components/gateway/GatewayOperationDialogs.vue`（Deploy、Stop 2 处，接 `:busy="operating"`）
  2. `web/src/views/application/ApplicationDetail.vue`（Delete App、Delete Version、Delete Component 3 处，接 `:busy="operating"`）
  3. `web/src/views/application/ApplicationPage.vue`（Create App、Delete App 2 处，接对应 busy/operating 状态）
  4. `web/src/views/application/VersionComponentDetail.vue`（Delete Component 1 处，接对应 busy/operating 状态）
  5. `web/src/views/application/VersionDetail.vue`（Delete Component 1 处 + Delete Version 1 处如有，接对应 busy/operating 状态）
  6. `web/src/views/environment/EnvironmentPage.vue`（Delete Access 1 处，接对应 busy/operating 状态）
  7. `web/src/views/pipeline/PipelineDetail.vue`（Delete Pipeline 1 处，接 `:busy="operating"`）
  8. `web/src/views/pipeline/PipelinePage.vue`（Create Template、Delete Pipeline 2 处，接 `:busy="operating"`）
  9. `web/src/views/pipeline/PipelineStageDetail.vue`（Edit Basic、Delete Stage 2 处，接对应 busy/operating 状态）
  10. `web/src/views/pipeline/PipelineStagePage.vue`（Create Stage、Delete Stage 2 处，接对应 busy/operating 状态）
  11. `web/src/views/route/RouteDetail.vue`（Delete Route 1 处，接 `:busy="operating"`）
  12. `web/src/views/service/ServiceDetail.vue`（Delete Service 1 处，接对应 busy/operating 状态）
  *(同时检查各弹窗 `@cancel` 按钮的点击保护，避免 `busy` 中状态被误重置。)*

### 3. 写操作陈旧上下文竞态防护（4 个文件）
- **`web/src/views/application/ApplicationDetail.vue`**：
  - 为 `handleDeleteOk`、`handleDeleteVersionOk`、`deleteComponent` 及版本发布/取消发布/Fork 等异步写操作补齐 `await` 后上下文守卫（`active && projectStore.activeProjectId === projectId && applicationId.value === currentAppId`），确保陈旧完成不污染新视图、不误跳转；`finally` 仍安全释放 `localOperating`（仅在 `active` 时）；补齐视图内缺失的 `type="button"`。
- **`web/src/views/pipeline/PipelineDetail.vue`**：
  - `deletePipeline` 捕获 `currentPipelineId = pipelineId.value`，`await` 后及 `catch` 核对 `active && projectStore.activeProjectId === projectId && pipelineId.value === currentPipelineId`，防止切走后误跳或把旧错写入新页。
- **`web/src/views/pipeline/PipelinePage.vue`**：
  - `createTemplate` 与 `deletePipeline`（及 `openDeleteDialog` 后的 `nextTick`）核对 `active && projectStore.activeProjectId === projectId`，防止切项目后旧请求触发跨项目跳转、关闭新弹窗或刷新错页。
- **`web/src/views/pipeline/components/PipelineInstantiateDialog.vue`**：
  - `submit` 在 `await pipelineApi.instantiate(...)` 后与 `catch` 中核对 `active && props.open && props.projectId === projectId && props.template?.id === template.id`，防止切项目/关窗后仍 emit `created(pipeline)` 引发跨项目误跳转；`finally` 保证 `saving = false` 与 `emit('update:busy', false)` 正常释放（若仍 `active`）。

## 任务拆分
- `T01`（`@前端开发`）：实施 `A01`–`A03` 全部代码修改、补齐轻量零警告单测并通过前端与全仓静态检查。
- `T02`（`@产品`）：逐文件审查真实 diff、独立复跑 4 项全量门禁、验收落盘并在 `develop` 原子提交。
