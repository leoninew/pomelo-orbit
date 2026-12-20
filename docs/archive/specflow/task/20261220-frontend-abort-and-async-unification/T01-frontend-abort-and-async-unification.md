# Task T01: 20261220-frontend-abort-and-async-unification — 前端 `isAbortError` 唯一收口与 `useStatusAsync` 退役迁移至 `useAbortableRequest`

最后修改时间: 2026-12-20 14:08:40

## 元信息
- **状态**: `Accepted`
- **负责人**: `@前端开发`
- **关联 Plan**: [20261220-frontend-abort-and-async-unification.md](../../plan/20261220-frontend-abort-and-async-unification.md)
- **基线提交**: `e17e7091`（分支 `develop`，不新开分支、不提交）

## 写范围（严格限制在 `web/` 内，严禁触碰 Go/SQL/Proto 与 `package.json`）
- **A01（`isAbortError` 唯一收口）**：
  - 删除 10 份重复定义并迁移 21 处调用至 `@/utils/request`（保留 `authErrors.ts` 中的 `AUTH_STATE_CHANGED_CODE` 与 `isAuthStateChangedError`）；
  - 同步更新 7 份 mock `@/utils/request` 的单测（`UserPage.test.ts`、`UserDetail.test.ts`、`Login.test.ts`、`GoogleCallback.test.ts`、`DNSPage.test.ts`、`useAssistantConversations.test.ts`、`AssistantPage.test.ts`）以及任何因 `useAbortableRequest` 间接依赖 `@/utils/request:isAbortError` 而需补齐 mock 导出的单测；
  - 清理 4 份表单单测中的重复 `isAbortError` 用例（`artifactRegistryForm.test.ts`、`roleForm.test.ts`、`settingsForm.test.ts`、`passwordChangeForm.test.ts`），确保 `web/src/utils/request.test.ts` 完整覆盖。
- **A02（`useAbortableRequest` 替代并删除 `useStatusAsync`）**：
  - 新增：`web/src/composables/useAbortableRequest.ts`、`web/src/composables/useAbortableRequest.test.ts`；
  - 删除：`web/src/composables/useStatusAsync.ts`、`web/src/composables/useStatusAsync.test.ts`（无兼容 re-export）；
  - 迁移全部 18 处消费者（3 处类型导入 + 15 处运行时调用；其中 `EnvironmentPage.vue` 改用 `execute(async (signal) => ...)` 与 `abort()` 移除外置重复 `fetchAbort` 并修复中止误置 error 态缺陷）。

## 验收条款（A01–A03）

### A01. `isAbortError` 唯一规范实现
1. 全仓仅 `web/src/utils/request.ts` 定义 `isAbortError`，其余 10 份副本（`userForm.ts`、`settingsForm.ts`、`credentialForm.ts`、`artifactRegistryForm.ts`、`dnsRecordForm.ts`、`assistantTypes.ts`、`authErrors.ts`、`roleForm.ts`、`passwordChangeForm.ts`、`Home.vue`）全部删除。
2. 全部生产调用方切换为 `import { isAbortError } from '@/utils/request'`；7 份手动 mock `@/utils/request` 的测试改为通过 `importOriginal` 保留 `isAbortError`（或显式导出 `isAbortError`）；4 份表单重复单测清理，完整断言集中于 `web/src/utils/request.test.ts`。

### A02. `useAbortableRequest` 替代并退役 `useStatusAsync`
1. `web/src/composables/useAbortableRequest.ts` 导出 `AsyncStatus` 与 `useAbortableRequest()`，返回 `{ status, loading, error, execute, abort, reset }`：
   - 每次 `execute(fn)` 自动中止前一个未完成请求并传入新 `AbortSignal`；
   - 忽略 `isAbortError` 与过期 `seq` 的状态写入；
   - 非 `Error` 异常将 `error.value` 置为 `undefined`（不写硬编码 `'Request failed'`）；
   - 通过 `if (getCurrentScope()) { onScopeDispose(...); }` 自动清理避免单测告警。
2. 全部 18 处 `useStatusAsync` 消费者迁移完成（重点：`EnvironmentPage.vue` 改用 `execute(async (signal) => ...)` + `abort()` 消除外置 `fetchAbort` 重复与中止翻错态 bug），删除 `useStatusAsync.ts` 与 `useStatusAsync.test.ts`。
3. 新增轻量零警告单测 `web/src/composables/useAbortableRequest.test.ts`。

### A03. 必跑验证与零残留扫描
- `rg -n "function isAbortError|const isAbortError" web/src/`：仅命中 `web/src/utils/request.ts` 1 处
- `rg -n "useStatusAsync" web/src/`：**0 条**
- `Set-Location web; corepack pnpm lint:fix; corepack pnpm typecheck; corepack pnpm test --reporter=default --silent=false --no-color`（全绿、**0 warnings**）
- 仓库根：`task check`（0 issues）、`git diff --check`

## 交付与自验记录
- **分配编号 / 基线**: `M7-T01-r1-20261220-1402` / `develop` @ `e17e7091`（未新开分支，未提交/推送）
- **A01（`isAbortError` 唯一规范收口）**:
  - 删除全部 10 份重复定义：`userForm.ts`、`settingsForm.ts`、`credentialForm.ts`、`artifactRegistryForm.ts`、`dnsRecordForm.ts`、`assistantTypes.ts`、`authErrors.ts`（保留 `AUTH_STATE_CHANGED_CODE` 与 `isAuthStateChangedError`）、`roleForm.ts`、`passwordChangeForm.ts`、`Home.vue`。
  - 全部 21 处生产调用方切换至 `import { isAbortError } from '@/utils/request'`。
  - 修复 12 份手动 mock `@/utils/request` 的单测改为 `importOriginal` 透传 `isAbortError`（原 7 份 + 因 `useAbortableRequest` 间接引入的 5 份 `ProjectPage`/`ProjectInitializationPage`/`ProjectDetail`/`RepositoryPage`/`RepositoryDetail`），并同步将 18 份受 `request -> handle-unauthorized -> router/index` 加载链影响的 `vue-router` mock 补齐 `importOriginal`（及 `useAssistantConversations.test.ts` 补 `happy-dom` 环境）。
  - 清理 4 份表单重复 `isAbortError` 单测断言（`artifactRegistryForm.test.ts`、`roleForm.test.ts`、`settingsForm.test.ts`、`passwordChangeForm.test.ts`），完整覆盖保留于 `web/src/utils/request.test.ts`。
- **A02（`useAbortableRequest.ts` 替代并退役 `useStatusAsync`）**:
  - 新增 `web/src/composables/useAbortableRequest.ts`（导出 `AsyncStatus`、`useAbortableRequest`，返回 `{ status, loading, error, execute, abort, reset }`）：自动中止前次请求并透传 `AbortSignal`、忽略 `isAbortError` 与过期 `seq`、非 `Error` 异常置 `error = undefined`、`getCurrentScope()` + `onScopeDispose()` 自动清理。
  - 迁移全部 18 处 `useStatusAsync` 消费方（3 处类型导入 + 15 处运行时调用；`EnvironmentPage.vue` 改用 `execute(async (signal) => ...)` 与 `abort()` 移除外置 `fetchAbort` 并修复中止误置 error 态缺陷）。
  - 删除 `web/src/composables/useStatusAsync.ts` 与 `useStatusAsync.test.ts`（无兼容 re-export）；新增 `web/src/composables/useAbortableRequest.test.ts`（3 tests）。
- **A03（实跑自验结果）**:
  - `rg -n "function isAbortError|const isAbortError" web/src/`: **仅命中 `web/src/utils/request.ts:30` 1 处**
  - `rg -n "useStatusAsync" web/src/`: **0 条**
  - `web/` 下 `corepack pnpm lint:fix`: **0 errors / 0 warnings**
  - `web/` 下 `corepack pnpm typecheck`: **0 errors**
  - `web/` 下 `corepack pnpm test --reporter=default --silent=false --no-color`: **175 passed (175) / 573 passed (573)**，耗时 `7.64s`，**0 warnings / 0 stderr**
  - 仓根 `task check`: **exit 0**（含 `typecheck`、`lint`、`format`、`golangci-lint` `0 issues.`；注：前次 `task check` 发现 ESLint 合并导入在 `GoogleCallback.vue`/`Login.vue`/`DNSPage.vue` 留下空格，已 Prettier 修正后复跑 `task check` 全绿，未改任何业务逻辑）
  - 仓根 `git diff --check`: **exit 0**
- **边界核对**: 仅改动 `web/` 与本任务文档；未触碰后端文件或 `package.json`。
- **状态**: Conflua 任务 `0SK78VPJ003PF` 保持 `in_progress`，待 `@产品` 验收。
