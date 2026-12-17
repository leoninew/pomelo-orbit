# Intent: `auth` 领域单点架构与代码熵减

- **ID**: `20261217-auth-entropy`
- **Status**: `Accepted`
- **Base**: `develop` @ `7543a04a`（不新开分支，不擅自推送）
- **Owner**: `@产品`（Lead）
- **Participants**: `@后端开发`（`T01`）、`@前端开发`（`T02`）

## 1. 目标与背景

完成 Pomelo Orbit `auth`（登录、密码修改、JWT/CSRF/Turnstile/Google OAuth、登录历史、MCP Access Token、鉴权中间件与前端认证页/Store）的单点架构与代码熵减，根除 HTTP 日志泄露明文令牌与 OAuth code、登录时序侧信道与 DB 错误误报、JWT/Bearer/MCP PAT 边界缺陷以及前端 Turnstile 脚本失败死锁、并发覆盖和弹窗/异步竞态问题，并补齐前后端单测。

## 2. 问题清单（P0 / P1）

### 后端 P0
1. **P0-1（HTTP 日志泄露明文 JWT、MCP PAT、CSRF/Turnstile Token 与 Google OAuth code/state）**：
   - `internal/api/http/middleware/logging.go` 仅对 `/api/repository-credential` 豁免请求/响应体抓取，导致 `/api/auth/login`、`/api/auth/google/callback`、`/api/auth/mcp-access-token`、`/api/auth/csrf-token`、`/api/auth/password` 明文记录令牌，且 `GET /google/callback?code=...&state=...` 的 `"uri"` 明文记录 OAuth 授权码。
2. **P0-2（`ListLoginHistory` `int32` 分页溢出与未夹紧）**：
   - `authrepo.ListLoginHistory` 未防 `int32((page-1)*perPage)` 溢出且无空/越界短路，`handler.ListLoginHistory` 未夹紧 `int32(...)`。
3. **P0-3（`Login` 吞掉 DB 错误、用户枚举时序侧信道与 `nil` logger panic）**：
   - 非 `ErrNotFound` 的数据库错误被吞为 `401`；不存在/禁用/无密码用户短路跳过 `bcrypt` 形成时序侧信道；`s.logger.Warn` 未判空。
4. **P0-4（`ChangePassword` 允许纯空白密码）**：
   - 缺失 `strings.TrimSpace(input.NewPassword) == ""` 校验，与 `usersvc` 不一致。
5. **P0-5（`Authorization` 头解析缺陷与 JWT 校验边界）**：
   - `security/authz.go` 使用 `TrimPrefix("Bearer ")` 接受无 scheme 裸令牌且拒绝大小写不敏感 `bearer` 方案。
   - `jwt.TokenService` 接受空密钥、未验证 JWT header `alg == "HS256"`、且 `claims.Exp < now` 存在 1 秒过期边界误差（应为 `<=`）。
6. **P0-6（`DeleteMCPAccessToken` 缺所有者作用域与 `:execrows`）**：
   - `DELETE FROM mcp_access_token WHERE id = ?` 缺 `AND user_id = ?` 且为 `:exec`，存在 TOCTOU 窗口与静默 0 行成功。

### 后端 P1
- **P1-1**：消除高频鉴权冗余查库（`CurrentUser` 只查 `UserById` 省 2 次查询；`RequirePermission` 复用 `Authenticate` 权限省 1 次查询；`GetMe` 复用 `AuthenticatedUser` 省 2 次查询；`CreateMCPAccessToken` 免重复 `authenticateUser`）。
- **P1-2**：`sqlc.yaml` 为 `auth` 启用 `omit_unused_structs: true`（削减 682 行 `models.go`）；`authrepo` 补齐重复/外键/404 翻译与 UTC 规范、`GoogleService` 映射 `ErrDuplicate`→`KindConflict`；Turnstile 响应体有界读（4 MiB）、`Login` 将本地 `csrf.Verify` 置于外网 Turnstile 之前并补 `nil` verifier 保护、`GetCSRFToken`/`Login` 补 `Cache-Control: no-store`；Google 用户名与 MCP PAT 名称去控制字符并按 rune 计长、`google/client.go` 判 `response.Response != nil`；Mapper/Handler 改返 `*authv1.*Resp` 指针去 `transport.Ptrs` 与重复 `h.logger.Error`；补齐 `authrepo/repository_test.go`、`handler/auth/handler_test.go`、`jwt`/`csrf`/`security` 单测及 `PRAGMA foreign_keys = ON`。

### 前端 P0
1. **P0-7（`Login.vue` Turnstile 失败死锁、卸载泄露与双提交竞态）**：
   - Turnstile `<script>` 加载失败不移除 DOM，SPA 重访时 `waitForTurnstile` 永久挂死在 `Initializing...`；`onMounted` 缺卸载守卫泄露 3 分钟定时器与过期 toast；表单缺 `if (loading.value) return` 防双提交且加载中未禁用 Google 按钮。
2. **P0-8（`GoogleCallback.vue` 定时器与卸载导航泄露）**：
   - `setTimeout` 未在 `onBeforeUnmount` 清理，异步回调缺卸载守卫与 `AbortSignal`。
3. **P0-9（`authApi`、`stores/auth`、`LoginHistoryPage` 与 `MCPAccessTokensPage` 竞态/保护缺陷）**：
   - `authApi.revokeMcpAccessToken` 未 `encodeURIComponent(id)`，各方法缺可选 `signal?: AbortSignal`。
   - `stores/auth.ts` `fetchUser()` 缺请求序号防同 token 并发乱序覆盖，`logout()` 无 token 仍发请求且不防并发。
   - `LoginHistoryPage.vue` 缺序号/`AbortSignal`/卸载守卫、翻页读实时 `searchText`、`<ListPagination>` 缺状态/空态保护、`goPage` 缺边界。
   - `MCPAccessTokensPage.vue` 两弹窗缺 Busy 禁关保护与关窗清错、操作按钮缺 `:disabled="operating"` 与重入保护、`loadTokens` 缺序号/卸载守卫且增删后重拉错误与成功 toast 冲突。

### 前端 P1
- **P1-3**：清理硬编码非本地化文本（`'登录状态已变更，请重试'`、toolbar `aria-label`）与死键 `loginHistory.title`；补全 `type="button"`、表单 `novalidate`/`<form>` Enter 提交/`aria-describedby`/`role="alert"`、列表/令牌错误态重试按钮、`GoogleCallback` 错态停转与返回登录、`ip_address || '-'` 回退；补齐 6 组轻量零警告单测（`api/auth/auth.test.ts`、扩展 `stores/auth.test.ts`、`Login.test.ts`、`GoogleCallback.test.ts`、`LoginHistoryPage.test.ts`、`MCPAccessTokensPage.test.ts`）。

## 3. 控制边界与不可破坏不变量

- **禁止修改**：`sql/migration/*`、`sql/schema/*`、`proto/*`、`web/src/gen/*`、`web/src/components/ui/*`、`web/src/router/*`、`web/src/utils/{request,handle-unauthorized,login-redirect}.ts`、`web/src/components/layout/AppUserMenu.vue` 及 `D:/SourceCodes/mywork/pomelo-orbit-1216`。
- **保持契约不变**：
  - 保留全部 12 条 `/api/auth` 路由、状态码、UoW `skipPaths`、`jwt` 包名（`package authsvc` 避免波及其他域）、`CurrentUser(c) (model.User, bool)` 签名、JWT/Fernet/CSRF/Google OAuth/MCP PAT 线格式、`logging_test.go` 非 auth 路径既有行为。
  - 保留 `useAuthStore` 全部导出契约及“非 401 `fetchUser` 失败不清除 `token`”不变量、`authApi` 全部方法名与端点、`MCPAccessTokenValue.vue` 掩码展示模式。
