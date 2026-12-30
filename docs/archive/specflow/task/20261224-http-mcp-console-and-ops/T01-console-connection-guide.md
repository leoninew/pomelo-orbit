# Task / 子任务 T01：console-connection-guide

最后修改时间: 2026-12-24 20:58:00

## Review status / 审查状态

Accepted

## Scope and plan / 范围与方案

- 总意图与总计划：`docs/intent/20261224-http-mcp-console-and-ops.md`、`docs/plan/20261224-http-mcp-console-and-ops.md`（`rev2`，基线 `develop` @ `e0f131c3`），对应 Conflua 频道 `0SKMSKE8R05BC` 任务 **`T7`**（父任务 `T2`）。
- 交付目标与验收：交付已认证只读端点 `GET /api/auth/mcp-http-config` 及 Web「访问令牌」页 HTTP MCP 接入指引弹窗，覆盖意图验收标准 **`A01`、`A02`**。
- 可写范围与前置依赖：
  - 前置依赖：**阶段 1 `T04`（频道 `T6`）** 验收完成。
  - 可写文件边界：
    - `proto/orbit/v1/auth/auth.proto`、`internal/gen/proto/orbit/v1/auth/*`、`web/src/gen/proto/orbit/v1/auth/*`
    - `internal/api/http/routes/auth.go`、`internal/api/http/handler/auth/{handler.go,handler_test.go}`
    - `web/src/api/auth/{auth.ts,auth.test.ts}`
    - `web/src/views/auth/mcpHttpGuide.ts`、`web/src/views/auth/mcpHttpGuide.test.ts`（新增）
    - `web/src/views/auth/components/MCPHTTPGuideDialog.vue`、`web/src/views/auth/components/MCPHTTPGuideDialog.test.ts`（新增）
    - `web/src/views/auth/MCPAccessTokensPage.vue`
    - `web/src/i18n/locales/{zh-CN,en-US}.ts`
  - **严禁改动**：`internal/api/mcp/orbit/**`（归属 `T02`）、数据库迁移、PAT 创建/撤销接口语义。
- 实施步骤与检查入口：
  1. 在 `proto/orbit/v1/auth/auth.proto` 新增 `MCPHTTPConfigResp { bool enabled = 1; string endpoint_path = 2; }` 并执行 `task proto`。
  2. 在 `internal/api/http/routes/auth.go` 与 `internal/api/http/handler/auth/handler.go` 接入 `r.cfg.MCP.HTTP.Enabled`，新增 `GET /api/auth/mcp-http-config`（强制 `CurrentUser` 鉴权；启用返回 `endpoint_path="/api/mcp"`，禁用返回 `""`）并补充后端 handler 单测。
  3. 在 `web/src/api/auth/auth.ts` 新增 `getMcpHttpConfig(signal?)` 及 `auth.test.ts` 单测。
  4. 新增 `web/src/views/auth/mcpHttpGuide.ts` 纯函数（结合 `publicUrl` 或当前 `origin` 规范拼接 `/api/mcp` URL，生成 `<YOUR_PAT>` 占位符客户端配置片段）及 `mcpHttpGuide.test.ts`。
  5. 新增 `web/src/views/auth/components/MCPHTTPGuideDialog.vue`（使用共享 `AppDialog` / `AppBadge`、12px 代码块展示与一键复制、启用/禁用态清晰分支，绝不回填明文 PAT）并接入 `MCPAccessTokensPage.vue` 单行工具条；补齐中英文文案与组件轻量单测。
  6. 必跑检查：`go test -count=1 ./internal/api/http/handler/auth/... ./internal/api/http/routes/...`、`task check`、`cd web && corepack pnpm lint:fix && corepack pnpm typecheck && corepack pnpm test`。

## Delivery and evidence / 交付与验证证据

- 工作区与基线：`d:/sourcecodes/mywork/pomelo-orbit`，分支 `develop` @ `e0f131c3`（保留工作区已有未提交的 `web/src/views/application/components/ApplicationNodeDetails.vue` 及并行 `T8` 的变更，未执行 `git commit`，未触碰 `internal/api/mcp/orbit/**`、`internal/bootstrap/**`、`docs/handbook/**` 与数据库迁移）。
- 实际变更与偏差：
  - Proto 契约：[auth.proto](../../../proto/orbit/v1/auth/auth.proto) 新增 `MCPHTTPConfigResp { bool enabled = 1; string endpoint_path = 2; }`（保持 LF 换行），执行 `task proto` 重新生成 [auth.pb.go](../../../internal/gen/proto/orbit/v1/auth/auth.pb.go) 与 [auth.ts](../../../web/src/gen/proto/orbit/v1/auth/auth.ts)。
  - 后端接口与路由：
    - [mapper.go](../../../internal/api/http/handler/auth/mapper.go) 新增 `mcpHTTPConfigResponse(enabled)`（启用返回 `"/api/mcp"`，关闭返回 `""`）。
    - [handler.go](../../../internal/api/http/handler/auth/handler.go) 为 `Handler` / `New(...)` 增加 `mcpHTTPEnabled bool` 并新增 `GetMCPHTTPConfig`（设置 `Cache-Control: no-store`，强制经 `h.authenticator.CurrentUser(c)` 校验登录态后仅返回 `enabled` 与 `endpoint_path`）。
    - [auth.go](../../../internal/api/http/routes/auth.go) 透传 `r.cfg.MCP.HTTP.Enabled` 并注册 `GET /api/auth/mcp-http-config`。
    - [handler_test.go](../../../internal/api/http/handler/auth/handler_test.go)、[google_test.go](../../../internal/api/http/handler/auth/google_test.go)（同步 `New(...)` 新签名 1 行）、[routes_test.go](../../../internal/api/http/routes/routes_test.go)：覆盖未登录 `401`、启用态 `{enabled:true, endpoint_path:"/api/mcp"}`、禁用态 `{enabled:false, endpoint_path:""}` 且无额外字段。
  - 前端 API、纯函数、弹窗与页面：
    - [auth.ts](../../../web/src/api/auth/auth.ts) / [auth.test.ts](../../../web/src/api/auth/auth.test.ts)：新增 `authApi.getMcpHttpConfig(signal?)` 及 `AbortSignal` 转发断言。
    - [mcpHttpGuide.ts](../../../web/src/views/auth/mcpHttpGuide.ts) / [mcpHttpGuide.test.ts](../../../web/src/views/auth/mcpHttpGuide.test.ts)：实现 `MCP_PAT_PLACEHOLDER = '<YOUR_PAT>'`、`resolveMcpHttpEndpointUrl`（兼容空 `publicUrl`、绝对域名、`/api` 与子路径前缀及末尾斜杠，避免双斜杠与重复 `/api`）和 `buildMcpHttpClientConfig`（通用 Streamable HTTP `mcpServers` JSON，仅含 `<YOUR_PAT>` 占位符）。
    - [MCPHTTPGuideDialog.vue](../../../web/src/views/auth/components/MCPHTTPGuideDialog.vue) / [MCPHTTPGuideDialog.test.ts](../../../web/src/views/auth/components/MCPHTTPGuideDialog.test.ts)：基于共享 `AppDialog` / `AppBadge` / `AppLoadingState`；URL 与 JSON 代码块使用 `app-code-content`（12px 等宽），其余正文与错误/提示均为 `text-sm`；打开时拉取最新状态，具备独立 `loading`/`loadError`/`config`/`copiedTarget` 状态与 `AbortController` + 序号竞态保护；启用态展示地址、占位符配置与复制按钮及 HTTPS/PAT/会话注意事项，禁用态清晰提示设置 `mcp.http.enabled: true` 或 `POMELO_ORBIT_MCP__HTTP__ENABLED=true` 并重启。
    - [MCPAccessTokensPage.vue](../../../web/src/views/auth/MCPAccessTokensPage.vue)：保持单行 `<AppToolbar class="app-toolbar-simple">`，右侧在「创建令牌」前新增「HTTP MCP 接入」次按钮打开页内弹窗（独立状态隔离）。
    - [zh-CN.ts](../../../web/src/i18n/locales/zh-CN.ts)、[en-US.ts](../../../web/src/i18n/locales/en-US.ts)：补充 `mcpAccessTokens.httpGuide` 中英文文案（`notePat` 使用 `{placeholder}` 插值消除 `vue-i18n` HTML 警告）。
  - 偏差说明：
    - 因 `authhandler.New(...)` 增加 `mcpHTTPEnabled bool` 参数，同步更新了同包既有测试 `internal/api/http/handler/auth/google_test.go` 第 56 行（1 行参数同步，无新增兼容层）。
    - `auth.httpGuide` 的 `notePat` 将 `<YOUR_PAT>` 改为 `{placeholder}` 插值并由组件传入 `MCP_PAT_PLACEHOLDER`，消除 `intlify` 对 HTML 标签的警告。
- 检查结果：
  - `task proto`：通过（仅变更 `proto/orbit/v1/auth/auth.proto`、`internal/gen/proto/orbit/v1/auth/auth.pb.go`、`web/src/gen/proto/orbit/v1/auth/auth.ts`）。
  - `go test -count=1 ./internal/api/http/handler/auth/... ./internal/api/http/routes/...`：通过（`handler/auth` 1.125s、`routes` 0.255s）。
  - `./bin/golangci-lint fmt --diff ./internal/api/http/handler/auth/... ./internal/api/http/routes/... && ./bin/golangci-lint run ./internal/api/http/handler/auth/... ./internal/api/http/routes/...`：通过（`0 issues.`）。
  - `web` 全量门禁（首次）：`corepack pnpm lint:fix`、`corepack pnpm typecheck`、`corepack pnpm test`（132 files / 444 tests）均通过，发现 `intlify` 对 `notePat` 的 HTML 警告及 4 个文件 Prettier 提示。
  - 修复警告与格式化后复验（`web/`）：对 4 个文件运行 `prettier --write` 后，`corepack pnpm lint:fix`、`corepack pnpm typecheck`、`vitest run --reporter=default --silent=false --no-color`（4 files / 15 tests，零警告）、受影响 9 个文件 `prettier --check` 均通过，`git diff --check` 通过。
  - `task check`（全仓）：未运行（与并行 `T8` 隔离，留待 `T9` 全仓验收统一执行）。
- 风险与阻塞：
  - T01 本身无阻塞；浏览器实机渲染/剪贴板交互未在本次单测阶段验证（已用 Vitest 轻量单测覆盖启用/禁用/错误重试/复制失败边界，符合 `testing-policy` 规范）。
