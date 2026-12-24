# Task / 子任务 T02：observability-and-sse-keepalive

最后修改时间: 2026-12-24 21:00:00

## Review status / 审查状态

Accepted

## Scope and plan / 范围与方案

- 总意图与总计划：`docs/intent/20261224-http-mcp-console-and-ops.md`、`docs/plan/20261224-http-mcp-console-and-ops.md`（`rev2`，基线 `develop` @ `e0f131c3`），对应 Conflua 频道 `0SKMSKE8R05BC` 任务 **`T8`**（父任务 `T2`）。
- 交付目标与验收：为三类 MCP 传输补齐统一脱敏结构化调用审计日志，并为 HTTP MCP SSE 流及长等待工具（`orbit_wait_deployment`、`orbit_wait_pipeline_run`）补齐并发安全的保活与进度通知能力，覆盖意图验收标准 **`A03`、`A04`**。
- 可写范围与前置依赖：
  - 前置依赖：**阶段 1 `T04`（频道 `T6`）** 验收完成（与阶段 2 `T01` 文件边界完全正交，可并行推进）。
  - 可写文件边界：
    - `internal/api/mcp/orbit/{types.go,server.go,registry.go,http.go,cd_deployment_tools.go,ci_run_tools.go}`
    - `internal/api/mcp/orbit/*_test.go`
    - `internal/bootstrap/{app.go,http.go}`（仅传入 `Transport` 标识）
  - **严禁改动**：`proto/**`、`internal/api/http/handler/auth/**`、`web/**`、数据库迁移及业务用例签名。
- 实施步骤与检查入口：
  1. 在 `orbit.Dependencies` 增加 `Transport string`（`bootstrap` 分别传入 `"http"`、`"stdio"`、`"inmemory"`），在 `registry.go` 的 `registerTool` 统一收口调用耗时与成功/失败结构化日志（含 `transport`、`user_id`、`project_id`、`tool`、`duration_ms`、`outcome`/`code`，严禁输出 `input`/`output`/令牌）。
  2. 为 `orbit_wait_deployment` 与 `orbit_wait_pipeline_run` 透传 `CallToolRequest` 的 `Session` 与 `progressToken`：若客户端提供 `progressToken`，等待期间按周期发送 `session.NotifyProgress`，返回或取消时同步回收 goroutine。
  3. 在 `internal/api/mcp/orbit/http.go` 增加并发安全的 `sseKeepaliveResponseWriter`（互斥锁保护 `Write`/`Flush`/`WriteHeader`，实现 `Unwrap()`；仅在 `Content-Type` 为 `text/event-stream` 时按可配置间隔默认 `25s` 发送 `: keepalive\n\n` + `Flush()`，请求返回或 `ctx.Done()` 时立即停止并等待退出）。
  4. 补充轻量单测：
     - 捕获 `slog` 输出，断言 `http`/`stdio`/`inmemory` 成功与失败调用均含脱敏审计字段，且不包含敏感入参、出参或 PAT 哨兵值；
     - 缩短保活周期（如 `20ms`）测试慢工具在 SSE 响应下产出 `: keepalive\n\n` 帧、带 `progressToken` 时收到进度通知、非 SSE 响应（`401`/`400`）绝不掺入保活字节、客户端取消后无 goroutine 泄漏或并发写竞态。
  5. 必跑检查：`go test -count=1 ./internal/api/mcp/orbit/... ./internal/bootstrap/...`、`task check`（支持 CGO 时额外运行 `go test -race -count=1 ./internal/api/mcp/orbit/...`）。

## Delivery and evidence / 交付与验证证据

- 工作区与基线：`d:/sourcecodes/mywork/pomelo-orbit`（`develop` @ `e0f131c3`）。未执行 `git commit`，未触碰 `proto/**`、`internal/api/http/**`、`web/**`（保留原有未提交的 `web/src/views/application/components/ApplicationNodeDetails.vue`）、`docs/handbook/**` 及数据库迁移。
- 实际变更与偏差：
  - **统一脱敏结构化审计日志（`A03`）**：
    - `internal/api/mcp/orbit/types.go`：新增 `TransportHTTP = "http"`、`TransportStdio = "stdio"`、`TransportInMemory = "inmemory"`、`TransportUnknown = "unknown"` 常量，并在 `Dependencies` 增加 `Transport string`。
    - `internal/api/mcp/orbit/scope.go`：新增只读无副作用读取 `c.selectedProjectId()`。
    - `internal/api/mcp/orbit/server.go`：新增 `normalizeTransport`（空值默认 `"unknown"`）与未导出 `newServer(deps, options, progressInterval)`（保留 `NewServer` 原签名不变）；`authorizeToolCalls` 认证失败日志补带 `transport`、`user_id`、`project_id`。
    - `internal/api/mcp/orbit/registry.go`：`registerTool` 统一收口调用耗时与结果日志：成功以 `slog.LevelInfo` 记 `"MCP tool call completed"`（`transport`、`user_id`、`project_id`、`tool`、`duration_ms`、`outcome="ok"`）；失败保留 `slog.LevelWarn`/`LevelError` 记 `"MCP tool call failed"`（并携带 `outcome="error"`、`code` 与 `error`）；panic 恢复补带相同审计字段；**绝不记录 `input`、`output` 或 PAT/凭据原值**。
    - `internal/api/mcp/orbit/http.go`：`getServer` 强制设置 `sessionDeps.Transport = TransportHTTP`；鉴权拒绝/异常与会话构建日志统一补带 `transport="http"`（及已知 `user_id`/`code`），绝不打印 `Authorization` 头。
    - `internal/bootstrap/app.go` 与 `internal/bootstrap/http.go`：`RunMCP` 传 `orbitmcp.TransportStdio`、`newOrbitMCPServer` 传 `orbitmcp.TransportInMemory`、`newHTTPServerDependencies` 传 `orbitmcp.TransportHTTP`。
  - **协议层 `NotifyProgress`（`A04`）**：
    - `internal/api/mcp/orbit/registry.go`：通过私有 context 键透传 `*mcp.CallToolRequest`（不改变其他工具签名）；新增 `startWaitProgress(ctx, interval)`（默认周期 `25s`，经未导出 `newServer` 透传 `KeepaliveInterval` 以便单测无全局状态污染地注入短周期），仅在 `req != nil && req.Session != nil && req.Params != nil && req.Params.GetProgressToken() != nil` 时按周期调用 `req.Session.NotifyProgress(..., &mcp.ProgressNotificationParams{ProgressToken: token, Progress: elapsed, Message: "waiting"})`，返回或 `ctx` 取消时同步 `cancel()` + `wg.Wait()`。
    - `internal/api/mcp/orbit/cd_deployment_tools.go`（`orbit_wait_deployment`）与 `internal/api/mcp/orbit/ci_run_tools.go`（`orbit_wait_pipeline_run`）接入 `defer startWaitProgress(ctx, c.progressInterval)()`。
  - **传输层并发安全 SSE 注释保活（`A04`）**：
    - `internal/api/mcp/orbit/http.go`：`HTTPHandlerOptions` 增加可选 `KeepaliveInterval time.Duration`（`< 0` 返回校验错误、`== 0` 默认 `25 * time.Second`）。
    - 新增 `sseKeepaliveResponseWriter`（互斥锁串行化 `WriteHeader`、`Write`、`Flush`、`writeKeepalive` 与 `close`，实现 `Unwrap() http.ResponseWriter`）：仅对经过鉴权后的 `StreamableHTTPHandler` 生效（`401`/`403` 根本不包装）；`GET /api/mcp` 在 `WriteHeader(200)` 同步确认 `text/event-stream` 后启动保活；由于 `go-sdk@v1.7.0` 在 `POST /api/mcp` 无 `eventStore` 时先设 `Content-Type: text/event-stream` 再经 `c.incoming <- msg` 分发给会话并阻塞于 `hangResponse`，因此通过 `sdkauth.TokenInfo.Extra` 将当前请求对应的 `kw.armKeepalive` 桥接至 `registerTool`（`armRequestSSEKeepalive`），严格在 `servePOST` 完成全部 `400`/`202` 校验与 `Header().Set(...)` 并经 channel happens-before 进入工具调用后才校验 `Content-Type == text/event-stream` 并启动保活（彻底消除在 `io.EOF` 处启动可能产生的 `http.Header` 并发 map 竞态及 `202`/`400` 抢写风险）。请求结束（`defer close()`）或 `req.Context().Done()` 时立即停止 ticker 并释放锁后 `wg.Wait()`，绝不向已关闭响应写字节。
  - **单测**：新增 `internal/api/mcp/orbit/observability_keepalive_test.go`，覆盖 `TestAuditLogsAcrossTransportsAndRedaction`、`TestWaitToolsSendProgressNotificationsAndExitCleanly`、`TestHTTPKeepaliveEmitsCommentsOnSlowSSEAndDecodesResult`、`TestHTTPKeepaliveNeverPollutesErrorOrNonSSEResponses`（含 JSON 响应调用 `armKeepalive()` 不污染）、`TestHTTPKeepaliveStopsCleanlyOnClientCancel`、`TestNewHTTPHandlerNegativeKeepaliveIntervalRejected`。
  - **主责审查与优化**：主责审查 `T02` 真实代码与 `go-sdk@v1.7.0` `servePOST` 源码后，发现原 `eofNotifyReadCloser` 在 `req.Body` `io.EOF` 时即启动保活协程，可能与 `servePOST` 后续 `w.Header().Set(...)` 产生并发 map 读写竞态或在 `202`/`400` 前误发 `200 OK`；已当场重构为通过 `TokenInfo.Extra` 在 `registerTool`（`c.incoming` channel happens-before 之后）精确 arm 当前请求的 `sseKeepaliveResponseWriter`，并补充 JSON `armKeepalive()` 防护断言、复跑测试与 lint 通过。
- 检查结果：
  - `go test -timeout=30s -count=1 ./internal/api/mcp/orbit/... ./internal/bootstrap/... ./internal/application/dialogue/...`：PASS（`api/mcp/orbit` `1.894s`、`bootstrap` `4.042s`、`dialogue/usecase` `0.713s`）。
  - `./bin/golangci-lint fmt --diff ./internal/api/mcp/orbit/... ./internal/bootstrap/...`：PASS（无格式差异）。
  - `./bin/golangci-lint run ./internal/api/mcp/orbit/... ./internal/bootstrap/...`：PASS（`0 issues`）。
  - `git diff --check`：PASS（退出码 `0`）。
  - `go test -race`：未运行，当前环境 `CGO_ENABLED=0`（`go1.25.12 windows/amd64`）。
- 风险与阻塞：无阻塞。频道任务 `T8` 保持 `in_progress`，待主责复核后标记 `done`。
