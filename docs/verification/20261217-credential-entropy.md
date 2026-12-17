# Verification: `credential` 领域单点架构与代码熵减

- **ID**: `20261217-credential-entropy`
- **Status**: `Accepted`
- **Base**: `develop` @ `9edf053c`
- **Plan**: `docs/plan/20261217-credential-entropy.md`
- **Verified By**: `@产品`（Lead）
- **Date**: `2026-12-17`

## 1. 验收项核验结论

| 验收项 | 归属 | 结论 | 关键证据 |
|---|---|---|---|
| `A01` | `T01` (`@后端开发`) | `Accepted` | `handler/credential/credential.go` 对 `GetCredential`/`ExportCredential` 补 `Cache-Control: no-store`、7 接口统一 trim `project_id`/`credential_id`/`type` 并夹紧 `clampInt32`；`repository_credential.sql` 改 `Update`/`Delete` 为 `:execrows`、搜索补 `LOWER(...)`、`sqlc.yaml` 仅 `repository_credential` 段加 `omit_unused_structs: true`（`models.go` 精简 677 行）；`credentialrepo` 补 `ErrDuplicate`（含 SQLite `PRIMARYKEY`）/`ErrNotFound`、带上下文 `ErrReferenced`、`ListCredentials` `int64` offset 防溢出短路与 `LowerSearchPattern` + UTC 时间戳；`validateCredentialData` 拒纯空白、校验 `gitee_token`/`gitea_token` `username:token` 与拒控制字符。 |
| `A02` | `T01` (`@后端开发`) | `Accepted` | `CreateCredential`/`ImportCredential` 将 `ensureProjectMembership` 前置于载荷校验；全路径 trim 校验非空 ID；`Create`/`Update`/`Delete` 去除冗余回查；Mapper/Handler 改返 `*credentialv1.*Resp` 指针去 `DoNotCopy`/`transport.Ptrs` 并删未用 `Handler.logger`（保留 `New` 签名）；`service_integration_test.go` 开 `PRAGMA foreign_keys = ON` 并修正 `github_token` 夹具；新建 `credentialrepo/repository_test.go` 与 `handler/credential/handler_test.go`（7 端点）并补齐 `service_test.go`。 |
| `A03` | `T02` (`@前端开发`) | `Accepted` | 编辑凭据不再拉取回填明文，`data` 默认留空并配 `common.emptyKeepUnchanged` 占位，仅在输入新值时提交 `data`；所有关窗/切页/卸载均清空明文；提交 trim `name`、不 trim `data`；`credentialApi` 补 `encodeURIComponent(id)` 与可选尾参 `signal`（未传省略 `signal` 键，100% 兼容 `RepositoryCredentialSelect` 与 `ArtifactRegistryEditorDialog`）；`Page`/`Detail` 脱离 `useStatusAsync` 补序号/`AbortSignal`/卸载/`operating` 守卫、`handleExport` 防重入与快照文件名、`handleFileImport` 校验纯对象与字符串字段、拆 `appliedSearch`、补错态重试/无项目空态/空态分页/末页删除回退与原地更新。 |
| `A04` | `T02` (`@前端开发`) | `Accepted` | 抽离共享 `CredentialFormDialog.vue`/`CredentialImportDialog.vue`/`CredentialDeleteDialog.vue`（受控 Busy 禁关、Enter 提交、`useId()` a11y、`.app-code-content`+`autocomplete="off"`+`spellcheck="false"`）；移除直接 `reka-ui` `ToolbarRoot` 与旧 blur hack；补 `type="button"`、`aria-hidden="true"`、具名路由、详情完整不截断 `id`+`updated_at` 与 `<SensitiveValue>` 本地化标签；新增 1:1 `credential.*` 全量 i18n（非测试文件硬编码中文与 `reka-ui` 零残留）；扩展/新增 5 组轻量零警告单测。 |

## 2. 边界与残留扫描

- **禁区核验**：未触碰 `sql/migration/*`、`sql/schema/*`、`proto/*`、`web/src/gen/*`、`web/src/components/ui/*`、`web/src/router/*`、`web/src/components/repository/*`、`web/src/views/artifact_registry/*` 及 `D:/SourceCodes/mywork/pomelo-orbit-1216`。
- **残留扫描**：
  - `rg -n "[\u4e00-\u9fff]" web/src/api/credential/ web/src/views/credential/ --glob "!*.test.ts"`：0 命中。
  - `rg -n "reka-ui" web/src/views/credential/`：0 命中。

## 3. 独立全量门禁复跑结果

1. `task check`：**PASS**（1m34s — `vue-tsc --noEmit`、`eslint src --cache`、`prettier --check`、`golangci-lint run`: `0 issues.`）
2. `go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`：**PASS**（58s — 全部包通过，含 `handler/credential` 0.252s、`credential/usecase` 0.676s、`credentialrepo` 0.538s、`mcp/orbit` 4.549s、`database` 4.597s、`e2e` 1.431s）
3. `cd web && corepack pnpm test --reporter=default --silent=false --no-color`：**PASS**（14.30s — `Test Files 138 passed (138)`、`Tests 472 passed (472)`，**0 warnings**）
4. `git diff --check`：**PASS**（提交前复验 exit 0）

## 4. 建议提交信息

```text
refactor(credential): harden secret caching/validation, SQL error mapping, secret-minimized edit UX, and tests

- Set Cache-Control: no-store on GetCredential and ExportCredential, translate unique/PK violations to ErrDuplicate (409) and add :execrows NotFound handling, guard ListCredentials int32 offset overflow with lowercase search, enable omit_unused_structs for repository_credential sqlc, tighten credential data validation, check project membership before payload validation, remove redundant lookups and proto value copies, and add full repo/handler/service tests
- Minimize secret exposure by omitting plaintext fetch/prefill on edit (empty keeps existing secret) and clearing secret inputs on dialog close, encode credentialApi paths with optional AbortSignal, guard async/export/import/dialog races and pagination edge cases across CredentialPage and CredentialDetail
- Extract shared CredentialFormDialog/CredentialImportDialog/CredentialDeleteDialog, remove direct reka-ui ToolbarRoot, adopt full credential.* i18n, and add 5 lightweight zero-warning unit test suites
```
