# Task T02: 前端 `auth` 领域 P0/P1 熵减与缺陷修复

- **Task ID**: `T02`
- **Conflua Task ID**: `0SJ7NBRNG03NG`
- **Assignment ID**: `T02-r1-20261217-1222`
- **Owner**: `@前端开发`
- **Status**: `Accepted`
- **Base**: `develop` @ `7543a04a`（不新开分支、不执行 `git commit`/`push`）

## 1. 目标与验收项（`A04`–`A05`）

### A04：P0 死锁、定时器泄露、并发覆盖与表单/弹窗保护
1. `web/src/views/auth/Login.vue`：
   - **修复 Turnstile 脚本失败死锁**：`loadTurnstileScript()` 监听失败时移除损坏的 `<script id="cloudflare-turnstile-script">` 节点，防止 SPA 切走再返回 `/login` 时永久卡在 `Initializing...`。
   - **修复卸载泄露**：`onMounted` 补 `active` 卸载守卫与 `AbortController`（卸载时中止初始化请求、清理 3 分钟 `sessionTimer`、不弹过期 `initFailed` toast）。
   - **防双提交与并发登录**：`handleLogin()` 入口加 `if (loading.value) return`，提交中禁用 `#email`/`#password` 与 Google 登录按钮，post-await 检查卸载态再 `toast.success`/`router.push`。
2. `web/src/views/auth/GoogleCallback.vue`：
   - 记录所有 `setTimeout` 句柄并在 `onBeforeUnmount` 中清理；为异步回调补 `active` 卸载守卫与 `AbortSignal`；错误或取消态停止旋转动画、渲染 `role="alert"` 与手动“返回登录”按钮。
3. `web/src/api/auth/auth.ts` & `web/src/stores/auth.ts`（严格保持所有导出名称、方法和 `auth.test.ts` 不变量 100% 兼容）：
   - `authApi.revokeMcpAccessToken` 使用 `encodeURIComponent(id)`；所有方法支持可选尾参 `signal?: AbortSignal`。
   - `stores/auth.ts`：`fetchUser()` 引入递增 `fetchSeq` 防止同 token 下并发请求乱序覆盖 `user.value`；`logout()` 无 `requestToken` 时不发无意义 `POST /api/auth/logout` 并防止并发重复登出；去除硬编码中文 `'登录状态已变更，请重试'`（抛出稳定 `ApiError` code 如 `'auth_state_changed'`，由视图层经 i18n 渲染）。
4. `web/src/views/auth/LoginHistoryPage.vue`：
   - 补递增请求序号、`AbortSignal` 与 `onUnmounted` 守卫（卸任后不覆写状态或弹过期 toast）；拆分 `searchText` 与 `appliedSearch`（翻页/切页大小不误用未提交输入）；错误态补 `role="alert"` 与重试按钮并移除重复 toast；`<ListPagination>` 仅在成功且 `history.length > 0` 时展示；`goPage` 补边界与无变化守卫；`record.ip_address || '-'` 补回退。
5. `web/src/views/auth/MCPAccessTokensPage.vue`：
   - 两个弹窗改受控 `:open` + `@update:open`（`operating` 时禁止 Esc/遮罩关闭），关闭撤销弹窗清空 `pendingRevokeId` 与 `revokeError`。
   - 操作中禁用工具栏创建按钮与行内撤销按钮，`openCreateDialog`/`openRevokeDialog`/`createToken`/`revokeToken` 补 `if (operating.value) return` 重入保护，`revokeToken` 校验 `pendingRevokeId` 非空。
   - `loadTokens` 补递增序号、`AbortSignal` 与卸载守卫；错误态补 `role="alert"` 与重试按钮（去除重复 toast）；创建/撤销成功后刷新列表失败与成功提示隔离且不引起整表 `<AppLoadingState>` 闪烁。

### A05：P1 a11y/i18n 收口与轻量零警告单测
1. **a11y 与组件细节**：
   - `ForbiddenPage.vue` 与 `MCPAccessTokensPage.vue` 非提交按钮补 `type="button"`。
   - `Login.vue`：`<form novalidate>`，移除孤立 `<label>` 或正确关联，为 `errors.verification`、`sessionExpired`、`initError` 补 `role="alert"`。
   - `MCPAccessTokensPage.vue`：创建弹窗改 `<form novalidate @submit.prevent="createToken">` 支持 Enter 提交，补 `formError` `id` + `role="alert"`、`#mcp-token-name` `aria-describedby` 与必填 `*` `aria-hidden="true"`。
   - `MCPAccessTokenValue.vue`：短字符串（`length <= 8`）安全全掩码不泄露全文（不破坏既有 57 字符 PAT 展示及单测）。
2. **i18n 收口**：
   - 仅在 `web/src/i18n/locales/{zh-CN,en-US}.ts` 的 `login.*`/`loginHistory.*`/`mcpAccessTokens.*`/`forbidden.*` 段：移除死键 `loginHistory.title`，补齐 `toolbarAriaLabel`、`authStateChanged`、`backToLogin` 等缺失双语 key，清零 `web/src/api/auth/`、`web/src/stores/auth.ts`、`web/src/views/auth/` 非测试文件全部硬编码中文/英文标签。
3. **轻量零警告单测**（遵循 `best-practices:frontend-unit-testing`）：
   - 新建 `web/src/api/auth/auth.test.ts`（覆盖关键方法、`encodeURIComponent` 与 `signal`）。
   - 扩展 `web/src/stores/auth.test.ts`（补 `logout`、`changePassword`、`clearToken`、并发 `fetchUser` 乱序防覆盖、无 token 跳过登出请求）。
   - 新建 `web/src/views/auth/Login.test.ts`、`GoogleCallback.test.ts`、`LoginHistoryPage.test.ts`、`MCPAccessTokensPage.test.ts`（保留 `MCPAccessTokenValue.test.ts` 全绿）。

## 2. 写范围与禁区

- **允许写**：`web/src/api/auth/`、`web/src/stores/{auth.ts,auth.test.ts}`、`web/src/views/auth/`、`web/src/i18n/locales/{zh-CN,en-US}.ts`（仅 `login.*`/`loginHistory.*`/`mcpAccessTokens.*`/`forbidden.*` 段）、本任务文档交付记录区。
- **严禁触碰**：`web/src/gen/*`、`web/src/components/ui/*`、`web/src/router/*`、`web/src/utils/{request,handle-unauthorized,login-redirect}.ts`、`web/src/components/layout/AppUserMenu.vue`、其他域视图、后端文件及 `D:/SourceCodes/mywork/pomelo-orbit-1216`；严禁新开分支或执行 `git commit`/`push`；严禁启停开发服务器。

## 3. 必跑检查清单

1. `cd web && corepack pnpm format`
2. `cd web && corepack pnpm lint:fix`
3. `cd web && corepack pnpm typecheck`
4. `cd web && corepack pnpm test --reporter=default --silent=false --no-color src/api/auth src/stores/auth.test.ts src/views/auth src/utils/handle-unauthorized.test.ts src/utils/login-redirect.test.ts`（必须 0 warnings）
5. `cd web && corepack pnpm test --reporter=default --silent=false --no-color`（必须 0 warnings）
6. `git diff --check`（仓库根目录）

## 4. 交付记录（由 `@前端开发` 完成后回填）

- **接收记录**：已核对 `T02-r1-20261217-1222`（频道任务 `0SJ7NBRNG03NG`），基线 `develop` @ `7543a04a`，未新开分支，未提交/推送。
- **核心变更摘要**：
  - **A04（P0 死锁、定时器泄露、并发覆盖与表单/弹窗保护）**：
    - `web/src/views/auth/Login.vue`：Turnstile `<script id="cloudflare-turnstile-script">` 加载失败时先移除损坏节点避免 SPA 重访死锁；`onMounted` 补 `active` 卸载守卫与 `AbortController` 杜绝 3 分钟 `sessionTimer` 与过期 `initFailed` toast 泄露；`handleLogin()` 入口加 `if (loading.value) return` 防双提交，提交中禁用 `#email`/`#password`/密码显隐按钮与 Google 登录按钮，post-await 检查卸载态再提示/跳转。
    - `web/src/views/auth/GoogleCallback.vue`：托管并清理所有 `setTimeout` 句柄，补 `active` 卸载守卫与 `AbortSignal`；取消/错误态停止旋转动画、渲染 `role="alert"` 与手动“返回登录”按钮。
    - `web/src/api/auth/auth.ts` & `web/src/stores/auth.ts`：`revokeMcpAccessToken` 路径段补 `encodeURIComponent(id)`，全部 11 个方法支持可选尾参 `signal?: AbortSignal`；`stores/auth.ts` 为 `fetchUser()` 引入递增 `fetchSeq` 防同 token 并发乱序覆盖，`logout()` 无 token 跳过后端请求并防并发重入，移除硬编码中文 `'登录状态已变更，请重试'`（抛出带 `code: 'auth_state_changed'` 的 `ApiError`，由 `Login.vue`/`GoogleCallback.vue` 经 i18n 渲染）。
    - `web/src/views/auth/LoginHistoryPage.vue`：移除 `useStatusAsync`/重复 toast，改用递增序号/`AbortSignal`/卸载守卫；拆分 `searchText`/`appliedSearch`；错误态补 `role="alert"` 与重试按钮；`<ListPagination>` 仅在 `!loading && !loadError && history.length > 0` 显示；`goPage` 补边界与无变化守卫；`record.ip_address || '-'` 补回退。
    - `web/src/views/auth/MCPAccessTokensPage.vue`：创建与撤销弹窗均改受控 `:open` + `@update:open`（`operating` 禁关，关闭撤销弹窗清空 `pendingRevokeId`/`revokeError`）；操作中禁用创建与行内撤销按钮，入口与提交均补 `if (operating.value) return` 重入保护且 `revokeToken` 校验 `pendingRevokeId` 非空；`loadTokens` 补递增序号/`AbortSignal`/卸载守卫与内联错态重试，增删成功后静默后台刷新并与成功提示隔离，不引起整表 `<AppLoadingState>` 闪烁。
  - **A05（P1 a11y/i18n 收口与轻量零警告单测）**：
    - `ForbiddenPage.vue` 与 `MCPAccessTokensPage.vue` 非提交按钮补 `type="button"`；`Login.vue` 补 `<form novalidate>`、移除孤立 `<label>` 并为 `errors.verification`/`sessionExpired`/`initError` 补 `role="alert"`；`MCPAccessTokensPage.vue` 创建弹窗改 `<form novalidate @submit.prevent="createToken">` 支持 Enter 提交，补 `formError` `id` + `role="alert"`、`#mcp-token-name` `aria-describedby` 与必填 `*` `aria-hidden="true"`；`MCPAccessTokenValue.vue` 对短值（`length <= 8`）安全全掩码 `'********'`。
    - 仅在 `web/src/i18n/locales/{zh-CN,en-US}.ts` 的 `login.*`/`loginHistory.*`/`mcpAccessTokens.*` 段移除死键 `loginHistory.title` 并补齐 `login.authStateChanged`、`login.backToLogin`、`loginHistory.toolbarAriaLabel`、`mcpAccessTokens.toolbarAriaLabel`；全部 `auth` 非测试文件硬编码中文/未本地化标签清零（正则扫描 0 命中）。
    - 新建 `web/src/api/auth/auth.test.ts`、`web/src/views/auth/Login.test.ts`、`web/src/views/auth/GoogleCallback.test.ts`、`web/src/views/auth/LoginHistoryPage.test.ts`、`web/src/views/auth/MCPAccessTokensPage.test.ts`，扩展 `web/src/stores/auth.test.ts` 与 `web/src/views/auth/components/MCPAccessTokenValue.test.ts`。
- **实跑验证证据**：
  1. `cd web && corepack pnpm format`：通过（`All matched files use Prettier code style!`）。
  2. `cd web && corepack pnpm lint:fix`：通过（0 errors, 0 warnings）。
  3. `cd web && corepack pnpm typecheck`：通过（`vue-tsc --noEmit` 0 errors）。
  4. `cd web && corepack pnpm test --reporter=default --silent=false --no-color src/api/auth src/stores/auth.test.ts src/views/auth src/utils/handle-unauthorized.test.ts src/utils/login-redirect.test.ts`：通过（9 passed / 9 files，41 passed / 41 tests，0 warnings）。
  5. `cd web && corepack pnpm test --reporter=default --silent=false --no-color`：通过（135 passed / 135 files，459 passed / 459 tests，0 warnings）。
  6. `git diff --check`（仓库根目录）：通过（0 issues）。
  7. 写范围核对：仅变更 `web/src/api/auth/`、`web/src/stores/{auth.ts,auth.test.ts}`、`web/src/views/auth/`、`web/src/i18n/locales/{zh-CN,en-US}.ts`（仅 `login.*`/`loginHistory.*`/`mcpAccessTokens.*` 段）与本任务文档；未触碰任何禁区文件。
