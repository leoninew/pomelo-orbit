# Task / 任务：T02-frontend-repository-entropy

最后修改时间: 2026-12-17 10:55:00

## Review status / 审查状态

Accepted

## Task metadata / 任务元数据

- **任务 ID / 分配编号**：`T02` / `T02-r1-20261217-1055`
- **频道任务 ID**：`0SJ715HDG02ZK`
- **执行者**：`前端开发`（`0SJ0T6H5401DJ`）
- **关联文档**：`docs/intent/20261217-repository-entropy.md`、`docs/plan/20261217-repository-entropy.md`
- **权威工作区与基线**：`D:/SourceCodes/mywork/pomelo-orbit`，分支 `develop`（基线 `b23ae3ad`，**严禁新开分支，严禁 `git commit`/`push`**）

## Write scope / 允许写范围（严格隔离）

- `web/src/api/repository/*`（保持 `list`/`get` 对 `Home.vue`/`PipelineRunDialog.vue` 100% 兼容）
- `web/src/components/repository/*`（保持 `RepositorySelect.vue` 文件路径、props/emits 100% 兼容）
- `web/src/views/repository/*`（含新建共享弹窗组件与轻量单测）
- `web/src/i18n/locales/zh-CN.ts`、`web/src/i18n/locales/en-US.ts`（**仅限**新增 `repository.*` 区块，不动其他域）
- 本任务文档 `docs/task/20261217-repository-entropy/T02-frontend-repository-entropy.md`

**严禁触碰**：`web/src/gen/*`、`web/src/components/ui/*`、`web/src/router/*`、`web/src/views/{home,pipeline,pipeline_run,artifact,credential}/*`、后端文件及 `D:/SourceCodes/mywork/pomelo-orbit-1216`。

## Scope & requirements / 实施要求（对应 `A04`–`A05`）

1. **A04 — 响应式路由、全页异步/冷加载/Busy 弹窗守卫、去除虚假 `delete_workspace` 与选择器竞态修复（P0-4 / P0-5）**
   - `RepositoryDetail.vue`：
     - `repositoryId` 改为响应式 `computed(() => String(route.params.id ?? ''))`，监听 `[repositoryId, () => projectStore.activeProjectId]`；切换仓库或项目时完整关闭并重置全部 4 个弹窗（Edit/Delete/Add Variable/Edit Variable）与错误状态。
     - 冷加载 `activeProjectId === null` 时静默等待而非立即 `router.push('/repository')`；加载失败展示错误态与重试按钮（而非空白页）。
     - 全部请求与写操作补递增序号、`onUnmounted` (`active`) 与 `activeProjectId`/`repositoryId` 核对及 `operating` 重入守卫；向 `<VariableDeclarationsTable>` 传入 `:disabled="operating"` 防止快速连点重置变量丢更新。
     - 添加变量弹窗拦截内置流水线变量名（`repository_code`/`repository_url`/`repository_ref`/`runtime_datetime`）与重名；`handleEditVariableOk` 目标变量缺失时显式报错不静默返回。
   - `RepositoryPage.vue`：
     - `fetchRepositories`（修正 `fetchProjects` 误命名）与写操作补递增序号、`active` 与 `activeProjectId` 核对及 `operating` 重入守卫；冷加载无项目时静默展示空/无项目态不弹错误 toast，切至无项目时重置 `status`/`error`。
     - 区分 `searchText` 与 `appliedSearch`（未提交输入不污染分页与删后重载），错误态下隐藏 `<ListPagination>`。
   - 共享契约与表单修复：
     - 移除 `RepositoryPage`/`RepositoryDetail` 删除弹窗中与后端不符的虚假 `delete_workspace` 勾选框，同步清理 `repositoryApi.delete` 对应无用参数（保留 `list`/`get`/`create`/`update` 签名兼容）。
     - 修复 `default_branch.trim() || 'master'`（Create/Edit 统一默认 `'master'`）；修复 `RepositoryCredentialSelect` 仅在当前 `git_credential_id` 等于原始凭据 ID 时传 `selectedLabel`；全部弹窗使用 `<form novalidate @submit.prevent>` 及受控 `@update:open`（Busy 禁关、关时清错）。
   - `RepositorySelect.vue` & `RepositoryCredentialSelect.vue`：
     - 将 `selectionSeq` 与列表 `generation` 解耦，防止搜索取消已选项 `get`、防快速切换 `modelValue` 乱序覆盖、防切换 `projectId` 误发跨项目 `get`；
     - `RepositoryCredentialSelect.vue` 补 `credentialApi.get` 回退查询与 `rows` 同步；
     - `!projectId` 时清理 `loadError`；显式声明 `disabled?: boolean` prop；保留 `RepositorySelect.vue` 既有路径与全部 props/emits 契约。

2. **A05 — 全量 i18n、共享弹窗拆解、冗余清理与轻量零警告单测（P1-2）**
   - 在 `zh-CN.ts`/`en-US.ts` 新增完整的 `repository` 命名空间，替换 `RepositoryPage.vue`、`RepositoryDetail.vue`、`repositoryForm.ts`、`RepositorySelect.vue`、`RepositoryCredentialSelect.vue` 中全部硬编码中文并修正“项目→仓库”误称（`repositoryForm.ts` 返回 i18n key 或接收 `t` 函数，保持 `repositoryForm.test.ts` 清晰易测）。
   - 抽离共享组件消除 3× 重复表单与 2× 重复删除/变量弹窗：
     - `web/src/views/repository/components/RepositoryFormDialog.vue`（Create/Edit 共用）
     - `web/src/views/repository/components/RepositoryDeleteDialog.vue`（Page/Detail 共用）
     - `web/src/views/repository/components/RepositoryVariableDialog.vue`（Add/Edit 共用）
   - 清理冗余代码：`repositoryLocation` 恒等包装、`repositoryVariableRows` 冗余别名、多余 `async`、无用 `editErrors.code`、冗余 `v-else-if="p.has_credential"` 分支；补齐 `label for`/a11y 与按钮 `type="button"`；保留 `workspace.css` 样式类兼容。
   - 按 `best-practices:frontend-unit-testing` 补齐轻量零警告单测：
     - `web/src/api/repository/repository.test.ts`
     - 扩展 `web/src/components/repository/RepositorySelect.test.ts`
     - `web/src/components/repository/RepositoryCredentialSelect.test.ts`
     - 更新 `web/src/views/repository/repositoryForm.test.ts`
     - `web/src/views/repository/RepositoryPage.test.ts`
     - `web/src/views/repository/RepositoryDetail.test.ts`

## Mandatory checks / 必跑验证

1. `corepack pnpm format`（`web/`）
2. `corepack pnpm lint:fix`（`web/`）
3. `corepack pnpm typecheck`（`web/`）
4. `corepack pnpm test --reporter=default --silent=false --no-color src/api/repository src/components/repository src/views/repository`（`web/`，必须零警告）
5. `corepack pnpm test --reporter=default --silent=false --no-color`（`web/`，全量零警告）
6. `git diff --check`（仓库根目录）

## Delivery report / 交付记录（执行者完成后回填）

- **接收确认**：2026-12-17 10:55，已核对 `T02-r1-20261217-1055`（基线 `develop @ b23ae3ad`、不新开分支、不执行 `git commit`/`push`）并将频道任务 `0SJ715HDG02ZK` 置为 `in_progress`。
- **交付摘要（对应 `A04`–`A05`）**：
  1. **响应式路由、全页异步/冷加载/Busy 弹窗守卫与去除虚假 `delete_workspace`（`A04`）**：
     - `web/src/api/repository/repository.ts`：移除 `repositoryApi.delete` 无用的 `delete_workspace` 参数，为 `get`/`update`/`delete` 路径中的 `id` 补充 `encodeURIComponent`，完整保留 `list`/`get`/`create`/`update` 对 `Home.vue`/`PipelineRunDialog.vue` 的兼容契约。
     - `web/src/views/repository/RepositoryDetail.vue`（740 → 625 行）：`repositoryId` 改为响应式 `computed`，监听 `[repositoryId, () => projectStore.activeProjectId]`，切换仓库或项目时同步关闭并重置全部 4 个弹窗与错误状态；冷加载无 `activeProjectId` 时静默等待不误跳 `/repository`；加载失败展示可重试错误态；全量请求与写操作补递增序号/`active`/`projectId`/`repositoryId`/`operating` 守卫，并向 `<VariableDeclarationsTable>` 透传 `:disabled="operating"`；新增变量拦截内置流水线变量（`repository_code`/`repository_url`/`repository_ref`/`runtime_datetime`）与重名，编辑缺失目标变量显式提示 `repository.variables.targetMissing`。
     - `web/src/views/repository/RepositoryPage.vue`（788 → 500 行）：`fetchProjects` 修正为 `fetchRepositories` 并补序号/`active`/`projectId`/`operating` 守卫；冷加载无项目静默展示不弹错误 toast；拆分 `searchText` 与 `appliedSearch` 防止未提交搜索污染分页与删后重载；非成功或空态隐藏 `<ListPagination>`；错误态提供重试按钮；保留全部 `workspace.css` 类名。
     - `web/src/components/repository/RepositorySelect.vue` & `RepositoryCredentialSelect.vue`：将 `selectionSeq` 与列表 `generation` 解耦（搜索不再取消已选项 `get`、快速切换 `modelValue` 丢弃乱序响应、切换 `projectId` 避免跨项目 `get`）；`RepositoryCredentialSelect` 补齐 `credentialApi.get` 回退与 `rows` 同步；`!projectId` 清理 `loadError`；显式声明 `disabled?: boolean` 并透传 `<ComboboxSelect>`；100% 保持 `RepositorySelect.vue` 路径与外部 props/emits 兼容。
  2. **全量 i18n、共享弹窗拆解与冗余清理（`A05`）**：
     - 在 `web/src/i18n/locales/zh-CN.ts`、`en-US.ts` 新增完整 `repository.*` 命名空间（含转义 `git{'@'}github.com:user/repo.git` 消除 vue-i18n 警告），彻底消除 `repository` 前端全部硬编码中文（非测试文件 CJK 检索 0 命中）并修正“项目→仓库”误称。
     - 抽离共享弹窗 `web/src/views/repository/components/RepositoryFormDialog.vue`（统一 `default_branch.trim() || 'master'`、条件 `selectedLabel`、`<form novalidate @submit.prevent>`、受控 Busy 禁关与完整 `label for`/a11y）、`RepositoryDeleteDialog.vue`（移除虚假 `delete_workspace` 勾选框）、`RepositoryVariableDialog.vue`（Add/Edit 共用与内置/重名校验）。
     - 清理 `repositoryLocation`、`repositoryVariableRows`、`fetchProjects`、多余 `async`、无用 `editErrors.code` 与冗余 `v-else-if="p.has_credential"` 分支；所有非提交按钮补齐 `type="button"`。
  3. **6 组轻量零警告单测**：
     - 新增：`web/src/api/repository/repository.test.ts`、`web/src/components/repository/RepositoryCredentialSelect.test.ts`、`web/src/views/repository/RepositoryPage.test.ts`、`web/src/views/repository/RepositoryDetail.test.ts`。
     - 扩展/更新：`web/src/components/repository/RepositorySelect.test.ts`、`web/src/views/repository/repositoryForm.test.ts`。
- **实跑验证结果（全部通过、零警告）**：
  1. `corepack pnpm format`（`web/`）：PASS（`All matched files use Prettier code style!`）
  2. `corepack pnpm lint:fix`（`web/`）：PASS（0 errors, 0 warnings）
  3. `corepack pnpm typecheck`（`web/`）：PASS（`vue-tsc --noEmit` 0 errors）
  4. `corepack pnpm test --reporter=default --silent=false --no-color src/api/repository src/components/repository src/views/repository`（`web/`）：PASS（6 test files / 18 tests passed，零警告）
  5. `corepack pnpm test --reporter=default --silent=false --no-color`（`web/`）：PASS（114 test files / 395 tests passed，零警告）
  6. `git diff --check`（仓库根目录）：PASS（无空白/冲突标记问题）
