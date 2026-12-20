# Intent / 意图：Orbit 运维能力补强（MCP 故障诊断、Route StripPrefix 与本地 CLI DNS）

最后修改时间: 2026-12-18 16:46:00

## Review status / 审查状态

Accepted

## Background and goals / 背景与目标

- **来源与现实痛点**（在 2026-12-18 真实 EasyTier 组网治理、`easytier-web` 上线与 Cloudflare DNS 切换过程中暴露）：
  1. **MCP 鉴权报错掩盖底层数据库不可达**：stdio MCP 进程（[internal/bootstrap/app.go](../../internal/bootstrap/app.go)）在每次工具调用前通过 `ActorAuthenticator` 查库校验令牌；[internal/api/mcp/orbit/server.go](../../internal/api/mcp/orbit/server.go) 的 `authenticationToolError` 将一切非 `KindUnauthorized` 错误统包为 `internal_error: MCP authentication is unavailable`。当远端 Postgres 因 IP 变更或网络波动断连时，调用方完全无法区分是数据库不可达还是 MCP 鉴权本身故障，只能盲猜排查。
  2. **自定义 HTTP Route 缺少路径前缀剥离（`StripPrefix`）**：[internal/infrastructure/external/traefik/route.go](../../internal/infrastructure/external/traefik/route.go) 与 [internal/application/route/usecase/sync_change.go](../../internal/application/route/usecase/sync_change.go) 仅生成 `Host` + `PathPrefix` 路由规则，不支持 Traefik `stripPrefix` 中间件。遇到单应用多端口且后端只监听根路径的场景（如 `easytier-web-embed` 同时提供 Web UI `:11211` 与 Config Server WS `:22020`），被迫拆成两个独立二级域名（`easytier.preflite.cn` + `easytier-ws.preflite.cn`），无法收敛到单域名子路径（如 `/ws`）。
  3. **本地 CLI 缺少 DNS 运维入口**：[internal/api/cli/command.go](../../internal/api/cli/command.go) 当前仅提供 `cli env` 子命令（`access` / `exec` / `forward` / `list` / `ssh`），未暴露已有的 `internal/application/dns/usecase` 能力。当常驻 MCP/Web 进程因底层切库暂时不可用时，即使本机 `.env*` 已指向新数据库、本地 CLI 可直连新库，也无法经 Orbit 管理 Cloudflare DNS，只能绕开 Orbit 手动取 Token 调外部 API。
  4. **待评估边界（Compose 宿主机网络与设备权限）**：[internal/application/deployment/usecase/compose_renderer.go](../../internal/application/deployment/usecase/compose_renderer.go) 当前不支持 `network_mode: host`、`cap_add`（如 `NET_ADMIN`）及 Linux 字符设备直通（如 `/dev/net/tun`）。该能力是否纳入 Orbit 涉及容器特权与安全边界取舍，需在意图确认阶段单独拍板。
- **产品目标**：
  - 在保持 Pomelo Orbit 清晰产品边界的前提下，补齐上述三项高收益运维短板：
    1. 让 MCP 鉴权路径准确透出数据库连接/存储不可用等底层依赖故障，不再以笼统鉴权错误误导排障；
    2. 为自定义 HTTP Route 提供可选的 `strip_prefix`（路径前缀剥离）能力，覆盖配置、Traefik 动态 YAML 发布、运行态比对与前后端/MCP 契约；
    3. 为本地 `pomelo-orbit cli` 补齐 `dns` 子命令（复用现有 `dns` 用例与权限体系），使基础设施应急变更不依赖常驻 Web/MCP 进程。

## Scope / 范围

### 1. 本轮拟交付（核心三项）
- **能力 1 — MCP 鉴权底层故障透出**：
  - 梳理 stdio MCP 与 HTTP MCP 鉴权路径（`AuthenticateMCPAccessToken` 及 `authenticationToolError`），当数据库不可达、连接超时或底层存储异常时，返回可明确区分的错误分类/诊断信息（如明确指向数据库/存储不可用，同时不泄露 DSN 口令或敏感凭据），并与真实令牌无效（`unauthorized`）清晰区分。
- **能力 2 — 自定义 HTTP Route 支持可选 `strip_prefix`**：
  - 仅在 HTTP 路由且 `path_prefix` 非根路径 `/` 时允许启用 `strip_prefix`（TCP 路由及 `path_prefix == "/"` 校验拒绝或禁用）；
  - 三库新迁移（SQLite / MySQL / PostgreSQL）为 `route` 持久化该布尔字段（不修改已执行迁移）；
  - Traefik 动态 YAML（`http.middlewares` + router `middlewares` 引用）、同步指纹/预览展示、`status_check` 运行态比对、Proto / HTTP API / MCP 工具与前端路由表单/详情全链路对齐。
- **能力 3 — 本地 CLI 新增 `dns` 子命令**：
  - 在 `pomelo-orbit cli` 下新增 `dns` 命令组（按项目代码 `--project` 选择已配 Gateway DNS Token 的项目，复用既有 `dns` 用例与成员权限校验），覆盖 Zone 列表与 A / CNAME 记录的查询、新增、更新与删除，支持人类可读表格与 `--json` 输出。

### 2. 待拍板扩展项（默认不在本轮核心内，视 Q1 决定）
- **Compose 受控支持 `network_mode: host` / `cap_add` / Linux 设备直通（`/dev/net/tun`）**：涉及宿主机权限边界扩大与多节点安全策略，默认建议暂不纳入本轮，拆至独立安全评估与变更。

### 3. 明确非目标（长期边界）
- **不把 L3 私有组网 / EasyTier 管控 / IPAM 纳入 Orbit**（由 EasyTier Web 等专用工具承担，Orbit 仅消费稳定的域名或 IP）；
- **不做宿主机 OS 级配置管理或 `systemd` 编排**（保留 `cli env exec` 作为受控逃生舱，不演进为 Ansible）；
- **不做通用 Traefik 任意自定义 Middleware 编排器**（本轮仅收敛到有明确刚需的 `strip_prefix`，避免引入复杂中间件 DSL）；
- **不修改任何已执行的数据库迁移，不添加兼容层或新旧契约并存**。

## Acceptance criteria / 验收标准

- A01 **MCP 数据库不可用诊断清晰**：当 Orbit 所连数据库不可达或超时时，MCP 工具调用返回明确的依赖/存储不可用诊断（不泄露 DSN 凭据），不再笼统提示 `MCP authentication is unavailable`；令牌无效/缺失仍准确返回 `unauthorized`；补充对应 Go 单测覆盖。
- A02 **HTTP Route `strip_prefix` 端到端闭环**：
  - 仅 HTTP 路由且 `path_prefix != "/"` 支持开启 `strip_prefix`（对 TCP 或根路径 `/` 启用返回校验错误）；
  - 同步生成的 Traefik 动态 YAML 包含对应 `stripPrefix` middleware 并挂载到 router，同步预览、路由基线指纹与 `status_check`（含 Traefik REST API 比对）正确识别 `strip_prefix` 一致与漂移；
  - Proto、HTTP API、MCP 工具与 Web 前端路由表单/详情保持契约一致，三库新迁移通过测试。
- A03 **本地 CLI `dns` 子命令可用且独立于 Web/MCP 服务**：在本地不启动 Web API / MCP 进程的情况下，通过 `task cli -- dns ...`（`pomelo-orbit cli dns`）可按 `--project` 完成 Cloudflare Zone 列表与 A/CNAME 记录的查询、创建、更新和删除（含 `--json` 输出与成员权限校验），且复用现有 `internal/application/dns/usecase` 不重复实现 Cloudflare 客户端。
- A04 **质量门禁通过**：前端 `corepack pnpm lint:fix` / `typecheck` / 轻量单测与后端 `task check` / `go test -count=1 ./cmd/... ./internal/... ./sql` 全部通过；活文档（如 `docs/handbook/guides/routes.md`、`docs/handbook/reference/cli.md` / `mcp.md`）同步更新。

## Workload and decomposition / 工作量与拆分

- 三项能力彼此耦合极低、可写文件边界清晰，建议在进入 Plan 阶段后拆分为 **3 个可独立并行与验收的子任务**：
  1. **T01（MCP 鉴权底层故障诊断）**：聚焦 `internal/api/mcp/orbit/` 与 `internal/application/auth/`，无数据库迁移、无前端改动，工作量小；
  2. **T02（本地 CLI `dns` 子命令）**：聚焦 `internal/api/cli/`、`internal/bootstrap/` 与 CLI 文档，复用现有 `internal/application/dns/usecase`（注意当前工作区存在 `dns` 相关未提交改动，实施前需先对齐基线）；
  3. **T03（HTTP Route `strip_prefix` 全链路）**：横跨三库新迁移、route 模型/用例、Traefik YAML 发布与 `status_check`、Proto/HTTP/MCP 及 Web 表单/详情，是本轮工作量最大的子任务。
- 具体文件可写范围、基线约定与实施顺序待 Intent 获 `Accepted` 后在 Plan 阶段细化。

## Questions and decisions / 未决问题与决定

以下决定均已在 Conflua 频道 `0SJJ69S9803SQ` `messageSeq: 32` 获用户确认（全部采纳推荐项）：

1. **Q1 — 本轮范围取舍（已确认）**：本轮仅纳入 **T01（MCP 数据库报错区分）+ T02（CLI `dns` 子命令）+ T03（Route `strip_prefix`）**；**Compose 宿主机网络/特权能力（`network_mode: host` / `cap_add` / `/dev/net/tun`）** 明确排除在本轮之外，如需推进单独立项评估。
2. **Q2 — CLI `dns` 命令覆盖范围（已确认）**：与 MCP 契约对齐，提供 `zones`、`records list/create/update/delete` 完整 CRUD，复用既有 `internal/application/dns/usecase`。
3. **Q3 — `strip_prefix` 边界（已确认）**：仅提供布尔开关 `strip_prefix`（对应 Traefik `stripPrefix`，`prefixes: [route.PathPrefix]`），仅在 HTTP 且 `path_prefix != "/"` 时可用，不引入 `replacePath` 等泛化中间件配置。

## Risks and review / 风险与审查记录

- **工作区基线确认**：前期 DNS 多类型过滤改动（`3b435879`）与 EasyTier 静态 IP 迁移记录（`d7d2fd2c`）已提交至 `develop`，当前基线干净（`d7d2fd2c`），可直接进入 Plan 与子任务拆分。
- **信息安全边界**：MCP 透出数据库连接故障时必须过滤/剥离包含口令的 DSN 原文，仅返回安全摘要与错误码。
- **Traefik `status_check` 兼容性**：校验 `strip_prefix` 运行态漂移时，需确认 Traefik REST API `/api/http/routers` 的 `middlewares` 字段格式，避免把带 `@file` 后缀的中间件名误判为漂移。
- **来源与授权**：2026-12-18 发起建档；Conflua 频道 `0SJJ69S9803SQ` `messageSeq: 32` 用户确认 Q1–Q3 全部采纳推荐项并指示拆分任务，本文状态更新为 `Accepted`，进入 `Plan` 与子任务方案起草阶段。
