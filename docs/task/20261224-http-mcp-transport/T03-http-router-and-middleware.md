# Task / 子任务 T03：http-router-and-middleware

最后修改时间: 2026-12-24 20:41:00

## Review status / 审查状态

Accepted

## Scope and plan / 范围与方案

- 总意图与总计划：`docs/intent/20261224-http-mcp-transport.md`、`docs/plan/20261224-http-mcp-transport.md`（`rev2`），对应 Conflua 频道 `0SKMSKE8R05BC` 任务 **`T5`**（父任务 `T1`）。
- 交付目标与验收：将 `/api/mcp` 按 `mcp.http.enabled` 开关接入 Gin 路由与 `bootstrap/http.go` 装配，完成 HTTP 日志正文脱敏跳过与 CORS MCP 协议头适配，并补齐路由与中间件单测，覆盖意图验收标准 **`A01`（路由开关部分）、`A04`**。
- 可写范围与前置依赖：
  - 前置依赖：**`T01`（频道 `T3`）**、**`T02`（频道 `T4`）**。
  - 可写文件边界：
    - `internal/api/http/routes/mcp.go`（新增）
    - `internal/api/http/routes/routes.go`、`internal/api/http/routes/routes_test.go`
    - `internal/api/http/middleware/logging.go`、`internal/api/http/middleware/logging_test.go`
    - `internal/api/http/middleware/cors.go`、`internal/api/http/middleware/cors_test.go`
    - `internal/bootstrap/http.go`、`internal/bootstrap/app.go`（`NewHTTPServer` 返回 `error` 的调用点同步）、`internal/bootstrap/*_test.go`、`internal/test/e2e/windows_ssh_e2e_test.go`（仅同步 `NewHTTPServer` 签名）
  - **严禁改动**：`internal/api/mcp/orbit/http.go`（除非反馈给 `T02` 协同修订）、`internal/infrastructure/mcp/orbit/**`、`web/**`、数据库迁移。
- 实施步骤与检查入口：
  1. 在 `internal/api/http/routes/routes.go` 的 `Dependencies` 新增 `MCPHandler http.Handler`，新增 `internal/api/http/routes/mcp.go`：`registerMCP(engine)` 仅在 `r.cfg.MCP.HTTP.Enabled && r.deps.MCPHandler != nil` 时注册 `GET`/`POST`/`DELETE /api/mcp`（使用 `gin.WrapH`）。
  2. 在 `internal/bootstrap/http.go` 的 `newHTTPServerDependencies` 中，当 `cfg.MCP.HTTP.Enabled` 为 `true` 时复用 `services` 和 `newOrbitMCPDependencies(services, logger)` 构造 `orbitmcp.NewHTTPHandler`（传入 `services.AuthService.AuthenticateMCPAccessToken` 封装、`cfg.MCP.HTTP.SessionTimeout`、`cfg.Server.PublicUrl`、`cfg.Server.CorsAllowedOrigins` 与 `logger`）；若返回错误则显式向上返回，不在启动期静默降级。
  3. 在 `internal/api/http/middleware/logging.go` 的 `shouldSkipBodyLogging` 中加入 `"/api/mcp"`，确保开启 `logging.http.enabled` 时绝不记录 MCP 请求体或响应体，同时验证 `bodyLogWriter.Unwrap()` 不阻断 SSE `Flush()`。
  4. 在 `internal/api/http/middleware/cors.go` 中为 `/api/mcp` 路径在命中允许 Origin 时放行 `Mcp-Session-Id, MCP-Protocol-Version, Last-Event-ID` 请求头并设置 `Access-Control-Expose-Headers: Mcp-Session-Id`（保持普通 `/api/*` 既有头集合不变）。
  5. 补充单测：
     - `routes_test.go`：`mcp.http.enabled=false` 时 `/api/mcp` 返回 `404`（非 SPA 页面）；`mcp.http.enabled=true` 时 `GET`/`POST`/`DELETE /api/mcp` 路由到 `MCPHandler`，`PUT /api/mcp` 返回 `405` + `Allow: DELETE, GET, POST`；普通 `/api/auth/me` 仍拒绝 MCP PAT（确保未混淆认证链）。
     - `logging_test.go`：`/api/mcp` 开启 HTTP 日志时不记录请求体与响应体，且 SSE 流式响应能通过 `http.NewResponseController(w).Flush()` 正常输出。
     - `cors_test.go`：`/api/mcp` 命中允许 Origin 的预检与正式请求携带上述 MCP CORS 头，非允许 Origin 预检返回 `403`。
  6. 核对 `DialogueService` 内存传输测试与 `RunMCP` stdio 测试零回归。
  7. 必跑检查：`go test -count=1 ./internal/api/http/... ./internal/bootstrap/... ./internal/api/mcp/orbit/... ./internal/application/dialogue/...`、`task check`。

## Delivery and evidence / 交付与验证证据

- 工作区与基线：`d:/sourcecodes/mywork/pomelo-orbit`（`develop` @ `50150413`）。前置 `T01`（`T3`）与 `T02`（`T4`）已就位；未执行 `git commit`，未触碰 `internal/api/mcp/orbit/http.go`、`internal/infrastructure/mcp/orbit/**`、`docs/handbook/**`、`web/**`（保留原有未提交的 `web/src/views/application/components/ApplicationNodeDetails.vue`）及数据库迁移。
- 实际变更与偏差：
  - 新增 `internal/api/http/routes/mcp.go`：`registerMCP(engine)` 仅当 `r.cfg.MCP.HTTP.Enabled && r.deps.MCPHandler != nil` 时注册 `GET`/`POST`/`DELETE /api/mcp`（`gin.WrapH`）。
  - 修改 `internal/api/http/routes/routes.go`：`Dependencies` 新增 `MCPHandler http.Handler`，`Handler()` 中调用 `r.registerMCP(engine)`（位于 `r.fallback(engine)` 之前）。
  - 修改 `internal/api/http/middleware/logging.go`：`shouldSkipBodyLogging` 加入 `"/api/mcp"`，确保开启 `logging.http.enabled` 时不采集 MCP 请求/响应正文，保留 `bodyLogWriter.Unwrap()` 以支持 SSE 刷新。
  - 修改 `internal/api/http/middleware/cors.go`：新增 `mcpCorsAllowHeaders`（追加 `Mcp-Session-Id, MCP-Protocol-Version, Last-Event-ID`）与 `mcpCorsExposeHeaders`（`Mcp-Session-Id`）；仅当 `path == "/api/mcp"` 且命中 `cors_allowed_origins` 时下发上述头，普通 `/api/*` 保持原有头集合且不设 `Access-Control-Expose-Headers`。
  - 修改 `internal/bootstrap/http.go`：`NewHTTPServer` 与 `newHTTPServerDependencies` 显式返回 `error`；仅在 `cfg.MCP.HTTP.Enabled == true` 时复用 `services` 与 `newOrbitMCPDependencies(services, logger)` 构造 `orbitmcp.NewHTTPHandler`（封装 `services.AuthService.AuthenticateMCPAccessToken` 返回 `authenticated.User.Id`），失败直接向上返回不静默降级；未改动 `DialogueService` 内存工厂与 `App.RunMCP`。
  - 同步 `NewHTTPServer` / `newHTTPServerDependencies` 返回 `error` 的全部调用点：`internal/bootstrap/app.go`、`internal/bootstrap/http_transaction_test.go`、`internal/test/e2e/windows_ssh_e2e_test.go`。
  - 新增/补充单测：
    - `internal/api/http/routes/routes_test.go`：`TestMCPRouteDisabledReturnsNotFoundWithoutSPA`（`enabled=false` 时 `GET`/`POST`/`DELETE` 均返回 `404` 非 HTML 且未调用 `MCPHandler`）、`TestMCPRouteEnabledDispatchesMethodsAndRejectsUnsupported`（`GET`/`POST`/`DELETE` 分发至 `MCPHandler`，`PUT`/`PATCH` 返回 `405` + `Allow: DELETE, GET, POST`）、`TestMCPRouteEnabledWithNilHandlerDoesNotRegister`（`404`）。
    - `internal/api/http/middleware/logging_test.go`：`TestLogRequestSkipsMCPBodiesAndAllowsSSEFlush`（`POST /api/mcp` 跳过正文采集且不泄露秘密字段；通过真实 `httptest.NewServer` 验证 `GET /api/mcp` `text/event-stream` 可经 `http.NewResponseController(w).Flush()` 实时刷出首块且无 `response_body` 日志）。
    - `internal/api/http/middleware/cors_test.go`：扩展 `assertCorsHeaders` 断言非 MCP 路径不返回 `Access-Control-Expose-Headers`；新增 `TestCorsMCPHeadersOnAllowedOrigin`（`OPTIONS`/`POST`/`GET`/`DELETE`）与 `TestCorsMCPDeniedPreflightReturnsForbidden`（`403` 无 CORS 头）。
    - 新增 `internal/bootstrap/http_mcp_test.go`：`TestNewHTTPServerFailsFastWhenMCPEnabledWithInvalidTimeout`、`TestNewHTTPServerMCPAuthIsolationAndRouting`（基于迁移后的临时 SQLite 与真实 `bootstrap.NewHTTPServer` 验证：`enabled=false` 返回 JSON `404`、`enabled=true` 时 `PUT /api/mcp` 返回 `405` + `Allow: DELETE, GET, POST`、JWT 访问 `/api/mcp` 返回 `401` + `WWW-Authenticate: Bearer`、PAT 访问 `/api/auth/me` 返回 `401`、JWT 访问 `/api/auth/me` 返回 `200`、PAT 经 `StreamableClientTransport` 调用 `orbit_list_projects` 与 `DELETE` 关闭成功、开启 `logging.http.enabled` 时 `/api/mcp` 无 `request_body`/`response_body` 且不泄露原始 PAT）。
  - 无功能偏差。
- 检查结果：
  - `go test -count=1 ./internal/api/http/... ./internal/bootstrap/... ./internal/api/mcp/orbit/... ./internal/application/dialogue/...`：PASS（全部通过；其中 `internal/api/http` `0.815s`、`middleware` `1.134s`、`routes` `1.227s`、`bootstrap` `5.585s`、`internal/api/mcp/orbit` `3.438s`、`internal/application/dialogue/usecase` `1.266s`；`RunMCPDisabledFailsBeforeOpeningDatabase` 与 `dialogue` 均通过，零回归）。
  - `task check`：PASS（`web` `typecheck`/`lint`/`format` 通过；`golangci-lint config verify`、`fmt --diff ./cmd/... ./internal/... ./sql`、`run ./cmd/... ./internal/... ./sql` 报 `0 issues`）。
  - `git diff --check`：PASS（退出码 `0`）。
- 风险与阻塞：无阻塞。频道任务 `T5` 保持 `in_progress`，待主责复核后标记 `done`。
