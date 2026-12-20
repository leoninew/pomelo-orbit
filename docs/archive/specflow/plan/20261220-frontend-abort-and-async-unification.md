# Plan: 20261220-frontend-abort-and-async-unification

最后修改时间: 2026-12-20 14:01:30

## 关联文档
- Intent: [20261220-frontend-abort-and-async-unification.md](../intent/20261220-frontend-abort-and-async-unification.md)
- Tasks:
  - [T01-frontend-abort-and-async-unification.md](../task/20261220-frontend-abort-and-async-unification/T01-frontend-abort-and-async-unification.md)
  - [T02-lead-review-and-gates.md](../task/20261220-frontend-abort-and-async-unification/T02-lead-review-and-gates.md)

## 架构设计方案

### A01. 全仓收拢 `isAbortError` 至唯一规范实现（`web/src/utils/request.ts`）
- **保留唯一规范定义**：`web/src/utils/request.ts`（已在 M6 加固覆盖 `axios.isCancel`、任意对象 `name === 'AbortError' | 'CanceledError'`、`code === 'ERR_CANCELED' | 'request_aborted'`）。
- **删除全部 10 份重复定义**：
  1. `web/src/views/user/userForm.ts`
  2. `web/src/views/settings/settingsForm.ts`
  3. `web/src/views/credential/credentialForm.ts`
  4. `web/src/views/artifact_registry/artifactRegistryForm.ts`
  5. `web/src/views/dns/dnsRecordForm.ts`
  6. `web/src/views/assistant/assistantTypes.ts`
  7. `web/src/views/auth/authErrors.ts`（保留文件内的 `AUTH_STATE_CHANGED_CODE` 与 `isAuthStateChangedError`）
  8. `web/src/views/role/roleForm.ts`
  9. `web/src/components/layout/passwordChangeForm.ts`
  10. `web/src/views/home/Home.vue`（移除本地 `isAbortError` 辅助函数，改导入 `@/utils/request`）
- **切换全部 21 个消费文件导入路径** 至 `@/utils/request`：`UserPage.vue`、`UserDetail.vue`、`Settings.vue`、`CredentialPage.vue`、`CredentialDetail.vue`、`ArtifactRegistryPage.vue`、`ArtifactRegistryDetail.vue`、`ArtifactRegistryEditorDialog.vue`、`DNSPage.vue`、`useAssistantConversations.ts`、`Login.vue`、`GoogleCallback.vue`、`LoginHistoryPage.vue`、`MCPAccessTokensPage.vue`、`RolePage.vue`、`RoleDetail.vue`、`RolePermissionsDialog.vue`、`AppTopBar.vue`、`AppUserMenu.vue`、`Home.vue`（以及核对无其他残留导入方）。
- **同步修复 7 份手动 mock `@/utils/request` 的单测**（避免因未导出 `isAbortError` 报运行时 `TypeError`；使用 `importOriginal` 透传 `isAbortError` 或显式导出）：
  - `web/src/views/user/UserPage.test.ts`
  - `web/src/views/user/UserDetail.test.ts`
  - `web/src/views/auth/Login.test.ts`
  - `web/src/views/auth/GoogleCallback.test.ts`
  - `web/src/views/dns/DNSPage.test.ts`
  - `web/src/views/assistant/useAssistantConversations.test.ts`
  - `web/src/views/assistant/AssistantPage.test.ts`
- **清理 4 份表单重复单测断言**（`artifactRegistryForm.test.ts`、`roleForm.test.ts`、`settingsForm.test.ts`、`passwordChangeForm.test.ts`），确保 `web/src/utils/request.test.ts` 完整覆盖全部 abort 形态。

### A02. 新增 `useAbortableRequest.ts` 并全量替换、退役 `useStatusAsync.ts`
- **新增 `web/src/composables/useAbortableRequest.ts`**（导出 `export type AsyncStatus = 'idle' | 'loading' | 'loaded' | 'error'` 与 `export function useAbortableRequest()`）：
  - `execute<T>(fn: (signal: AbortSignal) => Promise<T>): Promise<T>`：自动中止上一次未完成请求的内部 `AbortController`、分配新 `AbortController` 与递增 `latestSeq`；成功时仅在 `active && seq === latestSeq` 置 `'loaded'`；失败时仅在 `active && seq === latestSeq && !isAbortError(reason)` 置 `'error'` 且 `error.value = reason instanceof Error ? reason.message : undefined`（不硬编码英文 `'Request failed'`，允许视图安全回退至 `t(...)`）；`finally` 精准释放 `controller` 与 `loading`。
  - 提供 `abort()`（递增 `latestSeq`、中止在途 `controller`、若处于 `'loading'` 回退至 `'idle'` 并置 `loading = false`）与 `reset()`（`abort()` + 清 `status = 'idle'` 与 `error = undefined`）。
  - 使用 `if (getCurrentScope()) { onScopeDispose(...); }` 自动标记 `active = false` 并中止在途请求（不在独立单测触发 Vue 生命周期警告）。
  - 兼容零参回调 `() => Promise<T>`（TypeScript 中 `() => Promise<T>` 天然可赋值给 `(signal: AbortSignal) => Promise<T>`）。
- **迁移全部 18 处 `useStatusAsync` 消费者**：
  - 3 处仅 `import type { AsyncStatus }`：`ApplicationPage.vue`、`ServicePage.vue`、`GatewayDetail.vue` -> 改从 `@/composables/useAbortableRequest` 导入；
  - 15 处运行时消费者：`ProjectPage.vue`、`ProjectDetail.vue`、`ProjectInitializationPage.vue`、`ProjectMembersCard.vue`、`ProjectHandoverImportDialog.vue`、`RepositoryPage.vue`、`RepositoryDetail.vue`、`UserPage.vue`、`UserDetail.vue`、`RouteDetail.vue`、`RouteSyncDialog.vue`、`ArtifactDetail.vue`、`EnvironmentPage.vue`（改用 `execute(async (signal) => ...)` 与 `abort()`，移除外置 `fetchAbort` 重复控制并彻底修复中止误置 error 态缺陷）、`RoutePage.vue`、`TraefikRoutePage.vue`。
  - 注意检查：对于 `useAbortableRequest` 用于“写操作互斥（`operating`）”的调用方（如 `ProjectPage`、`UserPage` 等），仅用其单飞 `loading` 态与自动清理语义，不改变既有业务操作重入守卫与提示行为；若某个调用方曾因 `useAbortableRequest` 内部依赖 `isAbortError` 而其对应单测 mock 了 `@/utils/request`，一并检查补齐 `isAbortError` 导出！
- **彻底删除旧文件**：删除 `web/src/composables/useStatusAsync.ts` 与 `web/src/composables/useStatusAsync.test.ts`（无兼容 re-export）。
- **新增轻量单测 `web/src/composables/useAbortableRequest.test.ts`**：覆盖并发覆盖旧请求自动触发 `signal.aborted`、过期失败不污染状态、`isAbortError` 不置 `error` 态、非 `Error` 异常不写英文 `'Request failed'`、`abort()`/`reset()` 与 `effectScope().stop()` 自动中止清理。

### A03. 全量验证与零残留扫描
- `rg -n "function isAbortError|const isAbortError" web/src/` 仅命中 `web/src/utils/request.ts` 1 处；
- `rg -n "useStatusAsync" web/src/` 严格 **0 条**；
- `Set-Location web; corepack pnpm lint:fix; corepack pnpm typecheck; corepack pnpm test --reporter=default --silent=false --no-color`（全绿、**0 warnings**）；
- 仓库根目录：`task check`（0 issues）、`git diff --check`。

## 实施与验收安排
- **T01（`@前端开发`）**：独占 `web/` 写范围实施 A01–A03 并回填实跑证据。
- **T02（`@产品` Lead）**：逐文件审查 diff 与零残留，独立复跑全量 4 项门禁，落盘 Verification 并在 `develop` 上原子提交。
