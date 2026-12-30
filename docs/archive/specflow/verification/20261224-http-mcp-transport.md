# Verification / 验证：引入基于 HTTP 的 MCP 传输层（阶段 1：核心后端）

最后修改时间: 2026-12-24 20:51:00

## Review status / 审查状态

Accepted

## Scope and integration / 范围与集成

- **工作区与基线**：`d:/sourcecodes/mywork/pomelo-orbit`，分支 `develop` @ `50150413`。
- **意图与计划对齐结论**：阶段 1（`T01`–`T04`）交付与 `docs/intent/20261224-http-mcp-transport.md`、`docs/plan/20261224-http-mcp-transport.md`（`rev2`）完全对齐，无功能偏差或范围越界。本次未修改数据库 Schema 与迁移、未修改 `docs/archive/**`、未引入阶段 2 范围功能或兼容层、未执行 `git commit` 与服务启停；工作区原有的独立未提交前端改动 `web/src/views/application/components/ApplicationNodeDetails.vue` 保持原样未触碰。
- **各子任务真实 `git diff` 独立审查与集成核对**：
  - **`T01`（频道 `T3`：`mcp-http-config`）**：核查 `internal/config/config.go`、`configs/config.yaml`、`.env.example`、`internal/bootstrap/app.go` 与对应测试。确认 `MCPConfig` 扩展 `Stdio`（`enabled: true`）与 `HTTP`（`enabled: true`、`session_timeout: 30m`），`internal/config/fields.go` 自动发现三个非敏感键且未混入 `settings.secret_keys`；`Config.Validate()` 强制 `mcp.http.session_timeout > 0`（不论 `enabled` 真假）；`App.RunMCP` 在挂载检查与打开数据库前拦截 `mcp.stdio.enabled == false`，经 `cmd/server/main.go` 仅向 `stderr` 输出错误并以退出码 `1` 退出，不污染 `stdout`。
  - **`T02`（频道 `T4`：`mcp-http-handler`）**：核查 `internal/api/mcp/orbit/http.go`、`internal/api/mcp/orbit/http_test.go` 及底层 `go-sdk@v1.7.0` 源码（`mcp/streamable.go`、`auth/auth.go`）。确认适配器不依赖 `internal/config`；外层先执行 Host/Origin 防护（`403` 先于鉴权），再以 `PATAuthenticator` 单次校验 `Authorization: Bearer <PAT>` 并按错误类型映射 `401`（含 `WWW-Authenticate: Bearer`）/`503`/`500`（固定安全响应体、不回显 token 或 DSN）；通过私有 context 键桥接 `sdkauth.RequireBearerToken`（`AllowMissingExpiration: true`）零重复查库注入 `TokenInfo{UserID}`；每个新会话由 `getServer` 构造独立 `*mcp.Server`（`ActorUserId = userID`、`ActorAuthenticator = nil`、`ScopeFixed = false`），并由 SDK `lookupSession` 强制校验会话归属防跨用户劫持与空闲超时回收。
  - **`T03`（频道 `T5`：`http-router-and-middleware`）**：核查 `internal/api/http/routes/mcp.go`、`routes.go`、`middleware/logging.go`、`middleware/cors.go`、`internal/bootstrap/http.go`、`app.go` 及测试。确认 `registerMCP` 仅在 `cfg.MCP.HTTP.Enabled && MCPHandler != nil` 时注册 `GET`/`POST`/`DELETE /api/mcp`，关闭时落入 `/api` 命名空间 JSON `404`（不返回 SPA），开启后其他方法由 `NoMethod` 返回 `405` + `Allow: DELETE, GET, POST`；`NewHTTPServer` 向上传播构造错误实现启动 Fail-Fast；`logging.go` 跳过 `/api/mcp` 请求体/响应体采集且 `bodyLogWriter.Unwrap()` 不阻断 SSE `Flush()`；`cors.go` 仅对 `/api/mcp` 且命中允许源时放行 `Mcp-Session-Id, MCP-Protocol-Version, Last-Event-ID` 并暴露 `Mcp-Session-Id`；Web AI 助手 `DialogueService` 内存传输与本地 stdio 零改动、零回归。
  - **`T04`（频道 `T6`：`stage1-verification-and-docs`）**：同步更新 `docs/handbook/reference/mcp.md`、`docs/handbook/operations/configuration.md`、`docs/handbook/guides/access-tokens.md`、`docs/handbook/operations/troubleshooting.md`、`docs/README.md`，保留 `#配置客户端` 供 `cli.md` 锚点引用，通过独立无上下文冷读测试（7/7 问题答对，并采纳反馈修正 `OPTIONS` 预检说明、客户端示例占位符与 `server.public_url`/`server.cors_allowed_origins` 系统设置键）及 VitePress 文档构建验证。

## Acceptance results / 验收结果

| 验收 ID | 结果 | 证据或未满足原因 |
| --- | --- | --- |
| A01（双开关与配置校验） | 通过 | `configs/config.yaml` 与 `internal/config/config_test.go`（`TestLoadConfigMCPDefaultsAndEnvironmentOverrides`）验证默认 `mcp.http.enabled=true`、`mcp.stdio.enabled=true`、`mcp.http.session_timeout=30m`；`internal/config/validation_test.go`（`TestValidateMCPHTTPConfig`）与 `overrides_test.go`（`TestOverwriteMCPOptionsAndInvalidSessionTimeout`）验证非法/`0s`/负时长在启动与覆盖校验被拒绝；`internal/bootstrap/app_test.go`（`TestRunMCPDisabledFailsBeforeOpeningDatabase`）与 `cmd/server/main.go` 验证 `mcp.stdio.enabled=false` 时快速失败且仅写 `stderr`；`internal/api/http/routes/routes_test.go` 与 `internal/bootstrap/http_mcp_test.go` 验证 `mcp.http.enabled=false` 返回 JSON `404`（非 SPA），开启时仅注册 `GET`/`POST`/`DELETE`，`PUT`/`PATCH` 返回 `405` + `Allow: DELETE, GET, POST`。 |
| A02（PAT 认证与边界隔离） | 通过 | `internal/api/mcp/orbit/http.go`（`authenticatedHandler`）与 `http_test.go`（`TestHTTPHandlerAuthenticationResponses`、`TestHTTPHandlerFullSessionLifecycle`）验证每次 HTTP 请求单次调用 `PATAuthenticator`（`auth.calls == httpRequests`），缺失/非 Bearer/空/含空白/无效/过期/撤销均返回 `401` + `WWW-Authenticate: Bearer` 且响应与日志不回显原 token，`KindUnavailable` 返回 `503` 且不泄露 DB DSN，未知错误/空用户返回 `500`；`internal/bootstrap/http_mcp_test.go`（`TestNewHTTPServerMCPAuthIsolationAndRouting`）在真实 SQLite + `bootstrap.NewHTTPServer` 下验证 JWT 访问 `/api/mcp` 返回 `401`（带 `WWW-Authenticate: Bearer`）、PAT 访问 `/api/auth/me` 返回 `401`、JWT 访问 `/api/auth/me` 返回 `200`。 |
| A03（会话隔离与安全防护） | 通过 | `internal/api/mcp/orbit/http_test.go` 使用真实 `httptest.NewServer` + `mcp.StreamableClientTransport` 验证：`TestHTTPHandlerFullSessionLifecycle` 覆盖 `initialize` → `tools/list` → `orbit_list_projects` → `orbit_select_project` → `orbit_get_current_project` → `DELETE`（`204`）→ 再次 `POST`（`404`）；`TestHTTPHandlerConcurrentSessionIsolation` 验证同用户多会话及异用户会话 `projectScope` 隔离；`TestHTTPHandlerCrossUserSessionHijackRejected` 验证异用户持有效 PAT 复用他人 `Mcp-Session-Id` 在 `POST`/`GET`/`DELETE` 均返回 `403`；`TestHTTPHandlerRevokedPATRejectedMidSession` 验证中途撤销 PAT 下次请求立即 `401`；`TestHTTPHandlerSessionTimeoutExpiresIdleSession` 验证空闲超时回收返回 `404`；`TestHTTPHandlerHostAndOriginGuards` 验证 loopback 监听 Host 检查（放行 loopback 与 `AllowedPublicURL`、拒绝外部 Host 返回 `403`）及 Origin 校验。 |
| A04（日志脱敏、CORS 与零回归） | 通过 | `internal/api/http/middleware/logging_test.go`（`TestLogRequestSkipsMCPBodiesAndAllowsSSEFlush`）与 `internal/bootstrap/http_mcp_test.go` 验证开启 `logging.http.enabled: true` 时 `/api/mcp` 不记录 `request_body`/`response_body`、不泄露秘密与 PAT，且真实 `httptest.NewServer` 下 SSE `http.NewResponseController(w).Flush()` 正常刷出；`internal/api/http/middleware/cors_test.go`（`TestCorsMCPHeadersOnAllowedOrigin`、`TestCorsMCPDeniedPreflightReturnsForbidden`、`assertCorsHeaders`）验证仅 `/api/mcp` 放行并暴露 MCP 头；全量 Go 测试中 `internal/application/dialogue/usecase`、`internal/infrastructure/mcp/orbit`、`internal/api/mcp/orbit` 与 `cmd/server` 全绿通过，无回归。 |
| A05（质量门禁与文档） | 通过 | 已更新 `docs/handbook/{reference/mcp.md,operations/configuration.md,guides/access-tokens.md,operations/troubleshooting.md}` 与 `docs/README.md`，移除“不提供 HTTP MCP URL”旧表述，覆盖双开关、Streamable HTTP + Bearer PAT、HTTPS 前提、反代 Host/Origin（`server.public_url`）、`session_timeout` 与重启重选项目、长等待工具 `timeout_seconds` 建议及状态码排障；通过无上下文冷读测试与 `docs` VitePress 构建；全量 Go 测试、`task check` 与 `git diff --check` 全部通过。 |

## Check results / 检查结果

| 命令或检查 | 实际结果或未运行原因 |
| --- | --- |
| `go test -count=1 ./cmd/... ./internal/... ./sql`（`go1.25.12 windows/amd64`，`CGO_ENABLED=0`） | 通过（退出码 `0`，总耗时 `36s`）。全部有测试包通过，关键包耗时：`cmd/server` `1.778s`、`internal/config` `10.772s`、`internal/api/mcp/orbit` `8.249s`、`internal/api/http/middleware` `0.407s`、`internal/api/http/routes` `0.948s`、`internal/bootstrap` `11.398s`、`internal/application/dialogue/usecase` `1.476s`、`internal/infrastructure/mcp/orbit` `1.296s`。 |
| `task check`（仓库根目录） | 通过（退出码 `0`，耗时 `1m25s`）：`web` `vue-tsc --noEmit`、`eslint src --cache`、`prettier src --check` 通过；`./bin/golangci-lint config verify`、`fmt --diff ./cmd/... ./internal/... ./sql`、`run ./cmd/... ./internal/... ./sql` 报 `0 issues.`。 |
| `cd docs && corepack pnpm build`（VitePress 1.6.4） | 通过（退出码 `0`，`build complete in 10.91s.`），文档构建与内部链接锚点无报错。 |
| 活文档独立冷读测试（无上下文 `research` 子代理） | 通过：仅凭 4 份更新后的手册，7/7 典型接入与排障问题全部回答准确；按反馈补齐 `mcp.md` `OPTIONS` 预检说明、客户端示例占位符与 `configuration.md` `server.public_url`/`server.cors_allowed_origins` 系统设置键。 |
| `git diff --check` | 通过（退出码 `0`，无空白格式错误）。 |
| `git status -sb` | 通过：仅含阶段 1 后端代码、测试、配置模板、活文档及 SpecFlow 文档，工作区原有 `web/src/views/application/components/ApplicationNodeDetails.vue` 未被触碰。 |
| `go test -race -count=1 ./internal/api/mcp/orbit/...` | 未运行：当前环境 `CGO_ENABLED=0`（`go1.25.12 windows/amd64`），不支持 Go race detector。 |

## Risks and conclusion / 风险与结论

- **结论**：阶段 1（`20261224-http-mcp-transport`）已满足验收标准 `A01`–`A05`，独立代码审查与全量质量门禁均未发现阻塞缺陷，建议准予验收通过。
- **剩余风险与后续关注项**：
  1. **竞态检测未在本机运行**：当前 Windows 环境 `CGO_ENABLED=0`，建议在具备 CGO 的 Linux CI 环境中补跑 `go test -race -count=1 ./internal/api/mcp/orbit/...`。
  2. **反向代理与长等待工具运维约束**：同机反代经 loopback 转发公网域名或携带 HTTPS `Origin` 时须配置 `server.public_url`；阶段 1 暂未对 `orbit_wait_deployment` / `orbit_wait_pipeline_run` 增加 SSE 心跳（计划由阶段 2 `20261224-http-mcp-console-and-ops` 解决），相关规避建议已写入手册。
  3. **可写边界外的零星旧措辞**：`docs/handbook/concepts/core-model.md`（L46）与 `docs/handbook/operations/secrets.md`（L8）中 PAT 简介仍写为“本地 MCP / CLI”（超出本次 `T04` 可写边界，未改动），可在阶段 2 同步控制台指引时一并修订。
  4. **低概率边界观察（非阻塞）**：`internal/api/http/middleware/logging.go` 的 `shouldSkipBodyLogging` 对 `/api/mcp` 为精确匹配（与 `/api/auth/login` 等既有条目一致）；标准客户端路径 `/api/mcp` 无影响，若误配尾斜杠 `/api/mcp/` 且开启 `logging.http.enabled` 会在 Gin 307 重定向前记录一次请求体，可在后续顺带补充前缀匹配或保持现状。
- **待用户决策事项**：
  - 确认接受本阶段 1 验证报告（将状态由 `Draft` 转为 `Accepted`）；
  - 决定是否授权提交阶段 1 变更（注意与工作区已有未提交前端改动 `web/src/views/application/components/ApplicationNodeDetails.vue` 区分暂存范围）及归档阶段 1 SpecFlow 文档至 `docs/archive/specflow/`；
  - 决定是否启动阶段 2（`docs/intent/20261224-http-mcp-console-and-ops.md`，控制台接入指引、统一 MCP 审计日志与反代长等待 SSE 心跳）。
