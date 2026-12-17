# Task T01: 后端 `credential` 领域 P0/P1 熵减与安全加固

- **Task ID**: `T01`
- **Conflua Task ID**: `0SJ7SE40R023X`
- **Assignment ID**: `T01-r1-20261217-1240`
- **Owner**: `@后端开发`
- **Status**: `Accepted`
- **Base**: `develop` @ `9edf053c`（不新开分支、不执行 `git commit`/`push`）

## 1. 目标与验收项（`A01`–`A02`）

### A01：P0 安全头、SQL `:execrows`/错误翻译、分页溢出与凭据数据校验
1. `internal/api/http/handler/credential/credential.go`：
   - `GetCredential` 与 `ExportCredential` 设置 `c.Header("Cache-Control", "no-store")`。
   - 全部 7 个接口统一通过 `strings.TrimSpace` 读取 `project_id`、`credential_id` 与 `type`。
   - `ListCredentials` 使用 `clampInt32` 安全转换 `Total`/`Page`/`PerPage`/`Pages`。
2. `sql/query/repository_credential/repository_credential.sql` & `sqlc.yaml`：
   - `UpdateRepositoryCredential` 与 `DeleteRepositoryCredential` 改为 `:execrows`。
   - `CountRepositoryCredentials` 与 `ListRepositoryCredentials` 搜索改为 `LOWER(name) LIKE ... OR LOWER(type) LIKE ... OR LOWER(subtype) LIKE ...`（保留 `CAST(sqlc.narg(...) AS CHAR) IS NULL`）。
   - `sqlc.yaml` 仅在 `repository_credential` 段新增 `omit_unused_structs: true`，重跑 `task sqlc`。
3. `internal/repository/impl/sqlc/credential/repository.go`（保持 `repository.CredentialStore` 9 个签名及 `GitCredentialName` 在 `sql.ErrNoRows` 返 `(nil, nil)` 不变）：
   - `ListCredentials`：改用 `dbmodel.LowerSearchPattern(search)` 并 trim `credentialType`；使用 `int64` 计算 offset，在 `total <= 0 || offset < 0 || offset > math.MaxInt32 || offset >= int64(total)` 时短路返回空页；补 `sqlcommon.TranslateError`。
   - `CreateCredential`/`UpdateCredential`：补齐唯一/SQLite `PRIMARYKEY`→`repository.ErrDuplicate` 翻译，`UpdateCredential` 0 行返 `repository.ErrNotFound`，规范零值与 `.UTC()` 时间戳。
   - `DeleteCredential`：0 行返 `repository.ErrNotFound`，外键冲突返回带上下文的 `fmt.Errorf("delete credential %s: %w: %w", id, repository.ErrReferenced, err)`。
4. `internal/application/credential/usecase/service.go`：
   - 写路径映射 `repository.ErrDuplicate`→`apperror.KindConflict`、`repository.ErrNotFound`→`apperror.KindNotFound`、`repository.ErrReferenced`→`apperror.KindConflict`。
   - `validateCredentialData(credentialType, subtype, data string)`：
     - 拒绝纯空白字符串（`strings.TrimSpace(data) == ""`）。
     - `git` 令牌类（`github_token`/`gitee_token`/`gitea_token`）拒绝 `\r`/`\n`/`\x00`；其中 `gitee_token` 与 `gitea_token` 校验非空 `username:token`（按首个 `:` 拆分，前后均非空白）。
     - `git_ssh` 拒绝 `\x00`（允许换行 PEM 私钥）。
     - `registry` 保持原有 `username:password`（含拒绝 `\r`/`\n`/`\x00`）。

### A02：P1 鉴权顺序、去冗余回查、proto 指针返回与全量单测
1. `internal/application/credential/usecase/service.go`：
   - `CreateCredential` 与 `ImportCredential` 先执行 `ensureProjectMembership` 再校验载荷/版本。
   - `ensureProjectMembership`、`ListCredentials`、`loadCredentialForUser`、`DeleteCredential` 均 trim `projectId`/`credentialId`/`credentialType`，空白 `project_id`/`credential_id` 返回 `apperror.KindValidation`。
   - `createCredentialRecord` 与 `UpdateCredential` 直接返回内存中的 `model.Credential`（省去写后多余 `Credential()` 回查）。
   - `DeleteCredential` 直接 `ensureProjectMembership` + 校验 `credentialId` 非空 + `s.credential.DeleteCredential`（依靠 `:execrows`→`ErrNotFound` 映射 404，省去冗余预查）。
2. `internal/api/http/handler/credential/{handler.go,credential.go,mapper.go}`：
   - `credentialResponse` 与 `credentialDetailResponse` 改返回 `*credentialv1.CredentialResp` / `*credentialv1.CredentialDetailResp` 指针，消除 `DoNotCopy` 值拷贝与 `transport.Ptrs`。
   - 移除未使用的 `Handler.logger` 字段（保留 `New(_ *slog.Logger, ...)` 签名不变）。
3. 单测补齐：
   - `service_integration_test.go`：显式执行 `PRAGMA foreign_keys = ON`，更新 `github_token` 用例使用合法单行令牌（或 `git_ssh` 测多行私钥）。
   - 新建 `internal/repository/impl/sqlc/credential/repository_test.go`（显式 `PRAGMA foreign_keys = ON`，覆盖 CRUD、`ErrDuplicate` 含主键、`ErrNotFound`、`ErrReferenced`、`ListCredentials` 搜索/大小写/分页溢出短路、`GitCredentialName` 返回 `nil`）。
   - 新建 `internal/api/http/handler/credential/handler_test.go`（覆盖全部 7 个 HTTP 端点、鉴权、400 JSON、`Cache-Control: no-store`、trim、`clampInt32` 与错误状态码）。
   - 扩展 `internal/application/credential/usecase/service_test.go`（覆盖全量校验边界、成员鉴权、冲突/404/引用删除、局部更新保留加密数据、加解密失败）。

## 2. 写范围与禁区

- **允许写**：`sqlc.yaml`（仅 `repository_credential` 段）、`sql/query/repository_credential/`、`internal/gen/sqlc/repository_credential/`、`internal/repository/impl/sqlc/credential/`、`internal/application/credential/`、`internal/api/http/handler/credential/`、本任务文档交付记录区。
- **严禁触碰**：`sql/migration/*`、`sql/schema/*`、`proto/*`、`web/*`、其他域文件及 `D:/SourceCodes/mywork/pomelo-orbit-1216`，严禁新开分支或执行 `git commit`/`push`，严禁启停开发服务器。

## 3. 必跑检查清单

1. `task sqlc`
2. `go test -tags=unit -count=1 ./internal/application/credential/...`
3. `go test -count=1 ./internal/application/credential/... ./internal/repository/impl/sqlc/credential/... ./internal/api/http/handler/credential/... ./internal/api/mcp/orbit/... ./internal/application/repository/... ./internal/application/artifact_registry/... ./internal/application/pipeline_run/... ./internal/infrastructure/database/...`
4. `./bin/golangci-lint run ./internal/repository/impl/sqlc/credential/... ./internal/application/credential/... ./internal/api/http/handler/credential/...`
5. `go build ./cmd/... ./internal/... ./sql`
6. `git diff --check`

## 4. 交付记录（由 `@后端开发` 完成后回填）

### 接收记录
- **接收角色**：`@后端开发`
- **分配编号**：`T01-r1-20261217-1240`（频道任务 `0SJ7SE40R023X`）
- **核对基线**：`develop` @ `9edf053c`（主目录 `D:/SourceCodes/mywork/pomelo-orbit`，未新开分支，状态已置为 `in_progress`）

### 交付与实跑证据
- **A01（P0 安全头、SQL `:execrows`/错误翻译、分页溢出与凭据数据校验）**：
  - [credential.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/api/http/handler/credential/credential.go)：`GetCredential` 与 `ExportCredential` 设置 `Cache-Control: no-store`；全 7 个接口统一通过 `strings.TrimSpace` 读取 `project_id`/`credential_id`/`type`；`ListCredentials` 使用 `clampInt32` 夹紧 `Total`/`Page`/`PerPage`/`Pages`。
  - [sqlc.yaml](file:///d:/sourcecodes/mywork/pomelo-orbit/sqlc.yaml) & [repository_credential.sql](file:///d:/sourcecodes/mywork/pomelo-orbit/sql/query/repository_credential/repository_credential.sql)：仅在 `repository_credential` 段新增 `omit_unused_structs: true`；`UpdateRepositoryCredential`/`DeleteRepositoryCredential` 改为 `:execrows`；搜索改为 `LOWER(name)` / `LOWER(type)` / `LOWER(subtype)`（保留 `CAST(sqlc.narg(...) AS CHAR) IS NULL`）；已重跑 `task sqlc` 更新 `internal/gen/sqlc/repository_credential/`。
  - [repository.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/repository/impl/sqlc/credential/repository.go)：保持 `repository.CredentialStore` 9 个签名及 `GitCredentialName` 在 `sql.ErrNoRows` 返 `(nil, nil)`；`ListCredentials` 改用 `dbmodel.LowerSearchPattern`、trim `credentialType`、`int64` `boundedPageOffset` 防溢出及空/越界短路并统一 `sqlcommon.TranslateError`；`CreateCredential`/`UpdateCredential` 翻译唯一约束与 SQLite `PRIMARYKEY` 为 `repository.ErrDuplicate`，规范零值与 `.UTC()` 时间戳，`UpdateCredential` 0 行返 `repository.ErrNotFound`；`DeleteCredential` 0 行返 `repository.ErrNotFound`，外键冲突返回 `fmt.Errorf("delete credential %s: %w: %w", id, repository.ErrReferenced, err)`。
  - [service.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/application/credential/usecase/service.go)：写/删路径映射 `ErrDuplicate`→`KindConflict`、`ErrNotFound`→`KindNotFound`、`ErrReferenced`→`KindConflict`；`validateCredentialData(credentialType, subtype, data)` 拒纯空白、`github_token`/`gitee_token`/`gitea_token` 拒 `\r`/`\n`/`\x00`、`gitee_token`/`gitea_token` 校验非空 `username:token`、`git_ssh` 拒 `\x00`（允许换行 PEM）、`registry` 保持 `username:password` 校验。
- **A02（P1 鉴权顺序、去冗余回查、proto 指针返回与全量单测）**：
  - [service.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/application/credential/usecase/service.go)：`CreateCredential` 与 `ImportCredential` 先验 `ensureProjectMembership` 再校验载荷/版本（`ImportCredential` 避免重复鉴权）；全路径 trim `projectId`/`credentialId`/`credentialType` 并校验非空；`createCredentialRecord` 与 `UpdateCredential` 直接返回内存 `model.Credential` 省去写后回查；`DeleteCredential` 直接 `ensureProjectMembership` + 校验非空 ID + `DeleteCredential` 省去冗余预查。
  - [handler.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/api/http/handler/credential/handler.go)、[mapper.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/api/http/handler/credential/mapper.go)、[credential.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/api/http/handler/credential/credential.go)：`credentialResponse` 与 `credentialDetailResponse` 改返回指针，消除 `DoNotCopy` 值拷贝与 `transport.Ptrs`；移除未使用的 `Handler.logger`（保留 `New(_ *slog.Logger, ...)` 签名）。
  - 测试补齐：[service_integration_test.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/application/credential/usecase/service_integration_test.go)（显式 `PRAGMA foreign_keys = ON`，更新 `github_token` 夹具并补多行 `git_ssh` 往返验证）、新建 [repository_test.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/repository/impl/sqlc/credential/repository_test.go)（显式 `PRAGMA foreign_keys = ON`）、新建 [handler_test.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/api/http/handler/credential/handler_test.go)（7 端点全覆盖）、扩展 [service_test.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/application/credential/usecase/service_test.go)。
- **实跑验证结果（全部通过）**：
  1. `task sqlc`：exit 0
  2. `go test -tags=unit -count=1 ./internal/application/credential/...`：PASS（`usecase` 0.551s）
  3. `go test -count=1 ./internal/application/credential/... ./internal/repository/impl/sqlc/credential/... ./internal/api/http/handler/credential/... ./internal/api/mcp/orbit/... ./internal/application/repository/... ./internal/application/artifact_registry/... ./internal/application/pipeline_run/... ./internal/infrastructure/database/...`：全部 PASS
  4. `./bin/golangci-lint run ./internal/repository/impl/sqlc/credential/... ./internal/application/credential/... ./internal/api/http/handler/credential/...`：0 issues
  5. `go build ./cmd/... ./internal/... ./sql`：exit 0
  6. `git diff --check` & `gofmt -l`：均无问题（未新开分支，未执行 `git commit`/`push`，未改动禁区文件）
