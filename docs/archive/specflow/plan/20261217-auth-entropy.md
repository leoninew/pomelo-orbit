# Plan: `auth` 领域单点架构与代码熵减

- **ID**: `20261217-auth-entropy`
- **Intent**: `docs/intent/20261217-auth-entropy.md`
- **Status**: `Accepted`
- **Base**: `develop` @ `7543a04a`

## 1. 任务与写范围切分（严格互斥）

| Task | Owner | Conflua Task | 验收项 | 允许写范围 |
|---|---|---|---|---|
| `T01` | `@后端开发` | `0SJ7NBR1R02SR` | `A01`–`A03` | `sqlc.yaml`（仅 `auth` 段）、`sql/query/auth/`、`internal/gen/sqlc/auth/`、`internal/repository/auth.go`、`internal/repository/impl/sqlc/auth/`、`internal/auth/csrf/`、`internal/auth/jwt/`、`internal/application/auth/`、`internal/api/http/handler/auth/`、`internal/api/http/security/`、`internal/api/http/middleware/{logging.go,logging_test.go}`、`internal/infrastructure/external/google/`、`internal/infrastructure/external/turnstile/`、`docs/task/20261217-auth-entropy/T01-backend-auth-entropy.md` |
| `T02` | `@前端开发` | `0SJ7NBRNG03NG` | `A04`–`A05` | `web/src/api/auth/`、`web/src/stores/{auth.ts,auth.test.ts}`、`web/src/views/auth/`、`web/src/i18n/locales/{zh-CN,en-US}.ts`（仅 `login.*`/`loginHistory.*`/`mcpAccessTokens.*`/`forbidden.*` 段）、`docs/task/20261217-auth-entropy/T02-frontend-auth-entropy.md` |
| `T03` | `@产品` | `0SJ7NKSAW002R` | 跨端审查、全量门禁与提交 | `docs/plan/20261217-auth-entropy.md`、`docs/task/20261217-auth-entropy/T03-integration-review-verification.md`、`docs/verification/20261217-auth-entropy.md` |

## 2. 验收项（Acceptance Criteria）

- **A01（核心安全：日志防泄密、Bearer/JWT/密码与登录加固）**：
  - `middleware/logging.go`：对敏感 `/api/auth/*`（`login`/`csrf-token`/`google/callback`/`password`/`mcp-access-token` 及其子路径）关闭请求/响应体日志捕获，并对 `/google/callback` 的 `"uri"` 脱敏 `code`/`state` 查询参数（保留既有 `/api/test` 与 `/api/environment/terminal/ticket` 测试契约）。
  - `jwt/token.go`：保持包名不变；`Sign`/`Verify` 拒空 `secret`；`Verify` 解码并校验 header `alg == "HS256"` 且 `claims.Exp <= time.Now().Unix()` 视为过期。
  - `security/authz.go`：按 RFC 7235/6750 严格解析大小写无关 `Bearer <token>` 方案（拒绝无 scheme、非 Bearer、空令牌）。
  - `auth/usecase/service.go`：`Login` 区分 `repository.ErrNotFound` 与真实 DB 错误（不把 DB 故障吞为 401）、缺失/禁用/空哈希路径执行预计算 dummy bcrypt 消除时序侧信道、加 `s.logger != nil` 防护；`ChangePassword` 拒绝纯空白新密码；`CreateMCPAccessToken` 按 `utf8.RuneCountInString(name) > 100` 校验并拒控制字符。
- **A02（SQL/仓储加固与高频鉴权去冗余）**：
  - `sql/query/auth/auth.sql` & `sqlc.yaml`：`DeleteMCPAccessToken` 改为 `WHERE id = sqlc.arg(id) AND user_id = sqlc.arg(user_id)` + `:execrows`；`sqlc.yaml` 仅 `auth` 段启用 `omit_unused_structs: true` 并跑 `task sqlc`。
  - `repository/auth.go` & `authrepo/repository.go`：`DeleteMCPAccessToken(ctx, userId, tokenId)` 0 行返 `repository.ErrNotFound`；`ListLoginHistory` 补 `int64` offset 防溢出与空/越界短路；全量读写补 `ErrDuplicate`/`ErrMissingReference`/`sqlcommon.TranslateError` 与 `.UTC()` 规范。
  - `security/authz.go` & `auth/usecase/service.go` & `handler/auth/handler.go`：`CurrentUser` 仅校验并加载 `model.User`（省 2 次冗余查库）；`RequirePermission` 与 `GetMe` 复用单次 `Authenticate` 结果消除重复 `UserRoles`/`UserPermissions` 查询；`CreateMCPAccessToken` 复用已鉴权用户省去冗余查询；`RevokeMCPAccessToken` trim `token_id` 直走 `(userId, tokenId)` 删除映射 `ErrNotFound`→`KindNotFound`。
- **A03（OAuth/Turnstile/Handler 收口与全面单测）**：
  - `turnstile/verifier.go`：响应体使用 `io.LimitReader(..., 4<<20)`，删未用 `Hostname`/`Action` 字段。
  - `handler/auth/{handler.go,mapper.go}`：`Login` 将本地 `csrf.Verify` 移至外网 Turnstile 前并加 `h.turnstileVerifier == nil` fail-closed 保护；`GetCSRFToken`/`Login` 补 `Cache-Control: no-store`；`ListLoginHistory` 夹紧 `clampInt32`；Mapper/Handler 改返 `*authv1.*Resp` 指针去 `transport.Ptrs` 与重复 `h.logger.Error`；清理 `clientIP` 空白段问题。
  - `google/client.go` 判 `response.Response != nil`；`google.go` 用户名剥离控制字符并将 `ErrDuplicate` 映射为 `KindConflict`。
  - 测试：新建 `internal/repository/impl/sqlc/auth/repository_test.go` 与 `internal/api/http/handler/auth/handler_test.go`（覆盖剩余全部端点）；`service_integration_test.go` 开启 `PRAGMA foreign_keys = ON`；扩展 `jwt/token_test.go`、`csrf/csrf_test.go`、`security/authz_test.go`、`middleware/logging_test.go`、`turnstile/verifier_test.go`、`google_test.go`。
- **A04（前端 P0 死锁、定时器泄露、并发覆盖与表单/弹窗保护）**：
  - `Login.vue`：Turnstile `<script>` 失败时移除错误节点避免 SPA 重访永久死锁；`onMounted` 补卸载守卫与 `AbortController` 杜绝 3 分钟定时器与过期 toast 泄露；`handleLogin` 补 `if (loading.value) return` 防双提交、提交中禁用输入与 Google 按钮并加卸载守卫。
  - `GoogleCallback.vue`：清理全部 `setTimeout` 定时器，补卸载守卫与 `AbortSignal`，出错/取消态停止旋转并展示返回登录按钮与 `role="alert"`。
  - `auth.ts` & `stores/auth.ts`：`revokeMcpAccessToken` 路径段用 `encodeURIComponent(id)`，全部方法支持可选 `signal?: AbortSignal`；`stores/auth.ts` 为 `fetchUser()` 补递增序号防同 token 并发乱序覆盖，`logout()` 仅在有 token 时调后端且防并发重入，移除硬编码中文 `'登录状态已变更，请重试'`（统一由错误码 + i18n 渲染）。
  - `LoginHistoryPage.vue` & `MCPAccessTokensPage.vue`：全量补递增序号/`AbortSignal`/卸载守卫；`LoginHistoryPage` 拆 `appliedSearch`、补错误态 `role="alert"`+重试、`<ListPagination>` 状态与空态保护、`goPage` 边界与 `ip_address || '-'`；`MCPAccessTokensPage` 两弹窗改 `:open`+`@update:open` Busy 禁关与关窗清错、禁用操作中按钮并补重入保护、增删成功后刷新隔离不与成功 toast 冲突且不整表闪烁。
- **A05（前端 P1 a11y/i18n 收口与轻量零警告单测）**：
  - 补全 `type="button"`（`ForbiddenPage`/`MCPAccessTokensPage`）、`Login.vue` `novalidate` 与 `role="alert"`、`MCPAccessTokensPage` 创建弹窗改 `<form novalidate @submit.prevent>` 支持 Enter 提交并补 `aria-describedby`/`role="alert"`/`aria-hidden`；安全掩码 `MCPAccessTokenValue.vue` 短值边界。
  - 清零硬编码非本地化文本（`'登录状态已变更，请重试'`、两处 toolbar `aria-label`）与死键 `loginHistory.title`，仅在 `login.*`/`loginHistory.*`/`mcpAccessTokens.*`/`forbidden.*` 段补齐双语 key。
  - 新增/扩展 6 组轻量零警告单测：`api/auth/auth.test.ts`、`stores/auth.test.ts`、`Login.test.ts`、`GoogleCallback.test.ts`、`LoginHistoryPage.test.ts`、`MCPAccessTokensPage.test.ts`。

## 3. 全量收口门禁（`T03` 独立复跑）

1. `task check`
2. `go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`
3. `cd web && corepack pnpm test --reporter=default --silent=false --no-color`（必须 0 warnings）
4. `git diff --check` 与残留扫描
5. 更新 `docs/verification/20261217-auth-entropy.md`、`docs/plan/20261217-auth-entropy.md` 与任务文档状态为 `Accepted`，提交 `develop`（不推送）。
