# Task T02: 前端 `credential` 领域 P0/P1 熵减与缺陷修复

- **Task ID**: `T02`
- **Conflua Task ID**: `0SJ7SE4KG03PC`
- **Assignment ID**: `T02-r1-20261217-1240`
- **Owner**: `@前端开发`
- **Status**: `Accepted`
- **Base**: `develop` @ `9edf053c`（不新开分支、不执行 `git commit`/`push`）

## 1. 目标与验收项（`A03`–`A04`）

### A03：P0 秘密最小化、API 编码/取消与全量异步/导出/导入/弹窗守卫
1. **秘密最小化与关窗清空**：
   - 编辑凭据不再调用 `credentialApi.get()` 拉取并回填明文秘密；编辑弹窗中 `data` 默认留空，占位符提示“留空则保持不变”（复用 `common.emptyKeepUnchanged`），仅在用户输入新秘密时校验并随 `CredentialUpdateReq.data` 提交，否则省略 `data` 键以保留原加密数据。
   - 任何方式关闭新建/编辑/导入弹窗（取消、Esc、遮罩、切换项目/路由）必须立即清空 `form.data` 与 `importForm.data`；提交时 trim `name`、**不 trim `data`**。
2. `web/src/api/credential/credential.ts`（100% 保持对 `RepositoryCredentialSelect.vue` 与 `ArtifactRegistryEditorDialog.vue` 的兼容）：
   - `get`/`update`/`delete`/`exportCredential` 路径段使用 `encodeURIComponent(id)`。
   - 7 个方法支持可选尾参 `signal?: AbortSignal`，**当 `signal` 未传时不在 Axios config 中包含 `signal` 键**（确保既有跨页调用单测断言继续通过）。
3. `web/src/views/credential/CredentialPage.vue`：
   - 独立管理 `listLoading`/`listError` 与递增请求序号、`AbortSignal`、`onUnmounted` 守卫（不再用 `useStatusAsync` 避免并发请求错误清零加载态）；无 `!projectStore.activeProjectId` 时静默展示提示空态不弹冷加载 toast。
   - 拆分 `searchText` 与 `appliedSearch`；错误态补 `role="alert"` 与重试按钮（去除重复 toast）；`<ListPagination>` 仅在 `!listLoading && !listError && projectStore.activeProjectId && credentials.length > 0` 展示；删末页唯一项自动回退 `page - 1`；`goPage` / `handlePageSizeChange` 补边界与无变化守卫。
   - 全部操作按钮与弹窗补 `operating` 禁用与重入守卫；`handleFileImport` 校验 JSON 解析结果为非 null 纯对象且各字段为字符串（防止非字符串引发 `TypeError`）；无 `appliedSearch` 编辑保存直接原地替换行避免多余重拉；详情链接使用具名路由 `{ name: 'CredentialDetail', params: { id } }`。
4. `web/src/views/credential/CredentialDetail.vue`：
   - 独立管理 `detailLoading`/`detailError` 与递增序号、`AbortSignal`、`onUnmounted` 守卫；监听 `[() => projectStore.activeProjectId, () => props.id]` 切换时关闭全部弹窗、清空表单与所有错误并重载；补无项目空态及加载失败 `role="alert"` + 重试按钮。
   - `handleExport` 补 `exporting`/`operating` 重入保护、`AbortSignal`、卸载守卫与目标文件名快照（避免切路由导出错名）；`handleEditOk` 直接消费 `credentialApi.update` 返回体合并刷新（免多余 `fetchCredential`）；`handleDelete` 补重入/卸载/路由守卫，成功后关弹窗并 `await router.push('/repository-credential')`。

### A04：P1 共享弹窗抽离、全量 i18n、a11y/规范收口与轻量零警告单测
1. **共享弹窗与代码清理**：
   - 新建 `web/src/views/credential/components/CredentialFormDialog.vue`（新建/编辑共用）、`CredentialImportDialog.vue`、`CredentialDeleteDialog.vue`（删除弹窗展示目标名称与内联错误）。
   - 全部弹窗使用受控 `:open` + `@update:open`（`operating` 时禁关，关窗清全状态与明文）、`:disabled="operating"`、`<form novalidate @submit.prevent>` 支持 Enter 提交、`useId()` 作用域 ID、`aria-invalid`（有效时为 `undefined`）、`aria-describedby`、`role="alert"`；秘密 `<AppTextarea>` 添加 `.app-code-content`、`autocomplete="off"`、`spellcheck="false"`。
   - `CredentialPage.vue` 移除直接 `reka-ui` `ToolbarRoot`（改用 `<div class="app-toolbar-simple" role="toolbar">`）与废弃 blur hack，列表名称列加 `<AppTruncatedText>`；`CredentialDetail.vue` 补完整不截断 `id`（`break-all`）与 `updated_at`，为 `<SensitiveValue>` 补 `.app-code-content` 与本地化 `:show-label`/`:hide-label`；全部非提交按钮补 `type="button"`，装饰图标补 `aria-hidden="true"`。
2. **全量 i18n 收口**：
   - 仅在 `web/src/i18n/locales/{zh-CN,en-US}.ts` 新增 1:1 `credential.*` 区块（保留 `nav.credentials` 不变），清零 `web/src/api/credential/` 与 `web/src/views/credential/` 非测试文件全部硬编码中文。
   - `credentialForm.ts`：支持可选 `t` 翻译器（**保持 `credentialSubtypeLabel(type, subtype)` 2 参调用与 `RepositoryCredentialSelect.vue` 100% 兼容**），补齐编辑态可选 `data` 校验以及 `gitee_token`/`gitea_token` `username:token` 和令牌控制字符校验（与后端 `T01` 严格一致）。
3. **轻量零警告单测**（遵循 `best-practices:frontend-unit-testing`）：
   - 扩展 `web/src/api/credential/credential.test.ts`（覆盖全部 7 方法、`encodeURIComponent(id)` 与可选 `signal` 透传/省略）。
   - 扩展 `web/src/views/credential/credentialForm.test.ts`（覆盖非法名称/类型/子类型/空白数据/`gitee_token`+`gitea_token`+`registry` 格式/控制字符与编辑态留空保持不变）。
   - 新增 `web/src/views/credential/CredentialPage.test.ts`、`CredentialDetail.test.ts`、`components/CredentialFormDialog.test.ts`。

## 2. 写范围与禁区

- **允许写**：`web/src/api/credential/`、`web/src/views/credential/`、`web/src/i18n/locales/{zh-CN,en-US}.ts`（仅 `credential.*` 区块）、本任务文档交付记录区。
- **严禁触碰**：`web/src/gen/*`、`web/src/components/ui/*`、`web/src/router/*`、`web/src/components/repository/*`、`web/src/views/artifact_registry/*`、后端文件及 `D:/SourceCodes/mywork/pomelo-orbit-1216`；严禁新开分支或执行 `git commit`/`push`；严禁启停开发服务器。

## 3. 必跑检查清单

1. `cd web && corepack pnpm format`
2. `cd web && corepack pnpm lint:fix`
3. `cd web && corepack pnpm typecheck`
4. `cd web && corepack pnpm test --reporter=default --silent=false --no-color src/api/credential src/views/credential src/components/repository/RepositoryCredentialSelect.test.ts src/views/artifact_registry/ArtifactRegistryEditorDialog.test.ts`（必须 0 warnings）
5. `cd web && corepack pnpm test --reporter=default --silent=false --no-color`（必须 0 warnings）
6. `git diff --check`（仓库根目录）

## 4. 交付记录（由 `@前端开发` 完成后回填）

- **接收记录**：已核对 `T02-r1-20261217-1240`（频道任务 `0SJ7SE4KG03PC`），基线 `develop` @ `9edf053c`，未新开分支，未提交/推送。
- **核心变更摘要**：
  - **A03（P0 秘密最小化、API 编码/取消与全量异步/导出/导入/弹窗守卫）**：
    - **秘密最小化**：`CredentialPage.vue` 编辑凭据不再调用 `credentialApi.get()` 回填明文；`CredentialFormDialog.vue` 编辑态 `data` 默认留空并配 `common.emptyKeepUnchanged` 占位，仅在输入新值时校验并携带 `data` 字段提交（否则省略 `data` 键保留原加密数据）；所有弹窗关闭/切项目/卸载均立即清空明文 `form.data` 与导入缓存；提交时 trim `name`、**不 trim `data`**。
    - `web/src/api/credential/credential.ts`：`get`/`update`/`delete`/`exportCredential` 路径段补 `encodeURIComponent(id)`；7 个方法支持可选尾参 `signal?: AbortSignal`，未传 `signal` 时不在 Axios config 中附带 `signal` 键（100% 兼容 `RepositoryCredentialSelect.vue` 与 `ArtifactRegistryEditorDialog.vue`）。
    - `web/src/views/credential/CredentialPage.vue`：移除 `useStatusAsync` 与旧 blur hack，改用独立 `listLoading`/`listError`/递增序号/`AbortSignal`/`onUnmounted`/`operating` 守卫；无 `!projectId` 静默展示提示空态无冷加载 toast；拆分 `searchText`/`appliedSearch`；错误态补 `role="alert"` 与重试按钮；`<ListPagination>` 仅在成功且有项目且非空时显示；删末页唯一项自动回退 `page - 1`；`goPage`/`handlePageSizeChange` 补边界与无变化守卫；`handleFileImport` 通过 `parseCredentialImportJson` 校验纯对象与字符串字段类型；无 `appliedSearch` 编辑成功原地替换行；详情链接改用具名路由 `{ name: 'CredentialDetail', params: { id } }`。
    - `web/src/views/credential/CredentialDetail.vue`：独立管理 `detailLoading`/`detailError`/递增序号/`AbortSignal`/`onUnmounted` 守卫，监听 `[activeProjectId, props.id]` 切换关闭全部弹窗并重载；补无项目空态与加载失败 `role="alert"` + 重试；`handleExport` 补 `exporting`/`operating` 重入、`AbortSignal`、卸载守卫与文件名快照；`handleEditSubmit` 直接消费 `credentialApi.update` 返回体原地合并刷新（免多余 `fetchCredential`）；`handleDelete` 补重入/卸载/路由守卫，成功后关弹窗并 `await router.push('/repository-credential')`。
  - **A04（P1 共享弹窗抽离、全量 i18n、a11y/规范收口与轻量零警告单测）**：
    - 新建共享 `web/src/views/credential/components/CredentialFormDialog.vue`、`CredentialImportDialog.vue`、`CredentialDeleteDialog.vue`（受控 `:open`+`@update:open` Busy 禁关、`:disabled="busy"`、`<form novalidate @submit.prevent>` Enter 提交、`useId()`、`aria-invalid`/`aria-describedby`/`role="alert"`、秘密输入 `.app-code-content` + `autocomplete="off"` + `spellcheck="false"`）。
    - 移除直接 `reka-ui` `ToolbarRoot`（改 `<div class="app-toolbar-simple" role="toolbar">`），列表名称列补 `<AppTruncatedText>`；详情页补完整不截断 `id`（`break-all`）与 `updated_at`，`<SensitiveValue>` 补 `.app-code-content` 与本地化 `:show-label`/`:hide-label`；非提交按钮补 `type="button"`，装饰图标补 `aria-hidden="true"`。
    - 在 `web/src/i18n/locales/{zh-CN,en-US}.ts` 新增 1:1 `credential.*` 区块（保留 `nav.credentials`），非测试文件硬编码中文与 `reka-ui` 引用清零（0 命中）；`credentialForm.ts` 支持可选 `t`（2 参 `credentialSubtypeLabel` 100% 兼容）、编辑态可选 `data` 校验、`gitee_token`/`gitea_token` `username:token` 及控制字符校验。
    - 扩展 `credential.test.ts`、`credentialForm.test.ts`，新增 `components/CredentialFormDialog.test.ts`、`CredentialPage.test.ts`、`CredentialDetail.test.ts`。
- **实跑验证证据**：
  1. `cd web && corepack pnpm format`：通过（`All matched files use Prettier code style!`）。
  2. `cd web && corepack pnpm lint:fix`：通过（0 errors, 0 warnings）。
  3. `cd web && corepack pnpm typecheck`：通过（`vue-tsc --noEmit` 0 errors）。
  4. `cd web && corepack pnpm test --reporter=default --silent=false --no-color src/api/credential src/views/credential src/components/repository/RepositoryCredentialSelect.test.ts src/views/artifact_registry/ArtifactRegistryEditorDialog.test.ts`：通过（7 passed / 7 files，25 passed / 25 tests，0 warnings）。
  5. `cd web && corepack pnpm test --reporter=default --silent=false --no-color`：通过（138 passed / 138 files，472 passed / 472 tests，0 warnings）。
  6. `git diff --check`（仓库根目录）：通过（0 issues）。
  7. 写范围核对：仅变更 `web/src/api/credential/`、`web/src/views/credential/`、`web/src/i18n/locales/{zh-CN,en-US}.ts`（仅 `credential.*`）与本任务文档；未触碰任何禁区文件。
