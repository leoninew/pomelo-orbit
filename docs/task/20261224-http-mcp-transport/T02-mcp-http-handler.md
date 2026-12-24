# Task / 子任务 T02：mcp-http-handler

最后修改时间: 2026-12-24 20:36:30

## Review status / 审查状态

Accepted

## Scope and plan / 范围与方案

- 总意图与总计划：`docs/intent/20261224-http-mcp-transport.md`、`docs/plan/20261224-http-mcp-transport.md`（`rev2`），对应 Conflua 频道 `0SKMSKE8R05BC` 任务 **`T4`**（父任务 `T1`）。
- 交付目标与验收：实现传输层适配器 `internal/api/mcp/orbit/http.go` 及完整端到端单测，完成 Streamable HTTP 有状态会话、每次请求 PAT 鉴权、跨用户 session 劫持防护及 Host/Origin 保护，覆盖意图验收标准 **`A02`、`A03`**。
- 可写范围与前置依赖：
  - 前置依赖：无（与 `T01` 文件边界完全正交，不 import `internal/config`）。
  - 可写文件边界：
    - `internal/api/mcp/orbit/http.go`（新增）
    - `internal/api/mcp/orbit/http_test.go`（新增）
    - `internal/api/mcp/orbit/server.go` / `types.go`（仅在确需最小调整注释或辅助函数时改动，不改变既有 `NewServer` 与 stdio/in-memory 签名）
  - **严禁改动**：`internal/config/**`、`internal/api/http/**`、`internal/bootstrap/**`、既有 MCP 工具业务逻辑与 `web/**`。
- 实施步骤与检查入口：
  1. 定义窄鉴权回调（如 `type PATAuthenticator func(ctx context.Context, rawToken string) (string, error)`）与 `HTTPHandlerOptions`（`SessionTimeout`、`AllowedPublicURL`、`AllowedOrigins`、`Logger`、`SessionOptions`）并校验必填依赖（`PATAuthenticator != nil`、`SessionTimeout > 0`、`SessionOptions.validate()`）。
  2. 实现外层安全守卫：
     - **Host 检查**：读取 `req.Context().Value(http.LocalAddrContextKey)`；若监听端为 loopback，仅放行 loopback Host（`localhost`/`127.0.0.1`/`[::1]`）或与 `AllowedPublicURL` 主机匹配的 Host（兼容同机反代），其余返回 `403 Forbidden`。
     - **Origin 检查**：若请求带 `Origin` 头，仅放行与当前 `req.Host` 同源或命中 `AllowedOrigins`（忽略末尾 `/` 与大小写）的 Origin，其余返回 `403 Forbidden`；无 `Origin` 头直接放行。
  3. 实现两层 PAT 鉴权与会话绑定：
     - 外层解析 `Authorization: Bearer <PAT>` 并每次请求调用 `PATAuthenticator`：缺失/非 Bearer/`KindUnauthorized` 返回 `401` + `WWW-Authenticate: Bearer`；`KindUnavailable` 返回 `503`（不泄露底层 DB 错误）；其余返回 `500`；校验通过将 `userId` 写入私有 context 键。
     - 内层包 `sdkauth.RequireBearerToken`（`AllowMissingExpiration: true`），其 verifier 读取私有 context 键中的 `userId` 返回 `&sdkauth.TokenInfo{UserID: userId}`（不二次查库），由 SDK 注入标准 `TokenInfo` 上下文。
  4. 构造 `mcp.NewStreamableHTTPHandler(getServer, &mcp.StreamableHTTPOptions{...})`：
     - `Stateless: false`、`JSONResponse: false`、`SessionTimeout: options.SessionTimeout`、`PropagateRequestCancellation: true`、`DisableLocalhostProtection: true`（由步骤 2 显式接管）、`Logger: logger`；
     - `getServer(req)` 从 `sdkauth.TokenInfoFromContext(req.Context())` 读取 `UserID`，按该 `ActorUserId`（`ScopeFixed: false`、`ActorAuthenticator: nil`）新建独立 `*mcp.Server`。
  5. 在 `internal/api/mcp/orbit/http_test.go` 用真实 `httptest.Server` + `mcp.StreamableClientTransport` 编写轻量但覆盖关键边界的单测：
     - 完整会话流：`initialize` → `tools/list` → `orbit_list_projects` → `orbit_select_project` → `orbit_get_current_project` → `DELETE` 关闭；
     - 认证失败与错误码：无 Authorization / 非 Bearer / 无效 PAT / 过期 PAT / 撤销 PAT → `401`（含 `WWW-Authenticate: Bearer`）；DB 不可用 → `503` 且响应不含敏感 DSN；
     - 会话安全：同一会话中途撤销 PAT 下次调用立即 `401`；用户 B 持有效 PAT 复用用户 A 的 `Mcp-Session-Id` 被拒绝 `403`；两会话并发选不同项目互不串联；短 `SessionTimeout` 空闲过期后再请求返回 `404`；
     - Host/Origin 防护：loopback 监听下非法外部 Host 返回 `403`，匹配 `AllowedPublicURL` 的 Host 放行；非法跨源 `Origin` 返回 `403`，白名单 `Origin` 或无 `Origin` 放行。
  6. 必跑检查：`go test -count=1 ./internal/api/mcp/orbit/...`、`task check`（若支持 CGO 额外跑 `go test -race -count=1 ./internal/api/mcp/orbit/...`）。

## Delivery and evidence / 交付与验证证据

- 工作区与基线：`d:/sourcecodes/mywork/pomelo-orbit`（`develop` @ `50150413`）。未执行 `git commit`，未触碰 `internal/config/**`、`internal/api/http/**`、`internal/bootstrap/**`、`web/**`（保留原有未提交的 `web/src/views/application/components/ApplicationNodeDetails.vue`）及数据库迁移。
- 实际变更与偏差：
  - 新增 `internal/api/mcp/orbit/http.go`：导出锁定签名 `PATAuthenticator`、`HTTPHandlerOptions` 与 `NewHTTPHandler(deps Dependencies, authenticator PATAuthenticator, options HTTPHandlerOptions) (http.Handler, error)`，不 import `internal/config`。
    - 请求链路：`Host`/`Origin` 守卫（失败直接 `403`，不触发鉴权）→ 外层 `Authorization: Bearer <PAT>` 解析与单次 `PATAuthenticator` 调用（缺失/非法/`KindUnauthorized` 返回 `401` + `WWW-Authenticate: Bearer`，不回显 token；`KindUnavailable` 返回 `503`，不泄露 DB DSN；其余或空 `userID` 返回 `500`）→ 私有 context 键桥接至 `github.com/modelcontextprotocol/go-sdk/auth.RequireBearerToken`（`AllowMissingExpiration: true`，零重复查库）注入 `&TokenInfo{UserID}` → `mcp.NewStreamableHTTPHandler`（`Stateless: false`、`JSONResponse: false`、`SessionTimeout: options.SessionTimeout`、`PropagateRequestCancellation: true`、`DisableLocalhostProtection: true`、`Logger: logger`）。
    - 会话构造：`getServer` 从 `TokenInfo.UserID` 拷贝 `deps` 并新建独立 `NewServer`（`ActorUserId = userID`、`ActorAuthenticator = nil`、`SelectedProjectId = ""`、`ScopeFixed = false`）。
    - `Host`/`Origin` 守卫：`http.LocalAddrContextKey` 为 loopback 时仅放行 loopback Host（`localhost`/`127.0.0.1`/`[::1]`，含 `ip.Unmap().IsLoopback()`）及与 `AllowedPublicURL` 规范化 `host:port`（忽略默认端口差异与大小写）匹配的 Host；带 `Origin` 时拒绝多头、`null` 或带路径的非法 Origin，仅放行命中 `AllowedOrigins`（忽略末尾 `/` 与大小写及默认端口差异）、与当前 `req.Host` 同源或 `req.TLS == nil` 时命中 `AllowedPublicURL` origin 且 `req.Host` 一致的请求；无 `Origin` 放行。
    - 边界校验：`NewHTTPHandler` 校验 `authenticator != nil`、`SessionTimeout > 0`、`SessionOptions.validate()` 以及非空 `AllowedPublicURL`/`AllowedOrigins` 格式合法；未改动 `server.go` / `types.go` 及现有 stdio / in-memory 签名。
  - 新增 `internal/api/mcp/orbit/http_test.go`：使用真实 `httptest.NewServer` + `mcp.StreamableClientTransport` 覆盖：
    - `TestNewHTTPHandlerValidation`（必填依赖与非法超时/toolset/URL/origin）；
    - `TestHTTPHandlerFullSessionLifecycle`（`initialize` → `tools/list` → `orbit_list_projects` → `orbit_select_project` → `orbit_get_current_project` → `DELETE` 返回 `204` → 再次 `POST` 返回 `404`，并校验 `authenticator` 调用次数严格等于 HTTP 请求次数）；
    - `TestHTTPHandlerConcurrentSessionIsolation`（同用户双会话 + 异用户会话并发选择不同项目互不串联，且 `LoadForUser` 收到各自 `userID`）；
    - `TestHTTPHandlerAuthenticationResponses`（缺失/非 Bearer/空 Bearer/含空白 token/无效与过期 PAT 返回 `401` + `WWW-Authenticate: Bearer` 且不回显 token；`KindUnavailable` 返回 `503` 且不泄露 DSN；未知错误/空 `userID` 返回 `500`；大小写不敏感 `bearer` 放行；日志不泄露 token）；
    - `TestHTTPHandlerRevokedPATRejectedMidSession`（会话建立后撤销 PAT，下次携带 `Mcp-Session-Id` 请求立即 `401`）；
    - `TestHTTPHandlerCrossUserSessionHijackRejected`（用户 B 持有效 PAT 用用户 A 的 `Mcp-Session-Id` 发 `POST`/`GET`/`DELETE` 均返回 `403`，且用户 A 会话不受影响）；
    - `TestHTTPHandlerSessionTimeoutExpiresIdleSession`（`50ms` 超时 + 空闲 `150ms` 后再 `POST` 返回 `404`）；
    - `TestHTTPHandlerHostAndOriginGuards`（loopback 下合法/非法 Host 与 `AllowedPublicURL` 匹配、非法/跨源/`null`/多头 Origin 拦截与白名单放行、持有效 PAT 仍先于鉴权返回 `403`，以及非 loopback 监听场景）。
  - 无功能偏差。
- 检查结果：
  - `go test -count=1 ./internal/api/mcp/orbit/...`：PASS（`1.575s`；其中新增 8 组 HTTP MCP 测试定向跑 `0.570s` 全过）。
  - `task check`：PASS（`web` `typecheck`/`lint`/`format` 通过，`golangci-lint config verify`、`fmt --diff ./cmd/... ./internal/... ./sql`、`run ./cmd/... ./internal/... ./sql` 报 `0 issues`）。
  - `git diff --check`：PASS（退出码 `0`）。
  - `go test -race`：未运行，当前环境 `CGO_ENABLED=0`（Go `go1.25.12 windows/amd64`）。
- 风险与阻塞：无阻塞。可交 `T03`（频道 `T5`）直接调用 `orbit.NewHTTPHandler` 装配 `/api/mcp`。
