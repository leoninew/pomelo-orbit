# Intent / 意图：HTTP MCP 控制台接入指引与运维可观测性增强（阶段 2）

最后修改时间: 2026-12-24 20:53:00

## Review status / 审查状态

Accepted

## Background and goals / 背景与目标

- **前置依赖与现状**：
  - 本意图依赖阶段 1 [20261224-http-mcp-transport.md](./20261224-http-mcp-transport.md) 验收完成（此时 `/api/mcp` 与本地 stdio 均通过 `mcp.http.enabled` / `mcp.stdio.enabled` 控制且默认均开启，并复用现有 PAT）。
  - 阶段 1 仅完成核心后端接入与手册说明，但实际运维与多客户端接入仍存在两类体验与可靠性缺口：
    1. **客户端配置门槛**：用户在 Web「系统管理 → 访问令牌」创建 PAT 后，仍需自行翻文档拼装 `/api/mcp` 完整 URL 与 `Authorization: Bearer` 客户端配置片段，也无法在令牌页直观判断当前实例是否已启用 HTTP MCP。
    2. **远程运行可观测性与长等待反代稳定性**：阶段 1 已跳过 `/api/mcp` 的原始 HTTP 请求/响应体日志以防泄密，但需要统一、脱敏的 MCP 结构化调用审计日志（区分 `http` / `stdio` / `inmemory`）；此外 `orbit_wait_deployment` 与 `orbit_wait_pipeline_run` 等待时长可达 300s–1800s，经过 Traefik/Nginx/Cloudflare 等反向代理时若 SSE 响应流长期无字节输出，容易被 60s–100s 空闲超时中断。
- **目标**：
  - 在「系统管理 → 访问令牌」页提供轻量的 **HTTP MCP 接入指引**（展示当前实例启用状态、规范 `/api/mcp` 端点 URL 与主流客户端配置片段一键复制），不暴露任何敏感系统配置，也不影响原有令牌列表与创建/撤销交互。
  - 在 MCP 层补齐统一的脱敏结构化调用审计日志，并为 `orbit_wait_deployment` / `orbit_wait_pipeline_run` 补充适配反向代理的 SSE 保活与进度通知能力。
- **原则**：
  - 仅做纯增量增强，不破坏阶段 1 已验收的 `/api/mcp` 协议与鉴权边界；
  - 严禁在前端接入指引、HTTP 接口或结构化日志中输出明文 PAT、请求入参正文或工具返回正文；
  - 本阶段仍不扩展 PAT 的细粒度权限模型（如每令牌只读/固定项目限制）或引入 OAuth 2.1。

## Scope / 范围

- **纳入本轮（阶段 2）**：
  - **只读接入状态接口与控制台指引（后端 + 前端）**：
    - 新增已认证单数接口 `GET /api/auth/mcp-http-config`（对应 `proto/orbit/v1/auth/auth.proto` 中 `MCPHTTPConfigResp { bool enabled = 1; string endpoint_path = 2; }`），仅对已登录用户返回当前实例是否启用 HTTP MCP 以及端点路径（启用时为 `"/api/mcp"`，关闭时为 `""`），避免未认证探测。
    - 更新 `web/src/api/auth/auth.ts` 与 `web/src/views/auth/MCPAccessTokensPage.vue`：保持列表页单行 `<AppToolbar class="app-toolbar-simple">` 风格，在工具条新增「接入指引」按钮打开页内 `AppDialog`（展示 HTTP MCP 开启状态、由 `publicUrl` 或当前 origin 拼出的 `/api/mcp` 完整地址、占位符形式的 `Authorization: Bearer <YOUR_PAT>` 客户端配置片段与复制按钮；未启用时明确提示需在系统配置中将 `mcp.http.enabled` 设为 `true` 并重启服务）。
    - 同步更新中英文文案与前端轻量单测。
  - **统一脱敏审计日志与长等待 SSE 反代保活（后端）**：
    - 在 `internal/api/mcp/orbit` 统一记录每次 MCP 工具调用完成/失败的结构化日志（`transport`、`user_id`、`project_id`、`tool`、`duration_ms`、`outcome`、`code`），严格排除参数正文、返回正文与令牌内容。
    - 针对 `orbit_wait_deployment` / `orbit_wait_pipeline_run`：
      - 当客户端提供 MCP `_meta.progressToken` 时，在等待期间周期性通过 `ServerSession.NotifyProgress` 发送进度通知；
      - 在 HTTP MCP SSE 响应流上增加并发安全的周期性 SSE 注释保活帧（`: keepalive\n\n` + `Flush()`，默认间隔如 25s），仅对 `text/event-stream` 响应生效，防止经过反代的长等待连接被空闲超时切断，并在请求结束或客户端断连时立即退出保活协程。
  - **文档与全量前后端验证**：
    - 同步更新 `docs/handbook/reference/mcp.md`、`docs/handbook/guides/access-tokens.md`；
    - 运行 Go 与前端全量质量门禁并沉淀 `docs/verification/20261224-http-mcp-console-and-ops.md`。
- **不在本轮**：
  - 不修改数据库 Schema 或 PAT 权限模型；
  - 不在前端自动把某条真实明文 PAT 填进公开剪贴板模板（复制模板统一使用 `<YOUR_PAT>` 占位符，由用户从令牌行显式复制）；
  - 不引入 OAuth 2.1 或浏览器免令牌授权流程；
  - 不增加长连接超时配置泛化开关（先保持合理固定默认保活周期，避免配置膨胀）。

## Acceptance criteria / 验收标准

- A01（接入状态接口与鉴权）：`GET /api/auth/mcp-http-config` 拒绝未认证请求（`401`）；已认证请求在 `mcp.http.enabled=false` 时返回 `{enabled: false, endpoint_path: ""}`，在 `mcp.http.enabled=true` 时返回 `{enabled: true, endpoint_path: "/api/mcp"}`，不暴露 `session_timeout` 以外或任何敏感配置。
- A02（控制台接入指引 UI）：`MCPAccessTokensPage.vue` 保持单行工具条风格，提供页内「接入指引」弹窗；启用态展示完整 `/api/mcp` URL 与使用 `<YOUR_PAT>` 占位符的配置片段且可复制；禁用态清晰提示开启方式；前端新增轻量单测验证启用/禁用态渲染与 URL 拼装规则。
- A03（统一脱敏审计日志）：`http`、`stdio`、`inmemory` 三类传输的 MCP 工具调用均记录包含 `transport`、`user_id`、`project_id`、`tool`、`duration_ms`、`code` 的结构化日志，单测确认日志不含工具参数正文、返回值正文或 PAT 原值。
- A04（长等待反代 SSE 保活与无泄漏）：在 HTTP MCP SSE 流上进行耗时等待调用时，服务端按周期发出并发安全的 `: keepalive\n\n` 注释帧（且客户端提供 `progressToken` 时收到 `notifications/progress`），客户端断连或调用返回后保活协程正常退出、无写入竞态或泄漏。
- A05（质量门禁与文档）：活文档同步更新；后端 `go test -count=1 ./cmd/... ./internal/... ./sql`、`task check`、前端 `corepack pnpm lint:fix` / `corepack pnpm typecheck` / `corepack pnpm test` 与 `git diff --check` 全部通过。

## Workload and decomposition / 工作量与拆分

- 本 Flow（阶段 2，`20261224-http-mcp-console-and-ops`，频道父任务 `T2`）在阶段 1（`T6`）验收后启动，按互不冲突的可写文件边界拆为 3 个子任务：
  - **`T01`（频道 `T7`，依赖阶段 1 `T6`）**：`GET /api/auth/mcp-http-config` Proto/HTTP 接口与前端 `MCPAccessTokensPage.vue` 接入指引弹窗、文案及轻量单测，覆盖 `A01`、`A02`。
  - **`T02`（频道 `T8`，依赖阶段 1 `T6`，可与 `T01` 并行）**：MCP 统一结构化脱敏审计日志与长等待工具 SSE 保活/进度通知及单测，覆盖 `A03`、`A04`。
  - **`T03`（频道 `T9`，依赖 `T7`、`T8`）**：更新手册文档、跨端真实 diff 审查、全量前后端门禁验收并沉淀 `docs/verification/20261224-http-mcp-console-and-ops.md`，覆盖 `A01`–`A05`。

## Questions and decisions / 未决问题与决定

- **已沿用阶段 1 确认决定（来源：Conflua 频道 `0SKMSKE8R05BC` 消息 `#7`、`#9`、`#10`）**：
  - 端点路径固定 `/api/mcp`，`mcp.http.enabled` 与 `mcp.stdio.enabled` 默认均为 `true`（均支持按需显式关闭），直接复用现有 PAT。
- **已确定细化决策（随用户 `#23` 授权进入实施由主责锁定）**：
  1. 「接入指引」弹窗提供通用 Streamable HTTP JSON 配置片段（含完整 `url` 与 `Authorization: Bearer <YOUR_PAT>`，占位符绝不回填明文 PAT）及关键注意事项（HTTPS、`Mcp-Session-Id` 会话隔离、禁用态提示）。
  2. 传输层 SSE 注释保活与协议层 `NotifyProgress` 周期默认均为 `25s`（低于常见 60s 反代空闲超时的一半，单测支持注入更短周期）。
  3. 阶段 2 `T03` 文档收尾时一并修订阶段 1 验收遗留的 2 处零星旧措辞：`docs/handbook/concepts/core-model.md`（L46）与 `docs/handbook/operations/secrets.md`（L8）。

## Risks and review / 风险与审查记录

- **风险与关注点**：
  - SSE 注释保活与 `go-sdk` 的 `StreamableServerTransport` 并发写入同一个 `http.ResponseWriter` 时，必须通过互斥锁封装 `Write` / `Flush` 并仅在 `WriteHeader` 确认响应类型为 `text/event-stream` 且请求未结束前写入，严禁在响应结束后或非 SSE（如 `401`/`400`/`application/json`）响应中写入任何字节。
  - 若前端独立部署并通过 `window.__CONFIG__.publicUrl`（`server.public_url`）指向单独 API 域名，端点 URL 必须优先基于 `publicUrl` 拼装而非写死 `window.location.origin`。
- **审查与授权记录**：
  - 拆解来源：Conflua 频道 `0SKMSKE8R05BC` 消息 `#7`。
  - 阶段 2 实施授权：Conflua 频道 `0SKMSKE8R05BC` 消息 `#23`（阶段 1 已提交于 `develop` @ `e0f131c3`，正式启动阶段 2）。
  - 关联频道任务：父任务 `T2`，子任务 `T7`（`T01`）、`T8`（`T02`）、`T9`（`T03`）。
  - 当前状态为 `Accepted`，进入阶段 2 实施。
