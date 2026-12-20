# Task T02: 前端 `role` 领域 P0/P1 熵减与缺陷修复

- **Task ID**: `T02`
- **Conflua Task ID**: `0SJ7XDKTM02NN`
- **Assignment ID**: `T02-r1-20261217-1257`
- **Owner**: `@前端开发`
- **Status**: `Accepted`
- **Base**: `develop` @ `e835b505`（不新开分支、不执行 `git commit`/`push`）

## 1. 目标与验收项（`A03`–`A04`）

### A03：P0 路由响应、API 编码/取消、全量守卫、受控弹窗与权限懒加载
1. `web/src/api/role/role.ts`（100% 保持对 `UserRolesDialog.vue` 与 `UserDetail.test.ts` 的兼容）：
   - `get`/`update`/`delete` 路径段使用 `encodeURIComponent(id)`。
   - 全部 6 个方法支持可选尾参 `signal?: AbortSignal`，**未传 `signal` 时不在 Axios config 中包含 `signal` 键**。
2. `web/src/views/role/RoleDetail.vue`：
   - 监听 `() => props.id`（`immediate: true`），切换角色时关闭全部打开弹窗、清空表单与提交错误并重载；独立管理 `detailLoading`/`detailError` 与递增请求序号、`AbortSignal`、`onUnmounted` 守卫、`targetId` 快照与 `operating` 重入保护。
   - 补齐加载失败 `role="alert"` 内联提示与重试按钮；直接消费 `roleApi.update` 返回的 `RoleResp` 更新 `role`（省去冗余 `fetchRole()`）；将 `authStore.fetchUser()` 移入独立 `try/catch` 避免刷新失败掩盖已成功写操作或阻断删后跳转；删除成功后先关弹窗并 `await router.push('/roles')`；将 `$router` 统一命名为 `router`。
   - 详情页权限卡片名称解析：若加载详情时同时（或按需）能解析权限名可保留友好展示，且**打开编辑权限弹窗时由 `RolePermissionsDialog` 独立懒加载权限列表**（具备加载态、`role="alert"` 错误重试、以及加载中/出错时 `:confirm-disabled="true"` 禁止误提交清空权限）。
3. `web/src/views/role/RolePage.vue`：
   - 独立管理 `listLoading`/`listError` 与递增请求序号、`AbortSignal`、`onUnmounted`、`operating` 重入守卫；拆分 `searchText` 与 `appliedSearch`；错误态补 `role="alert"` 与重试按钮并移除重复 `toast.error`；`<ListPagination>` 仅在 `!listLoading && !listError && roles.length > 0` 显示；`goPage` 补边界与无变化守卫。
   - 操作中禁用新建与行内编辑/删除按钮；无 `appliedSearch` 编辑保存直接原地替换行；删末页唯一项自动回退 `page - 1`；`authStore.fetchUser()` 隔离于独立 `try/catch`；新建跳转 `await router.push(...)`；移除废弃 blur hack、修复 `!canWriteRoles` 时 `<colgroup>` 列数、详情链接使用具名路由 `{ name: 'RoleDetail', params: { id: role.id } }`。
4. `web/src/views/role/components/RolePermissionsCard.vue`：
   - 支持 `loading?: boolean` 与 `error?: string`（错误态展示 `role="alert"`，加载态不闪现 `common.noData`）。

### A04：P1 共享抽离、a11y/i18n 收口与轻量零警告单测
1. **抽离共享表单与弹窗**：
   - `web/src/views/role/roleForm.ts`：集中维护长度常量（`code` 50 + `/^[A-Za-z0-9_-]+$/`、`name` 100、`description` 500）、`isAbortError` 与纯表单校验。
   - `web/src/views/role/components/RoleFormDialog.vue`：供 `RolePage`/`RoleDetail` 共用的新建/编辑弹窗（受控 `:open`+`@update:open` Busy 禁关、关窗清全态、`:disabled="busy"`、`<form novalidate @submit.prevent>`、`useId()`、`aria-invalid`/`aria-describedby`/`role="alert"`、补齐 `description` 错误槽位）。
   - `web/src/views/role/components/RolePermissionsDialog.vue`：受控权限编辑弹窗（懒加载权限、加载/错态重试、加载/错态禁提交、Busy 禁关）。
   - `web/src/views/role/components/RoleDeleteDialog.vue`：受控删除确认弹窗（统一标题/宽度、展示角色名称与内联错误、Busy 禁关）。
2. **a11y 与 i18n 收口**：
   - 全部非提交按钮补 `type="button"`，装饰图标补 `aria-hidden="true"`；保持 0 直接 `reka-ui` 引用（工具栏继续使用 `<div class="app-toolbar-simple" role="toolbar">`）。
   - 仅在 `web/src/i18n/locales/{zh-CN,en-US}.ts` 的 `roleManagement.*` 段补齐缺失双语键（如 `toolbar`、`detailTitle`、`codeTooLong`、`nameTooLong`、`descriptionTooLong`、`permissionsLoadFailed`、`permissionsEmpty`），清零 `RolePage.vue`/`RoleDetail.vue` 硬编码中文（`角色工具栏`/`角色详情`）。
3. **补齐 5 组轻量零警告单测**（遵循 `best-practices:frontend-unit-testing`）：
   - `web/src/api/role/role.test.ts`：覆盖 6 个 API 方法、`encodeURIComponent(id)` 与可选 `signal` 透传/省略。
   - `web/src/views/role/roleForm.test.ts`：覆盖 `code`/`name`/`description` 必填、正则、rune 长度上限校验。
   - `web/src/views/role/components/RolePermissionsCard.test.ts`：覆盖 loading、error、空态与权限展示。
   - `web/src/views/role/RolePage.test.ts`：覆盖列表加载/错误重试、`appliedSearch` 翻页隔离、空态隐藏分页、编辑原地更新与末页删除回退。
   - `web/src/views/role/RoleDetail.test.ts`：覆盖 `props.id` 切换重载关弹窗、直接消费 `update` 返回体、权限弹窗懒加载错误重试与空态禁提交、`authStore.fetchUser()` 异常隔离与删后跳转。

## 2. 写范围与禁区

- **允许写**：`web/src/api/role/`、`web/src/views/role/`、`web/src/i18n/locales/{zh-CN,en-US}.ts`（仅 `roleManagement.*` 区块）、本任务文档交付记录区。
- **严禁触碰**：`web/src/gen/*`、`web/src/components/ui/*`、`web/src/router/*`、`web/src/views/user/*`、后端文件及 `D:/SourceCodes/mywork/pomelo-orbit-1216`；严禁新开分支或执行 `git commit`/`push`；严禁启停开发服务器。

## 3. 必跑检查清单

1. `cd web && corepack pnpm format`
2. `cd web && corepack pnpm lint:fix`
3. `cd web && corepack pnpm typecheck`
4. `cd web && corepack pnpm test --reporter=default --silent=false --no-color src/api/role src/views/role src/views/user/UserDetail.test.ts`（必须 0 warnings）
5. `cd web && corepack pnpm test --reporter=default --silent=false --no-color`（必须 0 warnings）
6. `git diff --check`（仓库根目录）

## 4. 交付记录（由 `@前端开发` 完成后回填）

- **接收记录**：已核对 `T02-r1-20261217-1257`（频道任务 `0SJ7XDKTM02NN`），基线 `develop` @ `e835b505`，未新开分支，未提交/推送。
- **核心变更摘要**：
  - **A03（P0 路由响应、API 编码/取消、全量守卫、受控弹窗与权限懒加载）**：
    - `web/src/api/role/role.ts`：`get`/`update`/`delete` 路径段补 `encodeURIComponent(id)`；全部 6 个方法支持可选尾参 `signal?: AbortSignal`，未传 `signal` 时不在 Axios config 中附带 `signal` 键（100% 兼容 `UserRolesDialog.vue` 与 `UserDetail.test.ts`）。
    - `web/src/views/role/RoleDetail.vue`：监听 `() => props.id`（`immediate: true`）切角色关全部弹窗、清错并重载；脱离 `useStatusAsync` 改用独立 `detailLoading`/`detailError`/递增序号/`AbortSignal`/`onUnmounted`/`targetId` 快照与 `operating` 重入守卫；补加载失败 `role="alert"` + 重试按钮；直接消费 `roleApi.update` 返回体更新 `role`（免多余 `fetchRole()`）；`authStore.fetchUser()` 移入独立 `try/catch`；删除成功后先关弹窗并 `await router.push('/roles')`；`$router` 统一命名为 `router`；编辑权限交由 `RolePermissionsDialog` 打开时独立懒加载。
    - `web/src/views/role/RolePage.vue`：脱离 `useStatusAsync` 与旧 blur hack，改用独立 `listLoading`/`listError`/递增序号/`AbortSignal`/`onUnmounted`/`operating` 守卫；拆 `searchText`/`appliedSearch`；错误态补 `role="alert"` + 重试去重复 toast；`<ListPagination>` 仅在 `!listLoading && !listError && roles.length > 0` 显示；`goPage`/`handlePageSizeChange` 补边界守卫；操作中禁用新建与行内编辑/删除按钮；无 `appliedSearch` 编辑原地更新行；删末页唯一项回退 `page - 1`；`authStore.fetchUser()` 独立 `try/catch` 隔离；新建跳转 `await router.push(...)`；修复 `!canWriteRoles` 时 `<colgroup>` 列数；详情链接使用具名路由 `{ name: 'RoleDetail', params: { id: role.id } }`。
    - `web/src/views/role/components/RolePermissionsCard.vue`：新增 `loading`/`error` props，加载态渲染 `<AppLoadingState>` 不闪 `common.noData`，错误态渲染 `role="alert"`。
  - **A04（P1 共享抽离、a11y/i18n 收口与 5 组轻量零警告单测）**：
    - 抽离 `web/src/views/role/roleForm.ts`（`code` 50 + `/^[A-Za-z0-9_-]+$/`、`name` 100、`description` 500 按 rune 长度校验与 `isAbortError`）及 `components/RoleFormDialog.vue`、`RolePermissionsDialog.vue`（懒加载权限 + 加载/错态重试 + 加载/错态/空态 `:confirm-disabled` + Busy 禁关）、`RoleDeleteDialog.vue`（受控 Busy 禁关与内联错误）。
    - 全部非提交按钮补 `type="button"`，装饰图标补 `aria-hidden="true"`，全字段补 `useId()`、`aria-invalid`、`aria-describedby`、`role="alert"`；保持 0 直接 `reka-ui` 引用。
    - 仅在 `web/src/i18n/locales/{zh-CN,en-US}.ts` 的 `roleManagement.*` 段补齐双语键（`toolbar`/`detailTitle`/`codeTooLong`/`nameTooLong`/`descriptionTooLong`/`permissionsLoadFailed`/`permissionsEmpty` 及插值 `deleteConfirm`），非测试文件硬编码中文与 `reka-ui` 均 0 命中。
    - 新建 5 组轻量零警告单测：`api/role/role.test.ts`、`views/role/roleForm.test.ts`、`views/role/components/RolePermissionsCard.test.ts`、`views/role/RolePage.test.ts`、`views/role/RoleDetail.test.ts`。
- **实跑验证证据**：
  1. `cd web && corepack pnpm format`：通过（`All matched files use Prettier code style!`）。
  2. `cd web && corepack pnpm lint:fix`：通过（0 errors, 0 warnings）。
  3. `cd web && corepack pnpm typecheck`：通过（`vue-tsc --noEmit` 0 errors）。
  4. `cd web && corepack pnpm test --reporter=default --silent=false --no-color src/api/role src/views/role src/views/user/UserDetail.test.ts`：通过（6 passed / 6 files，13 passed / 13 tests，0 warnings）。
  5. `cd web && corepack pnpm test --reporter=default --silent=false --no-color`：通过（143 passed / 143 files，483 passed / 483 tests，0 warnings）。
  6. `git diff --check`（仓库根目录）：通过（0 issues）。
  7. 写范围核对：仅变更 `web/src/api/role/`、`web/src/views/role/`、`web/src/i18n/locales/{zh-CN,en-US}.ts`（仅 `roleManagement.*`）与本任务文档；未触碰任何禁区文件。
