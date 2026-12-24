# Intent / 意图：引入基于 HTTP 的 MCP 传输层（阶段 1：核心后端）

最后修改时间: 2026-12-24 20:28:00

## Review status / 审查状态

Accepted

## Background and goals / 背景与目标

- **现状（基线 `develop` @ `50150413`）**：
  - 当前 Pomelo Orbit 的 MCP 核心（`internal/api/mcp/orbit`）仅通过两个传输入口暴露：
    1. Web AI 助手进程内内存传输（`mcp.NewInMemoryTransports()`，固定当前项目作用域）；
    2. 本地 stdio 子进程（`pomelo-orbit mcp`，读取 `POMELO_ORBIT_MCP__ACCESS_TOKEN` 并通过 `AuthService.AuthenticateMCPAccessToken` 校验个人 PAT）。
  - 本地 stdio 要求运行 Agent 的机器直接持有 `pomelo-orbit` 二进制、配置目录、数据库连接（`database.url`）与主 Fernet 密钥（`jwt.secret_key`），且容易因客户端与服务端的 `orbit.node_id`、工作区或 Docker 挂载不一致导致执行偏差。
- **目标**：
  - 在 Orbit HTTP 服务（`pomelo-orbit serve`）中引入基于 **MCP Streamable HTTP** 协议的远程接入端点 **`/api/mcp`**，新增独立开关配置 **`mcp.http.enabled`** 与 **`mcp.stdio.enabled`**，两者**默认均为 `true`**（开箱即用，且均支持按需显式关闭）。
  - 直接复用现有个人访问令牌（PAT，通过 `Authorization: Bearer <PAT>` 鉴权），让外部与远程 Agent 客户端仅凭 URL 和个人 PAT 即可调用完整 Orbit MCP 工具集，彻底避免在客户端机器暴露数据库凭据与主 Fernet 密钥。
  - 保留本地 `pomelo-orbit mcp`（stdio）入口与 Web AI 助手内存通道不变，三者共享同一套 `internal/api/mcp/orbit` 工具契约。
- **原则**：
  - 直接落地当前设计，不添加旧版浏览器 OAuth 回调/Token 文件或无鉴权兜底；
  - 严格隔离认证边界：`/api/mcp` 只接受 MCP PAT、不接受 Web JWT；其他 `/api/*` 路由继续只接受 Web JWT、不接受 MCP PAT；
  - 阶段 1 专注核心后端传输层、安全边界与手册更新，不改动数据库 Schema、Proto 契约或前端界面（控制台接入指引与结构化审计/SSE 保活归入阶段 2 [20261224-http-mcp-console-and-ops.md](./20261224-http-mcp-console-and-ops.md)）。

## Scope / 范围

- **纳入本轮（阶段 1）**：
  - **集中配置与校验（`internal/config`、`configs/config.yaml`、`.env.example`、`internal/bootstrap/app.go`）**：
    - 在 `MCPConfig` 下新增 `Stdio` 与 `HTTP` 子配置：`mcp.stdio.enabled`（布尔，默认 `true`）、`mcp.http.enabled`（布尔，默认 `true`）与 `mcp.http.session_timeout`（时长，默认 `30m`，必须为正值）；保持 `mcp.access_token` 及系统设置自动发现（`mcp__stdio__enabled`、`mcp__http__enabled`、`mcp__http__session_timeout` / `POMELO_ORBIT_MCP__STDIO__*`、`POMELO_ORBIT_MCP__HTTP__*`）一致。
    - 当 `mcp.stdio.enabled` 设为 `false` 时，`pomelo-orbit mcp`（`App.RunMCP`）在打开数据库前快速失败并向 `stderr` 输出清晰错误退出（不影响 `serve`/`worker`/`cli` 或 Web AI 助手）。
  - **Streamable HTTP 适配器与安全边界（`internal/api/mcp/orbit`）**：
    - 基于仓库既有 `github.com/modelcontextprotocol/go-sdk v1.7.0` 的 `mcp.NewStreamableHTTPHandler` 实现有状态会话（`Mcp-Session-Id`），每个新建会话对应独立的 `*mcp.Server` 实例，自然保持 `orbit_select_project` 等会话内项目状态隔离。
    - 每次 HTTP 请求（`POST`/`GET`/`DELETE`）在传输边界实时校验 `Authorization: Bearer <PAT>`：缺失/无效/过期/已撤销/用户禁用返回 `401 Unauthorized`（附 `WWW-Authenticate: Bearer`）；数据库不可用返回 `503 Service Unavailable`（不泄露底层 DSN）。
    - 将通过校验的用户 ID 绑定到 MCP 会话，后续携带 `Mcp-Session-Id` 的请求须匹配会话归属用户，跨用户复用返回 `403 Forbidden`；空闲会话按 `mcp.http.session_timeout` 自动关闭回收。
    - 保留请求体上限（默认 4 MiB）、断连取消传播，并实现兼顾本机直连 DNS Rebinding 防护与同机反向代理（允许 loopback 及匹配 `server.public_url` 的 Host）的 Host / Origin 防护策略。
  - **HTTP 路由、中间件与装配（`internal/api/http`、`internal/bootstrap`）**：
    - 仅当 `mcp.http.enabled == true` 时在 Gin 挂载 `GET`/`POST`/`DELETE /api/mcp`；关闭时完全不注册，请求 `/api/mcp` 走 `/api` 命名空间 `404 Not Found`（不被静态站点 fallback 劫持）。
    - `internal/api/http/middleware/logging.go` 跳过 `/api/mcp` 的请求体与响应体日志采集，防止环境变量、证书 PEM、Compose 预览或部署日志进入 HTTP 访问日志。
    - `internal/api/http/middleware/cors.go` 在配置了 `cors_allowed_origins` 时兼容 MCP 协议头（允许 `Mcp-Session-Id`、`MCP-Protocol-Version`、`Last-Event-ID`，暴露 `Mcp-Session-Id`）。
    - `internal/bootstrap/http.go` 复用 `serve` 进程已有 `applicationServices` 装配 `/api/mcp`，不改变 `DialogueService` 内存传输与 `RunMCP` stdio 入口。
  - **测试与活文档**：
    - 补齐配置校验、HTTP MCP 端到端会话与安全单测、路由开关与日志/CORS 中间件单测；
    - 更新 `docs/handbook/reference/mcp.md`、`docs/handbook/operations/configuration.md`、`docs/handbook/guides/access-tokens.md`、`docs/handbook/operations/troubleshooting.md`、`docs/README.md`。
- **不在本轮**：
  - 不修改数据库 Schema 或新增迁移；不改变 PAT 存储、加密、创建或撤销接口；
  - 不为 PAT 新增每令牌只读/固定项目/工具集权限字段；
  - 不引入 OAuth 2.1 / Protected Resource Metadata / Dynamic Client Registration；
  - 不修改 Web 前端页面（控制台接入指引与配置复制留待阶段 2）；
  - 不改造长等待工具（`orbit_wait_deployment`/`orbit_wait_pipeline_run`）的 SSE 心跳机制及统一审计日志字段（留待阶段 2）；
  - 不下线或改动本地 `pomelo-orbit mcp`（stdio）与 Web AI 助手内存通道。

## Acceptance criteria / 验收标准

- A01（双开关与配置校验）：默认配置下 `mcp.http.enabled` 为 `true`、`mcp.stdio.enabled` 为 `true`、`mcp.http.session_timeout` 为 `30m`；非法时长（`<= 0` 或无法解析）在启动配置校验阶段失败退出；`mcp.stdio.enabled: false` 时 `pomelo-orbit mcp` 快速失败退出且不输出到 `stdout`；`mcp.http.enabled: false` 时请求 `/api/mcp` 返回标准 API `404`（不返回 SPA 页面）；`mcp.http.enabled: true` 时正常挂载 `GET`/`POST`/`DELETE /api/mcp`，不允许的方法返回 `405` 与 `Allow` 头。
- A02（PAT 认证与边界隔离）：`/api/mcp` 每次 HTTP 请求均校验 `Authorization: Bearer <PAT>`；缺失、格式错误、篡改、过期、已撤销、所属用户禁用或误传 Web JWT 均返回 `401`（带 `WWW-Authenticate: Bearer`）；数据库不可用返回 `503` 且不泄露底层连接串；普通 `/api/*` 路由继续拒绝 PAT。
- A03（会话隔离与安全防护）：使用真实 `httptest.Server` + `mcp.StreamableClientTransport` 可完成 `initialize`、`tools/list`、`orbit_list_projects`、`orbit_select_project`、`orbit_get_current_project` 与 `DELETE` 关闭会话；两个并发会话（同用户或不同用户）的 `projectScope` 互不串联；不同用户携带他人 `Mcp-Session-Id` 被拒绝（`403`）；PAT 撤销或过期后同一会话的下一次请求立即被拒绝（`401`）；空闲会话超过 `session_timeout` 自动失效（`404`）；本机非授权 Host/跨源 Origin 请求被拦截（`403`），而配置 `server.public_url` 对应的同机反代 Host 放行。
- A04（日志脱敏、CORS 与零回归）：开启 `logging.http.enabled: true` 时 `/api/mcp` 请求与响应正文不落 HTTP 访问日志，且 SSE 响应可正常刷新输出；配置 `cors_allowed_origins` 时 `/api/mcp` 预检与响应头支持 `Mcp-Session-Id`、`MCP-Protocol-Version`、`Last-Event-ID`；现有 `pomelo-orbit mcp`（stdio）与 Web AI 助手内存通道行为无回归。
- A05（质量门禁与文档）：活文档准确说明 `/api/mcp` 启用方式、HTTPS 部署前提、客户端配置与排障说明；通过 `go test -count=1 ./cmd/... ./internal/... ./sql`、`task check` 与 `git diff --check`。

## Workload and decomposition / 工作量与拆分

- 引入 HTTP MCP 按「后端核心可用闭环」与「控制台体验及运维可观测性」拆分为两份独立 Flow，降低单次变更半径：
  - **本 Flow（阶段 1，`20261224-http-mcp-transport`，频道父任务 `T1`）** 聚焦纯 Go 后端与手册，按不重叠的可写文件边界拆为 4 个子任务：
    - **`T01`（频道 `T3`，无前置）**：配置项与校验（`internal/config`、`configs/config.yaml`、`.env.example`），覆盖 `A01`。
    - **`T02`（频道 `T4`，无前置，可与 `T01` 并行）**：Streamable HTTP 适配器、PAT 鉴权、会话归属校验、Host/Origin 防护与传输单测（`internal/api/mcp/orbit/http*.go`），覆盖 `A02`、`A03`。
    - **`T03`（频道 `T5`，依赖 `T01`、`T02`）**：Gin `/api/mcp` 按开关挂载、`bootstrap/http.go` 装配、`logging.go`/`cors.go` 安全适配及路由中间件单测，覆盖 `A01`、`A04`。
    - **`T04`（频道 `T6`，依赖 `T03`）**：同步活文档、真实 diff 审查、运行全量门禁并沉淀 `docs/verification/20261224-http-mcp-transport.md`，覆盖 `A01`–`A05`。
  - **后续 Flow（阶段 2，`20261224-http-mcp-console-and-ops`，频道父任务 `T2`）**：在阶段 1 验收完成后推进控制台接入指引、统一 MCP 审计日志与反代长等待 SSE 保活。

## Questions and decisions / 未决问题与决定

- **已确认决定（来源：Conflua 频道 `0SKMSKE8R05BC` 消息 `#7`、`#9`、`#10`）**：
  1. 挂载路径固定为 `/api/mcp`（位于既有 `/api` 命名空间下）。
  2. 新增独立开关 `mcp.http.enabled` 与 `mcp.stdio.enabled`，**默认均开启（`true`）**，支持按需显式关闭；本地 `pomelo-orbit mcp`（stdio）继续保留。
  3. 认证直接复用现有 MCP PAT（继承令牌所有者当前权限与项目成员关系），本轮不扩展 PAT 权限模型，不引入 OAuth 2.1。
  4. 用户明确授权先推进阶段 1（Flow 1）完成：按需拉起 `antigravity + gemini-helium + xhigh` 负责开发，拉起 `antigravity + gemini-4-neon + xhigh` 负责独立验收，由主责统筹协作。
- **已随 Plan 确认的技术默认值**：
  1. `mcp.http.session_timeout` 默认 `30m`（可通过 `configs/config.yaml`、环境变量 `POMELO_ORBIT_MCP__HTTP__SESSION_TIMEOUT` 或系统设置覆盖）。
  2. 同机反代兼容策略：当监听地址为 loopback 时，除 loopback Host 外自动放行与 `server.public_url` 主机匹配的 `Host` 头，防止本地 Traefik/Nginx 反代触发 SDK 403，同时保持对未知外部 Host 的 DNS Rebinding 防护。

## Risks and review / 风险与审查记录

- **风险与关注点**：
  - 现有 PAT 继承用户全部权限且默认永不过期，开放至网络后须在文档中明确要求生产环境通过 HTTPS 反代暴露，并按客户端单独签发 PAT 以便撤销。
  - 有状态会话保存在内存，Orbit 服务重启后客户端需重新 `initialize` 并再次调用 `orbit_select_project`；多副本部署需由上游负载均衡保持会话粘性。
  - 阶段 1 暂未对 `orbit_wait_deployment` / `orbit_wait_pipeline_run`（默认 300s、上限 1800s）添加 SSE 周期性心跳，经过 60s–100s 空闲超时反代时建议调小 `timeout_seconds` 或配合查询工具轮询（阶段 2 `T02` 将系统解决保活问题）。
  - 当前工作区含前一轮已验证未提交的前端改动 `web/src/views/application/components/ApplicationNodeDetails.vue`，实施阶段 1 时不得混改该文件。
- **审查与授权记录**：
  - 方案评估与三项核心决策确认：Conflua 频道 `0SKMSKE8R05BC` 消息 `#5`、`#6`、`#7`。
  - 口径更新与阶段 1 实施/验收授权：Conflua 频道 `0SKMSKE8R05BC` 消息 `#9`、`#10`（更新 `mcp.http.enabled` 与 `mcp.stdio.enabled` 默认均为 `true`，授权推进阶段 1 完成）。
  - 关联频道任务：父任务 `T1`，子任务 `T3`（`T01`）、`T4`（`T02`）、`T5`（`T03`）、`T6`（`T04`）。
  - 当前状态为 `Accepted`，进入阶段 1 实施。
