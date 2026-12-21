# Intent / 意图：mcp-error-logging-and-runtime-probe-errors

最后修改时间: 2026-12-21 10:02:30

## Review status / 审查状态

Accepted

## Background and goals / 背景与目标

- **触发问题**：在 2026-12-20 至 2026-12-21 使用 Pomelo Orbit MCP 部署与核验 `k12-ai-publishing-os` 生产环境时，暴露出两处错误可观测性与分类边界缺陷：
  1. **MCP 非 panic 错误完全无服务端日志**：`internal/api/mcp/orbit/registry.go`（`registerTool`）仅在 `recover()` 捕获 panic 时写 `slog`，对工具返回的普通 `err` 直接经 `toolError(err)` 脱敏后返回，未输出任何日志；`internal/api/mcp/orbit/server.go`（`authorizeToolCalls`）在鉴权失败时同样静默返回脱敏错误。虽然 `bootstrap.NewMCPLogger` 已将 `slog` 同时接入 `stderr` 与滚动文件 `logs/pomelo-orbit.log`，但客户端收到 `internal_error: Internal server error.` 时，服务端日志中查不到任何调用记录与底层根因（例如昨晚 MCP 旧进程持有坏数据库连接导致 `orbit_list_deployments` 连续报错，或运行时探查命令执行失败）。
  2. **`RuntimeInspector` / `HTTPProbe` 外部执行失败被笼统归为 `KindInternal`**：`internal/infrastructure/runner/docker/runtime_inspection.go` 中的 `RuntimeInspector.query` 将所有 Docker CLI / 远端执行失败统一构造为 `apperror.New(apperror.KindInternal, message)`（当 `output != ""` 时还丢失了原始 `err` wrap 链）。经 MCP/HTTP 边界统一脱敏后，调用方一律只看到 `internal_error: Internal server error.`。典型场景是 `orbit_runtime_http_probe` 对未安装 `curl` 的精简运行时镜像（如 `mcr.microsoft.com/dotnet/aspnet`）或未运行容器执行探测时，外部调用方既无法得知属于目标运行时不可用/探测条件不满足，也无法在服务端日志中看到真实命令失败原因。
- **目标**：
  - 建立与 HTTP 中间件一致、单一事实源的 MCP 非 panic 错误日志边界，在不破坏对外脱敏契约的前提下保证服务端日志可定位根因。
  - 按项目后端架构边界（`AGENTS.md` 与 `.agents/skills/backend-architecture-governance/references/backend-boundaries.md`）整体治理 `RuntimeInspector` 与 `RuntimeHTTPProbe` 的错误语义和运行态事实边界，避免仅在单个适配器方法里以英文 stderr 子串启发式匹配打补丁。

## Scope / 范围

- **纳入本轮（待 Plan 阶段细化与确认）**：
  - `internal/common/errors/error.go` 与 `internal/api/http/middleware/logging.go`：收口服务端错误级别判定（如 `apperror.IsServerError`）为单一事实源，供 HTTP 与 MCP 边界共享，消除重复逻辑。
  - `internal/api/mcp/orbit/registry.go`、`internal/api/mcp/orbit/server.go`（及配套单测）：在 MCP 工具调用和鉴权边界记录非 panic 错误的结构化 `slog` 日志（记录 `tool`/`code`/`error`，严禁记录工具入参或凭据；服务端错误用 `ERROR`，客户端/业务错误用 `WARN`），保持对外脱敏契约不变。
  - `internal/infrastructure/runner/docker/runtime_inspection.go` 与 `internal/application/deployment/usecase/runtime_tools.go`（及配套单测）：统一梳理 `RuntimeInspector` 外部命令失败的 `apperror.Kind` 与 wrapped cause 保留方式，并明确 `RuntimeHTTPProbe` 在容器未运行、缺少 `curl` 或 HTTP 探测失败时的职责边界。
- **不在本轮**：
  - 不修改数据库 Schema、迁移文件或 SQLC 查询。
  - 不向对外错误消息回显原始 Docker / `curl` 的 stdout/stderr 内容。
  - 不在 Docker 适配器层通过匹配多条英文 CLI 报错文本凭空构造未纳入契约的错误码，也不新增兼容兜底或纯转发封装。

## Acceptance criteria / 验收标准

- A01：MCP 工具返回任意非 panic 错误或 `authorizeToolCalls` 鉴权失败时，均记录一条结构化 `slog` 日志，包含 `tool`（工具调用场景）、错误 `code` 与保留底层 cause 的 `error`，不包含工具参数、令牌或凭据；`internal` / `unavailable` / 未分类错误为 `ERROR` 级别，其余业务错误为 `WARN` 级别；返回给 MCP 客户端的错误文本保持既有脱敏规则。
- A02：HTTP 日志中间件与 MCP 入口复用同一份服务端错误级别判定函数，不各自维护副本；日志获取方式简洁统一，不引入多层 nil 兜底或纯转发函数。
- A03：`RuntimeInspector` 的外部命令失败保留完整底层 `err` 与命令输出在服务端错误链中供日志排查，不向外部调用方回显原始命令输出；`RuntimeInspector` 与 `RuntimeHTTPProbe` 的错误分类在全部运行时查询方法及 usecase 之间语义一致，不再将可预期的运行态不可用/探测条件不满足笼统暴露为无法排查的 `internal_error`。
- A04：实施阶段完成后通过 `task check` 与 `go test -count=1 ./cmd/... ./internal/...`，补充轻量单测覆盖 MCP 非 panic 错误日志级别与脱敏边界，以及 `RuntimeInspector` / `RuntimeHTTPProbe` 的失败分类路径。

## Workload and decomposition / 工作量与拆分

- 涉及 `internal/common/errors`、HTTP/MCP 入站边界与 `deployment` / `docker` 运行时探查边界，改动面集中且存在统一错误契约依赖，不拆分子任务，待用户审查本意图并敲定未决问题后按单一 `Plan -> Implementation -> Verification` 推进。

## Questions and decisions / 未决问题与决定

- **问题 1（`RuntimeInspector` 与 `RuntimeHTTPProbe` 的错误分类及契约范围）**：**已决定采用选项 A**（Conflua 频道 `0SKB09S8G00PM` 消息 `#16`）
  - **选项 A（已采纳，最小契约、不新增自定义错误码）**：将 `RuntimeInspector.query` 的外部 Docker/SSH 执行失败统一归为 `apperror.KindUnavailable`（对外固定安全文案，完整 `err` 与有界 `output` 仅保留在 wrapped `Err` 供日志排查）；`RuntimeHTTPProbe` 在 `usecase/runtime_tools.go` 先复用单次 `openRuntimeSession` 与结构化 `Containers` 事实校验目标组件存在 `running` 容器，未运行返回 `KindConflict`，运行中探测失败统一返回 `KindUnavailable` 安全文案，不解析 Docker/curl stderr 文本。
  - **选项 B（未采纳）**：基于退出码或结构化返回显式区分“缺少 `curl`”与“HTTP 探测失败”。
- **问题 2（MCP logger 的获取方式）**：**已决定采用选项 B**（Conflua 频道 `0SKB09S8G00PM` 消息 `#16`）
  - **选项 A（未采纳）**：沿用全局 `slog.Default()`。
  - **选项 B（已采纳）**：在 `orbit.Dependencies` 增加可选 `Logger *slog.Logger`，仅在 `NewServer` 入口一次性归一化后传给 `core` 与 `toolRegistry`，`bootstrap/app.go` 与 `bootstrap/http.go` 透传既有 logger，`TestRegisterToolRecoversPanic` 同步传入 logger，避免在 `toolRegistry` 回流 nil 兜底，并使单测无需改写全局 `slog.Default()`。

## Risks and review / 风险与审查记录

- **剩余风险**：
  - `RuntimeHTTPProbe` 前置调用 `Containers` 事实校验会多执行一次 `docker compose ps`，已通过 `resolveProjectTarget -> openRuntimeSession -> runtimeScopeForTarget -> Containers -> HTTPProbe` 复用单次 SSH 会话避免重复握手开销。
  - 已核对 `RuntimeInspector.query` 从 `KindInternal` 调整为 `KindUnavailable` 后的全部调用方（7 个 MCP 运行时工具、`VerifyDeployment`、`ApplicationStatus`、`ExecutionService.reconcileCanceledService` 与相关单测），无破坏性影响；`ApplicationStatus` 从 500 变为 503 与 `ServiceStatusCheck` 对齐。
- **记录与授权来源**：
  - 问题登记：Conflua 频道 `0SK61MKQM00F2` 消息 `#45`、`#47`、`#49`（基于 `7a7a8296`）。
  - 方案确认与实施授权：Conflua 频道 `0SKB09S8G00PM` 消息 `#14`、`#15`、`#16`（用户确认问题 1 选 A、问题 2 选 B，接受 Intent 并授权产出 Plan 后按边界实施，同时要求 `TestRegisterToolRecoversPanic` 传入 logger、鉴权日志与 `authenticationToolError` 共用 code 映射）。
