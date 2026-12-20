# Plan: `credential` 领域单点架构与代码熵减

- **ID**: `20261217-credential-entropy`
- **Intent**: `docs/intent/20261217-credential-entropy.md`
- **Status**: `Accepted`
- **Base**: `develop` @ `9edf053c`

## 1. 任务与写范围切分（严格互斥）

| Task | Owner | Conflua Task | 验收项 | 允许写范围 |
|---|---|---|---|---|
| `T01` | `@后端开发` | `0SJ7SE40R023X` | `A01`–`A02` | `sqlc.yaml`（仅 `repository_credential` 段）、`sql/query/repository_credential/`、`internal/gen/sqlc/repository_credential/`、`internal/repository/impl/sqlc/credential/`、`internal/application/credential/`、`internal/api/http/handler/credential/`、`docs/task/20261217-credential-entropy/T01-backend-credential-entropy.md` |
| `T02` | `@前端开发` | `0SJ7SE4KG03PC` | `A03`–`A04` | `web/src/api/credential/`、`web/src/views/credential/`、`web/src/i18n/locales/{zh-CN,en-US}.ts`（仅 `credential.*` 段）、`docs/task/20261217-credential-entropy/T02-frontend-credential-entropy.md` |
| `T03` | `@产品` | `0SJ7SMZ9R012H` | 跨端审查、全量门禁与提交 | `docs/plan/20261217-credential-entropy.md`、`docs/task/20261217-credential-entropy/T03-integration-review-verification.md`、`docs/verification/20261217-credential-entropy.md` |

## 2. 验收项（Acceptance Criteria）

- **A01（后端 P0：响应安全头、SQL `:execrows`/错误翻译、分页溢出与凭据数据校验）**：
  - `handler/credential/credential.go`：`GetCredential` 与 `ExportCredential` 设置 `c.Header("Cache-Control", "no-store")`；全部 7 接口统一用 `strings.TrimSpace` 读取 `project_id`/`credential_id`/`type`；列表分页字段夹紧 `clampInt32`。
  - `sql/query/repository_credential/repository_credential.sql` & `sqlc.yaml`：`UpdateRepositoryCredential` 与 `DeleteRepositoryCredential` 改 `:execrows`；搜索改为 `LOWER(name)` / `LOWER(type)` / `LOWER(subtype)`；`sqlc.yaml` 仅 `repository_credential` 段加 `omit_unused_structs: true` 并跑 `task sqlc`。
  - `credentialrepo/repository.go`：补 `isUniqueOrPrimaryKeyViolation`→`repository.ErrDuplicate`、`Update`/`Delete` 0 行→`repository.ErrNotFound`、`ListCredentials` `int64` offset 防溢出与空/越界短路、改用 `dbmodel.LowerSearchPattern` 并 trim `credentialType`、规范 UTC 时间戳与统一错误上下文（保持 `GitCredentialName` 在 `sql.ErrNoRows` 返 `(nil, nil)`）。
  - `credentialsvc/service.go`：映射 `ErrDuplicate`→`KindConflict`、`ErrNotFound`→`KindNotFound`、`ErrReferenced`→`KindConflict`；`validateCredentialData(credentialType, subtype, data)` 拒纯空白、校验 `gitee_token`/`gitea_token` 为非空 `username:token`、拒令牌类含 `\r`/`\n`/`\x00` 与 `git_ssh` 含 `\x00`。
- **A02（后端 P1：鉴权顺序、去冗余回查、proto 指针返回与全量单测）**：
  - `credentialsvc`：`CreateCredential`/`ImportCredential` 将 `ensureProjectMembership` 提前至载荷校验前；`projectId`/`credentialId`/`type` 均 trim 并校验非空；`Create`/`Update` 直接返回内存对象省去多余回查；`DeleteCredential` 直接 `ensureProjectMembership` + 校验非空 ID + `DeleteCredential` 依赖 `ErrNotFound` 映射 404（省 1 次全行查库）。
  - `handler/credential/{handler.go,credential.go,mapper.go}`：Mapper/Handler 改返 `*credentialv1.*Resp` 指针去 `DoNotCopy`/`transport.Ptrs`；移除未用 `Handler.logger`（保留 `New(_ *slog.Logger, ...)` 签名）。
  - 测试：`service_integration_test.go` 开启 `PRAGMA foreign_keys = ON` 并修正 `github_token` 测试夹具；新建 `credentialrepo/repository_test.go` 与 `handler/credential/handler_test.go`（7 端点）；扩展 `service_test.go` 覆盖全部失败边界与局部更新保留加密数据。
- **A03（前端 P0：秘密最小化、API 编码/取消与页面/导出/导入/弹窗全量守卫）**：
  - 编辑凭据不调用 `credentialApi.get()` 回填明文，`data` 默认留空并配 `common.emptyKeepUnchanged` 提示，仅在用户输入新值时才发送 `data` 字段；任何弹窗关闭（取消/Esc/遮罩/切换）必须清空 `form.data` 与 `importForm.data`；提交时 trim `name`、不 trim `data`。
  - `credentialApi`：`get`/`update`/`delete`/`exportCredential` 使用 `encodeURIComponent(id)`，7 个方法支持可选尾参 `signal?: AbortSignal` 且未传时不在 Axios config 中附带 `signal` 键（100% 兼容跨页调用）。
  - `CredentialPage.vue` & `CredentialDetail.vue`：独立管理 loading/error 状态并补递增序号/`AbortSignal`/卸载/`operating` 重入守卫；`handleExport` 补重入/取消与文件名快照；`handleFileImport` 校验 JSON 纯对象与字符串字段类型；拆 `appliedSearch`、补错误态 `role="alert"`+重试、无 `!projectId` 静默空态、`<ListPagination>` 状态/空态守卫、末页删除页码回退、`goPage` 边界守卫；无搜索编辑成功原地更新行、详情编辑原地合并状态免多余重拉。
- **A04（前端 P1：共享弹窗抽离、全量 i18n、a11y/规范收口与轻量零警告单测）**：
  - 抽离共享 `CredentialFormDialog.vue`、`CredentialImportDialog.vue`、`CredentialDeleteDialog.vue`（全部受控 `:open`+`@update:open` Busy 禁关、`:disabled="operating"`、`<form novalidate @submit.prevent>`、Enter 提交、`useId()`、`aria-invalid`/`aria-describedby`/`role="alert"`、秘密输入 `.app-code-content` + `autocomplete="off"` + `spellcheck="false"`）。
  - 移除直接 `reka-ui` `ToolbarRoot`（改用 `<div class="app-toolbar-simple" role="toolbar">`）与旧 blur hack；补齐 `type="button"`、装饰图标 `aria-hidden="true"`、`<SensitiveValue>` 本地化标签与 `.app-code-content`、详情页补完整不截断 `id` 与 `updated_at`、具名路由跳转。
  - 在 `zh-CN.ts`/`en-US.ts` 新增 1:1 `credential.*` 区块（保留 `nav.credentials`），非测试文件硬编码中文清零；`credentialSubtypeLabel(type, subtype, t?)` 保持 2 参兼容 `RepositoryCredentialSelect.vue`。
  - 扩展 `credential.test.ts` 与 `credentialForm.test.ts`，新增 `CredentialPage.test.ts`、`CredentialDetail.test.ts`、`CredentialFormDialog.test.ts`（轻量零警告）。

## 3. 全量收口门禁（`T03` 独立复跑）

1. `task check`
2. `go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`
3. `cd web && corepack pnpm test --reporter=default --silent=false --no-color`（必须 0 warnings）
4. `git diff --check` 与硬编码中文/直接 Reka primitive 零残留扫描
5. 更新 `docs/verification/20261217-credential-entropy.md`、`docs/plan/20261217-credential-entropy.md` 与任务文档状态为 `Accepted`，提交 `develop`（不推送）。
