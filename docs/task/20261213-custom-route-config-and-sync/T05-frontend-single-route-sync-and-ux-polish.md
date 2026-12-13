# Task / 子任务 T05：前端彻底移除批量同步、单条同步成功自动关闭模态窗、孤儿清理与截断修复

最后修改时间: 2026-12-13 19:12:00

## Coordination metadata / 协调信息

- **Task ID**：`T05`（频道任务 `T7`）
- **Plan basis**：[Plan `rev-2`](../../plan/20261213-custom-route-config-and-sync.md)
- **Authoritative root**：`d:/sourcecodes/mywork/pomelo-orbit`
- **Owner / Assignee**：`前端开发（0SH11F0JR017V）`
- **Assignment ID**：`A-T05-1`
- **Status**：`in_progress`
- **Depends on**：`T04`（已审查接受，且 `web/src/gen/proto/orbit/v1/route/route.ts` 已更新）
- **Coverage**：`A02`、`A04`、`A06`（`rev-2` 前端 UI、单测与双语文案）

## Goal and scope / 目标与范围

基于 `T04` 生成的最新单条同步 TS Proto 契约，在前端彻底移除批量同步，实现同步成功后弹出 toast 并自动关闭模态窗、状态检查弹窗内单条孤儿「清理」，以及路由列表长路径前缀/域名溢出修复。

### 1. API 客户端对齐（`web/src/api/route/route.ts`）
- `previewSync` 与 `confirmSync` 直接复用 `T04` 生成的新 `RouteSyncPreviewReq` / `RouteSyncPreviewResp` / `RouteSyncConfirmReq` / `RouteSyncConfirmResp` 类型，保持路径 `POST /api/route/sync/preview` 与 `POST /api/route/sync/confirm`（`timeout: 0`）。

### 2. 单条同步模态窗（`web/src/components/route/RouteSyncDialog.vue`）
- Props 收敛为纯单条：`open: boolean`、`routeId?: string`、`orphanRouteName?: string`（彻底移除 `scope` 与 `routeIds`）。
- 预览请求：当 `props.orphanRouteName` 非空时传 `{ orphan_route_name: props.orphanRouteName }`，否则传 `{ route_id: props.routeId ?? '' }`。
- 预览展示：保留简洁单行表格（名称 + `external_file_changed` 警告徽章与 tooltip、操作、协议与证书 tooltip、规则、状态）及默认不勾选的「强制覆盖外部修改的网关文件」复选框（当 `preview.item?.external_file_changed` 为真时展示）。
- 确认执行：单次调用 `routeApi.confirmSync(projectId, { route_id: currentItem.route_id, business_hash: currentItem.business_hash, publication_hash: currentItem.publication_hash, force_overwrite: forceOverwrite.value })`：
  - **成功（`response.result?.code === 'route_sync_completed'`）**：弹出 `toast.success(t('route.syncConfigurationComplete'))`，触发 `emit('synced')` 与 `emit('finished')`，并**立即自动关闭模态窗**（直接 `emit('update:open', false)`，确保不被 `syncOperating` 拦截）。
  - **失败（结果非 `route_sync_completed` 或请求抛错）**：保留模态窗打开，更新行状态为 `failed` 并展示失败原因，同时 `toast.error(...)`，允许用户点击「重新预览」或「取消」。
- 补充错误码翻译：在 `zh-CN.ts` 与 `en-US.ts` 的 `route.syncErrorCodes` 中新增 `route_sync_orphan_unmanaged` 与 `route_sync_orphan_owned_by_live_route`。

### 3. 路由列表页与详情页（`RoutePage.vue` & `RouteDetail.vue`）
- `web/src/views/route/RoutePage.vue`：
  - **移除顶部「全部同步」按钮**及相关死代码（`openProjectSyncModal`、`hasUnsyncedRoutes`、`RefreshCw` 图标导入）；工具栏右侧仅保留「状态检查」与「创建路由」。
  - `syncTarget` 改为单条目标（`{ routeId?: string; orphanRouteName?: string }`），传递给 `<RouteSyncDialog>`。
  - **修复表格文本溢出**：为 `path_prefix` 列（及 `domain` 列）加上 `max-w-0` 并使用共享组件 `<AppTruncatedText>`，彻底解决长路径前缀（如 `/gw-9b049beb8dc0165c`）溢出压到右侧「目标服务」列的问题（对启用 HTTP 路由的 `domain` 外链保持 `<ExternalLink class="size-3 shrink-0" />` 且文本支持省略与 tooltip）。
- `web/src/views/route/RouteDetail.vue`：
  - `<RouteSyncDialog>` 改为仅传 `:route-id="routeData?.id"`，移除 `scope="selected"` 与 `:route-ids`。

### 4. 状态检查弹窗单条孤儿清理与去批量（`RouteStatusCheckDialog.vue` & `routeStatusCheck.ts`）
- `web/src/views/route/components/routeStatusCheck.ts`：
  - `RouteStatusSyncTarget` 收敛为 `{ routeId?: string; orphanRouteName?: string }`；
  - 移除 `resolveAbnormalRouteSyncTarget`（批量同步异常项逻辑）；
  - 新增 `canCleanOrphanStatusCheckItem(item)`（`item.runtime_status === 'orphan' && Boolean(item.route_name)`）。
- `web/src/views/route/components/RouteStatusCheckDialog.vue`：
  - **移除底部「同步异常项」按钮**，底部仅保留「关闭」与「重新检查」。
  - 操作列：
    - `canSyncStatusCheckItem(item)`（`not_effective` / `drifted` 且有 `route_id`）显示「同步」，点击关闭状态检查窗并触发 `emit('sync', { routeId: item.route_id })`；
    - `canCleanOrphanStatusCheckItem(item)`（`orphan` 且有 `route_name`）显示「清理」（`t('route.statusCheck.cleanOrphan')`），点击关闭状态检查窗并触发 `emit('sync', { orphanRouteName: item.route_name })`；
    - 其余显示 `-`。

### 5. 双语文案与轻量单测
- `web/src/i18n/locales/{zh-CN,en-US}.ts`：移除不再使用的 `route.syncAll` / `route.statusCheck.syncAbnormal`（若无他处引用），新增 `route.statusCheck.cleanOrphan`、`route.syncErrorCodes.route_sync_orphan_unmanaged`、`route.syncErrorCodes.route_sync_orphan_owned_by_live_route`。
- 遵循 `best-practices:frontend-unit-testing` 规范更新轻量单测：
  - `web/src/api/route/route.test.ts`：覆盖单条 `previewSync`（`route_id` / `orphan_route_name`）与 `confirmSync`；
  - `web/src/views/route/components/routeStatusCheck.test.ts`：覆盖 `canSyncStatusCheckItem`、`canCleanOrphanStatusCheckItem` 与徽章色调；
  - 新增轻量单测或逻辑单测验证同步成功后自动关闭与失败保留行为（严禁整页串联或重型集成测试）。

## Writable files / 可写范围

- `web/src/` 下与本任务相关的文件（**严禁修改 `web/src/gen/`**）
- 本任务文档 `docs/task/20261213-custom-route-config-and-sync/T05-frontend-single-route-sync-and-ux-polish.md` 的 `Progress and submission` 章节
- **禁止修改**：`cmd/`、`internal/`、`sql/`、`proto/`、`web/src/gen/`、`docs/handbook/`。

## Verification / 验证命令

- 在 `web/` 运行：
  - `corepack pnpm lint:fix`
  - `corepack pnpm typecheck`
  - `corepack pnpm format`
  - `corepack pnpm test --reporter=default --silent=false --no-color`
- 在仓库根目录运行：`git diff --check -- web/src/`

## Progress and submission / 进度与提交

- **接收与执行状态**：前端开发（`0SH11F0JR017V`）已接收任务 `A-T05-1`（频道任务 `T7` 已置为 `in_progress`）并完成全部改动，无阻塞。
- **实际改动摘要**：
  - `web/src/components/route/RouteSyncDialog.vue`：Props 收敛为 `open`、`routeId`、`orphanRouteName`（移除 `scope`、`routeIds` 及批量循环状态）；预览按 `orphanRouteName` / `routeId` 互斥传 `{ route_id, orphan_route_name }`；单条确认调用 `confirmSync` 传入 `route_id` / `business_hash` / `publication_hash` / `force_overwrite`；成功（`response.result?.code === 'route_sync_completed'`）时弹出 `toast.success(t('route.syncConfigurationComplete'))`、触发 `synced` 与 `finished` 并直接 `emit('update:open', false)` 自动关闭模态窗；失败时保持模态窗打开展示错误并支持「重新预览」。
  - `web/src/views/route/RoutePage.vue`：彻底移除顶部「全部同步」按钮及 `openProjectSyncModal` / `hasUnsyncedRoutes` / `RefreshCw` 死代码，工具栏保留「状态检查」与「创建路由」；为 `domain`（启用 HTTP 路由外链内嵌套 `<AppTruncatedText>` 且保留 `<ExternalLink class="size-3 shrink-0" />`）与 `path_prefix` 列加上 `max-w-0` + `<AppTruncatedText>` 修复长文本溢出压列问题；`<RouteSyncDialog>` 改为传 `:route-id` / `:orphan-route-name`。
  - `web/src/views/route/RouteDetail.vue`：`<RouteSyncDialog>` 收敛为仅传 `:route-id="routeData?.id"`。
  - `web/src/views/route/components/routeStatusCheck.ts` & `RouteStatusCheckDialog.vue`：移除 `resolveAbnormalRouteSyncTarget` 与底部「同步异常项」批量按钮（仅保留「关闭」与「重新检查」）；新增 `canCleanOrphanStatusCheckItem`，行内 `orphan` 行增加「清理」按钮触发单条 `orphanRouteName` 预览与撤下。
  - `web/src/i18n/locales/{zh-CN,en-US}.ts`：移除 `route.syncAll` 与 `route.statusCheck.syncAbnormal`，补齐 `route.statusCheck.cleanOrphan`、`route.syncErrorCodes.route_sync_orphan_unmanaged`、`route.syncErrorCodes.route_sync_orphan_owned_by_live_route`。
  - 轻量单测：更新 `web/src/api/route/route.test.ts` 与 `web/src/views/route/components/routeStatusCheck.test.ts`，新增 `web/src/components/route/RouteSyncDialog.test.ts` 覆盖单条同步成功自动关闭、失败保留弹窗与 `orphanRouteName` / `force_overwrite` 行为。
- **验证与门禁结果**（2026-12-13 实跑）：
  - `web/` `corepack pnpm lint:fix`：通过（0 errors, 0 warnings）。
  - `web/` `corepack pnpm typecheck`：通过。
  - `web/` `corepack pnpm format`：通过。
  - `web/` `corepack pnpm test --reporter=default --silent=false --no-color`：55 个测试文件、244 条用例全部通过，无警告。
  - 仓库根目录 `git diff --check -- web/src/`：通过。
