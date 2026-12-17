# Task T02: 前端 `user` 领域 P0/P1 熵减与缺陷修复

- **Task ID**: `T02`
- **Conflua Task ID**: `0SJ7BX0KC01NS`
- **Assignment ID**: `T02-r1-20261217-1141`
- **Owner**: `@前端开发`
- **Status**: `Accepted`
- **Base**: `develop` @ `cbb8ca91`（不新开分支、不执行 `git commit`/`push`）

## 1. 目标与验收项（`A04`–`A05`）

### A04：P0 路由响应、异步守卫、校验对齐、权限/受控 Tabs 与弹窗保护
1. **响应式路由与全量异步守卫**：
   - `UserDetail.vue`：监听 `() => props.id`（`immediate: true`），切换用户时关闭所有打开弹窗、清空错误与旧数据并重载；`fetchUser` 与全部写操作补齐递增请求序号、`AbortSignal`、卸载守卫、目标 `targetId` 快照与 `if (operating.value) return` 重入保护。
   - `UserPage.vue`：`fetchUsers` 与全部写操作补齐递增序号、`AbortSignal`、卸载与 `operating` 重入守卫；拆分 `searchText` 与 `appliedSearch`（翻页/切页大小不再误用未提交的输入文本）；操作中为新建按钮与行内编辑/禁用/启用按钮补 `:disabled="operating"`。
2. **前后端校验严格对齐**：
   - 邮箱最大长度统一为 **255**（修复创建与详情编辑页 `maxlength="36"` 截断 Bug）。
   - 密码校验统一为 **6..36 字符**（创建必填、编辑留空不改），**严禁对密码调用 `.trim()`**，仅拒绝纯空白密码（`password.trim().length === 0`），与后端及 `AppUserMenu.vue` 保持一致。
3. **权限门禁与受控 `TabsRoot` 修复**：
   - `UserDetail.vue`：`canAssignRoles` 改为同时要求 `PERMISSIONS.USER_WRITE && PERMISSIONS.ROLE_READ && PERMISSIONS.ROLE_WRITE`（与后端 `PUT /api/user/:id/role` 对齐）。
   - `UserRolesCard.vue`：将 `<TabsRoot>` 改为受控 `v-model`，监听 `user?.role_items` 自动同步选中 tab（修复切用户或删角色后内容空白）；支持 `loading` / `error` 状态不闪现 `common.noData`。
4. **加载/错误/重试/分页与懒加载角色选项**：
   - `UserDetail.vue`：接入加载 `status`/`error`，加载失败展示带 `role="alert"` 的错误提示与重试按钮（不再仅弹 toast 留空卡片）；移除 `openEditModal()` 抛错改为早退守卫。
   - `UserPage.vue`：错误态补 `role="alert"` 与重试按钮并移除重复 `toast.error`；仅在 `loadStatus === 'success' && users.length > 0` 渲染 `<ListPagination>`；修复 `goPage` 边界检查与 `!canWriteUsers` 时的 `<colgroup>` 列数。
   - 角色选项加载从 `UserDetail` 挂载预拉改为打开 `UserRolesDialog` 时懒加载（带加载态、内联错误提示与重试按钮、序号/卸载防护）。
5. **`userApi` 编码/取消与弹窗生命周期保护**：
   - `web/src/api/user/user.ts`：`get`/`update`/`updateRoles`/`disable`/`enable`/`delete` 全部 `id` 路径段使用 `encodeURIComponent(id)`，并为读/写方法支持可选 `signal?: AbortSignal`（100% 保持对 `ProjectMembersCard.vue` 与 `ProjectDetail.test.ts` 的兼容）；`UserPage.vue` 详情链接改用 `{ name: 'UserDetail', params: { id: user.id } }`。
   - 全部弹窗（新建/编辑、角色分配、禁用/删除确认）改用 `:open` + `@update:open` 在 `operating` 时阻止 Esc/遮罩关闭、关闭时完整清空表单/错误，提交中为所有输入控件与 `SelectControl` 补 `:disabled="operating"`。
   - `UserDetail.vue` 编辑与分配角色直接消费 `userApi.update` / `userApi.updateRoles` 返回的 `UserResp` 刷新页面（不再多余二次 `fetchUser()`）；将 `authStore.fetchUser()` 移入独立 `try/catch` 避免自刷新失败误报保存失败；新建/删除后先关弹窗并 `await router.push(...)`。

### A05：共享弹窗/表单抽离、a11y/i18n 清理与轻量零警告单测
1. **组件与纯逻辑抽离**（对齐 `views/project/` 与 `views/repository/` 模式）：
   - `web/src/views/user/userForm.ts`：集中维护长度常量（username 50、email 255、password 6..36）、状态选项与纯表单校验。
   - `web/src/views/user/components/UserFormDialog.vue`：供 `UserPage.vue` 与 `UserDetail.vue` 复用的新建/编辑用户弹窗（消除跨页重复与漂移）。
   - `web/src/views/user/components/UserRolesDialog.vue`：受控角色分配弹窗（含懒加载角色选项与错误重试）。
   - `web/src/views/user/components/UserConfirmDialog.vue`：受控禁用/删除确认弹窗（带插值文案与内联错误展示）。
2. **a11y 与 i18n 收口**：
   - 全部非提交按钮补 `type="button"`；全部表单字段补 `useId()` 作用域 ID、`aria-invalid`、`aria-describedby`、`role="alert"` 与状态 `SelectControl` 关联 `<label for>`；`UserPage.vue` 工具栏改用 `ToolbarRoot` 并配 i18n `aria-label`；移除 `openConfirmDialog` 废弃的 `activeElement.blur()` hack。
   - 清理全部硬编码中文（`用户工具栏`、`用户详情`）；仅在 `web/src/i18n/locales/{zh-CN,en-US}.ts` 的 `userManagement.*` 区块移除 2 个死键（`passwordHint`、`permissions`，**务必保留**被 `project` 域复用的 `basicInfo`/`username`/`email`/`authSource`/`lastLoginAt`），补齐状态本地化标签（`enabled`/`disabled`）、重试、插值确认文案与角色加载失败文案。
   - `UserDetail.vue` 移除多余的 `formatTime` 三元判断（`formatTime` 已处理空值返回 `'-'`），严守 `AGENTS.md` 字体规范（非代码文字不使用 12px）。
3. **补齐轻量零警告单测**（遵循 `best-practices:frontend-unit-testing`）：
   - `web/src/api/user/user.test.ts`：覆盖全部 8 个 API 方法、`encodeURIComponent` 与 `signal` 透传。
   - `web/src/views/user/userForm.test.ts`：覆盖邮箱 255、密码 6..36 不 trim、纯空白拒绝、用户名与状态校验。
   - `web/src/views/user/components/UserRolesCard.test.ts`：覆盖受控 `TabsRoot` 切用户/删角色自动同步与 loading 态。
   - `web/src/views/user/UserPage.test.ts`：覆盖列表加载/错误重试、`appliedSearch` 翻页隔离、隐藏非成功态分页、新建与编辑提交。
   - `web/src/views/user/UserDetail.test.ts`：覆盖 `props.id` 切换重载与关弹窗、`canAssignRoles` 需同时含 `USER_WRITE`、直接消费 `update` 返回体、删除与错误重试。

## 2. 写范围与禁区

- **允许写**：`web/src/api/user/`、`web/src/views/user/`、`web/src/i18n/locales/{zh-CN,en-US}.ts`（仅 `userManagement.*` 区块）、本任务文档交付记录区。
- **严禁触碰**：`web/src/gen/*`、`web/src/components/ui/*`、`web/src/router/*`、`web/src/views/project/*`、后端文件及 `D:/SourceCodes/mywork/pomelo-orbit-1216`；严禁新开分支或执行 `git commit`/`push`；严禁启停开发服务器。
- **兼容契约**：保持 `/users`、`/user/:id` 路由，`userApi` 对 `ProjectMembersCard.vue` / `ProjectDetail.test.ts` 的 100% 兼容，以及跨域 i18n 键不变。

## 3. 必跑检查清单

1. `cd web && corepack pnpm format`
2. `cd web && corepack pnpm lint:fix`
3. `cd web && corepack pnpm typecheck`
4. `cd web && corepack pnpm test --reporter=default --silent=false --no-color src/api/user src/views/user src/views/project/ProjectDetail.test.ts`（必须 0 warnings）
5. `cd web && corepack pnpm test --reporter=default --silent=false --no-color`（必须 0 warnings）
6. `git diff --check`（仓库根目录）

## 4. 交付记录（由 `@前端开发` 完成后回填）

- **接收确认**：2026-12-17 11:42，已核对 `T02-r1-20261217-1141`（基线 `develop @ cbb8ca91`、不新开分支、不执行 `git commit`/`push`）并将频道任务 `0SJ7BX0KC01NS` 置为 `in_progress`。
- **交付摘要（对应 `A04`–`A05`）**：
  1. **路由响应、异步守卫、校验对齐、权限/受控 Tabs 与弹窗保护（`A04`）**：
     - `web/src/api/user/user.ts`：`get`/`update`/`updateRoles`/`disable`/`enable`/`delete` 全量 `id` 路径段使用 `encodeURIComponent`，全部 8 个方法支持可选 `signal?: AbortSignal`，100% 保持对 `ProjectMembersCard.vue` 与 `ProjectDetail.test.ts` 的兼容。
     - `web/src/views/user/UserDetail.vue`：监听 `() => props.id`（`immediate: true`），切换用户时中止在途请求、关闭全部 4 个弹窗、清空旧数据与错误并重载；`fetchUser` 与全部写操作补递增序号/`AbortSignal`/卸载/`targetId` 快照与 `operating` 重入守卫；`canAssignRoles` 补齐 `PERMISSIONS.USER_WRITE && PERMISSIONS.ROLE_READ && PERMISSIONS.ROLE_WRITE`；加载失败展示带 `role="alert"` 的错误提示与重试按钮，移除 `openEditModal()` 抛错改早退守卫；直接消费 `update`/`updateRoles` 返回的 `UserResp` 免二次 `fetchUser()`；隔离 `authStore.fetchUser()` 异常；删除后先关弹窗并 `await router.push('/users')`。
     - `web/src/views/user/UserPage.vue`：`fetchUsers` 与全部写操作补递增序号/`AbortSignal`/卸载/`operating` 重入守卫；拆分 `searchText` 与 `appliedSearch`（翻页/切页大小不再误用未提交输入）；错误态补 `role="alert"` 与重试按钮并移除重复 `toast.error`；仅在 `loadStatus === 'success' && users.length > 0` 渲染 `<ListPagination>`；修复 `goPage` 边界校验与 `!canWriteUsers` 时的 `<colgroup>` 列数；新建与行内按钮补 `:disabled="operating"`，详情链接改用 `{ name: 'UserDetail', params: { id: user.id } }`；新建后先关弹窗并 `await router.push(...)`；移除废弃的 `activeElement.blur()` hack。
     - `web/src/views/user/components/UserRolesCard.vue`：`<TabsRoot>` 改受控 `v-model="activeRoleId"` 并监听 `user?.role_items` 自动同步，新增 `loading`/`error` 状态不闪现 `common.noData`。
     - 校验严格对齐：邮箱上限统一 **255**（修复创建/详情编辑 `maxlength="36"` 截断 Bug），密码统一 **6..36** 字符且**严禁 `.trim()`**（仅拒纯空白密码 `password.trim().length === 0`）。
  2. **共享表单/弹窗抽离与 a11y/i18n 收口（`A05`）**：
     - 抽离纯模块 `web/src/views/user/userForm.ts` 与共享弹窗 `components/UserFormDialog.vue`、`components/UserRolesDialog.vue`（打开时懒加载角色选项，带加载/错态重试与序号/卸载守卫）、`components/UserConfirmDialog.vue`（全部弹窗受控 `:open` + `@update:open` Busy 禁关与提交态禁用输入）。
     - 补齐 `type="button"`、`useId()` 作用域 ID、`aria-invalid`/`aria-describedby`/`role="alert"`、`<ToolbarRoot>` 与 `SelectControl` `label for` 关联；移除 `UserDetail` 多余 `formatTime` 三元判断；彻底清理硬编码中文（`用户工具栏`/`用户详情`，非测试文件 CJK 检索 0 命中）。
     - 仅更新 `zh-CN.ts`/`en-US.ts` 的 `userManagement.*` 区块：删除 2 个死键 `passwordHint`/`permissions`（全库 0 残留），完整保留跨域复用的 `basicInfo`/`username`/`email`/`authSource`/`lastLoginAt`，补齐状态本地化（`statusEnabled`/`statusDisabled`）与 `{username}` 插值确认文案。
  3. **5 组轻量零警告单测**：
     - 新增：`web/src/api/user/user.test.ts`、`web/src/views/user/userForm.test.ts`、`web/src/views/user/components/UserRolesCard.test.ts`、`web/src/views/user/UserPage.test.ts`、`web/src/views/user/UserDetail.test.ts`。
- **实跑验证结果（全部通过、零警告）**：
  1. `corepack pnpm format`（`web/`）：PASS（`All matched files use Prettier code style!`）
  2. `corepack pnpm lint:fix`（`web/`）：PASS（0 errors, 0 warnings）
  3. `corepack pnpm typecheck`（`web/`）：PASS（`vue-tsc --noEmit` 0 errors）
  4. `corepack pnpm test --reporter=default --silent=false --no-color src/api/user src/views/user src/views/project/ProjectDetail.test.ts`（`web/`）：PASS（6 test files / 12 tests passed，零警告）
  5. `corepack pnpm test --reporter=default --silent=false --no-color`（`web/`）：PASS（126 test files / 418 tests passed，零警告）
  6. `git diff --check`（仓库根目录）：PASS（无空白/冲突标记问题）
