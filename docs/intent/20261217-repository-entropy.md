# Intent / 意图：repository-entropy

最后修改时间: 2026-12-17 10:55:00

## Review status / 审查状态

Accepted

## Background and goals / 背景与目标

- 完成 `artifact`、`environment`、`route`、`gateway`、`service`、`application`、`pipeline`、`deployment`、`pipeline_run`、`project` 十个领域的熵减收口后，本轮按 `seq: 58` 自主推进节奏切入剩余高价值核心域 **`repository`**（后端 9 文件 / 784 行，前端 6 文件 / 1,961 行，共 2,745 行）。
- 基于真实源码逐文件审计，本轮聚焦修复后端 `CreateRepository` 返回零时间戳与 `UpdateRepository` 返回旧 `updated_at`、`local_directory` 外部 `git` 子进程与文件 I/O 在 DB 写事务内执行、缺失 SQL 写错误翻译与 `:execrows`、本地源码路径相对路径/子目录/子模块绕过与原始 OS/git 错误泄露、`sanitizeRepositoryVariables` 允许重名/非法标识符/静默丢弃内置变量、分页 offset 溢出与大小写敏感搜索、`remote_git` URL/分支缺失格式校验、死代码/冗余 `stores` 壳层/Protobuf 值拷贝及测试缺口；同时修复前端 `RepositoryDetail` 静态 `route.params.id` 跨仓库误改、两页异步竞态与冷加载/Busy 弹窗缺陷、虚假 `delete_workspace` 勾选框、未提交搜索污染分页、`default_branch`/`selectedLabel`/内置变量校验缺陷、`RepositorySelect`/`RepositoryCredentialSelect` 竞态，并补齐全量 i18n、抽离共享弹窗与轻量零警告单测。

## Scope / 范围

- **纳入本轮（P0 + P1）**：
  - **P0-1（后端：时间戳修复与脱离 DB 写事务跑 `git`/文件系统）**：
    - `CreateRepository` 在 usecase 初始化 UTC `CreatedAt`/`UpdatedAt` 并一致持久化返回；`UpdateRepository` 同步更新 `UpdatedAt` 返回最新时间戳。
    - `internal/bootstrap/http.go` 将 `"/api/repository"` 与 `"/api/repository/:repository_id"` 加入 `MutatingUnitOfWork` `skipPaths`，避免 `local_directory` 校验中的 `git` 子进程与文件系统 I/O 占用 SQLite 单连接写事务。
  - **P0-2（后端：SQL 写错误翻译、`:execrows`、分页溢出与大小写不敏感搜索）**：
    - `sql/query/repository/repository.sql`：`UpdateRepository` 与 `DeleteRepository` 改 `:execrows`；`CountRepositories`/`ListRepositories` 搜索改用 `LOWER(...) LIKE sqlc.narg(search_pattern)`（保留 `CAST(sqlc.narg(search_pattern) AS CHAR) IS NULL` 以兼容 `postgres_e2e_test.go`），`ListRepositories` 跳过 `count == 0 || offset >= count` 且防超大 `page` 致 `int32` offset 溢出；重跑 `task sqlc`。
    - `vcsrepo/repository.go`：补齐唯一冲突→`repository.ErrDuplicate`、外键冲突→`repository.ErrMissingReference`/`ErrReferenced`、`affected == 0`→`repository.ErrNotFound` 翻译，并在 `usecase` 映射为 `KindConflict`/`KindValidation`/`KindNotFound`（不返 500）。
  - **P0-3（后端：`local_directory` 安全校验、`remote_git` 格式校验与变量声明校验）**：
    - `repositorysource/source.go`：`resolvePath` 拒绝相对路径（须绝对路径）；`inspectGitRepository` 校验 `--show-toplevel` 与解析路径一致（且 `gitDir == filepath.Join(path, ".git")`），拒绝工作树子目录与子模块；校验 `DockerHostPath`（当配置 `resolver` 时）；对外不泄露原始 OS/git stderr 细节。
    - `repository/usecase/repository.go`：统一 Create/Update 共用 `normalizeRepositorySource`；`remote_git` 校验 `repository_url`（禁止空白/换行/控制字符/前导 `-`/禁止 `file://`，仅允许合法 `http://`/`https://`/`ssh://`/`git://` 或 `git@host:path`）与 `default_branch`（禁止空白/控制字符/前导 `-`）。
    - `sanitizeRepositoryVariables`：拒绝空名、重复变量名、非法 Liquid 标识符（`!templatex.IsVariableName`）及内置流水线变量名（`IsPipelineBuiltinVariable`），返回 `apperror.KindValidation` 而非静默丢弃；仅保留合法声明字段，不透传任意未知键。
  - **P0-4（前端：`RepositoryDetail` 响应式 `route.params.id` 与全页异步/冷加载/Busy 弹窗守卫）**：
    - `RepositoryDetail.vue`：`repositoryId` 改为响应式 `computed(() => String(route.params.id ?? ''))`，监听 `[repositoryId, () => projectStore.activeProjectId]` 并在切换时重置并关闭全部 4 个弹窗（含 Add/Edit Variable）。
    - `RepositoryPage.vue` 与 `RepositoryDetail.vue`：全量引入递增请求序号、`onUnmounted` (`active`) 与 `activeProjectId` 核对；全部写操作加 `operating` 重入守卫并透传 `:disabled="operating"` 给 `<VariableDeclarationsTable>` 与全部按钮/表单；修复冷加载 `activeProjectId === null` 误跳/误弹 toast/卡死状态；`RepositoryPage` 区分 `searchText` 与 `appliedSearch` 并于错误态隐藏 `<ListPagination>`；全部弹窗改为受控 `@update:open`（Busy 禁关、关时清错）。
  - **P0-5（前端：移除虚假 `delete_workspace`、修复表单校验与选择器竞态）**：
    - 移除前端与后端不符的虚假 `delete_workspace` 破坏性勾选框及 `repositoryApi.delete` 对应无用参数；修复 `default_branch.trim() || 'master'`（Create/Edit 统一默认 `'master'`）；修复 `RepositoryCredentialSelect` 仅在绑定原凭据 ID 时传 `selectedLabel`；新增变量弹窗拦截内置变量名与重名；`handleEditVariableOk` 缺失目标变量时显式报错；所有弹窗表单统一 `<form novalidate @submit.prevent>`。
    - `RepositorySelect.vue` 与 `RepositoryCredentialSelect.vue`：将 `selectionSeq` 与列表 `generation` 解耦（搜索不取消已选项 `get`、防快速切换 `modelValue` 乱序覆盖与切项目误发跨项目 `get`）；`RepositoryCredentialSelect` 补 `credentialApi.get` 回退与 `rows` 同步；`!projectId` 时清理 `loadError`；显式声明 `disabled?: boolean` prop。
  - **P1-1（后端：死代码清理、去 `stores` 壳层、指针返回与测试补齐）**：
    - 删除零引用 `LocalDirectorySource.ResolveRevision`（`port/local_source.go` + `repositorysource/source.go`）、未用 `Service.logger` 与 `Handler.logger`（保留 `New` 签名）、9 方法纯转发 `stores` 壳层；`handler/repository` 改返回 `*repositoryv1.RepositoryResp` 指针消除 Protobuf 值拷贝，精简 `variableDeclarationRequestMaps` 无用键。
    - 补齐 `repository/usecase/repository_test.go`、`handler/repository/repository_test.go`（补齐 5 端点 `httptest`）、`vcsrepo/repository_test.go` 与 `repositorysource/source_test.go`。
  - **P1-2（前端：全量 i18n、抽离共享弹窗与轻量零警告单测）**：
    - 在 `zh-CN.ts`/`en-US.ts` 补齐 `repository.*` 命名空间，消除 `RepositoryPage`/`RepositoryDetail`/`repositoryForm`/`RepositorySelect`/`RepositoryCredentialSelect` 全部硬编码中文并修正“项目”误称为“仓库”。
    - 抽离共享 `RepositoryFormDialog.vue`、`RepositoryDeleteDialog.vue`、`RepositoryVariableDialog.vue` 消除 3× 重复表单；清理 `repositoryLocation`、`repositoryVariableRows`、多余 `async`、无用 `editErrors.code` 与冗余 `has_credential` 分支；补齐 `label for`/a11y 与 `type="button"`。
    - 新增 `web/src/api/repository/repository.test.ts`、`RepositoryCredentialSelect.test.ts`、`RepositoryPage.test.ts`、`RepositoryDetail.test.ts`，扩展 `RepositorySelect.test.ts` 与 `repositoryForm.test.ts`（零警告）。
- **明确不做（控制边界）**：
  - 严禁修改 `sql/migration/`、`sql/schema/`、`proto/*`、`web/src/gen/*`、`web/src/components/ui/`、`web/src/router/`、`internal/api/mcp/orbit/*`、`web/src/styles/workspace.css`（除非同步调整且保留既有视觉类）及 `D:/SourceCodes/mywork/pomelo-orbit-1216`。
  - 保留全部活契约：5 条 `/api/repository` 路由与全局共享语义（`project_id IS NULL` + 成员鉴权）、`has_credential`/`git_credential_id`/`variable_overrides` ProtoJSON 契约、`repository.RepositoryStore` 接口、`CountRepositories` PostgreSQL 兼容、`RepositorySelect.vue` 外部 props/路径（被 `PipelineInstantiateDialog`/`PipelineRunPage`/`ArtifactPage` 复用）、`repositoryApi.{list,get}` 对 `Home`/`PipelineRunDialog` 兼容。
  - 不加兼容层与别名兜底；不新开分支，不推送。

## Acceptance criteria / 验收标准

- A01：`CreateRepository`/`UpdateRepository` 返回正确 UTC 时间戳；`/api/repository` 与 `/api/repository/:repository_id` 跳过请求级 `MutatingUnitOfWork`；`vcsrepo` 补齐唯一/外键/`:execrows` 错误翻译、防超大 `page` offset 溢出与大小写不敏感搜索（`task sqlc` 刷新）。
- A02：`local_directory` 拒绝相对路径/工作树子目录/子模块并校验 `DockerHostPath` 且不泄露原始 OS/git stderr；`remote_git` 校验 URL 与分支格式；`sanitizeRepositoryVariables` 拒绝重名/非法标识符/内置变量名并过滤未知键。
- A03：删除死 `ResolveRevision`、未用 `logger` 与 `stores` 转发壳层；`handler/repository` 改用指针返回；补齐 `usecase`/`handler`/`vcsrepo`/`repositorysource` 全部单测且零死符号残留。
- A04：`RepositoryDetail` 响应式监听 `route.params.id` 与 `activeProjectId`；两页补全请求序号/卸载/重入/冷加载/Busy 弹窗守卫与 `appliedSearch`；移除虚假 `delete_workspace`；修复 `default_branch`/`selectedLabel`/内置变量拦截；修复 `RepositorySelect`/`RepositoryCredentialSelect` 竞态与回退加载。
- A05：`repository` 前端全量切换至 `zh-CN`/`en-US` i18n 并修正“项目→仓库”误称；抽离共享表单/删除/变量弹窗并清理冗余代码；补齐 6 组轻量零警告单测且保持对外共享契约兼容。
- A06：主目录 `D:/SourceCodes/mywork/pomelo-orbit` 跨端合流后独立复跑 `task check`、`go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`、全量零警告前端单测与 `git diff --check` 全部通过。

## Workload and decomposition / 工作量与拆分

- 本轮不修改 `.proto` 与 `web/src/gen/*`，`T01`（后端）与 `T02`（前端）写范围 100% 正交并行实施；合流后由主责执行 `T03` 审查与全量门禁验收。

## Questions and decisions / 未决问题与决定

- **授权来源**：Conflua 频道 `0SJ0T1CXC0381` `seq: 58`（用户 `0SJ0T1D1C03RM` 明确授权自主推进）。
- **工作区与基线**：直接在主目录 `D:/SourceCodes/mywork/pomelo-orbit` 当前分支 `develop`（基线 `b23ae3ad`）实施，不新开分支。

## Risks and review / 风险与审查记录

- **风险**：
  - `internal/test/e2e/postgres_e2e_test.go` 直接调用 `repositorysqlc.Queries.CountRepositories`，`sql/query/repository/repository.sql` 必须保留 `CAST(sqlc.narg(search_pattern) AS CHAR) IS NULL` 跨方言写法；
  - `RepositorySelect.vue` 被 `PipelineInstantiateDialog`/`PipelineRunPage`/`ArtifactPage` 复用且被多处测试按路径 mock，`T02` 必须保持路径与 props/emits 100% 兼容。
