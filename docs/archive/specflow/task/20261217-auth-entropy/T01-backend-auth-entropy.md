# Task T01: 后端 `auth` 领域 P0/P1 熵减与安全加固

- **Task ID**: `T01`
- **Conflua Task ID**: `0SJ7NBR1R02SR`
- **Assignment ID**: `T01-r1-20261217-1222`
- **Owner**: `@后端开发`
- **Status**: `Accepted`
- **Base**: `develop` @ `7543a04a`（不新开分支、不执行 `git commit`/`push`）

## 1. 目标与验收项（`A01`–`A03`）

### A01：核心安全（日志防泄密、JWT/Bearer、登录与密码加固）
1. `internal/api/http/middleware/logging.go`：
   - 对敏感认证路径禁用请求/响应体日志捕获（`requestBodyLimit, responseBodyLimit = 0, 0`）：`/api/auth/login`、`/api/auth/csrf-token`、`/api/auth/google/callback`、`/api/auth/password`、`/api/auth/mcp-access-token` 及 `/api/auth/mcp-access-token/` 前缀（与 `/api/repository-credential` 一致；**务必保持**既有 `logging_test.go` 中 `/api/test` 与 `/api/environment/terminal/ticket` 测试行为不变）。
   - 在 `requestLogAttrs` 中，若请求路径为 `/google/callback` 且带有查询参数，对 `"uri"` 中 `code` 与 `state` 查询参数脱敏（或隐藏敏感值），避免 OAuth 授权码写入访问日志。
   - 在 `logging_test.go` 补齐上述敏感 `/api/auth/*` 路径不记录请求/响应体及 `/google/callback?code=...&state=...` 脱敏断言。
2. `internal/auth/jwt/token.go`（**保持 `package authsvc` 包名不变**）：
   - `Sign` 与 `Verify` 在 `strings.TrimSpace(s.secret) == ""` 时返回错误（不以空密钥签发/验签）。
   - `Verify` 解码并校验 `parts[0]` JSON header 满足 `alg == "HS256"`（允许 `typ == ""` 或 `typ == "JWT"`），且将过期判定从 `claims.Exp < time.Now().Unix()` 修正为 `claims.Exp <= time.Now().Unix()`。
3. `internal/api/http/security/authz.go`：
   - 提取 `extractBearerToken(header string) (string, bool)`：按 RFC 7235/6750 校验大小写不敏感的 `Bearer <token>` 方案（拒绝无 scheme 裸令牌、拒绝 `Basic` 等其他方案、拒绝空令牌）。
4. `internal/application/auth/usecase/service.go`：
   - `Login`：区分 `repository.ErrNotFound` 与真实 DB 错误（真实 DB 错误直接上抛，不吞为 401）；对不存在/禁用/无密码用户执行一次包级预计算的 dummy bcrypt 比较消除时序侧信道；`s.logger != nil` 判空防 panic。
   - `ChangePassword`：拒绝纯空白新密码（`strings.TrimSpace(input.NewPassword) == ""`），保留 `6..36` 字节上限。
   - `CreateMCPAccessToken`：名称改用 `utf8.RuneCountInString(name) > 100` 并拒绝控制字符（`unicode.IsControl`）。

### A02：SQL/仓储加固与高频鉴权去冗余
1. `sql/query/auth/auth.sql` & `sqlc.yaml`：
   - `DeleteMCPAccessToken` 改为 `-- name: DeleteMCPAccessToken :execrows` 且 `DELETE FROM mcp_access_token WHERE id = sqlc.arg(id) AND user_id = sqlc.arg(user_id);`。
   - `sqlc.yaml` 仅在 `auth` 段新增 `omit_unused_structs: true`，重跑 `task sqlc`。
2. `internal/repository/auth.go` & `internal/repository/impl/sqlc/auth/repository.go`：
   - `AuthStore.DeleteMCPAccessToken(ctx context.Context, userId, tokenId string) error`（同步更新 `security/authz_test.go` 等测试桩）；影响 0 行返 `repository.ErrNotFound`。
   - `ListLoginHistory`：用 `int64` 计算 offset，在 `total <= 0 || offset < 0 || offset > math.MaxInt32 || offset >= int64(total)` 时短路返回空切片。
   - 全部读写方法补齐 `ErrDuplicate`（含 SQLite `PRIMARYKEY`）、`ErrMissingReference` 与 `sqlcommon.TranslateError` 映射，并 `.UTC()` 规范时间戳。
3. 高频鉴权去冗余（保持 `Authenticator.CurrentUser(c) (model.User, bool)` 签名不变）：
   - `authsvc.Service` 新增 `AuthenticateUser(ctx, token) (model.User, error)`（仅验证令牌并查 `UserById` + 检查启用态，免查 `UserRoles`/`UserPermissions`），供 `Authenticator.CurrentUser` 调用。
   - `Authenticator.RequirePermission` 直接调内部 `a.authenticate(c)`（单次 `a.service.Authenticate`）并复用 `authenticated.Permissions`，不再二次调用 `UserPermissions`。
   - `Authenticator` 新增 `AuthenticatedUser(c) (authdto.AuthenticatedUser, bool)` 供 `Handler.GetMe` 复用单次 `Authenticate` 结果（免重复查 `UserRoles`/`UserPermissions`）。
   - `Service.CreateMCPAccessToken` 无需在已被 `CurrentUser` 校验后的路径重复查 `UserRoles`/`UserPermissions`（改为校验 user 存在且启用或直接查 `UserById`）；`RevokeMCPAccessToken` trim `userId`/`tokenId` 并直调 `DeleteMCPAccessToken(ctx, userId, tokenId)`（映射 `ErrNotFound`→`KindNotFound`，省去预 `SELECT` 与 TOCTOU）。

### A03：OAuth/Turnstile/Handler 收口与单测补齐
1. `internal/infrastructure/external/turnstile/verifier.go`：用 `io.LimitReader(response.Body, 4<<20)` 限制响应体大小，删除未使用的 `Hostname`/`Action` 字段。
2. `internal/infrastructure/external/google/client.go` & `internal/application/auth/usecase/google.go`：
   - `google/client.go` 检查 `response.Response != nil` 再访问 `StatusCode`。
   - `google.go`：`uniqueGoogleUsername` 剥离控制字符（`unicode.IsControl`）；`resolveUser` 将 `repository.ErrDuplicate` 映射为 `apperror.KindConflict`。
3. `internal/api/http/handler/auth/{handler.go,mapper.go}`：
   - `Login`：先校验本地 `csrf.Verify` 再调用外网 `turnstileVerifier.Verify`，且当 `h.turnstile.Enabled && h.turnstileVerifier == nil` 时 fail-closed 返回 `KindUnavailable`（不 panic）。
   - `GetCSRFToken` 与 `Login` 补 `c.Header("Cache-Control", "no-store")`。
   - `ListLoginHistory` 对 `Total`/`Page`/`PerPage`/`Pages` 安全夹紧 `clampInt32`；`RevokeMCPAccessToken` 对 `token_id` 执行 `strings.TrimSpace`；`clientIP` 忽略空白段。
   - `mapper.go` & `handler.go`：全部响应构造改为返回 `*authv1.*Resp` 指针，消除 protobuf `DoNotCopy` 值拷贝与 `transport.Ptrs`；清理重复的 `h.logger.Error`（保留 `New` 签名不变）。
4. 单测补齐：
   - 新建 `internal/repository/impl/sqlc/auth/repository_test.go`（显式 `PRAGMA foreign_keys = ON`，覆盖 `SaveLoginHistory`/`ListLoginHistory` 分页溢出短路/`CreateMCPAccessToken` 唯一与外键/`ListMCPAccessTokens`/`MCPAccessTokenByHash`/`DeleteMCPAccessToken` 所有者隔离与 `ErrNotFound`）。
   - 新建 `internal/api/http/handler/auth/handler_test.go`（覆盖 `GetCSRFToken`/`GetTurnstileConfig`/`Login`/`Logout`/`GetMe`/`ChangePassword`/`ListLoginHistory`/`ListMCPAccessTokens`/`CreateMCPAccessToken`/`RevokeMCPAccessToken`）。
   - `service_integration_test.go` 开启 `PRAGMA foreign_keys = ON`；扩展 `jwt/token_test.go`、`csrf/csrf_test.go`、`security/authz_test.go`、`service_test.go`、`google_test.go`、`turnstile/verifier_test.go`、`middleware/logging_test.go`。

## 2. 写范围与禁区

- **允许写**：`sqlc.yaml`（仅 `auth` 段）、`sql/query/auth/`、`internal/gen/sqlc/auth/`、`internal/repository/auth.go`、`internal/repository/impl/sqlc/auth/`、`internal/auth/csrf/`、`internal/auth/jwt/`、`internal/application/auth/`、`internal/api/http/handler/auth/`、`internal/api/http/security/`、`internal/api/http/middleware/{logging.go,logging_test.go}`、`internal/infrastructure/external/google/`、`internal/infrastructure/external/turnstile/`、本任务文档交付记录区。
- **严禁触碰**：`sql/migration/*`、`sql/schema/*`、`proto/*`、`web/*`、其他域文件及 `D:/SourceCodes/mywork/pomelo-orbit-1216`，严禁新开分支或执行 `git commit`/`push`，严禁启停开发服务器。

## 3. 必跑检查清单

1. `task sqlc`
2. `go test -tags=unit -count=1 ./internal/application/auth/... ./internal/auth/...`
3. `go test -count=1 ./internal/auth/... ./internal/application/auth/... ./internal/repository/impl/sqlc/auth/... ./internal/api/http/handler/auth/... ./internal/api/http/security/... ./internal/api/http/middleware/... ./internal/infrastructure/external/google/... ./internal/infrastructure/external/turnstile/... ./internal/api/mcp/orbit/... ./internal/infrastructure/database/...`
4. `./bin/golangci-lint run ./internal/auth/... ./internal/repository/... ./internal/application/auth/... ./internal/api/http/handler/auth/... ./internal/api/http/security/... ./internal/api/http/middleware/... ./internal/infrastructure/external/google/... ./internal/infrastructure/external/turnstile/...`
5. `go build ./cmd/... ./internal/... ./sql`
6. `git diff --check`

## 4. 交付记录（由 `@后端开发` 完成后回填）

- 接收记录：`2026-12-17 12:23` 由 `后端开发`（`0SJ0T53Y8010Y`）核对并接收（分配编号 `T01-r1-20261217-1222` / 频道任务 `0SJ7NBR1R02SR`），基于主目录 `D:/SourceCodes/mywork/pomelo-orbit` 分支 `develop` @ `7543a04a` 开始实施。
- 交付内容（`2026-12-17 12:34`）：
  - **A01（核心安全：日志防泄密、JWT/Bearer、登录与密码加固）**：
    - `internal/api/http/middleware/logging.go`：对敏感认证路径（`/api/auth/login`、`/api/auth/csrf-token`、`/api/auth/google/callback`、`/api/auth/password`、`/api/auth/mcp-access-token` 及 `/api/auth/mcp-access-token/` 前缀）禁用请求/响应体抓取；在 `requestLogAttrs` 中对 `/google/callback`（及 `/api/auth/google/callback`）的 `"uri"` 脱敏 `code`/`state` 查询参数；补齐 `logging_test.go`。
    - `internal/auth/jwt/token.go`（保持 `package authsvc`）：`Sign`/`Verify` 拒空密钥；`Verify` 解码校验 header `alg == "HS256"`（允许 `typ == ""` 或 `"JWT"`），修正 `claims.Exp <= time.Now().Unix()`。
    - `internal/api/http/security/authz.go`：新增 `extractBearerToken` 按 RFC 7235/6750 严格解析大小写无关 `Bearer <token>`（拒裸令牌、非 Bearer、空/含空白令牌）。
    - `internal/application/auth/usecase/service.go`：`Login` 区分 `repository.ErrNotFound` 与真实 DB 错误（不吞 DB 错误为 401），缺失/禁用/空哈希路径执行包级预计算 dummy bcrypt 消除时序侧信道，加 `s.logger != nil` 防护；`ChangePassword` 拒纯空白新密码；`CreateMCPAccessToken` 按 `utf8.RuneCountInString` 限 100 并拒控制字符。
  - **A02（SQL/仓储加固与高频鉴权去冗余）**：
    - `sql/query/auth/auth.sql` & `sqlc.yaml`：`DeleteMCPAccessToken` 改 `WHERE id = sqlc.arg(id) AND user_id = sqlc.arg(user_id)` + `:execrows`；仅 `auth` 段启用 `omit_unused_structs: true` 并跑 `task sqlc`（`models.go` 精简 652 行）。
    - `internal/repository/auth.go` & `internal/repository/impl/sqlc/auth/repository.go`：`DeleteMCPAccessToken(ctx, userId, tokenId)` 0 行返 `repository.ErrNotFound`；`ListLoginHistory` 补 `int64` offset 防溢出与空/越界短路；补齐 `ErrDuplicate`（含 SQLite `PRIMARYKEY`）、`ErrMissingReference`、`sqlcommon.TranslateError` 与 `.UTC()` 规范。
    - 高频鉴权去冗余：`authsvc.Service` 新增 `AuthenticateUser`（免查 `UserRoles`/`UserPermissions`）供 `Authenticator.CurrentUser` 使用；`Authenticator.RequirePermission` 与新增 `AuthenticatedUser`（供 `Handler.GetMe`）复用单次 `Authenticate`；`CreateMCPAccessToken` 改用 `loadEnabledUser`；`RevokeMCPAccessToken` trim 后直调 `DeleteMCPAccessToken(ctx, userId, tokenId)`。
  - **A03（OAuth/Turnstile/Handler 收口与单测补齐）**：
    - `internal/infrastructure/external/turnstile/verifier.go`：4 MiB `io.LimitReader` 限制响应体并删死字段 `Hostname`/`Action`。
    - `internal/infrastructure/external/google/client.go` & `internal/application/auth/usecase/google.go`：`google/client.go` 判 `response.Response != nil`；`google.go` 剥离用户名控制字符并将 `ErrDuplicate` 映射为 `KindConflict`。
    - `internal/api/http/handler/auth/{handler.go,mapper.go}`：`Login` 先本地 `VerifyCSRFToken` 再调 Turnstile + `turnstileVerifier == nil` fail-closed 返 `KindUnavailable`；`GetCSRFToken`/`Login` 补 `Cache-Control: no-store`；`ListLoginHistory` 夹紧 `clampInt32`；`RevokeMCPAccessToken` trim `token_id`；`clientIP` 跳过空白段；Mapper/Handler 全量返回 `*authv1.*Resp` 指针去 `transport.Ptrs` 与重复 `h.logger.Error`（保留 `New` 签名）。
    - 测试：新建 `internal/repository/impl/sqlc/auth/repository_test.go`（`PRAGMA foreign_keys = ON`）与 `internal/api/http/handler/auth/handler_test.go`；`service_integration_test.go` 开启 `PRAGMA foreign_keys = ON`；扩展 `jwt`/`csrf`/`security`/`service`/`google`/`turnstile`/`logging` 测试。
- 实跑验证结果（全部通过）：
  1. `task sqlc`：exit 0
  2. `go test -tags=unit -count=1 ./internal/application/auth/... ./internal/auth/...`：全部 PASS
  3. `go test -count=1 ./internal/auth/... ./internal/application/auth/... ./internal/repository/impl/sqlc/auth/... ./internal/api/http/handler/auth/... ./internal/api/http/security/... ./internal/api/http/middleware/... ./internal/infrastructure/external/google/... ./internal/infrastructure/external/turnstile/... ./internal/api/mcp/orbit/... ./internal/infrastructure/database/...`：全部 PASS
  4. `./bin/golangci-lint run ./internal/auth/... ./internal/repository/... ./internal/application/auth/... ./internal/api/http/handler/auth/... ./internal/api/http/security/... ./internal/api/http/middleware/... ./internal/infrastructure/external/google/... ./internal/infrastructure/external/turnstile/...`：`0 issues.`
  5. `go build ./cmd/... ./internal/... ./sql`：exit 0
  6. `git diff --check`：exit 0
