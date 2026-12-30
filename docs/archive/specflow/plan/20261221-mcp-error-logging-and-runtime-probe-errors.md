# Plan / 计划：mcp-error-logging-and-runtime-probe-errors

最后修改时间: 2026-12-21 10:02:30

## Review status / 审查状态

Accepted

## Intent basis / 意图依据

- 意图文档：`docs/intent/20261221-mcp-error-logging-and-runtime-probe-errors.md`（状态：`Accepted`）
- 已确认决定：问题 1 选 **选项 A**，问题 2 选 **选项 B**；额外约束：`TestRegisterToolRecoversPanic` 同步传入 logger 避免 `toolRegistry` 回流 nil 兜底；`authorizeToolCalls` 鉴权日志与 `authenticationToolError` 复用同一份 code 映射。
- 覆盖验收标准：`A01`、`A02`、`A03`、`A04`
- 授权来源：Conflua 频道 `0SKB09S8G00PM` 消息 `#16`

## Technical decisions / 技术设计与决策

1. **服务端错误级别单一事实源（对应 A02）**
   - `internal/common/errors/error.go` 新增 `IsServerError(err error) bool`：
     - `err == nil` 返回 `false`；
     - `apperror.As(err)` 未命中返回 `true`（未分类错误按 `internal_error` 处理）；
     - 命中时返回 `!isPublicKind(appErr.Kind) || appErr.Kind == KindUnavailable`（覆盖 `KindInternal`、`KindUnavailable` 与未知 `Kind`，与 `Classify()` 完全同源）。
   - `internal/api/http/middleware/logging.go` 删除本地 `isServerError`，统一调用 `apperror.IsServerError(lastError.Err)`。

2. **MCP Logger 入口归一化与边界结构化日志（对应 A01、A02）**
   - `internal/api/mcp/orbit/types.go`：在 `Dependencies` 增加 `Logger *slog.Logger`。
   - `internal/bootstrap/app.go`（`RunMCP`）与 `internal/bootstrap/http.go`（`newOrbitMCPServer`）：将既有 `logger` 透传给 `orbitmcp.Dependencies.Logger`。
   - `internal/api/mcp/orbit/server.go`：
     - 仅在 `NewServer` 入口一次性归一化：`logger := deps.Logger; if logger == nil { logger = slog.Default() }`，存入 `core.logger`；内部方法与 `toolRegistry` 不再做 nil 兜底。
     - 抽离单一鉴权错误分类辅助函数 `classifyAuthenticationError(err error) (code string, message string)`，由 `authorizeToolCalls` 日志记录与 `authenticationToolError` 共用，保证客户端响应与日志 `code` 同源一致：
       - `KindUnauthorized` -> `("unauthorized", "MCP authentication is required before tools can be used")`
       - `KindUnavailable` -> `("service_unavailable", apperror.Classify(err).Message)`
       - 其余 -> `("internal_error", "MCP authentication is unavailable")`
     - `authorizeToolCalls` 在 `ensureActor` 失败时按 `code == "unauthorized"` 记 `slog.LevelWarn`、其余记 `slog.LevelError`，输出 `msg="MCP tool authentication failed"`、`code`、`error`（保留原始 cause）；仅当 `request.GetParams()` 为 `*mcp.CallToolParamsRaw` 且 `Name != ""` 时附带 `tool`，严禁读取/记录 `Arguments` 与凭据。
   - `internal/api/mcp/orbit/registry.go`：
     - `toolRegistry` 持有 `logger *slog.Logger`（由 `core.registerTools` 传入 `c.logger`），`registerTool` 接收 `logger *slog.Logger` 供 panic 恢复与非 panic 错误共用，无 nil 兜底。
     - 工具返回非 panic `err` 时，按 `apperror.IsServerError(err)` 选 `slog.LevelError` / `slog.LevelWarn`，调用 `logger.Log(ctx, level, "MCP tool call failed", "tool", name, "code", apperror.Classify(err).Code, "error", err)`，严禁记录 `input` 参数；对外仍返回 `toolError(err)`。
   - `internal/api/mcp/orbit/transaction_test.go`：`TestRegisterToolRecoversPanic` 显式向 `toolRegistry` 传入测试 logger，确保测试不依赖回退逻辑并顺带校验 panic 日志输出。

3. **`RuntimeInspector` 错误分类与有界 cause 保留（对应 A03）**
   - `internal/infrastructure/runner/docker/runtime_inspection.go`：
     - `query(ctx, scope, publicMessage, args...)` 接收固定安全对外文案 `publicMessage`；当 `r.runner.Query` 返回 `err != nil` 时，将 `strings.TrimSpace(output)` 按 8192 字节上限截断（与 `docker/inventory.go` 对齐）拼入 wrapped cause（`fmt.Errorf("%w\n%s", err, diagnostic)`），返回 `apperror.Wrap(apperror.KindUnavailable, publicMessage, cause)`。
     - `HTTPProbe` 使用明确安全文案 `"Runtime HTTP probe failed; ensure curl is available in the container and the target endpoint is reachable"`；其余方法使用操作对应固定安全文案（`Containers` / `Config` / `Logs` / `InspectContainer` / `InspectNetwork` / `Version`），绝不将原始 stdout/stderr 放入 `Message`。
     - JSON 解码失败（命令返回 0 但输出非法 JSON）维持 `KindInternal`，与 `docker/container_logs.go` 一致。

4. **`RuntimeHTTPProbe` 前置运行态事实校验与单会话复用（对应 A03）**
   - `internal/application/deployment/usecase/runtime_tools.go`：
     - `RuntimeHTTPProbe` 校验输入与已声明组件后，按 `resolveProjectTarget -> openRuntimeSession -> runtimeScopeForTarget` 复用单次 SSH 会话（涵盖 `ServiceDirExists`、`Containers`、`HTTPProbe`）。
     - 调用 `s.inspector.Containers(sessionCtx, scope)` 读取结构化容器事实；若未找到 `Service == componentName` 且 `strings.EqualFold(strings.TrimSpace(State), "running")` 的容器，直接返回 `apperror.New(apperror.KindConflict, "component container is not running")`，不执行 `HTTPProbe`。
     - 目标组件存在运行中容器时，在同一 `sessionCtx` 上调用 `s.inspector.HTTPProbe`。

5. **回滚与恢复**
   - 本轮无数据库 Schema、迁移或持久化格式变更；所有改动局限在 Go 错误分类、边界日志与运行时探查代码及单测，可直接通过版本控制回退恢复。

## Implementation steps / 实施步骤

1. 更新 `internal/common/errors/error.go` 新增 `IsServerError` 并补充 `internal/common/errors/error_test.go`；更新 `internal/api/http/middleware/logging.go` 复用 `apperror.IsServerError`。
2. 更新 `internal/api/mcp/orbit/{types.go,server.go,registry.go}` 与 `internal/bootstrap/{app.go,http.go}`，落地 `Dependencies.Logger` 入口归一化、工具非 panic 错误日志及鉴权失败日志与 `authenticationToolError` 同源 code 映射。
3. 更新 `internal/infrastructure/runner/docker/runtime_inspection.go`，将 `query` 外部命令失败改为 `KindUnavailable` + 固定安全文案 + 保留 `err` 与有界输出的 wrapped cause。
4. 更新 `internal/application/deployment/usecase/runtime_tools.go`，在 `RuntimeHTTPProbe` 中复用单次会话前置校验 `Containers` 中目标组件处于 `running`。
5. 更新与补充轻量单测：`internal/api/mcp/orbit/{server_test.go,transaction_test.go}`、`internal/infrastructure/runner/docker/runtime_inspection_test.go`、`internal/application/deployment/usecase/runtime_tools_test.go`。
6. 运行针对性测试、`task check` 与 `go test -count=1 ./cmd/... ./internal/...`，填写 `docs/verification/20261221-mcp-error-logging-and-runtime-probe-errors.md` 并在 Conflua 频道回报。

## Tasks and coordination / 子任务与协调

小变更不拆分子任务，由当前会话（`开发`，`0SKB0BGEW00TS`）在 `d:/sourcecodes/mywork/pomelo-orbit` 直接实施与验证。

- 方案修订、权威协调根与主责：`rev1` / `d:/sourcecodes/mywork/pomelo-orbit` / `开发（0SKB0BGEW00TS）`
- 阶段授权：Conflua 频道 `0SKB09S8G00PM` 消息 `#16`（接受 Intent、授权产出 Plan 并按边界实施；Git 提交待用户另行授权）

## Checks and review / 检查与审查记录

- 检查入口：`go test -v -count=1 ./internal/common/errors/... ./internal/api/http/middleware/... ./internal/api/mcp/orbit/... ./internal/infrastructure/runner/docker/... ./internal/application/deployment/usecase/...`、`task check`、`go test -count=1 ./cmd/... ./internal/...`。
- 实际结果汇总记录于 `docs/verification/20261221-mcp-error-logging-and-runtime-probe-errors.md`。
