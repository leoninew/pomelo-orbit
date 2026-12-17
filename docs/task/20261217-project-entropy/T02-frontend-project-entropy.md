# Task / 任务：T02-frontend-project-entropy

最后修改时间: 2026-12-17 10:25:00

## Review status / 审查状态

Accepted

## Task metadata / 任务元数据

- **任务 ID / 分配编号**：`T02` / `T02-r1-20261217-1025`
- **频道任务 ID**：`0SJ6T8R1G00RH`
- **执行者**：`前端开发`（`0SJ0T6H5401DJ`）
- **关联文档**：`docs/intent/20261217-project-entropy.md`、`docs/plan/20261217-project-entropy.md`
- **权威工作区与基线**：`D:/SourceCodes/mywork/pomelo-orbit`，分支 `develop`（基线 `238b5ae7`，**严禁新开分支，严禁 `git commit`/`push`**）

## Write scope / 允许写范围（严格隔离）

- `web/src/stores/project.ts`、`web/src/stores/project.test.ts`
- `web/src/stores/projectInitialization.ts`、`web/src/stores/projectInitialization.test.ts`
- `web/src/components/layout/AppUserMenu.vue`（**仅限**登出时调用 `useProjectInitializationStore().clear()` 防止同页换人登录残留敏感初始化状态）
- `web/src/api/project/*`（保持 `projectEnvironmentApi` 与 `projectInitializationApi` 对外签名 100% 兼容）
- `web/src/components/project/*`（保持 `SshInitializationCommandDialog.vue` 既有 props/emits 兼容）
- `web/src/views/project/*`（含新建纯校验模块、共享弹窗与拆分组件及单测）
- `web/src/i18n/locales/zh-CN.ts`、`web/src/i18n/locales/en-US.ts`（**仅限** `project.*` 区块补充/清理死键，不动其他域）
- 本任务文档 `docs/task/20261217-project-entropy/T02-frontend-project-entropy.md`

**严禁触碰**：`web/src/gen/*`、`web/src/components/ui/*`、`web/src/router/*`、`web/src/views/{environment,service,gateway,home}/*`、后端文件及 `D:/SourceCodes/mywork/pomelo-orbit-1216`。

## Scope & requirements / 实施要求（对应 `A04`–`A05`）

1. **A04 — Store 竞态修复与 `ProjectDetail.vue` 缺陷修复（P0-5 / P0-6）**
   - `web/src/stores/project.ts`：
     - `selectFallbackProject()` 当无活跃项目时**只清理 `activeProjectId`/`activeProjectSummary` 与持久化键，不再清空 `projects.value`**（修复停用最后一个项目后无法查看/恢复/删除）。
     - `fetchProjects()` 引入递增请求序号，丢弃过期响应，避免旧请求覆盖新列表或误改 `activeProjectId`；保持全部既有导出与 localStorage 键兼容。
   - `web/src/stores/projectInitialization.ts` & `AppUserMenu.vue`：
     - 修复 `loading` 布尔在多项目重叠请求时提前置 `false`（改为按活跃请求计数或 `inflight.size > 0`），为 `clear()` 与写操作引入 per-project generation/version，避免已清理/过期 `fetchStatus` 回写覆盖新状态；在 `AppUserMenu.vue` 登出及 `ProjectPage` 删除/handover replace 后清理缓存。
   - `ProjectDetail.vue`：
     - 补 `watch(() => props.id, ...)` 监听，切换 `/project/A`→`/project/B` 时同步关闭弹窗、清理状态并重新拉取。
     - 解耦 `fetchMembers()` 与 `userApi.list()`（不放进同一 `Promise.all`）：成员表独立加载；`userApi.list` 仅在打开添加成员弹窗（或有 `user:read` 权限）时加载且 403/失败不影响成员表展示。
     - 补递增序号/卸载守卫、加载失败错误态与重试按钮（失败时禁用写操作）、客户端搜索不重拉、表单提交加 `operating` 防重入、`exportHandover` `finally` 延迟释放 blob URL；所有弹窗改为受控 `@update:open` 在 Busy 时禁关并在关闭时清错。

2. **A05 — `ProjectInitializationPage`/`ProjectPage` 修复、三大巨石页拆解与轻量单测（P0-7 / P0-8 / P1-2）**
   - `ProjectInitializationPage.vue`：
     - 统一以路由 `projectId` 为单一真源；冷加载无 `activeProjectName` 时补拉项目信息避免 SSH 注释生成 `project=null`。
     - `loadStatus`/`openSshCommand`/`saveEnvironment`/`probeEnvironment`/`createGateway` 全量补递增序号、`projectId` 核对与 `onUnmounted` 守卫；`resetWorkspace` 同步清空 `gatewayErrors`/`environmentSubmitError`/`gatewaySubmitError`/`activeOperation`。
     - `probeEnvironment` 正确检查 `saveEnvironment` 返回布尔值，step-1 校验失败时不继续探测与覆盖编辑；Step 3 全部输入/选择与 Stepper 在 `operating` 时锁定并防重入；修复 `probeCheckState` 错误态显示（支持 `'error'`）、ACME 切换清关联错、必需 Select `resetValue`；修复 `SshInitializationCommandDialog.vue` 非加载空态文案。
   - `ProjectPage.vue` & `web/src/api/project/project.ts`：
     - `fetchProjects` 补 `try/catch` 与错误态重试（保证 `?handover=import` 正常打开且响应路由变化并关闭时清 query）；修复新建后跳转 `redirect`→`returnTo` 参数漂移。
     - 全部 `AppDialog` 改受控 `@update:open`（Busy 禁关、关时清错），触发与表单输入补 `:disabled="operating"` 与重入守卫；修复 `code` 校验 `trim()`、name `maxlength="100"`、`!overrideEnvironment` 不发 `decryptionKey`、拖拽 JSON 文件校验、客户端搜索不重拉、加载/错/空态隐藏分页；移除多余 focus blur hack。
     - `projectApi` 路径参数补 `encodeURIComponent`，`importHandover` 补 60s 超时。
   - 拆解三大巨石页与清理 i18n：
     - 抽离共享 `ProjectFormDialog.vue`、`ProjectLifecycleDialogs.vue`、`projectForm.ts`（供 `ProjectPage` 与 `ProjectDetail` 共用），抽离 `ProjectHandoverImportDialog.vue`、`ProjectMembersCard.vue`，拆解 `ProjectInitializationPage.vue`（抽离 `InitializationStepProbe.vue`、`InitializationStepGateway.vue` 等子组件）。
     - 清理 `zh-CN.ts`/`en-US.ts` 中 `project.*` 未用死键（如 `project.noMembers`、`project.initialization.steps.{environmentNote,probeNote,gatewayNote}`）。
   - 按 `best-practices:frontend-unit-testing` 补齐轻量零警告单测：
     - `web/src/api/project/project.test.ts`、`web/src/api/project/initialization.test.ts`
     - `web/src/components/project/SshInitializationCommandDialog.test.ts`
     - 扩展 `web/src/stores/project.test.ts`、`web/src/stores/projectInitialization.test.ts`
     - `web/src/views/project/ProjectPage.test.ts`、`ProjectDetail.test.ts`、`ProjectInitializationPage.test.ts`

## Mandatory checks / 必跑验证

1. `corepack pnpm format`（`web/`）
2. `corepack pnpm lint:fix`（`web/`）
3. `corepack pnpm typecheck`（`web/`）
4. `corepack pnpm test --reporter=default --silent=false --no-color src/api/project src/components/project src/stores/project.test.ts src/stores/projectInitialization.test.ts src/views/project`（`web/`，必须零警告）
5. `corepack pnpm test --reporter=default --silent=false --no-color`（`web/`，全量零警告）
6. `git diff --check`（仓库根目录）

## Delivery report / 交付记录（执行者完成后回填）

- **接收确认**：2026-12-17 10:25，已核对 `T02-r1-20261217-1025`（基线 `develop @ 238b5ae7`、不新开分支、不执行 `git commit`/`push`）并将频道任务 `0SJ6T8R1G00RH` 置为 `in_progress`。
- **交付摘要（对应 `A04`–`A05`）**：
  1. **Store 竞态修复与登出/删除清理（`A04`）**：
     - `web/src/stores/project.ts`：新增 `clearActiveProject()`，`selectFallbackProject()` 无活跃项目时仅清理 `activeProjectId`/`activeProjectSummary` 与对应持久化键，不再清空 `projects.value`；`fetchProjects()` 与 `clearProjects()` 引入递增请求序号 `fetchRequestSeq` 丢弃过期响应，完整保留既有导出与 localStorage 键契约。
     - `web/src/stores/projectInitialization.ts`：将 `loading` 改为按在途请求计数（`inflightCount > 0`），并引入全局与 per-project 版本守卫（`globalVersion` + `projectVersions`），避免 `clear()` 或写操作后被过期 `fetchStatus` 回写覆盖。
     - `web/src/components/layout/AppUserMenu.vue`：登出时调用 `useProjectInitializationStore().clear()`。
  2. **`ProjectDetail.vue` 缺陷修复与拆解（`A04` / `A05`）**：
     - 补齐 `watch(() => props.id, ..., { immediate: true })` 切项目重置弹窗与状态并重新拉取；加载失败呈现错误态与重试按钮，同时禁用写操作。
     - 抽离 `web/src/views/project/components/ProjectMembersCard.vue`：彻底解耦 `fetchMembers()` 与 `userApi.list()`（`userApi.list` 仅在打开添加成员弹窗且有权限时懒加载，403/失败仅在弹窗内报错不影响成员表）；客户端搜索不再重拉接口；全异步补齐递增序号/`projectId`/`onUnmounted` 守卫与受控 Busy 弹窗。
     - `exportHandover` 使用 `try/finally` 延迟释放 blob URL（`setTimeout(..., 1000)`）；删除成功后清理 `projectInitializationStore` 缓存。
  3. **`ProjectPage.vue`、`projectApi` 修复与拆解（`A05`）**：
     - `web/src/api/project/project.ts`：全部路径参数补 `encodeURIComponent`；`importHandover` 补 60s 超时且 `!overrideEnvironment` 时不发送 `decryption_key`。
     - `ProjectPage.vue`：`fetchProjects` 补 `try/catch`、错误态重试与序号/卸载守卫；`watch(() => route.query.handover)` 确保即使加载失败也可打开 `?handover=import` 并在关闭后清理 query；新建跳转参数修复为 `query: { returnTo: '/gateway' }`；删除项目后清理 `projectInitializationStore` 缓存；客户端搜索不重拉、加载/错/空态隐藏分页、移除多余 focus blur hack；所有按钮补 `type="button"` 与 `:disabled="operating"`。
     - 抽离共享 `web/src/views/project/projectForm.ts`、`components/ProjectFormDialog.vue`、`components/ProjectLifecycleDialogs.vue`（供 `ProjectPage` 与 `ProjectDetail` 共用）与 `components/ProjectHandoverImportDialog.vue`（补齐拖拽/选择 JSON 文件校验、`code.trim()`、name `maxlength="100"`、replace 模式清初始化缓存与受控 Busy 禁关）。
  4. **`ProjectInitializationPage.vue` 与 `SshInitializationCommandDialog.vue` 修复与拆解（`A05`）**：
     - 统一以路由 `currentProjectId` 为单一真源；冷加载无 `activeProjectName` 时通过 `projectApi.get(id)` 补拉项目名称，避免 SSH 注释出现 `project=null`。
     - `loadStatus`/`openSshCommand`/`saveEnvironment`/`probeEnvironment`/`createGateway` 全量补齐递增序号、`projectId` 核对、`onUnmounted` 守卫与防重入；`resetWorkspace` 完整清理 `gatewayErrors`/`environmentSubmitError`/`gatewaySubmitError`/`activeOperation`。
     - `saveEnvironment()` 返回布尔值，`probeEnvironment()` 在脏表单保存校验失败时中止不再继续探测；Stepper 与 Step 3 全量输入/选择在 `operating` 时锁定；ACME profile 切换同步清理关联字段错误；必需 `SelectControl` 补齐 `reset-value`。
     - 抽离 `components/InitializationStepProbe.vue`（补齐 `probeStatus === 'failed'` 时的 `'error'` 态图标与文案）与 `components/InitializationStepGateway.vue`。
     - `web/src/components/project/SshInitializationCommandDialog.vue` 非加载空态改用 `project.initialization.sshCommandEmpty`。
  5. **i18n 死键清理与页面瘦身**：
     - 清理 `zh-CN.ts` / `en-US.ts` 中未使用的 `project.create`、`project.noMembers`、`project.initialization.steps.{environmentNote,probeNote,gatewayNote}`、`project.initialization.sshCommandLoading`，补充 `project.loadUsersFailed`、`project.handoverFileInvalid`、`project.initialization.sshCommandEmpty`；全库检索零残留引用。
     - 页面行数变化：`ProjectPage.vue`（834 → 521 行）、`ProjectDetail.vue`（543 → 429 行）、`ProjectInitializationPage.vue`（1060 → 748 行）。
  6. **轻量零警告单测（8 组全部补齐/扩展）**：
     - 新增：`web/src/api/project/project.test.ts`、`web/src/api/project/initialization.test.ts`、`web/src/components/project/SshInitializationCommandDialog.test.ts`、`web/src/views/project/ProjectPage.test.ts`、`web/src/views/project/ProjectDetail.test.ts`、`web/src/views/project/ProjectInitializationPage.test.ts`。
     - 扩展：`web/src/stores/project.test.ts`、`web/src/stores/projectInitialization.test.ts`。
- **实跑验证结果（全部通过、零警告）**：
  1. `corepack pnpm format`（`web/`）：PASS（`All matched files use Prettier code style!`）
  2. `corepack pnpm lint:fix`（`web/`）：PASS（0 errors, 0 warnings）
  3. `corepack pnpm typecheck`（`web/`）：PASS（`vue-tsc --noEmit` 0 errors）
  4. `corepack pnpm test --reporter=default --silent=false --no-color src/api/project src/components/project src/stores/project.test.ts src/stores/projectInitialization.test.ts src/views/project`（`web/`）：PASS（10 test files / 31 tests passed，零警告）
  5. `corepack pnpm test --reporter=default --silent=false --no-color`（`web/`）：PASS（110 test files / 384 tests passed，零警告）
  6. `git diff --check`（仓库根目录）：PASS（无空白/冲突标记问题）
