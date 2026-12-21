# Verification / 验证：mcp-error-logging-and-runtime-probe-errors

最后修改时间: 2026-12-21 10:08:00

## Review status / 审查状态

Draft

## Scope and integration / 范围与集成

- **基线与差异范围**：基于 `develop`（`7a7a8296`）按已接受的 `docs/intent/20261221-mcp-error-logging-and-runtime-probe-errors.md` 与 `docs/plan/20261221-mcp-error-logging-and-runtime-probe-errors.md` 实施，无范围漂移：
  - `internal/common/errors/error.go`、`error_test.go`：新增服务端错误级别判定单一事实源 `apperror.IsServerError` 及 14 组表驱动单测。
  - `internal/api/http/middleware/logging.go`：改用 `apperror.IsServerError`，移除本地重复 `isServerError`。
  - `internal/api/mcp/orbit/types.go`、`server.go`、`registry.go`、`internal/bootstrap/app.go`、`http.go`：在 `Dependencies` 增加 `Logger *slog.Logger` 并在 `NewServer` 入口一次性归一化后传给 `core` 与 `toolRegistry`（两处 bootstrap 装配透传既有 logger，`toolRegistry` 内部零 nil 兜底）；在 `registerTool` 补齐非 panic 错误结构化日志（`ERROR`/`WARN`、含 `tool`/`code`/`error`、不记录工具参数）并统一 panic 日志；抽离 `classifyAuthenticationError` 供 `authorizeToolCalls` 日志与 `authenticationToolErrorResult` 共用同一份 `code` 映射。
  - `internal/api/mcp/orbit/server_test.go`、`transaction_test.go`：补充 `TestToolErrorLoggingLevelsCauseAndRedaction`、`TestAuthorizeToolCallsLoggingLevelsAndCodeParity`；`TestRegisterToolRecoversPanic` 显式传入 logger 并校验 panic 日志。
  - `internal/infrastructure/runner/docker/runtime_inspection.go`、`runtime_inspection_test.go`：`RuntimeInspector.query` 外部命令失败统一返回 `apperror.Wrap(apperror.KindUnavailable, publicMessage, cause)`，对外仅返回固定安全文案，原始 `err` 与 UTF-8 安全截断（8192 字节上限）后的命令输出保留在 wrapped cause 供服务端日志排查；JSON 解码失败保持 `KindInternal`。
  - `internal/application/deployment/usecase/runtime_tools.go`、`runtime_tools_test.go`：`RuntimeHTTPProbe` 复用单次 `openRuntimeSession` 并先用结构化 `Containers` 事实校验目标组件处于 `running`，未运行直接返回 `KindConflict`；补充会话复用与容器未运行单测。

## Acceptance results / 验收结果

| 验收 ID | 结果 | 证据或未满足原因 |
| --- | --- | --- |
| A01 | 通过 | `TestToolErrorLoggingLevelsCauseAndRedaction` 与 `TestAuthorizeToolCallsLoggingLevelsAndCodeParity` 验证工具非 panic 错误及 `authorizeToolCalls` 鉴权失败均记录单条结构化 `slog` 日志，包含 `tool`、`code` 与保留底层 cause 的 `error`，不泄漏工具参数，服务端错误为 `ERROR`、业务错误为 `WARN`，对外返回文本严格保持既有脱敏规则且鉴权日志与客户端响应共用 `classifyAuthenticationError`。 |
| A02 | 通过 | `internal/api/http/middleware/logging.go` 与 `internal/api/mcp/orbit/registry.go` 均调用 `apperror.IsServerError`；`TestIsServerError` 全部通过；`Dependencies.Logger` 仅在 `NewServer` 入口一次性归一化，`TestRegisterToolRecoversPanic` 显式注入 logger，`toolRegistry` 无 nil 兜底。 |
| A03 | 通过 | `TestRuntimeInspectionPropagatesCommandAndDecodeFailures` 与 `TestBoundedRuntimeDiagnosticTruncatesOnUTF8Boundary` 验证全部 7 个查询方法命令失败返回 `KindUnavailable`、保留 `errors.Is` 链与有界输出且对外 `Classify(err).Message` 不回显原始 stderr，JSON 解码失败维持 `KindInternal`；`TestRuntimeProbeChecksRunningContainerAndReusesSingleSession` 验证容器未运行返回 `KindConflict` 且单次会话复用。 |
| A04 | 通过 | 最终格式化后 `task check`（0 issues）与 `go test -count=1 ./cmd/... ./internal/...`（全包通过）均以 `exit 0` 完成，无新增告警或耗时集成/竞态测试。 |

## Check results / 检查结果

| 命令或检查 | 实际结果或未运行原因 |
| --- | --- |
| `go test -v -count=1 ./internal/common/errors/... ./internal/api/http/middleware/... ./internal/api/mcp/orbit/... ./internal/infrastructure/runner/docker/... ./internal/application/deployment/usecase/...` | 通过（`exit 0`，10s；全部新增用例通过） |
| `task check`（格式化 2 个测试文件后复跑） | 通过（`exit 0`，56s；`vue-tsc`、`eslint`、`prettier --check`、`golangci-lint config verify/fmt/run` 均 `0 issues.`） |
| `go test -count=1 ./cmd/... ./internal/...`（格式化后复跑） | 通过（`exit 0`，16s；全量 Go 包 `ok`） |
| 真实外部 Docker/SSH/DB E2E（`internal/test/e2e`、`windows_remote_e2e_test.go` 等） | 按项目默认检查条件跳过（本次无 SQL 方言或迁移变更，运行时协议与错误包装边界已由适配器及用例单测覆盖） |

## Risks and conclusion / 风险与结论

- **结论**：已按已接受的 Intent 与 Plan 完成全部实现、单测、全量门禁与验证记录，可交付审阅。
- **提醒与待确认事项**：
  - 未启动/重启开发服务器，也未执行 `git add` / `git commit`；审阅确认后如需提交，可授权使用 `$best-practices:dev-commit`。
  - 建议提交信息：`fix(mcp,docker): log MCP errors and classify runtime inspection failures`
