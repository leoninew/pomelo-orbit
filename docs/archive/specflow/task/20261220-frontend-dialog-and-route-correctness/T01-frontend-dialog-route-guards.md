# Task T01: 20261220-frontend-dialog-and-route-correctness — RouteDetail 修复、AppDialog busy 护栏与陈旧上下文竞态防护

最后修改时间: 2026-12-20 15:41:00

## 元信息
- **状态**: `Accepted`
- **负责人**: `@前端开发`
- **关联 Plan**: [20261220-frontend-dialog-and-route-correctness.md](../../plan/20261220-frontend-dialog-and-route-correctness.md)
- **基线提交**: `23b0df39`（分支 `develop`，不新开分支、不提交）

## 写范围（严格限制在 `web/` 非生成文件内，严禁触碰后端、`proto/` 与 `web/src/gen/proto/**`）
- `web/src/components/ui/AppDialog.vue`（+ 新增 `AppDialog.test.ts`）
- `web/src/views/route/RouteDetail.vue`（+ 新增/补充 `RouteDetail.test.ts`）
- 接线 `:busy` 的 11 个业务文件：`GatewayOperationDialogs.vue`、`ApplicationDetail.vue`、`ApplicationPage.vue`、`VersionComponentDetail.vue`、`VersionDetail.vue`、`EnvironmentPage.vue`、`PipelineDetail.vue`、`PipelinePage.vue`、`PipelineStageDetail.vue`、`PipelineStagePage.vue`、`ServiceDetail.vue`（含 `RouteDetail.vue` 共 12 文件）
- 陈旧上下文写操作守卫：`ApplicationDetail.vue`、`PipelineDetail.vue`、`PipelinePage.vue`、`PipelineInstantiateDialog.vue`（+ 对应轻量单测补充）

## 验收条款（A01–A04）

### A01. `AppDialog.vue` 原生 `busy` 防误关护栏与全量接线
1. `web/src/components/ui/AppDialog.vue` 新增可选 `busy?: boolean`（默认 `false`）：当 `busy === true` 时，`openModel` 拒绝 `false` 变更且 `<DialogContent>` 阻止 `escape-key-down`、`pointer-down-outside`、`interact-outside`。
2. 新增轻量单测 `web/src/components/ui/AppDialog.test.ts` 断言 `busy=true` 拦截关闭、`busy=false` 放行。
3. 为 Plan 第 2 节列出的全部 12 个业务文件中的写操作 `<AppDialog>` 接上 `:busy`（确保全仓写操作 `v-model:open` `<AppDialog>` 零遗漏，纯信息只读弹窗除外）。

### A02. `RouteDetail.vue` 响应式路由/切项目与异步守卫修复
1. `routeId` 改为响应式 `computed`，`provideLogStreamCache` 跟随 `routeId.value` 与 `projectStore.activeProjectId`；监听 `[routeId, () => projectStore.activeProjectId]`（`immediate: true`），切换时关闭全部弹窗/抽屉、清空状态并重载。
2. `fetchRoute`/`loadGatewayForLogs` 引入递增请求序号、`active` 卸载守卫与冷加载空项目静默等待，`catch` 中安全核对上下文且不调用可能抛错的 `selectedProjectId()`。
3. `handleSetEnabled`/`handleDelete` 补齐 `operating` 与 post-await `(projectId, targetRouteId)` 上下文守卫。
4. 新增轻量单测 `web/src/views/route/RouteDetail.test.ts` 覆盖同页切路由重载、切项目关闭弹窗与过期错误不误跳。

### A03. 4 个业务文件写操作陈旧上下文竞态防护
1. `ApplicationDetail.vue`：为删除应用/版本/组件及版本状态变更写操作补齐 `await` 后 `(active, projectId, applicationId)` 守卫，补齐缺失的 `type="button"`。
2. `PipelineDetail.vue`：`deletePipeline` 补齐 `await` 后 `(active, projectId, pipelineId)` 守卫。
3. `PipelinePage.vue`：`createTemplate` 与 `deletePipeline` 补齐 `await` 后 `(active, projectId)` 守卫。
4. `PipelineInstantiateDialog.vue`：`submit` 补齐 `await` 后 `(active, open, projectId, template.id)` 守卫，避免切项目后误发 `created` 跨项目跳转；同步补充对应轻量单测断言。

### A04. 必跑验证
- `Set-Location web; corepack pnpm lint:fix; corepack pnpm typecheck; corepack pnpm test --reporter=default --silent=false --no-color`（全绿且 **0 warnings**）
- 仓根：`task check`（`0 issues.`）、`git diff --check`

## 交付与自验记录
- **完成时间**: `2026-12-20 15:38:40`
- **分配编号 / 频道任务**: `M13-T01-r1-20261220-1538` / `0SK7Y2MD80118`（保持 `in_progress` 待 `@产品` 验收后置 `done`）
- **基线 / 分支**: `develop` @ `23b0df39`（未新开分支、未提交/推送）

### 变更摘要
1. **A01 — `AppDialog.vue` 原生 `busy` 护栏 + 12 文件写弹窗全量接线**：
   - `web/src/components/ui/AppDialog.vue` 新增可选 `busy?: boolean`（默认 `false`）：`openModel.set` 在 `!value && props.busy` 时拦截关闭；`<DialogContent>` 绑定 `@escape-key-down`、`@pointer-down-outside`、`@interact-outside` 在 `busy` 时执行 `event.preventDefault()`。
   - 扩展 `web/src/components/ui/AppDialog.test.ts`（既有文件），新增 `busy: true` 拦截关闭请求与 dismiss 事件用例（并保持 `busy: false` 正常关闭）。
   - 为全部 12 个目标业务文件的 20 处写操作 `<AppDialog>` 接上 `:busy`（18 处 `v-model:open` + `ApplicationDetail.vue` / `VersionDetail.vue` 2 处 `:open` 删除弹窗）：`GatewayOperationDialogs.vue`（2）、`ApplicationDetail.vue`（3）、`ApplicationPage.vue`（2）、`VersionComponentDetail.vue`（1）、`VersionDetail.vue`（2）、`EnvironmentPage.vue`（1）、`PipelineDetail.vue`（1）、`PipelinePage.vue`（2）、`PipelineStageDetail.vue`（2）、`PipelineStagePage.vue`（2）、`RouteDetail.vue`（1）、`ServiceDetail.vue`（1）。
   - 全仓 `v-model:open` `<AppDialog` 扫描确认仅余 `AppUserMenu.vue` 关于弹窗与 `SshInitializationCommandDialog.vue` 两个纯只读弹窗未接 `:busy`。
2. **A02 — `RouteDetail.vue` 响应式路由/切项目与异步守卫修复**：
   - `routeId` 改为 `computed(() => String(currentRoute.params.id ?? ''))`，`provideLogStreamCache` 跟随 `${projectStore.activeProjectId ?? ''}:${routeId.value}`。
   - 用 `watch([routeId, () => projectStore.activeProjectId], ..., { immediate: true })` 替代 `onMounted`，切换时关闭全部弹窗/抽屉并清空 `deleteSubmitError`、`routeData`、`gatewayForLogs`。
   - `fetchRoute`/`loadGatewayForLogs` 引入 `active`、`loadRequestSeq` 与冷加载空项目静默等待，`catch` 核对当前上下文后安全回退 `projectPath(projectId, '/routes')`，移除会抛错的 `selectedProjectId()`。
   - `handleSetEnabled`/`handleDelete` 补 `operating` 守卫与 `await` 后 `(active, projectId, targetRouteId)` 上下文校验；新增轻量单测 `web/src/views/route/RouteDetail.test.ts`（覆盖冷加载静默等待、切路由重载、切项目关窗与过期错误不误跳）。
3. **A03 — 4 个业务文件写操作陈旧上下文竞态防护**：
   - `ApplicationDetail.vue`：`handleDeleteOk`/`handlePublish`/`handleUnpublish`/`handleDeleteVersionOk`/`deleteComponent` 补 `await` 后 `isCurrentAppContext(projectId, currentAppId)` 校验与 `onUnmounted` `active = false`，并补齐模板缺失的 `type="button"`。
   - `PipelineDetail.vue`：`deletePipeline` 补 `await` 后 `(active, projectId, currentPipelineId)` 守卫。
   - `PipelinePage.vue`：`createTemplate`/`deletePipeline` 补 `await` 后 `(active, projectId)` 守卫，`openDeleteDialog` `nextTick` 后核对 `(active, projectId)`。
   - `PipelineInstantiateDialog.vue`：`submit` 补 `await` 后 `(active, props.open, projectId, template.id)` 守卫；扩展 `PipelineInstantiateDialog.test.ts` 覆盖切项目后陈旧完成不 emit `created`（复用 `mountDialog` helper，零 ESLint 警告）。

### 实跑验证证据（A04）
- 全仓 `v-model:open` `<AppDialog` 漏接 `:busy` 扫描：**0 处写操作遗漏**（仅余 `AppUserMenu.vue` About 与 `SshInitializationCommandDialog.vue` 两个只读弹窗）
- `web/` `corepack pnpm lint:fix`：**exit 0（0 errors, 0 warnings）**
- `web/` `corepack pnpm typecheck`：**exit 0（0 errors）**
- `web/` `corepack pnpm test --reporter=default --silent=false --no-color`：**178 passed (178), 584 passed (584)，0 warnings，Duration 9.28s**
- 仓根 `task check`：**exit 0**（Prettier `All matched files use Prettier code style!`、`golangci-lint` `0 issues.`）
- 仓根 `git diff --check`：**exit 0**

### 写边界自检
- 已修改 16 个文件（`+371/-60`）+ 新增 `web/src/views/route/RouteDetail.test.ts`，均严格位于 `web/` 非生成文件及本任务单交付记录内；未触碰后端、`proto/`、`web/src/gen/proto/**`，未新开分支、未提交/推送。
