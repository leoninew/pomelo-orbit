# Plan / 计划：HTTP MCP 控制台接入指引与运维可观测性增强（阶段 2）

最后修改时间: 2026-12-24 20:53:00

## Review status / 审查状态

Accepted

## Intent basis / 意图依据

- 意图文档：`docs/intent/20261224-http-mcp-console-and-ops.md`（状态：`Accepted`）
- 前置阶段：`docs/plan/20261224-http-mcp-transport.md`（阶段 1 已验收并提交至 `develop` @ `e0f131c3`；工作区保留无关未提交 `web/src/views/application/components/ApplicationNodeDetails.vue`，本阶段严禁触碰）
- 授权来源：Conflua 频道 `0SKMSKE8R05BC` 消息 `#7`、`#23`（已授权推进阶段 2 实现）
- 覆盖验收标准：`A01`、`A02`、`A03`、`A04`、`A05`

## Technical decisions / 技术设计与决策

1. **只读 HTTP MCP 接入状态接口与前端指引（对应 A01、A02）**
   - **Proto 契约（`proto/orbit/v1/auth/auth.proto`）**：
     - 新增：
       ```protobuf
       message MCPHTTPConfigResp {
         bool enabled = 1;
         string endpoint_path = 2;
       }
       ```
     - 运行 `task proto` 生成 `internal/gen/proto/orbit/v1/auth/auth.pb.go` 与 `web/src/gen/proto/orbit/v1/auth/auth.ts`。
   - **后端 HTTP 路由与 Handler（`internal/api/http/routes/auth.go`、`internal/api/http/handler/auth/handler.go`）**：
     - 在 `authhandler.Handler` 注入 `mcpHTTPEnabled bool`（或 `config.MCPHTTPConfig` 只读字段）；
     - 新增单数路由 `GET /api/auth/mcp-http-config`：通过 `h.authenticator.CurrentUser(c)` 校验登录态后返回 `MCPHTTPConfigResp{Enabled: enabled, EndpointPath: "/api/mcp" /* disabled 时为 "" */}`。
   - **前端 API 与页面（`web/src/api/auth/auth.ts`、`web/src/views/auth/MCPAccessTokensPage.vue`、新增 `web/src/views/auth/components/MCPHTTPGuideDialog.vue` 与纯工具函数）**：
     - `authApi.getMcpHttpConfig(signal?)` 调用 `GET /api/auth/mcp-http-config`；
     - 新增纯函数模块（如 `web/src/views/auth/mcpHttpGuide.ts` + 轻量单测）：结合运行期 `publicUrl`（来自 `web/src/config.ts`）或 `window.location.origin` 与 `endpoint_path` 解析规范完整 URL（妥善处理 `publicUrl` 末尾 `/` 或自带路径前缀，避免出现双斜杠或重复 `/api/api/mcp`），并生成使用 `<YOUR_PAT>` 占位符的配置片段；
     - 在 `MCPAccessTokensPage.vue` 工具条右侧（紧邻「创建令牌」按钮，保持单行 `<AppToolbar class="app-toolbar-simple">`）添加「HTTP MCP 接入」次按钮，点击打开 `MCPHTTPGuideDialog.vue`（使用 `AppDialog`、`AppBadge`、12px 代码块展示 URL 与配置片段及复制按钮，遵循 `frontend-ui-contracts` 排版与状态隔离契约）；
     - 同步补齐 `web/src/i18n/locales/{zh-CN,en-US}.ts` 文案与 `MCPHTTPGuideDialog` / `mcpHttpGuide` 轻量单测。

2. **统一脱敏结构化 MCP 审计日志（对应 A03）**
   - 在 `internal/api/mcp/orbit/types.go` / `server.go` / `registry.go`：
     - `Dependencies` 增加 `Transport string`（由调用方分别填入 `"http"`、`"stdio"`、`"inmemory"`，未传时默认 `"unknown"`）；
     - 在 `registerTool` 统一收口调用耗时与结果日志：
       - 成功路径以 `slog.LevelInfo` 记录 `"MCP tool call completed"`，携带 `transport`、`user_id`、`project_id`（读取当前选中项目 ID，空值不阻断）、`tool`、`duration_ms`、`outcome="ok"`；
       - 失败路径保留现有 `slog.LevelWarn` / `slog.LevelError` 的 `"MCP tool call failed"`，补充 `transport`、`user_id`、`project_id`、`duration_ms`、`code`；
       - 严禁记录工具输入 `input`、输出 `output` 或 PAT 原文；
     - 在 `http.go` 会话建立与鉴权拒绝处补充带 `transport="http"`、`user_id`、`code` 的结构化日志（严禁打印 `Authorization` 头原值）。
   - 同步更新 `internal/bootstrap/{app.go,http.go}` 传入对应 `Transport` 标识。

3. **长等待工具的反代 SSE 保活与进度通知（对应 A04）**
   - **协议层进度通知（支持带 `progressToken` 的客户端）**：
     - 在 `internal/api/mcp/orbit/cd_deployment_tools.go`（`orbit_wait_deployment`）与 `internal/api/mcp/orbit/ci_run_tools.go`（`orbit_wait_pipeline_run`）的 handler 签名允许访问 `*mcp.CallToolRequest`（或通过薄包装把 `req.Session` 与 `req.Params.GetProgressToken()` 传入上下文）；
     - 当 `progressToken != nil` 时，在等待期间启动受 `ctx` 控制的周期性 ticker（默认 25s，单测可注入更短间隔），调用 `session.NotifyProgress(ctx, &mcp.ProgressNotificationParams{ProgressToken: token, Progress: elapsedSeconds, Message: "waiting"})`；工具返回或 `ctx` 取消时通过 `defer` 停止 ticker 并等待协程退出。
   - **传输层 SSE 注释保活（兼容未发送 `progressToken` 的通用客户端）**：
     - 在 `internal/api/mcp/orbit/http.go` 中为 `StreamableHTTPHandler` 外层包装并发安全的 `sseKeepaliveResponseWriter`：
       - 使用 `sync.Mutex` 串行化所有 `Write`、`Flush`、`WriteHeader` 与保活帧写入；
       - 仅当 `WriteHeader` 后响应 `Content-Type` 为 `text/event-stream` 时启动周期性（默认 25s，支持选项覆盖便于单测）SSE 注释保活帧 `": keepalive\n\n"` + `Flush()`；
       - 一旦底层 handler 返回（`defer close()`）或 `req.Context().Done()` 触发，立即停止 ticker 并同步等待保活协程退出，确保绝不向已结束的 `http.ResponseWriter` 写入字节，且绝不污染 `application/json` 或错误响应。
       - 需实现 `Unwrap() http.ResponseWriter` 保持标准 `http.ResponseController` 兼容。

4. **回滚策略**
   - 阶段 2 无数据库迁移；前端接入指引弹窗、审计日志与 SSE 保活均可独立按提交回退，不影响阶段 1 `/api/mcp` 核心可用性。

## Implementation steps / 实施步骤

1. **T01（频道 `T7`：Web 控制台 HTTP MCP 接入指引）**：扩展 `auth.proto` 并运行 `task proto`，实现 `GET /api/auth/mcp-http-config` 及后端单测；新增 `mcpHttpGuide.ts`、`MCPHTTPGuideDialog.vue` 并接入 `MCPAccessTokensPage.vue`，补齐中英文文案与前端轻量单测。
2. **T02（频道 `T8`：结构化审计日志与长等待反代 SSE 保活）**：在 `internal/api/mcp/orbit` 落地统一脱敏工具调用审计日志、`Transport` 标识、`NotifyProgress` 进度通知与并发安全 `sseKeepaliveResponseWriter`，补齐单测（含并发写入/取消退出验证）。
3. **T03（频道 `T9`：阶段 2 文档同步与全量验收）**：同步 `docs/handbook/{reference/mcp.md,guides/access-tokens.md}`，审查跨端真实 diff，执行 Go 与前端全量质量门禁并沉淀 `docs/verification/20261224-http-mcp-console-and-ops.md`。

## Tasks and dependencies / 任务拆解与依赖

- 方案修订与授权依据：`rev2` / `d:/sourcecodes/mywork/pomelo-orbit` / Conflua 频道 `0SKMSKE8R05BC` 消息 `#7`、`#23`（基线 `develop` @ `e0f131c3`，已 `Accepted`）

| ID | 频道任务 | 任务文档 | 直接前置依赖 | 预期交付与验收归属 |
| --- | --- | --- | --- | --- |
| T01 | T7 | `docs/task/20261224-http-mcp-console-and-ops/T01-console-connection-guide.md` | 阶段 1 T04（T6） | `GET /api/auth/mcp-http-config`、Proto 生成、`MCPAccessTokensPage.vue` 接入指引弹窗与前后端单测（`A01`、`A02`） |
| T02 | T8 | `docs/task/20261224-http-mcp-console-and-ops/T02-observability-and-sse-keepalive.md` | 阶段 1 T04（T6） | MCP 统一脱敏结构化审计日志、长等待进度通知与并发安全 SSE 保活及单测（`A03`、`A04`） |
| T03 | T9 | `docs/task/20261224-http-mcp-console-and-ops/T03-stage2-verification-and-docs.md` | T01（T7）、T02（T8） | 手册更新、跨端真实 diff 审查、全量前后端门禁与阶段 2 验证文档（`A01`–`A05`） |

- 集成顺序与责任：阶段 1 `T6` 已完成提交（`e0f131c3`）；复用既有空闲成员并行推进：`配置开发`（`agy+helium+xhigh`）负责 `T01`（`T7`），`传输开发`（`agy+helium+xhigh`）负责 `T02`（`T8`），两者文件边界完全正交；交付并经主责核对后由 `验收`（`agy+neon+xhigh`）执行 `T03`（`T9`）文档同步（含补齐 `core-model.md`/`secrets.md` 零星旧措辞）、跨端真实 diff 审查与全量前后端验收闭环。

## Checks and review / 检查与审查记录

- 契约生成：`task proto`
- 后端全量门禁：`go test -count=1 ./cmd/... ./internal/... ./sql`、`task check`（支持 CGO 时加跑 `go test -race -count=1 ./internal/api/mcp/orbit/...`）
- 前端全量门禁：`cd web && corepack pnpm lint:fix && corepack pnpm typecheck && corepack pnpm test`
- 仓库基线检查：`git diff --check`、`git status -sb`
- 实际证据与偏差在实施后回填至 `T01`–`T03` 与 `docs/verification/20261224-http-mcp-console-and-ops.md`。
