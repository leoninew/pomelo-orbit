# Task T02: 前端 `assistant` 领域 P0/P1 熵减与缺陷修复

- **Task ID**: `T02`
- **Conflua Task ID**: `0SJ77EM0C01G7`
- **Assignment ID**: `T02-r1-20261217-1121`
- **Owner**: `@前端开发`
- **Status**: `Accepted`
- **Base**: `develop` @ `b8eeb024`（不新开分支、不执行 `git commit`/`push`）

## 1. 目标与验收项（`A04`–`A05`）

### A04：P0 交互、竞态、流式清理与内存边界修复
1. **IME 组合态防护**：消息输入框 Enter 快捷键必须忽略 `event.isComposing || event.keyCode === 229`，避免中文输入法确认候选词误发送。
2. **粘底自动滚动 + `requestAnimationFrame` 合批**：
   - 消息列表仅在用户处于底部阈值内（sticky-bottom，如距底 ≤ 48px）时自动跟随滚底；用户主动上翻后停止劫持，直到滚回底部或发出新消息。
   - 流式 `content_delta` 合并在 `requestAnimationFrame` 中批量提交到响应式状态并滚动，组件卸载时清理挂起的 `rAF`（同时显著缓解流式阶段每片重排与 Markdown 重复解析开销）。
3. **删除弹窗与跨项目/卸载状态守卫**：
   - 删除弹窗通过 `@update:open` 在 `deletingConversation === true` 时阻止 Esc/遮罩关闭，关闭时清空 `conversationToDelete` 与 `deleteSubmitError`；弹窗中展示目标会话标题并内联显示 `deleteSubmitError`（`role="alert"`）。
   - `activeProjectId` 切换与 `onUnmounted` 必须重置 `deletingConversation = false`、中止在途请求并清空弹窗状态；`deleteConversation` 成功后必须核对请求序号与活跃态，不再对已切走的项目或已卸载组件弹过期 toast。
4. **解耦列表与详情加载态 + 列表错态重试**：
   - `AssistantHistory` 的 `:loading` 仅绑定 `listLoading`，不再与 `detailLoading` 耦合，点击会话不再卸载整个侧栏；消息区展示独立的 `detailLoading` 状态。
   - `loadConversations` 在拿到列表后先置 `listLoading = false` 再触发初始 `selectConversation`（不阻塞 `listLoading`），确保点选 `+ 新建对话` 不会锁死侧栏与输入框。
   - 会话列表拉取失败时保存 `listError`，`AssistantHistory` 渲染明确错误提示与重试按钮（不再误显“尚无已保存的对话”）。
5. **SSE 流式清理、错误归一化与 CRUD `AbortSignal`**：
   - `web/src/api/assistant/assistant.ts`：`listConversations`/`getConversation`/`deleteConversation` 支持可选 `signal?: AbortSignal`；`content-type` 校验改大小写不敏感。
   - `readEventStream` `finally` 中 `await reader.cancel().catch(() => undefined)` 后再 `reader.releaseLock()`；`completeTurnStream` `finally` 中调用 `controller.abort()` 确保早于 EOF 结束时干净断开底层连接。
   - 隔离 `onEvent` 回调抛出的客户端异常，不再将其误包为网络错误；移除 `assistant.ts` 中的硬编码中文字符串（使用稳定的 `ApiError` code：`network_error`、`contract_mismatch`、`request_timeout`、`request_aborted`、`unauthorized` 等，由视图层统一通过 i18n 渲染）。
6. **消除跨用户全局 Store 残留**：
   - 删除 `web/src/stores/assistant.ts` 并移除 `web/src/stores/index.ts` 中的 `useAssistantStore` 导出；会话列表、消息与选中状态由助手域本地 composable 持有，页面卸载即自然回收。
7. **只读权限（`!canWrite`）防深链陷阱**：
   - `!canWrite` 时隐藏 `+ 新建对话` 按钮（侧栏及移动端抽屉）；`route.query` 携带 `prompt` 时不执行 `startNewConversation()` 也不写入隐藏 `draft`（确保正常加载历史会话）；空状态展示只读文案。

### A05：巨石页拆解、UX 修复与轻量零警告单测
1. **拆解 `AssistantPage.vue`（799 行）**：
   - 拆出专注 composable（如 `useAssistantConversations.ts`、`useAssistantTurn.ts`）与子组件（如 `AssistantMessageThread.vue`、`AssistantComposer.vue`、`AssistantDeleteDialog.vue`），让 `AssistantPage.vue` 聚焦布局编排与路由/项目协调。
2. **渲染与交互收口**：
   - 消息列表 `v-for` 改用稳定唯一 `key`（如按会话/消息生成稳定 `id`），消除切会话时 `<details>` 展开态跨会话串态。
   - 被中断/失败的用户消息（`interrupted: true`）补齐清晰的视觉状态标识（与多轮发送时被忽略的语义对齐）。
   - 流式态 `streamingMessage` 只要有 `content` 或非空 `tool_calls` 即展示，避免仅执行工具期间隐藏工具调用细节。
   - `AssistantHistory.vue` 为每条有写权限的会话提供删除菜单（不再限制仅当前活跃会话），桌面收起/展开历史按钮补 `:aria-expanded="!historyCollapsed"`。
   - 仅在 `web/src/i18n/locales/{zh-CN,en-US}.ts` 的 `assistant.*` 区块补齐所需新 key 并修正 `en-US.ts` 中 `Dialogue` → `Assistant` 用词漂移（保持双语 1:1 对应、0 死键）。
3. **补齐轻量零警告单测**（严格遵循 `best-practices:frontend-unit-testing`，不写集成/并发/整页串联重测）：
   - 扩展 `web/src/api/assistant/assistant.test.ts`：覆盖 `listConversations`/`getConversation`/`deleteConversation`（含 `encodeURIComponent` 与 `AbortSignal`）、401 `handleUnauthorized`、大小写不敏感 `content-type`、非 SSE 拒绝、损坏 JSON/`tool_call`、`onEvent` 抛错不被误判网络错误、网络失败与早于 EOF `complete` 取消清理。
   - 新增助手域 composable / 组件单测（如 `useAssistantConversations.test.ts`、`useAssistantTurn.test.ts`、`AssistantHistory.test.ts`、`AssistantComposer.test.ts`、`AssistantDeleteDialog.test.ts` 或精简页面单测），覆盖 IME Enter 防护、粘底滚动、删除弹窗 Busy 保护与切项目重置、列表错态重试、只读深链保护、稳定 key 与 `interrupted` 标识。

## 2. 写范围与禁区

- **允许写**：`web/src/api/assistant/`、`web/src/stores/assistant.ts`（删除）、`web/src/stores/index.ts`（仅删 `useAssistantStore` 导出）、`web/src/views/assistant/`、`web/src/i18n/locales/{zh-CN,en-US}.ts`（仅 `assistant.*` 区块）、本任务文档交付记录区。
- **严禁触碰**：`web/src/gen/*`、`web/src/components/ui/*`、`web/src/router/*`、`web/src/utils/event-stream.ts`、其他业务域视图（如 `deployment`/`pipeline_run`）、后端文件及 `D:/SourceCodes/mywork/pomelo-orbit-1216`；严禁新开分支或执行 `git commit`/`push`；严禁启停开发服务器。
- **兼容契约**：保持 `/assistant` 路由与 `/assistant?scope=...&readonly=...&prompt=...` 深链查询契约、`assistantScope.ts` 与 `assistantConversationId.ts` 对外契约、12px 仅限代码/日志/命令字体规范不变。

## 3. 必跑检查清单

1. `cd web && corepack pnpm format`
2. `cd web && corepack pnpm lint:fix`
3. `cd web && corepack pnpm typecheck`
4. `cd web && corepack pnpm test --reporter=default --silent=false --no-color src/api/assistant src/views/assistant`（必须 0 warnings）
5. `cd web && corepack pnpm test --reporter=default --silent=false --no-color`（必须 0 warnings）
6. `git diff --check`（仓库根目录）

## 4. 交付记录（由 `@前端开发` 完成后回填）

- **接收确认**：2026-12-17 11:22，已核对 `T02-r1-20261217-1121`（基线 `develop @ b8eeb024`、不新开分支、不执行 `git commit`/`push`）并将频道任务 `0SJ77EM0C01G7` 置为 `in_progress`。
- **交付摘要（对应 `A04`–`A05`）**：
  1. **P0 交互、竞态、流式清理与内存边界修复（`A04`）**：
     - **IME 防护**：`AssistantComposer.vue` 在 Enter 快捷键处理器中先判断 `event.isComposing || event.keyCode === 229` 后再 `preventDefault()` 与发送，彻底避免中文输入法确认候选词误发送。
     - **粘底自动滚动 + `rAF` 合批**：`AssistantMessageThread.vue` 维护 48px 粘底阈值（用户上翻停止劫持、滚回底部或发送新消息重新粘底）并用 `requestAnimationFrame` 合批滚动；`useAssistantTurn.ts` 在 `requestAnimationFrame` 中合批 `content_delta` 并于结束/取消/卸载时清理挂起 `rAF`。
     - **删除弹窗与跨项目/卸载守卫**：`AssistantDeleteDialog.vue` 展示目标会话标题与内联 `deleteSubmitError`（`role="alert"`），`deletingConversation === true` 时阻止 Esc/遮罩关闭；`useAssistantConversations.ts` 在切项目与 `dispose()`（`onUnmounted`）时中止在途请求并重置 `deletingConversation`、核对请求序号与项目态后再弹成功 toast。
     - **解耦加载态与列表错态重试**：`AssistantHistory.vue` `:loading` 仅绑定 `listLoading`（点选会话不再卸载侧栏），`loadConversations` 拿到列表即先置 `listLoading = false` 再触发初始选中（避免新建锁死），列表失败通过 `listError` 展示错误提示与重试按钮；消息区独立展示 `detailLoading`。
     - **SSE 流式清理、CRUD `AbortSignal` 与错误归一化**：`web/src/api/assistant/assistant.ts` 为 `listConversations`/`getConversation`/`deleteConversation` 补可选 `signal?: AbortSignal`；`content-type` 改大小写不敏感；`readEventStream` `finally` 先 `await reader.cancel().catch(() => undefined)` 再 `releaseLock()`；`completeTurnStream` `finally` 调用 `controller.abort()`；通过 `StreamCallbackError` 隔离 `onEvent` 异常避免误判 `network_error`；彻底消除硬编码中文错误（统一 code + 视图层 i18n）。
     - **消除全局 Store 残留**：删除 `web/src/stores/assistant.ts` 并移除 `web/src/stores/index.ts` 的 `useAssistantStore` 导出（全库 0 残留引用），状态由本地 `useAssistantConversations.ts` 持有随页面卸载回收。
     - **只读权限防深链陷阱**：`!canWrite` 时隐藏桌面/移动端 `+ 新建对话` 按钮与输入框，`route.query.prompt` 不调用 `startNewConversation()` 也不写隐藏 `draft`（历史列表正常自动加载），空状态展示 `assistant.emptyReadOnly`。
  2. **巨石页拆解、UX 修复与 i18n 整理（`A05`）**：
     - `AssistantPage.vue`（799 → 327 行）拆解为 `assistantTypes.ts`、`useAssistantConversations.ts`、`useAssistantTurn.ts`、`components/AssistantMessageThread.vue`、`components/AssistantComposer.vue`、`components/AssistantDeleteDialog.vue`。
     - 消息列表 `v-for` 使用会话/消息稳定唯一 `id` key 防止 `<details>` 跨会话串态；`interrupted` 用户消息补虚线警告边框与 `assistant.messageInterrupted` 视觉标识；流式气泡兼容仅含 `tool_calls` 状态；`AssistantHistory.vue` 为所有有写权限的会话提供删除菜单；桌面收起/展开按钮补 `:aria-expanded="!historyCollapsed"`。
     - 仅更新 `zh-CN.ts`/`en-US.ts` 的 `assistant.*` 区块，补齐新 key（双语 1:1 对应、0 死键）并修正 `en-US.ts` `Dialogue` → `Assistant` 用词。
  3. **轻量零警告单测**：
     - 扩展：`web/src/api/assistant/assistant.test.ts`（8 tests，覆盖 CRUD `AbortSignal`/编码、大小写不敏感 `content-type`、非 SSE/损坏 JSON/`tool_call`/截断、`onEvent` 异常隔离、401 `handleUnauthorized`、网络失败、早于 EOF `complete` 取消清理、外部 abort 与 600s 超时）。
     - 新增：`useAssistantConversations.test.ts`、`useAssistantTurn.test.ts`、`components/AssistantComposer.test.ts`、`components/AssistantHistory.test.ts`、`components/AssistantMessageThread.test.ts`、`components/AssistantDeleteDialog.test.ts`、`AssistantPage.test.ts`。
- **实跑验证结果（全部通过、零警告）**：
  1. `corepack pnpm format`（`web/`）：PASS（`All matched files use Prettier code style!`）
  2. `corepack pnpm lint:fix`（`web/`）：PASS（0 errors, 0 warnings）
  3. `corepack pnpm typecheck`（`web/`）：PASS（`vue-tsc --noEmit` 0 errors）
  4. `corepack pnpm test --reporter=default --silent=false --no-color src/api/assistant src/views/assistant`（`web/`）：PASS（10 test files / 25 tests passed，零警告）
  5. `corepack pnpm test --reporter=default --silent=false --no-color`（`web/`）：PASS（121 test files / 409 tests passed，零警告）
  6. `git diff --check`（仓库根目录）：PASS（无空白/冲突标记问题）
