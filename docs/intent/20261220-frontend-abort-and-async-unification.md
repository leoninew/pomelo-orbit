# Intent: 20261220-frontend-abort-and-async-unification

最后修改时间: 2026-12-20 14:01:30

## 背景与问题
在完成 M6（前端共享 SSE 客户端、`useRemoteSelect` 与 `reka-ui` 共享封装收口）后，`web/src/` 仍有两类横跨数十个页面的异步生命周期与中止判断重复债务：
1. **`isAbortError` 存在 10 份历史重复拷贝**：规范实现已落地并加固于 `web/src/utils/request.ts`，但仍有 10 处散落副本（`userForm.ts`、`settingsForm.ts`、`credentialForm.ts`、`artifactRegistryForm.ts`、`dnsRecordForm.ts`、`assistantTypes.ts`、`authErrors.ts`、`roleForm.ts`、`passwordChangeForm.ts`、`Home.vue`）及 21 个消费文件与 4 份表单重复单测，容易出现口径漂移。
2. **`useStatusAsync.ts` 缺失中止与作用域清理并存在真实缺陷**：全仓 18 处调用（3 处仅引用 `AsyncStatus` 类型，15 处运行时调用）依赖的 `useStatusAsync.ts` 既不管理 `AbortController`，也不在组件卸载时清理，也不识别 `isAbortError`（导致 `EnvironmentPage.vue` 主动 `fetchAbort.abort()` 时误将内部 `status` 翻转为 `'error'`），且在非 `Error` 异常时硬编码英文 `'Request failed'` 覆盖页面的 i18n 回退文案。

## 目标与价值
- 彻底清理全部 10 份重复 `isAbortError` 定义，全仓统一从 `@/utils/request` 导入，并集中收敛 `isAbortError` 断言至 `web/src/utils/request.test.ts`。
- 新增可中止、自动随作用域清理、静默忽略 `isAbortError` 且不硬编码英文报错的 `web/src/composables/useAbortableRequest.ts`（导出 `AsyncStatus`、`useAbortableRequest`），将全部 18 处 `useStatusAsync` 消费者一次性迁移到位（顺手修复 `EnvironmentPage.vue` 中止误置 error 态并复用内置 `signal`），彻底删除 `web/src/composables/useStatusAsync.{ts,test.ts}`（无兼容别名）。

## 范围与控制边界
- **包含**：
  - 删除全部 10 份重复 `isAbortError` 定义（保留 `authErrors.ts` 其余 `AUTH_STATE_CHANGED_CODE` / `isAuthStateChangedError` 导出），21 处生产调用方改用 `@/utils/request`；
  - 更新 7 份手动 mock `@/utils/request` 且遗漏 `isAbortError` 的单测文件，清理 4 份表单单测中的重复 `isAbortError` 用例；
  - 新增 `web/src/composables/useAbortableRequest.ts` 与 `useAbortableRequest.test.ts`，迁移全部 18 处 `useStatusAsync` 导入方，删除 `web/src/composables/useStatusAsync.{ts,test.ts}`。
- **不包含**：
  - 不改动后端任何文件（`internal/`、`cmd/`、`sql/`、`proto/`）或 `package.json`；
  - 不强行重构各列表页的分页/过滤状态机（不引入 `usePaginatedList`）；
  - 不引入 `useStatusAsync` re-export 兼容壳层。

## 成功标准
1. `rg -n "function isAbortError|export const isAbortError" web/src/` 仅命中 `web/src/utils/request.ts` 唯一 1 处。
2. `rg -n "useStatusAsync" web/src/` 返回 **0 条**，`web/src/composables/useStatusAsync.{ts,test.ts}` 已删除。
3. `useAbortableRequest.test.ts` 覆盖并发新请求自动中止旧请求、`isAbortError` 不置 `error` 态、过期请求不回写状态、`abort()`/`reset()` 与 `onScopeDispose` 清理。
4. 全量四项门禁零错误零警告通过：`corepack pnpm lint:fix`、`corepack pnpm typecheck`、`corepack pnpm test`（0 warnings）、`task check`（0 issues）、`git diff --check`。
