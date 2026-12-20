# Task T02: 前端 `artifact_registry` 领域 P0/P1 熵减与缺陷修复

- **Task ID**: `T02`
- **Conflua Task ID**: `0SJ7GSW7W03FT`
- **Assignment ID**: `T02-r1-20261217-1202`
- **Owner**: `@前端开发`
- **Status**: `Accepted`
- **Base**: `develop` @ `361c8d71`（不新开分支、不执行 `git commit`/`push`）

## 1. 目标与验收项（`A03`–`A04`）

### A03：P0 API、选择器竞态与页面/详情/编辑弹窗全量守卫
1. `web/src/api/artifact_registry/artifactRegistry.ts`：
   - `get`/`update`/`delete` 的 `id` 路径段使用 `encodeURIComponent(id)`；全部 5 个方法支持可选尾参 `signal?: AbortSignal`；`list` 的 `search` 放宽为可选 `search?: string`（100% 兼容 `PipelineImagePushCard.vue` 与既有调用方）。
2. `web/src/components/artifact_registry/ArtifactRegistrySelect.vue`（保持对外 props/emits 与 `ArtifactPage.vue` 100% 兼容）：
   - 合并双 watcher 为单 watcher，避免切换项目时在父级清空前误发跨项目 `get(newProjectId, oldId)`，且仅在 `modelValue` 非空时 emit 清空。
   - 解耦 `selectionSeq` 与列表 `generation`（打开/搜索不再丢弃在途 `get`）；将加载后的 `rows` 同步回 `selected`；`refresh()` 与 `!projectId` 清理 `loadError`/`loading`；`catch`、防抖回调与异步续行补 `projectId`/卸载/`disabled` 守卫并正确清理 `timer = undefined`。
3. `web/src/views/artifact_registry/ArtifactRegistryPage.vue`：
   - `loadRegistries` 补递增请求序号、`AbortSignal`、卸载守卫及 `!projectId` 清空 `listLoading`/`listError`；拆分 `searchText` 与 `appliedSearch`（翻页/改页大小/刷新不误用未提交输入）；错误态补重试按钮；`<ListPagination>` 仅在 `!listLoading && !listError && projectId && registries.length > 0` 显示；`goPage` 补边界与无变化守卫。
   - 删除流程补 `deleting` 重入守卫、请求前/后 `active` & `projectId` 核对；删除弹窗操作期间禁用 Create/Edit/Delete 按钮并正确清理 `deleteError`；无 `appliedSearch` 编辑保存直接原地替换行避免多余重拉（有搜索时重拉保证筛选准确）。
4. `web/src/views/artifact_registry/ArtifactRegistryDetail.vue`：
   - `fetchRegistry` 补递增序号、`AbortSignal`、卸载守卫与独立 `detailLoading`/`detailError`（避免 `useStatusAsync` 覆写并发请求 loading）；冷加载 `!projectId` 静默展示不误弹 toast；加载失败渲染带 `role="alert"` 的内联错误与重试按钮，且仓库加载失败/404 时不再触发或残留无效 `fetchArtifacts`。
   - `fetchArtifacts` 拆 `appliedArtifactSearch`、补卸载守卫、错误态重试按钮、空态分页保护与 `goArtifactPage` 边界守卫。
   - 删除弹窗接入共享受控删除弹窗（`:open` + `@update:open` Busy 禁关），`handleDelete` 补 `operating` 重入与 post-await `active`/`projectId`/`props.id` 守卫，成功后关弹窗并 `await router.push('/artifact-registry')`；编辑/删除入口按钮在 `operating` 时禁用。
5. `web/src/views/artifact_registry/ArtifactRegistryEditorDialog.vue`：
   - 弹窗关闭时完整清理 `editingId`/`formErrors`/`saveError`/`credentialOptions`/`credentialsError`/`credentialsLoading`（修复凭据加载中关闭导致 `credentialsLoading` 永久卡死 `true` 的缺陷）；补加载序号与卸载守卫，并监听 `props.registry`。
   - `saveRegistry` 补 post-await 卸载与 `projectId` 守卫（防卸载后误弹 toast/emit）；凭据列表加载失败时提供内联重试按钮（不再强制关窗重开）；编辑态凭据已缺失时提供回退标签；表单支持 Enter 提交（关联 `<form id>` 或提交按钮），`credentialsError` 绑定 `id` 与 `SelectControl` `aria-describedby`。

### A04：P1 全量 i18n、共享删除弹窗与轻量零警告单测
1. **全量 i18n 收口**：
   - 仅在 `web/src/i18n/locales/{zh-CN,en-US}.ts` 新增 `artifactRegistry.*` 区块（双语 1:1 对应，保留 `nav.artifactRegistries` 不变），清零 `web/src/api/artifact_registry/`、`web/src/components/artifact_registry/`、`web/src/views/artifact_registry/` 非测试文件全部硬编码中文。
   - `artifactRegistryForm.ts`：支持传入 `t` 翻译器，并对 `credential_id` 执行 `trim()`（保留 `namespace: ''` 清空语义）。
2. **共享删除弹窗与细节收口**：
   - 新建 `web/src/views/artifact_registry/ArtifactRegistryDeleteDialog.vue` 供 `ArtifactRegistryPage.vue` 与 `ArtifactRegistryDetail.vue` 共用（统一受控 Busy 禁关、宽度、错误展示与清理）。
   - 路由链接使用具名路由或 `encodeURIComponent(id)`，表格文本列补溢出样式，装饰图标补 `aria-hidden="true"`；严守 `AGENTS.md` 字体规范（非代码文字不用 12px）与 ID 列不截断规范。
3. **轻量零警告单测**（遵循 `best-practices:frontend-unit-testing`）：
   - 扩展 `web/src/api/artifact_registry/artifactRegistry.test.ts`（覆盖 5 个方法、`encodeURIComponent`、`signal`）。
   - 扩展 `web/src/views/artifact_registry/artifactRegistryForm.test.ts`（覆盖空/超长名称、非法主机/端口/schema/path、非法命名空间、缺失凭据与 `credential_id` trim）。
   - 新增 `web/src/components/artifact_registry/ArtifactRegistrySelect.test.ts`、`web/src/views/artifact_registry/ArtifactRegistryPage.test.ts`、`web/src/views/artifact_registry/ArtifactRegistryDetail.test.ts`、`web/src/views/artifact_registry/ArtifactRegistryEditorDialog.test.ts`。

## 2. 写范围与禁区

- **允许写**：`web/src/api/artifact_registry/`、`web/src/components/artifact_registry/`、`web/src/views/artifact_registry/`、`web/src/i18n/locales/{zh-CN,en-US}.ts`（仅 `artifactRegistry.*` 区块）、本任务文档交付记录区。
- **严禁触碰**：`web/src/gen/*`、`web/src/components/ui/*`、`web/src/router/*`、`web/src/views/artifact/*`、`web/src/views/pipeline/*`、后端文件及 `D:/SourceCodes/mywork/pomelo-orbit-1216`；严禁新开分支或执行 `git commit`/`push`；严禁启停开发服务器。

## 3. 必跑检查清单

1. `cd web && corepack pnpm format`
2. `cd web && corepack pnpm lint:fix`
3. `cd web && corepack pnpm typecheck`
4. `cd web && corepack pnpm test --reporter=default --silent=false --no-color src/api/artifact_registry src/components/artifact_registry src/views/artifact_registry`（必须 0 warnings）
5. `cd web && corepack pnpm test --reporter=default --silent=false --no-color`（必须 0 warnings）
6. `git diff --check`（仓库根目录）

## 4. 交付记录（由 `@前端开发` 完成后回填）

- **接收记录**：已核对 `T02-r1-20261217-1202`（频道任务 `0SJ7GSW7W03FT`），基线 `develop` @ `361c8d71`，未新开分支，未提交/推送。
- **核心变更摘要**：
  - **A03（P0 API、选择器竞态与页面/详情/编辑弹窗全量守卫）**：
    - `web/src/api/artifact_registry/artifactRegistry.ts`：`get`/`update`/`delete` 路径段均补 `encodeURIComponent(id)`；5 个方法支持可选尾参 `signal?: AbortSignal`；`list` 的 `search` 改为可选 `search?: string`。
    - `web/src/components/artifact_registry/ArtifactRegistrySelect.vue`：合并双 watcher 为单 watcher，切项目仅在 `modelValue` 非空时 emit `''` 且不发跨项目 `get`；解耦 `selectionSeq` 与列表 `generation`；列表加载后通过 `syncSelectedFromRows()` 同步 `selected`；`refresh()` 与 `!projectId` 清空 `loadError`/`loading`；`catch`/防抖/卸载/`disabled` 均补守卫并清理 `timer = undefined`。
    - `web/src/views/artifact_registry/ArtifactRegistryPage.vue`：`loadRegistries` 补递增序号、`AbortSignal`、卸载与 `!projectId` 清理；拆分 `searchText`/`appliedSearch`；错误态补内联 `role="alert"` 与重试按钮；`<ListPagination>` 仅在 `!listLoading && !listError && projectId && registries.length > 0` 显示；`goPage` 补边界与无变化守卫；删除流程补 `deleting` 重入、`AbortSignal`、`active`/`projectId` 核对并禁用操作按钮；无 `appliedSearch` 时编辑成功原地更新行（有搜索时重拉）。
    - `web/src/views/artifact_registry/ArtifactRegistryDetail.vue`：移除 `useStatusAsync`，改用独立 `detailLoading`/`detailError`/递增序号/`AbortSignal`/卸载守卫；冷加载 `!projectId` 静默展示无 toast；仓库加载失败展示带 `role="alert"` 的内联错误与重试按钮且不触发/残留 `fetchArtifacts`；`fetchArtifacts` 拆 `appliedArtifactSearch`、补卸载守卫、内联重试、空态分页保护与 `goArtifactPage` 边界守卫；接入共享受控删除弹窗，`handleDelete` 补重入与 post-await 守卫，成功后关弹窗并 `await router.push('/artifact-registry')`，`operating` 时禁用编辑/删除入口。
    - `web/src/views/artifact_registry/ArtifactRegistryEditorDialog.vue`：关闭时完整清理全部状态（修复凭据加载中关窗导致 `credentialsLoading` 卡死 `true`）；监听 `[open, projectId, registry]`；凭据加载失败提供内联重试并绑定 `SelectControl` `aria-describedby`；编辑态已删凭据提供回退标签；表单支持 Enter 提交；`saveRegistry` 补 post-await 卸载/`projectId`/序号/`AbortSignal` 守卫。
  - **A04（P1 全量 i18n、共享删除弹窗与轻量零警告单测）**：
    - `web/src/i18n/locales/{zh-CN,en-US}.ts`：新增完整 1:1 `artifactRegistry.*` 区块（保留 `nav.artifactRegistries`）；全部 `artifact_registry` 非测试文件硬编码中文清零（正则扫描 0 命中）；`artifactRegistryForm.ts` 支持 `t` 翻译器、`credential_id` trim（保留 `namespace: ''` 清空语义）及严格主机/端口/IPv4 校验。
    - 新增共享 `web/src/views/artifact_registry/ArtifactRegistryDeleteDialog.vue`（58 行）；列表/详情路由链接改用具名路由或 `encodeURIComponent(id)`，表格文本列补溢出保护（保留制品 ID 列完整展示不截断），装饰图标补 `aria-hidden="true"`。
    - 扩展 `artifactRegistry.test.ts`、`artifactRegistryForm.test.ts`，新增 `ArtifactRegistrySelect.test.ts`、`ArtifactRegistryPage.test.ts`、`ArtifactRegistryDetail.test.ts`、`ArtifactRegistryEditorDialog.test.ts`。
- **实跑验证证据**：
  1. `cd web && corepack pnpm format`：通过（`All matched files use Prettier code style!`）。
  2. `cd web && corepack pnpm lint:fix`：通过（0 errors, 0 warnings）。
  3. `cd web && corepack pnpm typecheck`：通过（`vue-tsc --noEmit` 0 errors）。
  4. `cd web && corepack pnpm test --reporter=default --silent=false --no-color src/api/artifact_registry src/components/artifact_registry src/views/artifact_registry`：通过（6 passed / 6 files，27 passed / 27 tests，0 warnings）。
  5. `cd web && corepack pnpm test --reporter=default --silent=false --no-color`：通过（130 passed / 130 files，440 passed / 440 tests，0 warnings）。
  6. `git diff --check`（仓库根目录）：通过（0 issues）。
  7. 写范围核对：仅变更 `web/src/api/artifact_registry/`、`web/src/components/artifact_registry/`、`web/src/views/artifact_registry/`、`web/src/i18n/locales/{zh-CN,en-US}.ts`（仅 `artifactRegistry.*`）与本任务文档；未触碰任何禁区文件。
