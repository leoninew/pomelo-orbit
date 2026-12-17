# Plan / 计划：repository-entropy

最后修改时间: 2026-12-17 11:11:00

## Review status / 审查状态

Accepted

## Intent basis / 意图依据

- 意图文档：`docs/intent/20261217-repository-entropy.md`（`Accepted`）
- 覆盖范围：`repository` 领域 P0-1 ~ P0-5、P1-1 ~ P1-2 及全部控制边界（对应验收标准 `A01`–`A06`）。

## Technical decisions / 技术设计与决策

1. **后端时间戳、事务边界、SQL 翻译与分页/搜索（P0-1 / P0-2）**
   - `CreateRepository` / `UpdateRepository` 在 usecase 统一生成并持久化 UTC 时间戳，消除零值与旧值返回。
   - `internal/bootstrap/http.go` 将 `"/api/repository"` 与 `"/api/repository/:repository_id"` 纳入 `MutatingUnitOfWork` `skipPaths`，防止 `git` 子进程与文件 I/O 占用 SQLite 单连接写事务。
   - `sql/query/repository/repository.sql`：`UpdateRepository`/`DeleteRepository` 改 `:execrows`；`CountRepositories`/`ListRepositories` 改用 `LOWER(...) LIKE sqlc.narg(search_pattern)`（保留 `CAST(sqlc.narg(...) AS CHAR) IS NULL`）并跑 `task sqlc`；`vcsrepo` 补齐 `ErrDuplicate`/`ErrMissingReference`/`ErrReferenced`/`ErrNotFound` 翻译、防超大 `page` 溢出与 `count == 0` 短路。

2. **本地源安全校验、远端格式校验、变量校验与清理（P0-3 / P1-1）**
   - `repositorysource/source.go` 拒绝相对路径、校验 `--show-toplevel` 与 `.git` 排除子目录/子模块、校验 `DockerHostPath` 且避免泄露原始 OS/git stderr。
   - 统一 Create/Update 共用 `normalizeRepositorySource`，校验 `remote_git` URL（拒空白/换行/前导 `-`/`file://`）与 `default_branch`；`sanitizeRepositoryVariables` 拒绝空名/重名/非法标识符/内置变量名并仅保留白名单字段。
   - 删除死 `ResolveRevision`、未用 `logger` 与 `stores` 壳层；`handler/repository` 改用指针返回消除 Protobuf 值拷贝；补齐 `usecase`/`handler`/`vcsrepo`/`repositorysource` 全部单测。

3. **前端响应式路由、竞态/弹窗守卫、去除虚假选项、i18n 与拆解（P0-4 / P0-5 / P1-2）**
   - `RepositoryDetail.vue` 改 `repositoryId` 为 `computed`，监听 `[repositoryId, activeProjectId]`，切项目关全弹窗；两页全补递增序号/卸载/重入/冷加载守卫与受控 Busy 弹窗；`RepositoryPage` 用 `appliedSearch` 并于错态隐藏分页。
   - 移除虚假 `delete_workspace` 勾选框与参数；对齐 `default_branch.trim() || 'master'`、条件 `selectedLabel`、拦截内置变量与统一 `<form novalidate @submit.prevent>`；修复 `RepositorySelect`/`RepositoryCredentialSelect` `selectionSeq` 与回退加载。
   - 全量接入 `zh-CN`/`en-US` `repository.*` i18n，修正“项目→仓库”误称；抽离共享 `RepositoryFormDialog`/`RepositoryDeleteDialog`/`RepositoryVariableDialog`；补齐 6 组轻量零警告单测。

## Implementation steps / 实施步骤

1. **并行实施阶段（Batch 1）**：`T01`（后端）与 `T02`（前端）写范围 100% 正交并行派发。
2. **跨端审查与全量验证阶段（Batch 2）**：`T01`、`T02` 交付后，主责执行 `T03`，审查真实 diff、核对死符号与控制边界、独立复跑全量门禁并落盘 `docs/verification/20261217-repository-entropy.md`，全绿后按 `seq: 58` 授权直接提交（不推送）并推进下一领域。

## Tasks and coordination / 子任务与协调

- 方案修订、权威协调根与主责：`r1` / `D:/SourceCodes/mywork/pomelo-orbit`（当前分支 `develop`，基线 `b23ae3ad`，按要求不新开分支）/ 主责 `产品`（`0SJ0T41HW03P3`）
- 阶段授权：Conflua 频道 `0SJ0T1CXC0381` `seq: 58`（用户 `0SJ0T1D1C03RM`）

| ID | 任务文档 | 直接前置任务与版本要求 | 预期交付与验收归属 |
| --- | --- | --- | --- |
| T01 | `docs/task/20261217-repository-entropy/T01-backend-repository-entropy.md` | 无（基于 `develop` @ `b23ae3ad`） | 后端 P0-1~P0-3、P1-1 代码/SQLC 与测试；对应 `A01`–`A03` |
| T02 | `docs/task/20261217-repository-entropy/T02-frontend-repository-entropy.md` | 无（基于 `develop` @ `b23ae3ad`） | 前端 P0-4~P0-5、P1-2 修复、i18n、拆解与轻量单测；对应 `A04`–`A05` |
| T03 | `docs/task/20261217-repository-entropy/T03-integration-review-verification.md` | `T01`（`accepted`）、`T02`（`accepted`） | 跨端真实 diff 核验、全量门禁与 `docs/verification/20261217-repository-entropy.md`；对应 `A06` |

| ID | 频道任务 ID | 执行状态 | 执行者 | 分配编号 | 工作基线或交付位置 | 审查结论或阻塞 |
| --- | --- | --- | --- | --- | --- | --- |
| T01 | `0SJ715GSW034A` | accepted | 后端开发（`0SJ0T53Y8010Y`） | `T01-r1-20261217-1055` | `D:/SourceCodes/mywork/pomelo-orbit` (`develop` @ `b23ae3ad`) | 已逐文件审查真实 diff 并独立跑通全量 Go 测试（1m10s 全绿），已置 `done` |
| T02 | `0SJ715HDG02ZK` | accepted | 前端开发（`0SJ0T6H5401DJ`） | `T02-r1-20261217-1055` | `D:/SourceCodes/mywork/pomelo-orbit` (`develop` @ `b23ae3ad`) | 已逐文件审查真实 diff 与 6 组单测，验收通过并置 `done` |
| T03 | `0SJ716EB401Q4` | accepted | 产品（`0SJ0T41HW03P3`） | `T03-r1-20261217-1055` | `D:/SourceCodes/mywork/pomelo-orbit` (`develop` @ `b23ae3ad`) | 全量质量门禁与跨端核验全部通过，已落盘验证文档并置 `done` |

- **分配历史**：
  - `2026-12-17 10:55`：`T01`（`T01-r1-20261217-1055`）分配给 `后端开发`（`0SJ0T53Y8010Y`），频道任务 `0SJ715GSW034A`，授权依据 `seq: 58`。
  - `2026-12-17 10:55`：`T02`（`T02-r1-20261217-1055`）分配给 `前端开发`（`0SJ0T6H5401DJ`），频道任务 `0SJ715HDG02ZK`，授权依据 `seq: 58`。
  - `2026-12-17 10:55`：`T03`（`T03-r1-20261217-1055`）创建为 `todo`，归属主责 `产品`（`0SJ0T41HW03P3`），频道任务 `0SJ716EB401Q4`。

## Checks and review / 检查与审查记录

- **验证文档**：`docs/verification/20261217-repository-entropy.md`（`Accepted`）
- **跨端真实 diff 核验**：既有跟踪文件 `26 files changed, 2543 insertions(+), 1386 deletions(-)` + 新增 7 个前端文件 + SpecFlow 文档；残余死符号检索 0 残留；严格遵守全部控制边界。
- **全量门禁实跑结果（2026-12-17，均在 `D:/SourceCodes/mywork/pomelo-orbit`）**：
  - `task check`：通过（1m31s，`golangci-lint`: `0 issues.`，`vue-tsc`/`eslint`/`prettier` 全绿）
  - `go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`：通过（1m10s，全部有测包 `ok`）
  - `cd web && corepack pnpm test --reporter=default --silent=false --no-color`：通过（`114 files / 395 tests passed`，0 warnings，11.56s）
  - `git diff --check`：通过（exit 0）
