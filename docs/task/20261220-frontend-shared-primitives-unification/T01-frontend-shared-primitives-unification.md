# Task T01: 20261220-frontend-shared-primitives-unification — 前端共享 SSE 客户端、RemoteSelect 组合式函数与 Reka-UI 共享封装收口

最后修改时间: 2026-12-20 13:59:45

## 元信息
- **状态**: `Accepted`
- **负责人**: `@前端开发`
- **关联 Plan**: [20261220-frontend-shared-primitives-unification.md](../../plan/20261220-frontend-shared-primitives-unification.md)
- **基线提交**: `85dea02e`（分支 `develop`，不新开分支、不提交）

## 写范围（严格限制在 `web/` 内，严禁触碰 Go/SQL/Proto 文件与 `package.json` 依赖）
- **A01（SSE 统一）**：
  - 新增：`web/src/utils/sse-client.ts`、`web/src/utils/sse-client.test.ts`
  - 修改：`web/src/api/log/log.ts`、`web/src/api/assistant/assistant.ts`
- **A02（RemoteSelect 统一）**：
  - 修改：`web/src/utils/request.ts`、`web/src/utils/request.test.ts`、`web/src/api/repository/repository.ts`
  - 新增：`web/src/composables/useRemoteSelect.ts`、`web/src/composables/useRemoteSelect.test.ts`
  - 修改：`web/src/components/artifact_registry/ArtifactRegistrySelect.vue`、`web/src/components/repository/RepositorySelect.vue`、`web/src/components/repository/RepositoryCredentialSelect.vue`、`web/src/components/repository/RepositorySelect.test.ts`、`web/src/components/repository/RepositoryCredentialSelect.test.ts`
- **A03（`components/ui/` 共享封装 + 20 消费文件收敛 + ESLint 门禁）**：
  - 新增：`web/src/components/ui/{AppToolbar,AppToolbarButton,AppSwitch,AppTabs,AppSegmentedControl,AppStepper,AppCollapsible,AppDropdownMenu,AppDropdownMenuItem,AppDropdownMenuSeparator,AppNavigationMenu}.vue`、`web/src/components/ui/uiWrappers.test.ts`
  - 修改：`web/eslint.config.js` 及全部 20 个直接导入 `reka-ui` 的生产文件（见 Plan A03 清单，及必要时对应交互单测）

## 验收条款（A01–A04）

### A01. 共享 SSE 客户端（`web/src/utils/sse-client.ts`）
1. 抽取统一 `readEventStream`：收拢外部 `AbortSignal` 转发与 pre-abort 检查、`useAuthStore().syncToken()` + `Authorization`/`Accept` + `runtimeConfig.publicUrl`、非 OK JSON 错误归一化（`toApiError`）+ 401 `handleUnauthorized(token)`（跳过 `contract_mismatch`）、大小写无关 `text/event-stream` 校验及**异常路径取消 `response.body`**、`ReadableStream` + `TextDecoder` + `EventStreamParser` 与 `finally` 完整清理。
2. 显式支持 4 项协议参数以 100% 保留 `api/log/log.ts` 与 `api/assistant/assistant.ts` 对外签名及语义：
   - 外部 abort 错误定制（`log.ts` 原样抛 abort；`assistant.ts` 抛 `ApiError('Generation stopped.', undefined, 'request_aborted')`）；
   - 双阶段滚动超时（`log.ts` 15s/45s -> `network_error` `'Log stream timed out'`）与总截止超时（`assistant.ts` 600s -> `code: 'request_timeout'`）；
   - 401 映射与回调上下文 `token`（`log.ts` 流内 401；`assistant.ts` `handled === true` -> `'Session expired.'` 401）；
   - `ctx.stop()` 提前结束（`assistant.ts` `complete` 事件）、`onEOF`、`EventStreamError` 映射与 `onData` 回调异常隔离（避免被改写为 `network_error`）。
3. `web/src/api/log/log.test.ts` 与 `web/src/api/assistant/assistant.test.ts` 无需修改即可全绿；新增 `web/src/utils/sse-client.test.ts` 覆盖关键路径。

### A02. 共享 `useRemoteSelect` 与规范 `isAbortError` 加固
1. `web/src/utils/request.ts`：`isAbortError` 补齐对任意对象 `name === 'AbortError' || name === 'CanceledError'` 的判定（不限于 `instanceof DOMException`），同步更新 `web/src/utils/request.test.ts`。
2. `web/src/api/repository/repository.ts`：`get(projectId, id, signal?)` 补可选尾参 `signal?: AbortSignal`（未传时严格省略 Axios config 中的 `signal` 键）。
3. 新增 `web/src/composables/useRemoteSelect.ts`（使用 `getCurrentScope()` + `onScopeDispose()` 避免单测告警）与 `useRemoteSelect.test.ts`，完整承接防抖搜索、`listAbort`/`selectionAbort` 双中止、独立请求序号、切项目清空选中不跨项目回查、`!projectId` 清错、`disabled` 守卫、列表同步 `selected` 与 `refresh()`。
4. 重构 `ArtifactRegistrySelect.vue`、`RepositorySelect.vue`、`RepositoryCredentialSelect.vue` 复用 `useRemoteSelect`（保持各自 props/emits/slots/i18n/option 渲染 100% 兼容）；仅微调 `RepositoryCredentialSelect.test.ts`（`get` 第 3 参 `expect.any(AbortSignal)`）与 `RepositorySelect.test.ts`（拆分 `disabled` 透传与进行中搜索用例），`ArtifactRegistrySelect.test.ts` 保持原样全绿。

### A03. 收敛全部 20 处散落 `reka-ui` 导入 + ESLint 永久门禁
1. 在 `web/src/components/ui/` 新增轻量共享封装组件（严守既有样式类、禁止引入 12px 非代码文字或截断表格 ID、完整转发 `$attrs`/`modelValue`/`open`/`disabled` 与无障碍属性）。
2. 迁移全部 20 个生产文件，使 `web/src/`（除 `components/ui/` 与测试文件外）对 `reka-ui` 的直接导入严格归零。
3. 在 `web/eslint.config.js` 新增 `no-restricted-imports` 规则永久禁止业务层直接导入 `reka-ui`。
4. 新增 `web/src/components/ui/uiWrappers.test.ts` 并确认全部 16 份现有 `vi.mock('reka-ui')` 测试零警告全绿。

### A04. 必跑验证（遵循 `best-practices:frontend-unit-testing`，轻量零警告）
- `rg -n "from ['\"]reka-ui['\"]" web/src/ --glob '!**/components/ui/**' --glob '!**/*.test.ts'`（必须 **0 条**）
- `Set-Location web; corepack pnpm lint:fix`
- `Set-Location web; corepack pnpm typecheck`
- `Set-Location web; corepack pnpm test --reporter=default --silent=false --no-color`（全部通过且 **0 warnings**）
- 仓库根目录：`task check`、`git diff --check`

## 交付与自验记录
- **分配编号 / 基线**: `M6-T01-r1-20261220-1350` / `develop` @ `85dea02e`（未新开分支，未提交/推送）
- **A01（共享 SSE 客户端）**:
  - 新增 `web/src/utils/sse-client.ts` 与 `web/src/utils/sse-client.test.ts`：统一外部 `AbortSignal` 转发/预检查、`useAuthStore().syncToken()` + `Authorization`/`Accept` + `runtimeConfig.publicUrl`、非 OK `toApiError` + 401 `handleUnauthorized(token)`（跳过 `contract_mismatch`）、大小写无关 `text/event-stream` 校验及异常路径 `await response.body?.cancel()`（修复 `assistant.ts` 泄漏）、`ReadableStream` + `TextDecoder` + `EventStreamParser` 与 `finally` 全清理；参数化支持 `onExternalAbort`、双阶段滚动超时 vs 总截止超时、`onUnauthorized` + `token` 透传、`ctx.stop()`/`onEOF`/`onEventStreamError`/`ctx.isolate` 回调异常隔离。
  - 重构 `web/src/api/log/log.ts` 与 `web/src/api/assistant/assistant.ts` 调用 `readEventStream`，既有导出签名与语义不变，`log.test.ts` 与 `assistant.test.ts` **零修改全绿**。
- **A02（共享 `useRemoteSelect` + `isAbortError` 加固）**:
  - `web/src/utils/request.ts`：`isAbortError` 扩展覆盖任意对象 `name === 'AbortError' || name === 'CanceledError'`；同步更新 `web/src/utils/request.test.ts`。
  - `web/src/api/repository/repository.ts`：`get(projectId, id, signal?)` 补可选尾参 `signal?: AbortSignal`（未传省略 `signal` 键）。
  - 新增 `web/src/composables/useRemoteSelect.ts`（`getCurrentScope()` + `onScopeDispose()`，双 `AbortController`、独立序号、200ms 防抖、切项目清空选中不跨项目回查、`!projectId` 清错、`disabled` 守卫、`refresh()`）与 `web/src/composables/useRemoteSelect.test.ts`。
  - 重构 `ArtifactRegistrySelect.vue`、`RepositorySelect.vue`、`RepositoryCredentialSelect.vue` 为薄包装（自动补齐后两者缺失的 `AbortController`/`isAbortError`/`disabled` 守卫）；`ArtifactRegistrySelect.test.ts` 零修改全绿，`RepositoryCredentialSelect.test.ts` 补 `get` 第 3 参 `expect.any(AbortSignal)`，`RepositorySelect.test.ts` 拆分 `disabled` 透传与进行中搜索用例。
- **A03（`components/ui/` 共享封装 + 20 处 `reka-ui` 收口 + ESLint 门禁）**:
  - 新增 11 个薄封装：`AppToolbar.vue`、`AppToolbarButton.vue`、`AppSwitch.vue`、`AppTabs.vue`、`AppSegmentedControl.vue`、`AppStepper.vue`、`AppCollapsible.vue`、`AppDropdownMenu.vue`、`AppDropdownMenuItem.vue`、`AppDropdownMenuSeparator.vue`、`AppNavigationMenu.vue` 及 `web/src/components/ui/uiWrappers.test.ts`。
  - 迁移全部 20 个非 `components/ui/` 生产消费文件：`ApplicationPage`、`VersionsPage`、`LoginHistoryPage`、`MCPAccessTokensPage`、`DeploymentPage`、`PipelineRunPage`、`ProjectPage`、`RepositoryPage`、`RoutePage`、`TraefikRoutePage`、`ServicePage`、`UserPage`、`AppTopBar`、`RouteFormDialog`、`ProjectHandoverImportDialog`、`VersionComponentDetail`、`UserRolesCard`、`ProjectInitializationPage`、`AppVerticalNav`、`AppUserMenu`。
  - 在 `web/eslint.config.js` 添加 `no-restricted-imports` 永久报错规则（排除 `src/components/ui/**` 与 `**/*.test.ts`）。
- **A04（实跑自验结果）**:
  - `rg -n "from ['\"]reka-ui['\"]" web/src/ --glob '!**/components/ui/**' --glob '!**/*.test.ts'`: **0 条**（single=0, double=0）
  - `web/` 下 `corepack pnpm lint:fix`: **0 errors / 0 warnings**
  - `web/` 下 `corepack pnpm typecheck`: **0 errors**
  - `web/` 下 `corepack pnpm test --reporter=default --silent=false --no-color`: **175 passed (175) / 574 passed (574)**，耗时 `7.86s`，**0 warnings / 0 stderr**
  - 仓根 `task check`: **exit 0**（含 `typecheck`、`lint`、`format`、`golangci-lint` `0 issues.`）
  - 仓根 `git diff --check`: **exit 0**
- **边界核对**: 仅改动 `web/` 与本任务文档；未触碰后端 Go/SQL/Proto 文件或 `package.json`。
- **状态**: Conflua 任务 `0SK7671A403CG` 保持 `in_progress`，待 `@产品` 验收。
