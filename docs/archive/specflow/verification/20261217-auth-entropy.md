# Verification: `auth` 领域单点架构与代码熵减

- **ID**: `20261217-auth-entropy`
- **Status**: `Accepted`
- **Base**: `develop` @ `7543a04a`
- **Plan**: `docs/plan/20261217-auth-entropy.md`
- **Verified By**: `@产品`（Lead）
- **Date**: `2026-12-17`

## 1. 验收项核验结论

| 验收项 | 归属 | 结论 | 关键证据 |
|---|---|---|---|
| `A01` | `T01` (`@后端开发`) | `Accepted` | `middleware/logging.go` 豁免敏感 `/api/auth/*` 请求/响应体抓取并脱敏 `/google/callback` 的 `uri`（保留 `/api/test` 与 `/api/environment/terminal/ticket` 测试契约）；`jwt/token.go`（保留 `package authsvc`）拒空密钥、校验 header `alg == "HS256"`、修正 `claims.Exp <= now`；`security/authz.go` 严格解析大小写无关 `Bearer <token>`；`auth/usecase/service.go` `Login` 区分 DB 错误与 401、补预计算 dummy bcrypt 消除时序侧信道并判空 `logger`；`ChangePassword` 拒纯空白密码；`CreateMCPAccessToken` 按 rune 限 100 字符并拒控制字符。 |
| `A02` | `T01` (`@后端开发`) | `Accepted` | `auth.sql` `DeleteMCPAccessToken` 补 `AND user_id = sqlc.arg(user_id)` + `:execrows`；`sqlc.yaml` 仅 `auth` 段加 `omit_unused_structs: true`（`models.go` 精简 652 行）；`authrepo` 补 `DeleteMCPAccessToken(ctx, userId, tokenId)` 0 行返 `ErrNotFound`、`ListLoginHistory` `int64` offset 防溢出短路、错误翻译与 `.UTC()`；`CurrentUser` 改走 `AuthenticateUser`（免查 2 次角色/权限），`RequirePermission`/`GetMe` 复用单次 `Authenticate`，`CreateMCPAccessToken`/`RevokeMCPAccessToken` 消除多余查询。 |
| `A03` | `T01` (`@后端开发`) | `Accepted` | `turnstile/verifier.go` 4 MiB 有界读并删死字段；`google/client.go` 判 `response.Response != nil`，`google.go` 用户名剥离控制字符并映射 `ErrDuplicate`→`KindConflict`；`handler/auth` `Login` 先本地 `csrf.Verify` 再外网 Turnstile + `turnstileVerifier == nil` fail-closed、`GetCSRFToken`/`Login` 补 `Cache-Control: no-store`、`ListLoginHistory` `clampInt32`、`Revoke` trim `token_id`、全量返回 `*authv1.*Resp` 指针去 `transport.Ptrs` 与重复 `h.logger.Error`；新建 `authrepo/repository_test.go` 与 `handler/auth/handler_test.go`，`service_integration_test.go` 开 `PRAGMA foreign_keys = ON`，补齐 `jwt`/`csrf`/`security`/`logging`/`turnstile` 单测。 |
| `A04` | `T02` (`@前端开发`) | `Accepted` | `Login.vue` 修复 Turnstile 加载失败移除损坏 `<script>` 防 SPA 重访死锁、补 `onMounted` 卸载与 `AbortController` 防定时器/toast 泄露、`handleLogin` 防双提交并禁用提交中输入与 Google 按钮；`GoogleCallback.vue` 清理全部 `setTimeout` 并补卸载/`AbortSignal` 守卫、错态停转提供返回登录；`authApi` `revokeMcpAccessToken` 补 `encodeURIComponent(id)` 与全方法可选 `signal`；`stores/auth.ts` `fetchUser` 补 `fetchSeq` 防并发覆盖、`logout` 无 token 跳过请求且防重入、去硬编码中文；`LoginHistoryPage` 与 `MCPAccessTokensPage` 全量补序号/`AbortSignal`/卸载守卫、错态重试、`appliedSearch`、空态分页保护、受控弹窗 Busy 禁关与增删刷新隔离。 |
| `A05` | `T02` (`@前端开发`) | `Accepted` | 补全 `type="button"`、`Login.vue` `novalidate` 与 `role="alert"`、`MCPAccessTokensPage` 创建弹窗 `<form novalidate @submit.prevent>` 与 `aria-describedby`、`MCPAccessTokenValue` 短值全掩码；移除死键 `loginHistory.title` 并补齐双语 key（非测试文件硬编码中文/英文标签清零）；新建/扩展 6 组轻量零警告单测。 |

## 2. 边界与残留扫描

- **禁区核验**：未触碰 `sql/migration/*`、`sql/schema/*`、`proto/*`、`web/src/gen/*`、`web/src/components/ui/*`、`web/src/router/*`、`web/src/utils/{request,handle-unauthorized,login-redirect}.ts`、`web/src/components/layout/AppUserMenu.vue` 及 `D:/SourceCodes/mywork/pomelo-orbit-1216`。
- **残留扫描**：
  - `rg -n "loginHistory\.title\b" web/src/`：0 命中。
  - `rg -n "[\u4e00-\u9fff]" web/src/api/auth/ web/src/stores/auth.ts web/src/views/auth/ --glob "!*.test.ts"`：0 命中。

## 3. 独立全量门禁复跑结果

1. `task check`：**PASS**（1m56s — `vue-tsc --noEmit`、`eslint src --cache`、`prettier --check`、`golangci-lint run`: `0 issues.`）
2. `go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`：**PASS**（58s — 全部包通过，含 `handler/auth` 0.310s、`security` 0.335s、`middleware` 0.462s、`auth/usecase` 1.416s、`authrepo` 0.471s、`turnstile` 0.957s、`google` 1.043s、`database` 4.540s、`e2e` 0.830s）
3. `cd web && corepack pnpm test --reporter=default --silent=false --no-color`：**PASS**（13.00s — `Test Files 135 passed (135)`、`Tests 459 passed (459)`，**0 warnings**）
4. `git diff --check`：**PASS**（提交前复验 exit 0）

## 4. 建议提交信息

```text
refactor(auth): harden auth log redaction, JWT/Bearer/login security, redundant auth queries, and auth views

- Skip HTTP body logging on sensitive /api/auth/* routes and redact /google/callback query secrets, reject empty JWT secrets and non-HS256 headers with exp<=now, parse Authorization Bearer strictly (case-insensitive), fix Login DB error swallowing/timing side-channel/nil logger, reject blank passwords, and scope DeleteMCPAccessToken by user_id with :execrows
- Eliminate redundant DB queries across CurrentUser/RequirePermission/GetMe/MCP token flows, guard ListLoginHistory int32 offset overflow, enable omit_unused_structs for auth sqlc, bound Turnstile response reads and verify CSRF before Turnstile, return proto pointers, and add full authrepo/handler/jwt/csrf/security tests
- Fix Login Turnstile script failure deadlock, unmount timer/toast leaks, and double-submit races; clean GoogleCallback timers/navigation; encode revokeMcpAccessToken path with AbortSignal; guard concurrent fetchUser overwrites and logout re-entrancy in auth store
- Harden LoginHistoryPage and MCPAccessTokensPage async races, appliedSearch, retry/empty pagination, and busy dialogs; clean hardcoded strings and dead loginHistory.title key; and add 6 lightweight zero-warning unit test suites
```
