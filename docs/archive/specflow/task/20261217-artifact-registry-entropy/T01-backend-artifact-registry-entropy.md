# Task T01: 后端 `artifact_registry` 领域 P0/P1 熵减与缺陷修复

- **Task ID**: `T01`
- **Conflua Task ID**: `0SJ7GSVJW02KS`
- **Assignment ID**: `T01-r1-20261217-1202`
- **Owner**: `@后端开发`
- **Status**: `Accepted`
- **Base**: `develop` @ `361c8d71`（不新开分支、不执行 `git commit`/`push`）

## 1. 目标与验收项（`A01`–`A02`）

### A01：P0 分页溢出短路、SQLite 主键冲突、大小写无关搜索与参数 trim
1. `sql/query/artifact_registry/artifact_registry.sql`：
   - `CountArtifactRegistries` 与 `ListArtifactRegistries` 中 `namespace LIKE sqlc.narg(search_pattern)` / `registry.namespace LIKE sqlc.narg(search_pattern)` 改为 `LOWER(namespace)` / `LOWER(registry.namespace)`，保留 `CAST(sqlc.narg(search_pattern) AS CHAR) IS NULL` 跨方言规则；重跑 `task sqlc`。
2. `internal/repository/impl/sqlc/artifact_registry/repository.go`：
   - `ListArtifactRegistries` 与 `ListRegistryArtifacts`：使用 `int64` 计算 `offset = int64(page-1) * int64(perPage)`，在 `total == 0 || offset < 0 || offset > math.MaxInt32 || offset >= int64(total)` 时直接短路返回空切片，杜绝 `int32` 负数溢出及无效 JOIN 查询。
   - `translateWriteError`：补齐 SQLite `sqlite3.SQLITE_CONSTRAINT_PRIMARYKEY` → `repository.ErrDuplicate` 翻译（与 `userrepo` 一致）。
   - `ListArtifactRegistries` 与各写方法补齐错误上下文包装与 `sqlcommon.TranslateError`；`CreateArtifactRegistry`/`UpdateArtifactRegistry`/`CreateRegistryArtifact` 规范零值与 `.UTC()` 时间戳；`optionalStringPtr` 返回 `strings.TrimSpace(*value)`。
3. `internal/api/http/handler/artifact_registry/handler.go`：
   - 全部 5 个接口对 `project_id` query 与 `registry_id` param 执行 `strings.TrimSpace`。
   - `List` 响应的 `Total`/`Page`/`PerPage`/`Pages` 通过 `clampInt32` 安全转换，防止超大 `page` 回绕负数。
4. `internal/application/artifact_registry/usecase/service.go`：
   - `ensureProjectMembership` 先 `strings.TrimSpace(projectId)` 再校验非空（空白返回 `KindValidation`）；`Get`/`Update`/`Delete` 对 `id` trim 并校验非空（空白返回 `KindValidation`）。

### A02：P1 宿主/端口校验收紧、去 `Update` 冗余查库与单测补齐
1. `internal/application/artifact_registry/usecase/fields.go`：
   - `validHost`：对全由数字和 `.` 组成的主机名强制走 `netip.ParseAddr` 校验（拒绝 `999.999.999.999`、`127.0.0.999:5000` 等非法 IPv4）；大小写不敏感匹配 `localhost`（仍允许 `localhost`/`127.0.0.1`/`[::1]:5000`/`registry:5000`/`registry.example.test`，且**不改变写入时保存的 `Host` 原始大小写**）。
   - `validPort`：拒绝前导零端口（如 `05000`、`00080`）。
2. `internal/application/artifact_registry/usecase/service.go`：
   - `Update`：当 `input.CredentialId == nil` 或 trim 后等于 `item.CredentialId` 时，跳过冗余的 `ArtifactRegistryCredentialExists` 查询与写后 `s.load(ctx, id)`（更新 `item.UpdatedAt` 后直接返回保留既有 `CredentialName` 的 `item`）；当 `CredentialId` 实际变更时正常校验并回查 `CredentialName`。
3. 补齐并完善测试：
   - `internal/repository/impl/sqlc/artifact_registry/repository_test.go`：显式执行 `PRAGMA foreign_keys = ON`，补齐 `DeleteArtifactRegistry` 返回 `ErrReferenced`、`ArtifactRegistriesByPipeline`、重复 PK `id`→`ErrDuplicate`、`UpdateArtifactRegistry` `ErrNotFound`/`ErrMissingReference`、分页 `int32` offset 溢出与空/越界短路、大小写 `namespace` 搜索、UTC 时间戳单测。
   - `internal/application/artifact_registry/usecase/service_test.go`：补齐 `List`、空白 `project_id`/`id` 校验、403/404 成员鉴权、`validHost`/`validPort`/`namespace` 边界（含非法 IPv4、前导零端口、`LOCALHOST`、保留原大小写）、`Update` 未改 `CredentialId` 免重查、`writeError` 全分支映射。
   - `internal/api/http/handler/artifact_registry/handler_test.go`（新建）：覆盖全部 5 个 HTTP 端点（认证/鉴权、JSON 400、trim、分页 `clampInt32`、200/201/204/4xx/5xx 与 proto JSON 响应）。

## 2. 写范围与禁区

- **允许写**：`sql/query/artifact_registry/`、`internal/gen/sqlc/artifact_registry/`、`internal/repository/impl/sqlc/artifact_registry/`、`internal/application/artifact_registry/`、`internal/api/http/handler/artifact_registry/`、本任务文档交付记录区。
- **严禁触碰**：`sql/migration/*`、`sql/schema/*`、`proto/*`、`web/*`、其他域文件及 `D:/SourceCodes/mywork/pomelo-orbit-1216`，严禁新开分支或执行 `git commit`/`push`，严禁启停开发服务器。

## 3. 必跑检查清单

1. `task sqlc`
2. `go test -tags=unit -count=1 ./internal/application/artifact_registry/...`
3. `go test -count=1 ./internal/application/artifact_registry/... ./internal/repository/impl/sqlc/artifact_registry/... ./internal/api/http/handler/artifact_registry/... ./internal/api/mcp/orbit/... ./internal/application/pipeline/... ./internal/application/pipeline_run/... ./internal/infrastructure/database/...`
4. `./bin/golangci-lint run ./internal/repository/impl/sqlc/artifact_registry/... ./internal/application/artifact_registry/... ./internal/api/http/handler/artifact_registry/...`
5. `go build ./cmd/... ./internal/... ./sql`
6. `git diff --check`

## 4. 交付记录（由 `@后端开发` 完成后回填）

- 接收记录：`2026-12-17 12:03` 由 `后端开发`（`0SJ0T53Y8010Y`）核对并接收（分配编号 `T01-r1-20261217-1202` / 频道任务 `0SJ7GSVJW02KS`），基于主目录 `D:/SourceCodes/mywork/pomelo-orbit` 分支 `develop` @ `361c8d71` 开始实施。
- 交付内容（`2026-12-17 12:07`）：
  - **A01（分页溢出短路、SQLite 主键冲突、大小写无关搜索与参数 trim）**：
    - `sql/query/artifact_registry/artifact_registry.sql` + `task sqlc`：`CountArtifactRegistries` / `ListArtifactRegistries` 中 `namespace` 搜索补 `LOWER(...)`（保留 `CAST(sqlc.narg(search_pattern) AS CHAR) IS NULL` 跨方言规则）。
    - `internal/repository/impl/sqlc/artifact_registry/repository.go`：`ListArtifactRegistries` 与 `ListRegistryArtifacts` 使用 `int64` 计算 `offset` 并在 `total <= 0 || offset < 0 || offset > math.MaxInt32 || offset >= total` 时短路返回空页；`translateWriteError` 补齐 SQLite `SQLITE_CONSTRAINT_PRIMARYKEY`→`repository.ErrDuplicate`；全读写方法补齐错误上下文包装与 `sqlcommon.TranslateError`；`CreateArtifactRegistry`/`UpdateArtifactRegistry`/`CreateRegistryArtifact` 规范零值与 `.UTC()` 时间戳；`optionalStringPtr` 返回 `strings.TrimSpace` 后值。
    - `internal/api/http/handler/artifact_registry/handler.go`：5 个接口统一 trim `project_id`/`registry_id`；`List` 分页字段经 `clampInt32` 安全转换。
    - `internal/application/artifact_registry/usecase/service.go`：`ensureProjectMembership` 及 `Get`/`Update`/`Delete` 对 `project_id`/`id` trim 并校验非空（空白返 `KindValidation`）。
  - **A02（宿主/端口校验收紧、去 `Update` 冗余查库与单测补齐）**：
    - `internal/application/artifact_registry/usecase/fields.go`：`validHost` 对全数字+点主机强制走 `netip.ParseAddr` 校验拒绝非法 IPv4，大小写不敏感匹配 `localhost` 且保留写入 `Host` 原始大小写；`validPort` 拒绝前导零端口。
    - `internal/application/artifact_registry/usecase/service.go`：`Update` 在 `CredentialId` 未变更（`nil` 或 trim 后等于原值）时跳过冗余的 `ArtifactRegistryCredentialExists` 与写后 `s.load`，直接返回保留 `CredentialName` 与新 `UpdatedAt` 的记录；实际变更时正常校验并重载。
    - 测试：在 `repository_test.go` 显式启用 `PRAGMA foreign_keys = ON` 并补齐 `ErrReferenced`、`ArtifactRegistriesByPipeline`、重复 PK `ErrDuplicate`、`Update` `ErrNotFound`/`ErrMissingReference`、分页溢出/短路、大小写 `namespace` 搜索、UTC 时间戳与 `optionalStringPtr` 测试；扩展 `service_test.go`；新建 `handler/artifact_registry/handler_test.go` 覆盖全部 5 端点。
- 实跑验证结果（全部通过）：
  1. `task sqlc`：exit 0
  2. `go test -tags=unit -count=1 ./internal/application/artifact_registry/...`：PASS（0.557s）
  3. `go test -count=1 ./internal/application/artifact_registry/... ./internal/repository/impl/sqlc/artifact_registry/... ./internal/api/http/handler/artifact_registry/... ./internal/api/mcp/orbit/... ./internal/application/pipeline/... ./internal/application/pipeline_run/... ./internal/infrastructure/database/...`：全部 PASS
  4. `./bin/golangci-lint run ./internal/repository/impl/sqlc/artifact_registry/... ./internal/application/artifact_registry/... ./internal/api/http/handler/artifact_registry/...`：`0 issues.`
  5. `go build ./cmd/... ./internal/... ./sql`：exit 0
  6. `git diff --check`：exit 0
