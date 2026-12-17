# Intent: `credential` 领域单点架构与代码熵减

- **ID**: `20261217-credential-entropy`
- **Status**: `Accepted`
- **Base**: `develop` @ `9edf053c`（不新开分支，不擅自推送）
- **Owner**: `@产品`（Lead）
- **Participants**: `@后端开发`（`T01`）、`@前端开发`（`T02`）

## 1. 目标与背景

完成 Pomelo Orbit `credential`（仓库/制品库共享凭据加解密、CRUD、导入/导出、引用保护与前后端凭据管理界面）的单点架构与代码熵减，解决后端明文响应缺 `Cache-Control: no-store`、唯一约束与并发删除报 500、分页溢出、凭据格式校验缺口，以及前端编辑回填明文秘密、关窗滞留明文、异步与导出竞态、弹窗 Busy 保护缺失和 100% 硬编码中文问题，并补齐前后端测试覆盖。

## 2. 问题清单（P0 / P1）

### 后端 P0
1. **P0-1（明文凭据响应缺 `Cache-Control: no-store`）**：
   - `GetCredential` 与 `ExportCredential` 返回解密明文，未设置 `Cache-Control: no-store`。
2. **P0-2（唯一约束冲突与并发删除报 500）**：
   - `credentialrepo` 未翻译唯一/主键冲突至 `repository.ErrDuplicate`，且 `UpdateRepositoryCredential` / `DeleteRepositoryCredential` 用 `:exec` 忽略 0 行更新/删除，`usecase` 未映射 `ErrDuplicate`（409）与 `ErrNotFound`（404）。
3. **P0-3（分页 `int32` offset 溢出与未夹紧响应）**：
   - `ListCredentials` 直接计算 `int32((page-1)*perPage)` 且无空/越界短路，`handler` 直接 `int32(...)` 强转。
4. **P0-4（凭据数据格式校验缺口）**：
   - `validateCredentialData` 接受纯空白字符串、未校验 `gitee_token`/`gitea_token` 的 `username:token` 格式、未拒绝令牌类凭据的 `\r`/`\n`/`\x00` 与 `git_ssh` 的 `\x00`。

### 后端 P1
- **P1-1**：`sqlc.yaml` 为 `repository_credential` 启用 `omit_unused_structs: true`（削减 682 行死结构体）；`repository_credential.sql` 搜索改用 `LOWER(...)` + `dbmodel.LowerSearchPattern`；`credentialrepo` 规范 UTC 时间戳、trim `credentialType` 并补齐错误上下文。
- **P1-2**：`Create`/`Import` 将 `ensureProjectMembership` 提前至载荷校验前；全接口统一 trim `project_id`/`credential_id`/`type` 并校验非空；消除 `Create`/`Update`/`Delete` 冗余回查；Handler/Mapper 改返 `*credentialv1.*Resp` 指针去 `DoNotCopy`/`transport.Ptrs`，移除未用 `Handler.logger`（保留 `New` 签名）；显式开启 `PRAGMA foreign_keys = ON`，新建 `credentialrepo/repository_test.go` 与 `handler/credential/handler_test.go`（7 端点）并补齐 `service_test.go`。

### 前端 P0
1. **P0-5（编辑回填明文秘密与关窗滞留内存）**：
   - 编辑弹窗先拉取并直接把明文秘密灌入 `<AppTextarea>` 且强制重传，违背后端 `CredentialUpdateReq.data?: string` 的“留空保持不变”语义；取消/Esc/遮罩关闭弹窗不清空 `form.data`/`importForm.data`。
2. **P0-6（异步竞态、导出竞态、`credentialApi` 编码与导入崩溃）**：
   - `CredentialPage` / `CredentialDetail` 依赖 `useStatusAsync` 且无序号/`AbortSignal`/卸载/`operating` 守卫；`handleExport` 无防重入/取消/快照文件名保护；`handleFileImport` 未校验 JSON 解析结果为纯对象及字符串字段（非字符串会抛 `TypeError`）。
   - `credentialApi` 的 `get`/`update`/`delete`/`exportCredential` 未 `encodeURIComponent(id)`，且 7 个方法缺可选 `signal?: AbortSignal`。
3. **P0-7（弹窗 Busy 保护与加载/错态/分页缺陷）**：
   - 全部 5 个弹窗用原始 `v-model:open` 且提交中未禁用输入；`CredentialDetail` 缺错误态/重试/无项目空态；`CredentialPage` 错态无 `role="alert"`/重试、无 `!projectId` 空态、`<ListPagination>` 无状态/空态守卫、分页耦合实时 `searchText`、删末页唯一项不回退页码、`goPage` 无边界守卫。

### 前端 P1
- **P1-3**：补齐 `credential.*` 完整双语 i18n（清零 100% 硬编码中文；保持 `credentialSubtypeLabel` 2 参兼容 `RepositoryCredentialSelect.vue`）；抽离共享 `CredentialFormDialog.vue`、`CredentialImportDialog.vue`、`CredentialDeleteDialog.vue` 消除重复；补全 `type="button"`、`<form novalidate @submit.prevent>` Enter 提交、`useId()` a11y、`.app-code-content` + `autocomplete="off"` + `spellcheck="false"`、`<SensitiveValue>` 本地化标签、详情补 `id`（不截断）与 `updated_at`、移除直接 `reka-ui` `ToolbarRoot` 与旧 blur hack；更新成功后原地刷新免多余重拉；扩展 `credential.test.ts`/`credentialForm.test.ts` 并新增视图/弹窗轻量零警告单测。

## 3. 控制边界与不可破坏不变量

- **禁止修改**：`sql/migration/*`、`sql/schema/*`、`proto/*`、`web/src/gen/*`、`web/src/components/ui/*`、`web/src/router/*`、`web/src/components/repository/RepositoryCredentialSelect.vue`、`web/src/views/artifact_registry/*` 及 `D:/SourceCodes/mywork/pomelo-orbit-1216`。
- **保持契约不变**：
  - 全部 7 条 `/api/repository-credential` 路由、日志体豁免规则、`repository.CredentialStore` 9 个方法签名（含 `GitCredentialName` 在 `sql.ErrNoRows` 返回 `(nil, nil)`）、MCP 工具仅返回元数据与共享作用域过滤 `project_id IS NULL AND type IN ('git', 'registry')` 不变。
  - 保留 `credentialApi` 对 `RepositoryCredentialSelect.vue`（严格 2 参断言）与 `ArtifactRegistryEditorDialog.vue` 的 100% 兼容（未传 `signal` 时不在 Axios config 中附加 `signal` 键），以及 `credentialSubtypeLabel(type, subtype)` 2 参调用兼容与 `nav.credentials` i18n 键。
