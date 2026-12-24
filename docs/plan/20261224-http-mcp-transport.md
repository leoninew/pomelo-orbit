# Plan / 计划：引入基于 HTTP 的 MCP 传输层（阶段 1：核心后端）

最后修改时间: 2026-12-24 20:28:00

## Review status / 审查状态

Accepted

## Intent basis / 意图依据

- 意图文档：`docs/intent/20261224-http-mcp-transport.md`（状态：`Accepted`）
- 基线与工作区：`d:/sourcecodes/mywork/pomelo-orbit`，分支 `develop` @ `50150413`（工作区已有独立前端未提交修改 `web/src/views/application/components/ApplicationNodeDetails.vue`，本计划严禁触碰）
- 授权来源：Conflua 频道 `0SKMSKE8R05BC` 消息 `#7`、`#9`、`#10`（已更新双开关默认开启并授权推进阶段 1）
- 覆盖验收标准：`A01`、`A02`、`A03`、`A04`、`A05`

## Technical decisions / 技术设计与决策

1. **配置模型、集中校验与 stdio 开关门禁（对应 A01）**
   - 在 `internal/config/config.go` 中扩展 `MCPConfig`：
     ```go
     type MCPConfig struct {
         AccessToken string         `mapstructure:"access_token" yaml:"access_token"`
         Stdio       MCPStdioConfig `mapstructure:"stdio" yaml:"stdio"`
         HTTP        MCPHTTPConfig  `mapstructure:"http" yaml:"http"`
     }

     type MCPStdioConfig struct {
         Enabled bool `mapstructure:"enabled" yaml:"enabled"`
     }

     type MCPHTTPConfig struct {
         Enabled        bool          `mapstructure:"enabled" yaml:"enabled"`
         SessionTimeout time.Duration `mapstructure:"session_timeout" yaml:"session_timeout"`
     }
     ```
   - `internal/config/fields.go` 会自动发现上述字段并映射到：
     - `mcp.stdio.enabled` / `mcp__stdio__enabled` / `POMELO_ORBIT_MCP__STDIO__ENABLED`（默认 `true`）
     - `mcp.http.enabled` / `mcp__http__enabled` / `POMELO_ORBIT_MCP__HTTP__ENABLED`（默认 `true`）
     - `mcp.http.session_timeout` / `mcp__http__session_timeout` / `POMELO_ORBIT_MCP__HTTP__SESSION_TIMEOUT`（默认 `30m`）
   - 在 `Config.Validate()` 中新增校验：`mcp.http.session_timeout <= 0` 返回错误（无论 `enabled` 真假均保持配置合法，与 `worker`、`route`、`deployment` 等既有超时校验风格一致）。
   - 在 `internal/bootstrap/app.go` 的 `App.RunMCP(ctx)` 入口处校验 `if !a.cfg.MCP.Stdio.Enabled { return errors.New("stdio MCP is disabled by mcp.stdio.enabled") }`，在打开数据库前快速失败（仅退出 `pomelo-orbit mcp`，不影响 `serve`/`worker`/`cli` 或 Web AI 助手）。
   - 同步更新 `configs/config.yaml` 默认值与 `.env.example` 注释示例；不将新开关/超时字段列入 `settings.secret_keys`（非敏感项）。

2. **Streamable HTTP 适配器、PAT 鉴权与会话绑定（对应 A02、A03）**
   - 新增 `internal/api/mcp/orbit/http.go`，对外提供锁定签名的窄装配函数（供 `T03` 直接集成，不耦合 `internal/config`）：
     ```go
     type PATAuthenticator func(ctx context.Context, rawToken string) (string, error)

     type HTTPHandlerOptions struct {
         SessionTimeout   time.Duration
         AllowedPublicURL string
         AllowedOrigins   []string
         Logger           *slog.Logger
         SessionOptions   SessionOptions
     }

     func NewHTTPHandler(deps Dependencies, authenticator PATAuthenticator, options HTTPHandlerOptions) (http.Handler, error)
     ```
   - **单次鉴权 + SDK 原生会话绑定防劫持机制（已核对 `go-sdk@v1.7.0` 源码）**：
     - `go-sdk` 的 `StreamableHTTPHandler.lookupSession` 原生支持从 `auth.TokenInfoFromContext(req.Context())` 读取 `UserID`，并在创建会话时记录 `sessInfo.userID`，后续携带 `Mcp-Session-Id` 的请求若 `UserID` 不一致直接返回 `403 Forbidden`。
     - 由于 `auth.tokenInfoKey` 在 SDK 中未导出，且 `auth.RequireBearerToken` 默认将非 `ErrInvalidToken` 错误统一映射为 `500`（而 Orbit 规范对数据库不可用返回 `503`），采用两层薄包装：
       1. **外层 Orbit PAT 鉴权中间件**：解析 `Authorization: Bearer <PAT>`（缺失、非 Bearer、空值或含空白直接返回 `401` + `WWW-Authenticate: Bearer`）；调用 `PATAuthenticator` 验证 PAT：
          - `apperror.IsKind(err, apperror.KindUnauthorized)` → `401 Unauthorized` + `WWW-Authenticate: Bearer`（安全固定文案，不回显 token）；
          - `apperror.IsKind(err, apperror.KindUnavailable)` → `503 Service Unavailable`（记录服务端日志，响应仅返回安全文案，不暴露 DB DSN）；
          - 其他错误 → `500 Internal Server Error`。
          - 校验通过后将 `userId` 存入内部 request context 键，交由内层处理。
       2. **内层 SDK `auth.RequireBearerToken` 桥接**（`AllowMissingExpiration: true`，因 Orbit PAT 允许永不过期）：其 `verifier` 直接读取外层已校验的 `userId`（零重复查库），返回 `&sdkauth.TokenInfo{UserID: userId}`，由 SDK 注入标准 `TokenInfo` 上下文。
     - **`getServer(req *http.Request) *mcp.Server`**：
       - 仅在无 `Mcp-Session-Id` 新建会话时由 SDK 调用；读取 `sdkauth.TokenInfoFromContext(req.Context()).UserID`，若为空记录错误并返回 `nil`；
       - 构造新的 `orbit.NewServer(sessionDeps, options.SessionOptions)`：`ActorUserId = userId`、`ActorAuthenticator = nil`（因每次 HTTP 请求已在外层实时鉴权）、`ScopeFixed = false`、`SelectedProjectId = ""`。
       - 每个 MCP 会话持有独立的 `core` 与 `projectScope`，彻底避免跨会话/跨用户项目选择串联。
   - **`StreamableHTTPOptions` 参数选型**：
     - `Stateless: false`（有状态，支持 `orbit_select_project` 会话状态）；
     - `JSONResponse: false`（默认保留 SSE 流式响应，兼容标准 Streamable HTTP 客户端）；
     - `SessionTimeout: options.SessionTimeout`（空闲自动回收会话）；
     - `MaxRequestBodyBytes: 0`（沿用 SDK 默认 4 MiB 上限）；
     - `PropagateRequestCancellation: true`（遵循新版协议请求取消传播）；
     - `Logger: logger`；
     - `DisableLocalhostProtection: true` 配合外层显式 Host/Origin 守卫（见下条）。
   - **Host / Origin 防护（兼顾直连防 DNS Rebinding 与同机反代）**：
     - 核查 `go-sdk@v1.7.0` 源码发现，SDK 默认保护通过 `http.LocalAddrContextKey` 判断监听地址为 loopback 时拦截所有非 loopback `Host`（会导致本机 `127.0.0.1:9021` 挂在同机 Traefik/Nginx 域名反代后必报 `403`）。
     - 因此在 `internal/api/mcp/orbit/http.go` 实现显式守卫：
       1. **Host 检查**：当 `req.Context().Value(http.LocalAddrContextKey)` 为 loopback 地址时，仅允许 `Host` 为 loopback（`localhost`/`127.0.0.1`/`[::1]`）或与 `AllowedPublicURL`（即 `server.public_url`）的 host（忽略默认端口差异）一致，其余返回 `403 Forbidden`；
       2. **Origin 检查**：若请求携带 `Origin` 头（浏览器/Electron 场景），仅允许与当前请求 `Host` 同源或命中 `AllowedOrigins`（即 `server.cors_allowed_origins`），其余返回 `403 Forbidden`；无 `Origin` 头的非浏览器 CLI/Agent 客户端直接放行。

3. **Gin 路由挂载、中间件安全与装配（对应 A01、A04）**
   - **`internal/api/http/routes/routes.go` & 新增 `internal/api/http/routes/mcp.go`**：
     - 在 `routes.Dependencies` 增加可选 `MCPHandler http.Handler`；
     - 仅当 `r.cfg.MCP.HTTP.Enabled && r.deps.MCPHandler != nil` 时注册：
       - `engine.GET("/api/mcp", gin.WrapH(r.deps.MCPHandler))`
       - `engine.POST("/api/mcp", gin.WrapH(r.deps.MCPHandler))`
       - `engine.DELETE("/api/mcp", gin.WrapH(r.deps.MCPHandler))`
     - 未启用时不注册任何 `/api/mcp` 路由，请求命中 `NoRoute`（因 `/api/mcp` 匹配默认 `api_path_prefixes: ["/api"]`），返回标准 JSON `404`；启用后若收到 `PUT`/`PATCH` 等方法，由 Gin `HandleMethodNotAllowed = true` 返回 `405` + `Allow: DELETE, GET, POST`。
     - 注意：`OPTIONS /api/mcp` 在 `Cors` 中间件配置了允许 Origin 时提前返回 `204`，未配置或不允许 Origin 时保持既有 CORS 策略。
   - **`internal/bootstrap/http.go`**：
     - 在 `newHTTPServerDependencies` 中，仅当 `cfg.MCP.HTTP.Enabled` 为 `true` 时使用既有 `services` 与 `newOrbitMCPDependencies(services, logger)` 构造 `orbitmcp.NewHTTPHandler(...)`；调整 `NewHTTPServer` 与 `newHTTPServerDependencies` 返回 `error`（同步更新调用点 `internal/bootstrap/app.go`、`internal/bootstrap/http_transaction_test.go`、`internal/test/e2e/windows_ssh_e2e_test.go`），确保构造异常在启动期 Fail-Fast 而非静默忽略。
     - 保持 `services.DialogueService` 内存工厂与 `App.RunMCP`（stdio）零改动；`httpServer.BaseContext = runCtx`（`internal/bootstrap/runtime.go`）在服务优雅关闭时会自动取消活跃的 SSE 请求上下文。
   - **`internal/api/http/middleware/logging.go`**：
     - 在 `shouldSkipBodyLogging(path string)` 中新增 `"/api/mcp"`，避免将 MCP 工具调用参数/返回内容（可能含服务环境变量、证书 PEM、Compose 预览、日志）写入 HTTP 访问日志。
     - 确认 `bodyLogWriter` 已实现 `Unwrap() http.ResponseWriter`，在单测中验证经 `LogRequest` 包装后的 `http.ResponseController.Flush()` 对 `text/event-stream` 正常工作。
   - **`internal/api/http/middleware/cors.go`**：
     - 针对 `/api/mcp` 路径（仅当 `Origin` 命中 `cors_allowed_origins` 时）：
       - `Access-Control-Allow-Headers` 追加 `Mcp-Session-Id, MCP-Protocol-Version, Last-Event-ID`；
       - 设置 `Access-Control-Expose-Headers: Mcp-Session-Id`；
       - 不放宽普通业务 API 路由的默认 CORS 头集合。

4. **回滚与风险控制策略**
   - 本阶段无数据库迁移与持久化格式变更；默认 `mcp.http.enabled: true`、`mcp.stdio.enabled: true`，线上如遇异常可通过配置或 `POMELO_ORBIT_MCP__HTTP__ENABLED=false` / `POMELO_ORBIT_MCP__STDIO__ENABLED=false` 重启即时关闭对应入口，代码回退零数据影响。

## Implementation steps / 实施步骤

1. **T01（频道 `T3`：MCP 双开关配置项、校验与 stdio 门禁）**：修改 `internal/config/config.go`、`configs/config.yaml`、`.env.example`、`internal/bootstrap/app.go` 及对应单测，完成 `mcp.http.enabled`（默认 `true`）、`mcp.stdio.enabled`（默认 `true`）、`mcp.http.session_timeout`（默认 `30m`）默认值、环境变量/`overwrite.env` 加载、启动校验与 `RunMCP` 关闭门禁。
2. **T02（频道 `T4`：Streamable HTTP 适配器、PAT 鉴权与会话隔离）**：新增 `internal/api/mcp/orbit/http.go` 与 `internal/api/mcp/orbit/http_test.go`，完成单次 PAT 鉴权 + SDK `TokenInfo` 绑定、独立会话创建、Host/Origin 守卫与全套 `StreamableClientTransport` 端到端单测。
3. **T03（频道 `T5`：Gin `/api/mcp` 挂载、中间件安全收敛与装配）**：新增 `internal/api/http/routes/mcp.go`，更新 `internal/api/http/routes/routes.go`、`internal/bootstrap/{http.go,app.go,http_transaction_test.go}`、`internal/test/e2e/windows_ssh_e2e_test.go`、`internal/api/http/middleware/{logging.go,cors.go}` 及对应测试文件，覆盖开关路由、404/405、日志正文跳过、SSE 刷新与 CORS MCP 头。
4. **T04（频道 `T6`：阶段 1 文档同步与独立验收）**：更新 `docs/handbook/{reference/mcp.md,operations/configuration.md,guides/access-tokens.md,operations/troubleshooting.md}` 与 `docs/README.md`，由独立验收角色（`antigravity + gemini-4-neon + xhigh`）逐项核对真实 diff 与验收标准 `A01`–`A05`，运行全量 Go 门禁并沉淀 `docs/verification/20261224-http-mcp-transport.md`。

## Tasks and dependencies / 任务拆解与依赖

- 方案修订与授权依据：`rev2` / `d:/sourcecodes/mywork/pomelo-orbit` / Conflua 频道 `0SKMSKE8R05BC` 消息 `#7`、`#9`、`#10`（基线 `develop` @ `50150413`，已 `Accepted`）

| ID | 频道任务 | 任务文档 | 直接前置依赖 | 预期交付与验收归属 |
| --- | --- | --- | --- | --- |
| T01 | T3 | `docs/task/20261224-http-mcp-transport/T01-mcp-http-config.md` | 无 | `mcp.http` 与 `mcp.stdio` 双开关配置、校验、默认值、示例文件、`RunMCP` 门禁与单测（`A01`） |
| T02 | T4 | `docs/task/20261224-http-mcp-transport/T02-mcp-http-handler.md` | 无 | `internal/api/mcp/orbit/http.go` 适配器、PAT 鉴权、会话绑定与 Host/Origin 守卫及传输单测（`A02`、`A03`） |
| T03 | T5 | `docs/task/20261224-http-mcp-transport/T03-http-router-and-middleware.md` | T01（T3）、T02（T4） | Gin `/api/mcp` 路由按开关挂载、`bootstrap/http.go` 装配、`logging`/`cors` 安全适配及测试（`A01`、`A04`） |
| T04 | T6 | `docs/task/20261224-http-mcp-transport/T04-stage1-verification-and-docs.md` | T03（T5） | 手册文档同步、独立真实 diff 审查、全量 Go 门禁与阶段 1 验证文档（`A01`–`A05`） |

- 集成顺序与责任：`T01`（`配置开发`，`agy+helium+xhigh`）与 `T02`（`传输开发`，`agy+helium+xhigh`）文件边界完全正交、并行推进；两者交付并经主责核对后由 `传输开发` 承接 `T03` 集成至 HTTP 路由、中间件与 bootstrap；随后拉起独立 `验收`（`agy+neon+xhigh`）完成 `T04` 文档核对、真实 diff 审查与全量验收闭环。

## Checks and review / 检查与审查记录

- 后端定向检查：`go test -count=1 ./internal/config/... ./internal/api/mcp/orbit/... ./internal/api/http/... ./internal/bootstrap/...`
- 后端全量门禁：`go test -count=1 ./cmd/... ./internal/... ./sql`、`task check`
- 仓库基线检查：`git diff --check`、`git status -sb`
- 并发安全建议：若环境支持 CGO/race，额外对 `internal/api/mcp/orbit` 运行 `go test -race -count=1 ./internal/api/mcp/orbit/...`；不支持时如实记录未运行原因。
- 实际证据与偏差在实施后回填至 `T01`–`T04` 与 `docs/verification/20261224-http-mcp-transport.md`。
