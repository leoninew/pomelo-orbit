# Plan: 20261220-frontend-shared-primitives-unification

最后修改时间: 2026-12-20 13:49:00

## 关联文档
- Intent: [20261220-frontend-shared-primitives-unification.md](../intent/20261220-frontend-shared-primitives-unification.md)
- Tasks:
  - [T01-frontend-shared-primitives-unification.md](../task/20261220-frontend-shared-primitives-unification/T01-frontend-shared-primitives-unification.md)
  - [T02-lead-review-and-gates.md](../task/20261220-frontend-shared-primitives-unification/T02-lead-review-and-gates.md)

## 架构设计方案

### A01. 共享 SSE 流式读取层（`web/src/utils/sse-client.ts`）
抽取 `readEventStream(options)` 统一承接 `fetch` + `EventStreamParser` 传输层，消除 `api/log/log.ts` 与 `api/assistant/assistant.ts` 的重复实现，同时修复 `assistant.ts` 非 SSE `Content-Type` 未取消 `response.body` 的泄漏：
- **公共逻辑**：
  1. 外部 `AbortSignal` 转发至内部 `AbortController` 并在 `fetch` 前校验预中止；
  2. 通过 `useAuthStore().syncToken()` 获取 `token`，构造 `Authorization: Bearer <token>` 与 `Accept: text/event-stream`，基于 `runtimeConfig.publicUrl` 拼接请求 URL；
  3. 非 OK 响应解析 JSON 经 `toApiError(status, body)` 归一化，401 且非 `contract_mismatch` 时调用 `handleUnauthorized(token)`；
  4. 大小写无关校验 `Content-Type` 包含 `text/event-stream` 且 `response.body` 非空，不匹配时显式 `await response.body?.cancel()`；
  5. `ReadableStream.getReader()` + `TextDecoder({ stream: true })` + `EventStreamParser` 循环读取并在 `finally` 统一清理定时器、移除 abort 监听、`controller.abort()`、`reader.cancel()`、`reader.releaseLock()`。
- **4 项显式参数化协议差异**（确保 `log.test.ts` 与 `assistant.test.ts` 零破坏通过）：
  1. **外部中止错误**：`onExternalAbort`（`log.ts` 原样抛出 abort 错误；`assistant.ts` 抛 `new ApiError('Generation stopped.', undefined, 'request_aborted')`）；
  2. **超时模型**：支持双阶段滚动超时（`connectTimeoutMs: 15_000` + 每 chunk 刷新 `inactivityTimeoutMs: 45_000`，`log.ts` 抛 `network_error` `'Log stream timed out'`）与单次总截止超时（`totalTimeoutMs: 600_000`，`assistant.ts` 抛 `code: 'request_timeout'`）；
  3. **401 映射与 `token` 透传**：`onUnauthorized(apiError, handled)` 与回调上下文提供 `token`（`log.ts` 保留 `token` 处理流内 `{ type: 'error', http_status: 401 }`；`assistant.ts` 在 `handled === true` 时抛 `'Session expired.'` 401）；
  4. **EOF / `stop()` 提前结束 / `EventStreamError` 分类 / `onData` 回调异常隔离**：`onData(data, ctx)` 提供 `ctx.stop()` 提前安全取消并结束流（供 `assistant.ts` 处理 `complete` 事件），内部用专用哨兵包装 `onData` 抛出的业务/UI 异常避免被外层 `catch` 改写为 `network_error`，并允许调用方自定义 `EventStreamError` 与 `onEOF` 语义。
- 重构 `web/src/api/log/log.ts` 与 `web/src/api/assistant/assistant.ts` 调用 `readEventStream`，保持全部导出函数签名与行为 100% 不变；新增轻量单测 `web/src/utils/sse-client.test.ts`。

### A02. 共享远程选择器组合式函数（`web/src/composables/useRemoteSelect.ts`）
- **规范 `isAbortError` 加固**：在 `web/src/utils/request.ts` 扩展 `isAbortError` 以覆盖任意对象 `name === 'AbortError' || name === 'CanceledError'`（与 `axios.isCancel`、`ERR_CANCELED`、`request_aborted` 一并统一），在 `web/src/utils/request.test.ts` 补齐断言。
- **补齐 `repositoryApi.get` 可选 `signal`**：`web/src/api/repository/repository.ts` 的 `get(projectId, id, signal?)` 仅在传入 `signal` 时附带 `{ signal }`，保持既有调用与单测兼容。
- **新增 `web/src/composables/useRemoteSelect.ts` + `useRemoteSelect.test.ts`**：
  - 统一承载 3 个域选择器的全部状态机与竞态防护：`listAbort` / `selectionAbort` 双 `AbortController`、独立的 `listGeneration` 与 `selectionSeq`、200ms 防抖搜索、单 watcher 处理 `[projectId, modelValue]`（切项目且 `modelValue` 非空时仅 emit `''` 不发跨项目 `get`；`!projectId` 时清空 `rows`/`selected`/`loadError`/`loading`）、列表加载同步命中 `selected`、`isAbortError` 静默忽略、`disabled` 禁用搜索守卫、`refresh()` 与 `getCurrentScope()` + `onScopeDispose()` 资源清理。
- **重构 3 个选择器为薄包装组件**：
  - `web/src/components/artifact_registry/ArtifactRegistrySelect.vue`（切至 `@/utils/request:isAbortError` 与 `useRemoteSelect`）
  - `web/src/components/repository/RepositorySelect.vue`（自动补齐缺失的 `AbortController`、`isAbortError`、`disabled` 守卫）
  - `web/src/components/repository/RepositoryCredentialSelect.vue`（自动补齐缺失的 `AbortController`、`isAbortError`、`disabled` 守卫）
- **最小测试同步**：
  - `RepositoryCredentialSelect.test.ts`：`credentialApi.get` 断言补充第 3 参 `expect.any(AbortSignal)`；
  - `RepositorySelect.test.ts`：拆分 `disabled` 透传验证与非禁用态“搜索不取消在途 `get`”验证。

### A03. `web/src/components/ui/` 共享封装收敛全部 20 处 `reka-ui` 直接导入 + ESLint 永久门禁
严格复用 `web/src/style.css` 既有样式类（`.app-toolbar-simple`、`.app-toolbar-scroll`、`.app-switch-root`/`.app-switch-thumb`、`.app-tab`、`.app-segmented-control`/`.app-segmented-item` 等），在 `web/src/components/ui/` 新增轻量薄封装组件：
1. `AppToolbar.vue` + `AppToolbarButton.vue`（封装 `ToolbarRoot`、`ToolbarButton`）
2. `AppSwitch.vue`（封装 `SwitchRoot`、`SwitchThumb`，转发 `modelValue`/`disabled`/`id`/`aria-*`）
3. `AppTabs.vue`（封装 `TabsRoot`、`TabsList`、`TabsTrigger`、`TabsContent`，支持受控 `modelValue`、`items`、`scrollable` 与具名/作用域内容插槽）
4. `AppSegmentedControl.vue`（封装 `ToggleGroupRoot`、`ToggleGroupItem`）
5. `AppStepper.vue`（封装 `StepperRoot`/`Item`/`Trigger`/`Indicator`/`Title`/`Description`/`Separator`）
6. `AppCollapsible.vue`（封装 `CollapsibleRoot`/`Trigger`/`Content`）
7. `AppDropdownMenu.vue` + `AppDropdownMenuItem.vue` + `AppDropdownMenuSeparator.vue`（封装 `DropdownMenuRoot`/`Trigger`/`Portal`/`Content`/`Item`/`Separator`，满足 TopBar/UserMenu 的图标、自定义内容与分隔线需求）
8. `AppNavigationMenu.vue`（封装 `NavigationMenuRoot`/`List`/`Item`/`Link`）

**迁移全部 20 个非 `components/ui/` 生产消费文件**：
- Toolbar（12 列表页 + TopBar）：`ApplicationPage.vue`、`VersionsPage.vue`、`LoginHistoryPage.vue`、`MCPAccessTokensPage.vue`、`DeploymentPage.vue`、`PipelineRunPage.vue`、`ProjectPage.vue`、`RepositoryPage.vue`、`RoutePage.vue`、`TraefikRoutePage.vue`、`ServicePage.vue`（同时切 `AppSegmentedControl`）、`UserPage.vue`、`AppTopBar.vue`（同时切 `AppToolbarButton`、`AppDropdownMenu*`、`AppNavigationMenu`）
- Switch（2）：`RouteFormDialog.vue`、`ProjectHandoverImportDialog.vue`
- Tabs（2）：`VersionComponentDetail.vue`、`UserRolesCard.vue`
- Stepper（1）：`ProjectInitializationPage.vue`
- Collapsible（1）：`AppVerticalNav.vue`
- DropdownMenu（1，TopBar 已计）：`AppUserMenu.vue`

**永久 ESLint 门禁与单测**：
- `web/eslint.config.js` 增加规则：对 `files: ['src/**/*.{ts,vue}']`、`ignores: ['src/components/ui/**', '**/*.test.ts']` 配置 `'no-restricted-imports': ['error', { paths: [{ name: 'reka-ui', message: 'Import shared UI wrappers from @/components/ui instead of raw reka-ui primitives.' }] }]`。
- 新增轻量单测 `web/src/components/ui/uiWrappers.test.ts`，并验证全部现有 16 份 `vi.mock('reka-ui')` 测试零警告全绿。

### A04. 全量验证
- 零残留扫描：`rg -n "from ['\"]reka-ui['\"]" web/src/ --glob '!**/components/ui/**' --glob '!**/*.test.ts'` 必须为 0 条；
- `web/` 必跑：`corepack pnpm lint:fix`、`corepack pnpm typecheck`、`corepack pnpm test --reporter=default --silent=false --no-color`（**0 warnings**）；
- 仓库门禁：`task check`、`git diff --check`。

## 实施与验收安排
- **T01（`@前端开发`）**：独占 `web/` 写范围实施 A01–A04 并回填自验实跑证据。
- **T02（`@产品` Lead）**：逐文件审查 diff 与 UI/SSE/RemoteSelect 封装边界，独立复跑全量 4 项门禁，落盘 Verification 并在 `develop` 上原子提交。
