# Task / 任务：T01-backend-repository-entropy

最后修改时间: 2026-12-17 10:55:00

## Review status / 审查状态

Accepted

## Task metadata / 任务元数据

- **任务 ID / 分配编号**：`T01` / `T01-r1-20261217-1055`
- **频道任务 ID**：`0SJ715GSW034A`
- **执行者**：`后端开发`（`0SJ0T53Y8010Y`）
- **关联文档**：`docs/intent/20261217-repository-entropy.md`、`docs/plan/20261217-repository-entropy.md`
- **权威工作区与基线**：`D:/SourceCodes/mywork/pomelo-orbit`，分支 `develop`（基线 `b23ae3ad`，**严禁新开分支，严禁 `git commit`/`push`**）

## Write scope / 允许写范围（严格隔离）

- `sql/query/repository/repository.sql`（及 `task sqlc` 刷新的 `internal/gen/sqlc/repository/*`）
- `internal/repository/impl/sqlc/repository/*`
- `internal/application/repository/*`
- `internal/api/http/handler/repository/*`
- `internal/infrastructure/storage/local/repositorysource/*`
- `internal/bootstrap/http.go`（仅将 `"/api/repository"` 与 `"/api/repository/:repository_id"` 加入 `MutatingUnitOfWork` `skipPaths`）
- 本任务文档 `docs/task/20261217-repository-entropy/T01-backend-repository-entropy.md`

**严禁触碰**：`sql/migration/*`、`sql/schema/*`、`proto/*`、`web/src/*`、`internal/repository/vcs_repository.go` 对外活接口签名、`internal/api/mcp/orbit/*`（保留 `dto.RepositoryDetail.GitCredentialName` 兼容 MCP `ci_mapper.go`）、其他无关业务域及 `D:/SourceCodes/mywork/pomelo-orbit-1216`。

## Scope & requirements / 实施要求（对应 `A01`–`A03`）

1. **A01 — 时间戳修复、脱离 DB 写事务跑 `git`/FS、SQL 写错误翻译与分页/搜索（P0-1 / P0-2）**
   - `CreateRepository` 在 usecase 初始化 UTC `CreatedAt`/`UpdatedAt`（持久化并与返回值一致，不再返回 `0001-01-01T00:00:00Z`）；`UpdateRepository` 更新 `UpdatedAt` 返回最新时间戳。
   - `internal/bootstrap/http.go` 将 `"/api/repository"` 与 `"/api/repository/:repository_id"` 加入 `MutatingUnitOfWork` `skipPaths`，避免 `local_directory` 校验的 `git` 子进程与文件 I/O 占用 SQLite 写事务。
   - `sql/query/repository/repository.sql`：`UpdateRepository` 与 `DeleteRepository` 改 `:execrows`；`CountRepositories`/`ListRepositories` 搜索改用 `LOWER(...) LIKE sqlc.narg(search_pattern)`（保留 `CAST(sqlc.narg(search_pattern) AS CHAR) IS NULL` 以兼容 `postgres_e2e_test.go`）；运行 `task sqlc`。
   - `vcsrepo/repository.go`：改用 `dbmodel.LowerSearchPattern(search)`，防超大 `page` 致 `int32` offset 溢出且 `count == 0 || offset >= count` 短路；补齐唯一冲突→`repository.ErrDuplicate`、外键冲突→`repository.ErrMissingReference`/`ErrReferenced`、`affected == 0`→`repository.ErrNotFound` 翻译，并在 `usecase` 映射 `KindConflict`/`KindValidation`/`KindNotFound`。

2. **A02 — `local_directory` 安全校验、`remote_git` 格式校验与变量声明校验（P0-3）**
   - `repositorysource/source.go`：
     - `resolvePath` 要求输入必须为绝对路径（`filepath.IsAbs`，拒绝相对路径按服务 CWD 展开）；
     - `inspectGitRepository` 校验 `--show-toplevel` 与解析路径一致（且 `gitDir == filepath.Join(path, ".git")`），拒绝工作树子目录与 Git 子模块（保留正常非 bare 仓与错误提示测试语义）；
     - 当配置 `resolver` 时同步校验 `DockerHostPath`；
     - 错误消息面向用户清晰安全，不直接泄露原始 OS/git stderr 内部细节。
   - `repository/usecase/repository.go`：
     - 统一 Create 与 Update 共用 `normalizeRepositorySource`；
     - `remote_git` 校验 `repository_url`（禁止空白/换行/控制字符/前导 `-`/禁止 `file://`，仅允许合法 `http://`/`https://`/`ssh://`/`git://` 或 `git@host:path`）与 `default_branch`（禁止空白/控制字符/前导 `-`）。
     - `sanitizeRepositoryVariables`：拒绝空名、重复变量名、非法 Liquid 标识符（`!templatex.IsVariableName`）及内置流水线变量名（`pipelinevariable.IsPipelineBuiltinVariable`），返回 `apperror.KindValidation` 而非静默丢弃；仅保留合法声明白名单字段（与 `pipelinevariable` 声明契约对齐，不透传任意未知键）。

3. **A03 — 死代码清理、去 `stores` 壳层、指针返回与测试补齐（P1-1）**
   - 删除零引用 `LocalDirectorySource.ResolveRevision`（`port/local_source.go` + `repositorysource/source.go` + 对应旧测）。
   - 删除未用 `Service.logger` 与 `Handler.logger` 字段（保留 `New` 签名兼容路由与 bootstrap）；删除 `service.go` 9 方法纯转发 `stores` 壳层，直接注入仓储接口到 `Service`。
   - `handler/repository/repository.go` 改用 `*repositoryv1.RepositoryResp` 指针返回消除 Protobuf 值拷贝；精简 `handler/repository/mapper.go` 中 `variableDeclarationRequestMaps` 无用键（保留 `variable_declaration_mapper_test.go` 核心契约）。
   - 补齐全面测试：
     - 扩展 `internal/application/repository/usecase/repository_test.go`（覆盖 List/Create/Get/Update/Delete、时间戳、重复 code 409、凭据缺失、本地路径校验、`remote_git` 校验、变量重名/非法/内置拦截）
     - 扩展 `internal/api/http/handler/repository/repository_test.go`（5 端点 `httptest` 覆盖 200/201/204/400/404/409、认证守卫、非法 JSON）
     - 扩展 `internal/repository/impl/sqlc/repository/repository_test.go`（Update/Delete `ErrNotFound`、唯一/FK 冲突翻译、大小写不敏感搜索、分页溢出）
     - 扩展 `internal/infrastructure/storage/local/repositorysource/source_test.go`（绝对路径/相对路径/bare 仓/子目录/子模块/非目录/空路径）

## Mandatory checks / 必跑验证

1. `task sqlc`
2. `go test -tags=unit -count=1 ./internal/application/repository/...`
3. `go test -count=1 ./internal/application/repository/... ./internal/repository/impl/sqlc/repository/... ./internal/api/http/handler/repository/... ./internal/infrastructure/storage/local/repositorysource/... ./internal/api/mcp/orbit/... ./internal/application/pipeline/... ./internal/application/pipeline_run/... ./internal/application/credential/... ./internal/infrastructure/database/... ./internal/test/e2e/...`
4. `./bin/golangci-lint run ./internal/repository/... ./internal/application/repository/... ./internal/api/http/handler/repository/... ./internal/infrastructure/storage/local/repositorysource/... ./internal/bootstrap/...`
5. `go build ./cmd/... ./internal/... ./sql`
6. `git diff --check`

## Delivery report / 交付记录（执行者完成后回填）

- 接收记录：`2026-12-17 10:56` 由 `后端开发`（`0SJ0T53Y8010Y`）核对并接收（分配编号 `T01-r1-20261217-1055` / 频道任务 `0SJ715GSW034A`），基于主目录 `D:/SourceCodes/mywork/pomelo-orbit` 分支 `develop` @ `b23ae3ad` 开始实施。
- 交付内容（`2026-12-17 11:05`）：
  - **A01（时间戳、UoW 边界、SQL 错误翻译与分页/搜索）**：
    - `internal/application/repository/usecase/repository.go`：`CreateRepository` 初始化 UTC `CreatedAt`/`UpdatedAt` 并一致持久化返回；`UpdateRepository` 更新 UTC `UpdatedAt` 并返回最新时间戳；映射 `ErrDuplicate`→`KindConflict`、`ErrMissingReference`→`KindValidation`、`ErrReferenced`→`KindConflict`、`ErrNotFound`→`KindNotFound`。
    - `internal/bootstrap/http.go`：将 `"/api/repository"` 与 `"/api/repository/:repository_id"` 加入 `MutatingUnitOfWork` `skipPaths`，避免 `local_directory` 校验的 `git` 子进程与 FS I/O 占用 SQLite 写事务。
    - `sql/query/repository/repository.sql` + `task sqlc`：`UpdateRepository`/`DeleteRepository` 改 `:execrows`；`CountRepositories`/`ListRepositories` 搜索改为 `LOWER(...) LIKE sqlc.narg(search_pattern)`（保留 `CAST(sqlc.narg(search_pattern) AS CHAR) IS NULL` 兼容 `postgres_e2e_test.go`）。
    - `internal/repository/impl/sqlc/repository/repository.go`：改用 `dbmodel.LowerSearchPattern(search)`，对超大 `page` 防 `int32` offset 溢出并在 `total == 0 || offset >= total` 时短路返回空页与真实 `Total`；补齐唯一/主键冲突→`ErrDuplicate`、FK 违例→`ErrMissingReference`/`ErrReferenced`、`affected == 0`→`ErrNotFound`。
  - **A02（`local_directory` 安全校验、`remote_git` 格式校验与变量声明校验）**：
    - `internal/infrastructure/storage/local/repositorysource/source.go`：`resolvePath` 强制要求绝对路径（拒相对路径）；`inspectGitRepository` 校验 bare 仓根目录及非 bare 仓 `--show-toplevel` 与 `.git` 实目录（拒绝工作树子目录、bare 子目录、Git 子模块与重定向 `.git` 文件，保留 linked worktree 报错语义）；`Validate` 在配置 `resolver` 时同步校验 Docker 宿主机路径可达性；收口所有错误消息不泄露原始 OS 路径与 `git` stderr。
    - `internal/application/repository/usecase/repository.go`：统一 Create/Update 共用 `normalizeRepositorySource`；校验 `remote_git` 的 `repository_url`（拒空白/换行/控制字符/前导 `-`/`file://`，仅允许合法 `http/https/ssh/git` URL 或 SCP `user@host:path`）与 `default_branch`（拒空/空白/控制字符/前导 `-`）；`sanitizeRepositoryVariables` 改为显式校验返回 `KindValidation`（拒空名、非法 Liquid 标识符、内置变量名、重复名及错误字段类型），仅保留合法白名单键（`name`/`description`/`default`/`value`/`secret`/`source`/`editable`）。
  - **A03（死代码清理、去 `stores` 壳层、指针返回与测试补齐）**：
    - 删除零引用 `LocalDirectorySource.ResolveRevision`（`port/local_source.go`、`repositorysource/source.go` 及旧测断言）；删除未用 `Service.logger` 与 `Handler.logger`（保留 `New` 签名）及 9 方法纯转发 `stores` 壳层（`usecase/service.go`）。
    - `handler/repository/repository.go` 改为返回 `*repositoryv1.RepositoryResp` 指针消除 `transport.Ptrs` 与 Protobuf 值拷贝；精简 `handler/repository/mapper.go` 移除无用键（`source`/`editable`/`stage_id`）。
    - 补齐全面测试：`usecase/repository_test.go`、`handler/repository/repository_test.go`（5 端点 `httptest`）、`vcsrepo/repository_test.go` 与 `repositorysource/source_test.go`。
- 实跑验证结果（全部通过）：
  1. `task sqlc`：exit 0
  2. `go test -tags=unit -count=1 ./internal/application/repository/...`：PASS（`usecase` 0.608s）
  3. `go test -count=1 ./internal/application/repository/... ./internal/repository/impl/sqlc/repository/... ./internal/api/http/handler/repository/... ./internal/infrastructure/storage/local/repositorysource/... ./internal/api/mcp/orbit/... ./internal/application/pipeline/... ./internal/application/pipeline_run/... ./internal/application/credential/... ./internal/infrastructure/database/... ./internal/test/e2e/...`：全部 PASS
  4. `./bin/golangci-lint run ./internal/repository/... ./internal/application/repository/... ./internal/api/http/handler/repository/... ./internal/infrastructure/storage/local/repositorysource/... ./internal/bootstrap/...`：0 issues
  5. `go build ./cmd/... ./internal/... ./sql`：exit 0
  6. `git diff --check`：exit 0；`rg -n "ResolveRevision|\bstores\b" internal/application/repository/ internal/infrastructure/storage/local/repositorysource/`：0 命中
