# Verification / 验证：HTTP MCP 控制台接入指引与运维可观测性增强（阶段 2）

最后修改时间: 2026-12-24 21:35:00

## Review status / 审查状态

Accepted

## Scope and integration / 范围与集成

- **工作区与基线**：`d:/sourcecodes/mywork/pomelo-orbit`，分支 `develop` @ `e0f131c3`（阶段 1 `20261224-http-mcp-transport` 已合入基线）。
- **意图与计划对齐结论**：阶段 2（`T01`–`T03`）全部交付与 `docs/intent/20261224-http-mcp-console-and-ops.md`、`docs/plan/20261224-http-mcp-console-and-ops.md`（`rev2`）完全对齐，无契约漂移或范围越界。本次未修改数据库 Schema/迁移、未修改 `docs/archive/**`、未执行 `git commit` 或服务启停；工作区原有的独立未提交前端改动 `web/src/views/application/components/ApplicationNodeDetails.vue` 保持原样未触碰。
- **跨端真实 `git diff` 独立审查与缺陷闭环**：
  - **`T01`（频道 `T7`：`console-connection-guide`）**：核查 `proto/orbit/v1/auth/auth.proto`、`internal/gen/proto/orbit/v1/auth/auth.pb.go`、`web/src/gen/proto/orbit/v1/auth/auth.ts`、`internal/api/http/routes/auth.go`、`internal/api/http/handler/auth/{handler.go,mapper.go,handler_test.go}`、`web/src/api/auth/{auth.ts,auth.test.ts}`、`web/src/views/auth/{mcpHttpGuide.ts,mcpHttpGuide.test.ts,MCPAccessTokensPage.vue}`、`web/src/views/auth/components/{MCPHTTPGuideDialog.vue,MCPHTTPGuideDialog.test.ts}` 与 `web/src/i18n/locales/{zh-CN,en-US}.ts`。确认 Proto 与 Go/TS 生成物同步；`GET /api/auth/mcp-http-config` 强制 `CurrentUser` 鉴权（`401`、`Cache-Control: no-store`）且仅输出 `enabled` 与 `endpoint_path`；`MCPAccessTokensPage.vue` 保持单行 `<AppToolbar class="app-toolbar-simple">`；`MCPHTTPGuideDialog.vue` 遵循共享组件与排版契约（仅 3 处 `<pre>` 使用 `app-code-content` 12px，其余正文/错误均为 `text-sm`，状态独立并带 `AbortController` + 序号保护，绝不填入明文 PAT）；`mcpHttpGuide.ts` 正确处理空/绝对/相对 `publicUrl` 及 `/api` 去重；中英文文案与轻量单测在 `--silent=false` 下零警告。
  - **`T02`（频道 `T8`：`observability-and-sse-keepalive`）**：核查 `internal/api/mcp/orbit/{types.go,scope.go,server.go,registry.go,http.go,cd_deployment_tools.go,ci_run_tools.go,observability_keepalive_test.go}`、`internal/bootstrap/{app.go,http.go}` 及底层 `go-sdk@v1.7.0`（`mcp/streamable.go`、`mcp/event.go`）。
    - **初审发现与阻塞闭环**：独立审查在 `internal/api/mcp/orbit/http.go`（`(*sseKeepaliveResponseWriter).armKeepalive`）发现 1 处并发生命周期缺陷——stateful POST 客户端若在 `servePOST` 将请求推入 `c.incoming` 后、`registerTool` 触发 `armKeepalive()` 前断连，HTTP Handler 已执行 `defer kw.close()` 并退回 `net/http`，但独立会话协程进入 `armKeepalive()` 时在检查 `w.closed` 前直接访问 `w.rw.Header().Get("Content-Type")`。经频道汇报 `@开发` 后已当场修复：在 `armKeepalive()` 持锁首行增加 `if w.closed || w.disabled || w.started || w.ctx.Err() != nil { return }`，并补齐确定性单测 `TestHTTPKeepaliveArmAfterCloseDoesNotTouchResponseWriter`；复核 diff 与全量门禁确认已彻底关闭。
    - 同时核实 `go-sdk` `event.go:writeEvent` 为单次缓冲原子 `w.Write`，配合 `sseKeepaliveResponseWriter.mu` 串行化无事件帧撕裂风险；`GET` SSE、`401`/`403`/`400`/JSON 隔离、`startWaitProgress` 与取消清理均正确无泄漏。
  - **`T03`（频道 `T9`：`stage2-verification-and-docs`）**：同步 `docs/handbook/reference/mcp.md`、`docs/handbook/guides/access-tokens.md`、`docs/handbook/operations/troubleshooting.md`（经主责授权同步 L27）、`docs/handbook/concepts/core-model.md`（L46）与 `docs/handbook/operations/secrets.md`（L8）；通过独立无上下文冷读测试（5/5 准确，跨 5 份文档零前后矛盾与旧措辞残留）及 VitePress 文档站构建验证。

## Acceptance results / 验收结果

| 验收 ID | 结果 | 证据或未满足原因 |
| --- | --- | --- |
| A01（接入状态接口与鉴权） | 通过 | `proto/orbit/v1/auth/auth.proto` 新增 `MCPHTTPConfigResp { bool enabled = 1; string endpoint_path = 2; }` 且 Go/TS 生成产物完全同步；`internal/api/http/handler/auth/handler.go`（`GetMCPHTTPConfig`）设置 `Cache-Control: no-store` 并强依赖 `h.authenticator.CurrentUser(c)`；`internal/api/http/handler/auth/handler_test.go` 与 `internal/api/http/routes/routes_test.go` 验证未登录返回 `401`，启用返回 `{enabled: true, endpoint_path: "/api/mcp"}`，禁用返回 `{enabled: false, endpoint_path: ""}` 且响应仅有 2 个字段、无敏感字段泄露。 |
| A02（控制台接入指引 UI） | 通过 | `web/src/views/auth/MCPAccessTokensPage.vue` 保持单行 `<AppToolbar class="app-toolbar-simple">` 并在工具条新增「HTTP MCP 接入」按钮；`web/src/views/auth/components/MCPHTTPGuideDialog.vue` 基于共享 `AppDialog`/`AppBadge`/`AppLoadingState`，仅代码/URL/环境变量 `<pre>` 使用 `app-code-content`（12px），状态桶独立含 `AbortController` 与 `loadSeq` 防竞态；`web/src/views/auth/mcpHttpGuide.ts` 与 `mcpHttpGuide.test.ts`、`MCPHTTPGuideDialog.test.ts`、`auth.test.ts` 验证空/绝对/相对 `publicUrl` 及 `/api` 去重、`<YOUR_PAT>` 占位符（不含明文 PAT）、启用/禁用/错误重试/复制失败边界，前端全量单测 132 files / 444 tests 在 `--silent=false` 下零警告通过。 |
| A03（统一脱敏审计日志） | 通过 | `internal/api/mcp/orbit/{types.go,scope.go,server.go,registry.go,http.go}` 与 `internal/bootstrap/{app.go,http.go}` 为 `http`/`stdio`/`inmemory`（缺省 `unknown`）统一补齐 `transport` 标识，并在 `registerTool` 与鉴权拒绝处统一记录 `transport`、`user_id`、`project_id`、`tool`、`duration_ms`、`outcome`（失败附 `code`）；`internal/api/mcp/orbit/observability_keepalive_test.go`（`TestAuditLogsAcrossTransportsAndRedaction`）以入参/出参/PAT 哨兵值验证跨三类传输零泄露。 |
| A04（长等待反代 SSE 保活与无泄漏） | 通过 | `internal/api/mcp/orbit/http.go`（`sseKeepaliveResponseWriter`）与 `registry.go`/`cd_deployment_tools.go`/`ci_run_tools.go` 实现 `25s` 默认周期的 SSE `: keepalive\n\n` 注释保活与带 `_meta.progressToken` 的 `NotifyProgress` 进度通知；经复核 `go-sdk@v1.7.0` `servePOST`、`event.go:writeEvent` 及修复后的 `armKeepalive()`（`w.closed` 首行拦截），确认 `GET`/慢 `POST` SSE 正常发送保活且不撕裂帧、`401`/`403`/`400`/`application/json` 绝不污染、关闭与客户端断连后干净回收且绝不再触碰 `http.ResponseWriter`；`observability_keepalive_test.go` 全部 6 组用例（含新增 `TestHTTPKeepaliveArmAfterCloseDoesNotTouchResponseWriter`）通过。 |
| A05（质量门禁与文档） | 通过 | 已更新 `docs/handbook/{reference/mcp.md,guides/access-tokens.md,operations/troubleshooting.md,concepts/core-model.md,operations/secrets.md}`，通过独立无上下文冷读测试（5/5 全对、零矛盾）与 VitePress 文档构建；全量 Go 测试、`task check`、前端 `lint:fix` + `typecheck` + `test` 与 `git diff --check` 全部通过。 |

## Check results / 检查结果

| 命令或检查 | 实际结果或未运行原因 |
| --- | --- |
| `go test -count=1 ./cmd/... ./internal/... ./sql`（`go1.25.12 windows/amd64`，`CGO_ENABLED=0`，缺陷修复后复跑） | 通过（退出码 `0`，总耗时 `23s`）。关键包耗时：`internal/api/http/handler/auth` `1.254s`、`internal/api/http/routes` `1.807s`、`internal/api/mcp/orbit` `3.272s`、`internal/bootstrap` `8.646s`、`internal/application/dialogue/usecase` `2.228s`、`cmd/server` `2.332s`。 |
| `task check`（仓库根目录，缺陷修复后复跑） | 通过（退出码 `0`，耗时 `58s`）：`web` `vue-tsc --noEmit`、`eslint src --cache`、`prettier src --check` 通过；`./bin/golangci-lint config verify`、`fmt --diff ./cmd/... ./internal/... ./sql`、`run ./cmd/... ./internal/... ./sql` 报 `0 issues.`。 |
| `cd web && corepack pnpm lint:fix && corepack pnpm typecheck && corepack pnpm test`（缺陷修复后复跑；另预检执行过 `vitest --reporter=default --silent=false --no-color`） | 通过（退出码 `0`，耗时 `21s`）：`eslint --fix` 零改动、`vue-tsc --noEmit` 零错误、`vitest` `132 passed (132)` / `444 passed (444)`，显式 `--silent=false` 核验零控制台/i18n 警告。 |
| `cd docs && corepack pnpm build`（VitePress 1.6.4，全量 5 份手册更新后复跑） | 通过（退出码 `0`，`build complete in 11.57s.`），无死链与语法错误。 |
| 活文档独立冷读测试（无上下文 `research` 子代理，覆盖 5 份手册） | 通过：5/5 典型接入、审计日志、SSE 保活、PAT 与 `mcp__access_token` 边界问题全对，跨 5 份文档零前后矛盾与旧措辞残留。 |
| `git diff --check` & `git status -sb` | 通过（退出码 `0`）：工作区仅含阶段 2 变更与保留的原未提交 `web/src/views/application/components/ApplicationNodeDetails.vue`（未被触碰）。 |
| `go test -race -count=1 ./internal/api/mcp/orbit/...` | 未运行：当前环境 `CGO_ENABLED=0`（`go1.25.12 windows/amd64`），不支持 Go race detector。 |
| 真实浏览器可视化渲染与系统剪贴板联调 | 未运行：未启动开发服务器（按项目约束未经授权不启停服务），已通过 Vitest + happy-dom 轻量单测与静态排版契约审查覆盖。 |

## Risks and conclusion / 风险与结论

- **结论**：阶段 2（`20261224-http-mcp-console-and-ops`）已满足全部验收标准 `A01`–`A05`；初审发现的 `A04` `armKeepalive()` 生命周期竞态缺陷已修复并补齐确定性单测，全量 Go / 前端 / Docs 质量门禁均已通过，建议准予验收通过。
- **剩余风险与后续建议**：
  1. **竞态检测建议在 Linux CI 补跑**：本机 Windows 环境 `CGO_ENABLED=0` 无法执行 `-race`，建议合入后在支持 CGO 的 CI 环境运行 `go test -race -count=1 ./internal/api/mcp/orbit/...`。
  2. **反向代理响应缓冲与总超时**：虽然服务端已每 25s 发送 SSE `: keepalive` 注释帧与 `NotifyProgress` 通知，但若反代开启响应缓冲（如 Nginx `proxy_buffering on`）或设置了较短的**总请求超时**仍可能导致长等待断流；相关运维提示已同步写入 `mcp.md` 与 `troubleshooting.md`。
  3. **浏览器实机视觉验收**：弹窗交互与剪贴板逻辑已由轻量单测验证，建议下次常规启动本地环境时顺手做一次浏览器实机点验（亮/暗色主题与剪贴板权限）。
- **待用户决策事项**：
  - 确认接受本阶段 2 验证报告（将状态由 `Draft` 转为 `Accepted`）；
  - 决定是否授权提交阶段 2 变更（注意继续与工作区无关未提交文件 `web/src/views/application/components/ApplicationNodeDetails.vue` 分离暂存），以及是否将阶段 1 与阶段 2 的 SpecFlow 文档一并归档至 `docs/archive/specflow/`。
