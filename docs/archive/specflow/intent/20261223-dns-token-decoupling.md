# Intent / 意图：Cloudflare DNS API Token 归属解耦与统一接入（阶段 2）

最后修改时间: 2026-12-23 16:57:00

## Review status / 审查状态

Accepted

## Background and goals / 背景与目标

- **现状与前置（承接阶段 1 [20261223-dns-domain-management.md](./20261223-dns-domain-management.md)）**：
  - 当前项目级 `Cloudflare DNS API Token` 寄生在 `gateway_config.dns_api_token` 中，并与网关「自定义 Route 证书」的 `acme_profile` 强耦合：
    - 仅当 `acme_profile` 为 `dns` 或 `http-dns` 时才允许保存 Token，项目若仅需 DNS 解析（不使用 DNS-01 证书）被迫开启网关 DNS ACME 并填写 `acme_email`；
    - 一旦在网关将 `acme_profile` 切回 `http` 或未启用，`normalizeGatewayCertificateConfig` 会直接清空 `dns_api_token`，导致 `/dns` 与域名管理同步失效。
  - 全仓共有 6 处依赖该字段：`gateway_config` 持久化、`dnssvc.Service`、Gateway 部署渲染（注入 Traefik `CF_DNS_API_TOKEN`）、自定义 Route（`DNS01Available` 判定）、项目初始化（`gateway.dns_api_token` 默认值）以及项目移交（导出/校验/导入加密 Token）。
- **目标**：
  - 建立 **「DNS 拥有凭据，Gateway 消费凭据」** 的清晰所有权模型：将 Cloudflare DNS API Token 从 `gateway_config` 上收为独立的项目级 DNS 接入配置，在「域名管理」页通过**页内模态窗**统一完成配置、更换与清空。
  - 网关「自定义 Route 证书」不再录入或清空 Token，仅管理 `acme_profile` 与 `acme_email`，并只读展示当前项目 Cloudflare DNS Token 的配置状态与快捷跳转链接；当选择 `dns` / `http-dns` 时校验项目 DNS 凭据已配置，部署网关时实时读取该凭据注入 `CF_DNS_API_TOKEN`。
- **原则**：
  - 直接落地新归属模型，通过正向迁移搬迁存量加密 Token 并移除 `gateway_config` 中的旧字段，不保留新旧双轨读取或双写兼容层；
  - 延续 Fernet 静态加密、响应/日志脱敏及“配置变更后需显式重新部署网关生效”的既有安全与运维契约。

## Scope / 范围

- **纳入本轮**：
  - **数据存储与正向迁移（SQLite / MySQL / PostgreSQL）**：
    - 新增项目级 DNS 接入配置表（如 `project_dns_config`，含 `project_id` 主键/外键、`provider` 当前仅支持 `cloudflare`、Fernet 加密存储的 `api_token` 及时间戳）；
    - 编写三库正向迁移：将存量非空 `gateway_config.dns_api_token` 密文搬迁至项目级 DNS 配置表，并移除 `gateway_config.dns_api_token` 列（同步更新 `sql/schema/mysql.sql`、`sql/query/` 与 SQLC 仓储，清理 `secrets_backfill` 对旧列的引用或按新表收敛）。
  - **DNS 接入配置用例与契约（HTTP / MCP）**：
    - 提供项目级 DNS 接入状态查询与更新/清空接口（响应仅返回 `configured` / `has_token` 等布尔状态，绝不回传明文 Token）；
    - 清空 Token 前校验当前项目网关未处于 `dns` / `http-dns` ACME profile，若仍在使用则明确拦截提示先调整网关 ACME profile；
    - 保留 `dnssvc.Service` 改读项目级 DNS 凭据（不再读取 `gateway_config`），同步检查 MCP/CLI 报错文案与引导口径。
  - **全链路消费切换（Gateway / Deployment / Route / 项目初始化 / 项目移交）**：
    - `gateway` 用例/Proto/HTTP/MCP：移除 `GatewayUpdateReq.dns_api_token` 写入字段与切换 `acme_profile` 清空 Token 的副作用；启用 `dns`/`http-dns` 时校验项目级 DNS 凭据非空；响应中只读反映当前项目 DNS 凭据是否已配置。
    - `deployment`（`gateway_enrichment.go` / `deployment_execution.go`）：部署网关且 `acme_profile` 为 `dns`/`http-dns` 时实时读取项目级 DNS 凭据注入 `CF_DNS_API_TOKEN`，凭据不落入 `options_json` 快照。
    - `route`（`service.go`）：`DNS01Available` 改为基于 `gatewaySupportsDNS01(acme_profile) && projectDNSTokenConfigured` 判定。
    - `project_initialization` 与 `project_handover`：适配默认 DNS Token 初始化写入项目级 DNS 配置以及项目移交包对项目级 DNS 凭据（与可用域名白名单）的导出、校验与导入。
  - **前端域名管理模态窗与相关页面适配（`web/src`）**：
    - 域名管理页新增「Cloudflare 接入 / API Token」状态区与**页内模态窗**，支持配置、更换（留空不改或显式清空）Token；当网关当前启用了 `dns`/`http-dns` 且用户更换了 Token 时，保存后提示用户重新部署网关以刷新 Traefik 容器中的 `CF_DNS_API_TOKEN`。
    - `/dns` 未配置 Token 空态引导链接改指向「域名管理」页（不再导向 `/gateway`）。
    - `GatewayDetail.vue` 与 `GatewayConfigEditDialogs.vue` 移除 Token 输入框，改为只读展示配置状态并提供「前往域名管理配置」链接；`ProjectInitializationPage.vue` / `InitializationStepGateway.vue` 同步适配。
    - 同步更新 `docs/handbook/guides/{dns,gateway,certificates}.md`、`docs/README.md` 及 CLI/MCP 文档与前后端轻量单测。
- **不在本轮**：
  - 不接入除 Cloudflare 外的其他 DNS 提供商（仅通过 `provider='cloudflare'` 保持模型干净，不提前实现多解析商抽象壳子）。
  - 不改变 Traefik ACME 证书签发机制、不自动触发网关重新部署。
  - 不修改已执行的历史数据库迁移。

## Acceptance criteria / 验收标准

- A01（数据迁移与静态加密）：三库正向迁移无损搬迁存量 `gateway_config.dns_api_token` 至项目级 DNS 配置表并移除旧列；Token 持续使用 Fernet 加密落库，API、MCP、日志与部署快照均不泄露明文 Token。
- A02（域名管理模态窗与安全约束）：域名管理页可通过页内模态窗配置、更换与清空 Cloudflare DNS API Token；未开启网关 ACME 的项目可独立配置 Token 使用域名管理与 `/dns`；当网关处于 `dns`/`http-dns` 时清空 Token 被明确拦截；更换 Token 后给出显式重新部署网关提示。
- A03（网关证书卡片解耦）：网关「自定义 Route 证书」卡片不再提供 Token 输入框，改为只读展示当前项目 DNS Token 状态与跳转域名管理链接；网关启用 `dns`/`http-dns` 校验项目 DNS Token 存在；网关切回 `http` 或未启用不再清空项目 DNS Token，`/dns` 持续可用。
- A04（全链路消费一致）：Gateway 部署实时读取项目级 DNS Token 注入 `CF_DNS_API_TOKEN`；自定义 Route `DNS01Available` 判定准确；项目初始化默认 Token 与项目移交导出/校验/导入全部基于新归属正常工作。
- A05（前端引导统一）：`/dns` 未配置 Token 时空态引导跳转至域名管理页配置；中英文文案无遗漏或旧引导残留。
- A06（质量门禁与文档）：补齐迁移测试与前后端轻量单测，更新活文档；通过 `task check`、`go test -count=1 ./cmd/... ./internal/... ./sql`、前端 `corepack pnpm lint:fix` / `corepack pnpm typecheck` / Vitest 与 `git diff --check`。

## Workload and decomposition / 工作量与拆分

- 前置依赖：需在阶段 1（[20261223-dns-domain-management.md](./20261223-dns-domain-management.md)，频道任务 `T5`）验收完成后推进。
- 涉及三库迁移、项目级 DNS 凭据读写、跨 5 个后端业务域的消费切换与多页前端适配，按写入边界拆分为 4 个子任务（已在 Conflua 频道 `0S9AKJ92KZZFR` 流程页签登记，父任务 **`T7`**，依赖 `T5`）：
  - **`T01`（频道 `T10`，依赖阶段 1 `T9`）**：项目级 DNS 凭据表三库正向迁移（搬迁存量 Token 并移除旧列）、加密仓储、Token 配置/更换/清空用例与 Proto/HTTP/MCP 契约及单测（对应 `A01`、`A02`）。
  - **`T02`（频道 `T11`，依赖 `T10`）**：Gateway、Deployment、Route、项目初始化、项目移交与 MCP/CLI 全链路切换为消费项目级 DNS 凭据及单测（对应 `A02`、`A03`、`A04`）。
  - **`T03`（频道 `T12`，依赖 `T11`）**：前端域名管理页 Token 状态区与页内模态窗、`/dns` 空态引导切换、网关详情/弹窗与项目初始化页适配、中英文文案及前端轻量单测（对应 `A02`、`A03`、`A05`）。
  - **`T04`（频道 `T13`，依赖 `T12`）**：更新活文档、跨端真实 diff 与迁移审查、运行全量质量门禁并沉淀 `docs/verification/20261223-dns-token-decoupling.md`（对应 `A01`–`A06`）。
- 待阶段 1 验收完成且本意图审定（`Accepted`）后再进入 `Plan` 阶段细化实现计划。

## Questions and decisions / 未决问题与决定

- **已明确方向（来源：Conflua 频道 `0S9AKJ92KZZFR` 消息 `#5`、`#6`、`#11`）**：
  - 采用「DNS 拥有凭据、Gateway 消费凭据」模型，作为独立阶段 2 在阶段 1 完成后推进。
  - 在域名管理页内部使用模态窗完成 Cloudflare DNS API Token 管理，不再于网关卡片重复录入。
- **已确认工程决定（授权推进：Conflua 频道 `0S9AKJ92KZZFR` 消息 `#27`，基线 `5e5c55e5`）**：
  1. **项目初始化阶段的 Token 体验**：保留在项目初始化「准备网关」步骤选 `dns` / `http-dns` 时直接录入初始 Token 或勾选使用全局默认 `gateway.dns_api_token` 的快捷能力，底层直接加密写入 `project_dns_config`（与创建网关同事务原子提交），不再写入 `gateway_config`。
  2. **项目移交（`project_handover`）覆盖范围**：移交包新增顶层 `dns` 节，导出与导入一并包含项目级加密 Cloudflare DNS API Token 及阶段 1 的可用域名白名单（`zones`）；移除 `GatewayDefinition.EncryptedDNSApiToken` / `GatewayConfig.DNSApiToken` 旧结构，导入时先恢复项目 DNS 配置再创建网关与路由。
  3. **域名管理页模态窗保存 Token 校验方式**：保存前校验非空、长度上限（`<= 4096`）与无换行符后即加密落库，不阻断于外部网络校验；弹窗关闭后页面自动刷新域名列表，若 Token 无效/失权即时展示 `dns_permission_denied`。

## Risks and review / 风险与审查记录

- **风险与关注点**：
  - 涉及移除 `gateway_config.dns_api_token` 列与存量数据搬迁，需确保 SQLite / MySQL / PostgreSQL 三库迁移在已有数据与空库场景下均可安全执行并通过迁移单测。
  - 更换 Cloudflare Token 后不会自动重启正在运行的 Traefik 容器，须在界面提示用户重新部署网关，避免证书自动续期仍使用旧环境变量。
  - 更换为不同账号/权限范围的 Token 后，已勾选的可用域名白名单可能出现失效项，需衔接阶段 1 的失效标记与清理能力。
- **记录与来源**：
  - 需求提出与分阶段规划：Conflua 频道 `0S9AKJ92KZZFR` 消息 `#2`、`#5`、`#6`、`#11`。
  - 推进授权：Conflua 频道 `0S9AKJ92KZZFR` 消息 `#27`（阶段 1 提交 `5e5c55e5` 后授权推进阶段 2，复用空闲成员 `DNS开发` 实施）。
  - 关联频道任务：父任务 `T7`（依赖 `T5`），子任务 `T10`（`T01`）、`T11`（`T02`）、`T12`（`T03`）、`T13`（`T04`）。
