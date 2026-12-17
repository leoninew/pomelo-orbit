# Verification / 验证：repository-entropy

最后修改时间: 2026-12-17 11:11:00

## Review status / 审查状态

Accepted

## Scope and integration / 范围与集成

- **权威工作区与基线**：`D:/SourceCodes/mywork/pomelo-orbit`，当前分支 `develop`（基线 `b23ae3ad`，按用户要求不新开分支）。
- **范围与控制边界核对**：
  - 既有跟踪文件差异 `26 files changed, 2543 insertions(+), 1386 deletions(-)` + 新增 7 个前端文件（3 个共享弹窗 `RepositoryFormDialog.vue`/`RepositoryDeleteDialog.vue`/`RepositoryVariableDialog.vue` + 4 份新单测 `api/repository/repository.test.ts`/`RepositoryCredentialSelect.test.ts`/`RepositoryPage.test.ts`/`RepositoryDetail.test.ts`）+ SpecFlow 文档。
  - `sql/migration/`、`sql/schema/`、`proto/`、`web/src/gen/`、`web/src/components/ui/`、`web/src/router/`、`internal/api/mcp/orbit/` 及 `D:/SourceCodes/mywork/pomelo-orbit-1216` 零变更；保留全部活契约（5 条 `/api/repository` 路由与全局共享语义、`repository.RepositoryStore`、`CountRepositories` PostgreSQL 兼容、`RepositorySelect.vue` 路径与 props/emits、`repositoryApi.{list,get}` 兼容）。
  - 残余死符号检索（`ResolveRevision`、`delete_workspace` 非测试、`repositoryLocation`、`repositoryVariableRows`）：**0 残留**。
- **子任务审查与集成**：
  - `T01`（`0SJ715GSW034A` / `T01-r1-20261217-1055`，`后端开发`）：逐文件核对 `repository.sql`、`vcsrepo`、`repository/usecase`、`repositorysource`、`handler/repository`、`bootstrap/http.go` 及全部扩展单测真实 diff，验收通过并置 `done`。
  - `T02`（`0SJ715HDG02ZK` / `T02-r1-20261217-1055`，`前端开发`）：逐文件核对 `api/repository/repository.ts`、`RepositorySelect.vue`、`RepositoryCredentialSelect.vue`、`RepositoryPage.vue`、`RepositoryDetail.vue`、`repositoryForm.ts`、3 个共享弹窗、i18n 与 6 组轻量单测，验收通过并置 `done`。
  - `T03`（`0SJ716EB401Q4` / `T03-r1-20261217-1055`，主责 `产品`）：跨端合流后独立复跑全量质量门禁全部通过，已置 `done`。

## Acceptance results / 验收结果

| 验收 ID | 结果 | 证据或未满足原因 |
| --- | --- | --- |
| A01 | 通过 | `CreateRepository`/`UpdateRepository` 初始化并持久化准确 UTC 时间戳；`/api/repository` 与 `/api/repository/:repository_id` 纳入 `MutatingUnitOfWork` `skipPaths`；`repository.sql` 改 `:execrows` 与 `LOWER(...) LIKE sqlc.narg(search_pattern)`（保留 `CAST(sqlc.narg(...) AS CHAR) IS NULL`，`task sqlc` 刷新）；`vcsrepo` 补齐 `ErrDuplicate`/`ErrMissingReference`/`ErrReferenced`/`ErrNotFound` 翻译、防超大 `page` offset 溢出与短路查询。 |
| A02 | 通过 | `repositorysource/source.go` 要求绝对路径、校验 `--show-toplevel` 与 `.git` 实目录（拒子目录/子模块）、校验 `DockerHostPath` 且不泄露原始 OS/git stderr；统一 Create/Update 共用 `normalizeRepositorySource`；校验 `remote_git` URL 与 `default_branch` 格式；`sanitizeRepositoryVariables` 拒绝空名/重名/非法 Liquid 标识符/内置变量名并仅留白名单字段。 |
| A03 | 通过 | 删除零引用 `LocalDirectorySource.ResolveRevision`、未用 `Service.logger`/`Handler.logger` 及 9 方法 `stores` 壳层；`handler/repository` 改返 `*repositoryv1.RepositoryResp` 指针并精简 `variableDeclarationRequestMaps`；补齐 `usecase`/`handler`（5 端点 `httptest`）/`vcsrepo`/`repositorysource` 全套测试。 |
| A04 | 通过 | `RepositoryDetail` 改响应式 `computed` `repositoryId` 并监听 `[repositoryId, activeProjectId]`，切换关全 4 弹窗；两页全补序号/卸载/重入/冷加载/Busy 弹窗守卫与 `appliedSearch`；移除虚假 `delete_workspace`；修 `default_branch.trim() || 'master'`、条件 `selectedLabel`、拦截内置变量；修 `RepositorySelect`/`RepositoryCredentialSelect` `selectionSeq` 竞态与回退加载。 |
| A05 | 通过 | `zh-CN`/`en-US` 新增完整 `repository.*` 命名空间，全量消除硬编码中文与“项目→仓库”误称；抽离共享 `RepositoryFormDialog`/`RepositoryDeleteDialog`/`RepositoryVariableDialog` 并清理冗余代码；补齐 6 组轻量零警告单测，全量前端 114 files / 395 tests 零警告通过。 |
| A06 | 通过 | 主目录 `D:/SourceCodes/mywork/pomelo-orbit` 独立复跑 `task check`、`go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`、全量前端单测与 `git diff --check` 全部通过。 |

## Check results / 检查结果

| 命令或检查 | 实际结果或未运行原因 |
| --- | --- |
| `task check`（`D:/SourceCodes/mywork/pomelo-orbit`） | 通过（1m31s，`vue-tsc --noEmit`、`eslint src --cache`、`prettier --check`、`golangci-lint`：`0 issues.`） |
| `go test -p 4 -count=1 ./cmd/... ./internal/... ./sql` | 通过（1m10s，全部有测包 `ok`，含 `handler/repository` 0.208s、`vcsrepo` 0.943s、`repositorysource` 3.591s、`database` 4.668s、`e2e` 1.512s 等） |
| `cd web && corepack pnpm test --reporter=default --silent=false --no-color` | 通过（`Test Files 114 passed (114)`，`Tests 395 passed (395)`，零警告，11.56s） |
| `git diff --check` | 通过（exit 0） |
| 残余死符号检索 | 通过（`repository` 域 0 残留） |

## Risks and conclusion / 风险与结论

- **结论**：`repository-entropy`（`T01`–`T03`）全部验收项 `A01`–`A06` 均已满足，全量质量门禁全绿，按 `seq: 58` 授权直接提交至 `develop`（不推送）。
- **提交信息**：
  ```text
  refactor(repository): harden local/git validation, SQL error mapping, i18n, and combobox/view races

  - Stamp UTC created_at/updated_at consistently, skip HTTP UoW on /api/repository routes to keep git/fs out of DB transactions, add :execrows and duplicate/FK error translation, and use case-insensitive search with pagination overflow guards
  - Harden local_directory validation (absolute path, git toplevel/submodule checks, DockerHostPath, no raw stderr leak), validate remote_git URL/branch, reject duplicate/invalid/builtin repository variables, remove dead ResolveRevision/stores/loggers, return proto pointers, and add full backend tests
  - Make RepositoryDetail route param reactive, guard async races/cold loads/busy dialogs across RepositoryPage and RepositoryDetail, remove phantom delete_workspace option, and decouple selectionSeq in RepositorySelect/RepositoryCredentialSelect
  - Adopt full repository.* i18n across views/components, extract shared form/delete/variable dialogs, and add lightweight unit tests
  ```
