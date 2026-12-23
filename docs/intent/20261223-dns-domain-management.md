# Intent / 意图：域名管理与 DNS 可用域名白名单（阶段 1）

最后修改时间: 2026-12-23 16:07:00

## Review status / 审查状态

Accepted

## Background and goals / 背景与目标

- **现状（基线 `develop` @ `46baf187` / `v0.374.18`）**：
  - 当前 `/p/:projectId/dns` 页面通过 `GET /api/dns/zone` 实时拉取当前项目网关 Cloudflare DNS API Token 有权访问的全部 Zone，Orbit 本地未维护项目级可用域名范围。
  - 当同一 Cloudflare 账号或 API Token 被多个项目/环境共享时，`/dns` 下拉框会暴露 Token 权限范围内的所有域名，存在跨项目误改解析记录的风险，且缺乏集中的「域名管理」视角查看托管域名与控制可用范围。
- **目标**：
  - 将网络接入的 DNS 体验梳理为 **「域名管理」** 与 **「DNS 解析」** 两个页面，但**不在左侧导航新增菜单项**，而是从 `/dns` 工具栏「新增解析」右侧按钮及无可用域名时的空态链接进入域名管理子页。
  - 域名管理页展示当前 Token 下 Cloudflare 托管的域名列表，支持跳入 Cloudflare 控制台执行新增/修改/删除等域名级操作，并在 Orbit 内通过勾选决定哪些域名可用于当前项目的 DNS 解析。
  - `/dns` 页面与后端 DNS 用例仅加载并允许操作当前项目已勾选的可用域名；当项目尚未勾选任何可用域名时，`/dns` 列表展示空数据并给出跳转至域名管理页勾选的明确链接。
- **原则**：
  - 直接落地项目级白名单语义，不添加“白名单为空则默认全部开放”的隐式兼容兜底；
  - 阶段 1 暂不改变 `gateway_config.dns_api_token` 的存储归属与网关证书配置链路（Token 归属解耦留待阶段 2 [20261223-dns-token-decoupling.md](./20261223-dns-token-decoupling.md)）。

## Scope / 范围

- **纳入本轮**：
  - **数据存储与迁移（SQLite / MySQL / PostgreSQL）**：
    - 新增项目级可用域名白名单表（如 `project_dns_zone`，按 `(project_id, zone_id)` 唯一约束，带项目外键级联删除，可冗余 `zone_name` 用于失效回显），配套 `sql/schema/mysql.sql`、`sql/query/dns` 与 SQLC 仓储实现。
  - **Cloudflare 适配器与后端用例 / 契约（HTTP / MCP / CLI）**：
    - 扩展 `cloudflare.Client.ListZones` 解析响应中的 `account.id` 与 `status` 字段（不增加额外外部请求），供前端构造单域名精准跳转链接（`https://dash.cloudflare.com/<account_id>/<zone_name>`）与展示域名状态。
    - 扩展 `proto/orbit/v1/dns/dns.proto` 及生成代码、单数风格 HTTP 路由与 Handler，提供：
      - 域名管理页接口：列出当前 Token 可访问的 Cloudflare 全部域名及本项目启用状态（并能识别已启用但上游 CF 已消失/失权的失效条目以便清理），以及更新当前项目可用域名启用状态的写接口；
      - DNS 解析页接口：`GET /api/dns/zone` 返回**已启用 ∩ CF 当前可访问**的可用域名列表。
    - 在 `dnssvc.Service` 的 `ListRecords` / `CreateRecord` / `UpdateRecord` / `DeleteRecord` 中统一校验目标 `zone_id` 已在当前项目启用，使 Web、MCP（`orbit_*_dns_*`）与 CLI（`pomelo-orbit cli dns`）共享一致的白名单保护。
  - **前端路由与双页界面（`web/src`）**：
    - 新增域名管理子页（如 `/p/:projectId/dns/domains`，沿用 `meta: { menuKey: 'dns' }`），不新增左侧导航项；补齐 `web/src/navigation.ts` 中 `getNavigationScope` 的 `subPath.startsWith('/dns/')` 匹配，保障侧栏高亮与项目切换正常。
    - 域名管理页展示 Cloudflare 托管域名列表、状态、跳入 Cloudflare 控制台管理的外链以及本项目可用域名勾选项。
    - 改造 `DNSPage.vue`：在「新增解析」按钮右侧新增「域名管理」入口按钮（只要已选项目且非操作提交中即保持可点，不受 `!zoneId` 禁用）；下拉框与列表仅加载可用域名；明确区分 3 种空态：① 未配置 Token（提示并跳转 `/gateway`）、② 已配 Token 但无可用域名（展示空数据 + 跳转域名管理页勾选的链接）、③ 当前可用域名下无记录或无搜索结果。
    - 同步更新中英文文案、`docs/handbook/guides/dns.md`、`docs/README.md` 及相关 CLI/MCP 文档与轻量单测。
- **不在本轮**：
  - 不迁移或解耦 `gateway_config.dns_api_token`（不在本轮修改 Gateway / Deployment / Route / 项目初始化 / 项目移交的 Token 逻辑，留待阶段 2）。
  - 不在 Orbit 内实现 Cloudflare 域名的创建、删除、NS 切换或套餐修改（一律跳转 Cloudflare 控制台）。
  - 不改变 DNS 记录可管理类型（仍为 `A` 和 `CNAME`）及上游校验语义。
  - 不修改已执行的历史数据库迁移。

## Acceptance criteria / 验收标准

- A01（存储与三库迁移）：SQLite / MySQL / PostgreSQL 正向与回滚迁移、`sql/schema/mysql.sql` 与 SQLC 仓储通过校验；项目级可用域名白名单持久化落库并受项目成员权限保护，删除项目时白名单记录随之清理。
- A02（后端白名单与三端一致）：域名管理接口能正确返回 Cloudflare 全量 Zone（含 `account_id`、`status`）、启用状态及失效已选项并支持更新启用状态；`GET /api/dns/zone`（以及 MCP `orbit_list_dns_zones` / CLI `dns zones`）仅返回已启用且 CF 可访问的可用域名；对未启用 `zone_id` 发起记录查询、新增、编辑或删除时后端一律拒绝。
- A03（导航与双页入口）：左侧导航不新增菜单项；`/dns` 工具栏「新增解析」右侧展示「域名管理」按钮且在无可用域名/未配 Token 时仍可点击进入域名管理子页；子页保持「持续部署 → 网络接入 → DNS 解析」侧栏高亮且切换项目正常重载。
- A04（域名管理页与 `/dns` 空态体验）：域名管理页展示 CF 托管域名列表、状态、可跳入 CF 控制台的链接及可用域名勾选控制；`/dns` 仅加载可用域名的解析列表，并在「未配置 Token」「已配 Token 但无可用域名（含跳转域名管理页勾选链接）」「无匹配记录」三种空态之间清晰区分。
- A05（质量门禁与文档）：补充后端用例/适配器/Handler 及前端轻量单测，更新活文档；通过 `task check`、`go test -count=1 ./cmd/... ./internal/... ./sql`、前端 `corepack pnpm lint:fix` / `corepack pnpm typecheck` / Vitest 与 `git diff --check`。

## Workload and decomposition / 工作量与拆分

- 涉及数据库迁移、SQLC/Proto 契约、后端 DNS 领域（HTTP/MCP/CLI）、前端双页与导航路由改造，按写入边界拆分为 3 个串行子任务（已在 Conflua 频道 `0S9AKJ92KZZFR` 流程页签登记，父任务 **`T5`**）：
  - **`T01`（频道 `T6`，无前置）**：域名白名单三库迁移、SQLC 仓储、Cloudflare Zone 元数据扩展、Proto/HTTP/MCP/CLI 接口与后端全链路白名单校验及单测（对应 `A01`、`A02`、`A05`）。
  - **`T02`（频道 `T8`，依赖 `T6`）**：前端域名管理子页、路由与导航作用域适配、`DNSPage.vue` 入口与三种空态改造、中英文文案及前端轻量单测（对应 `A03`、`A04`、`A05`）。
  - **`T03`（频道 `T9`，依赖 `T8`）**：更新手册与文档、跨端真实 diff 审查、运行全量质量门禁并沉淀 `docs/verification/20261223-dns-domain-management.md`（对应 `A01`–`A05`）。
- 本意图审定（`Accepted`）后再进入 `Plan` 阶段产出总计划与子任务实施细则。

## Questions and decisions / 未决问题与决定

- **已明确方向（来源：Conflua 频道 `0S9AKJ92KZZFR` 消息 `#2`、`#5`、`#11`）**：
  - 采用「域名管理 + DNS 解析」双页设计，不在侧栏新增导航项，由 `/dns`「新增解析」右侧按钮及无可用域名空态链接进入域名管理页。
  - 域名管理页只提供可用域名勾选项与跳转 Cloudflare 控制台链接，不在 Orbit 内做域名增删改。
  - 分两个 Flow 意图分步推进：阶段 1 先交付双页与可用域名白名单，阶段 2 再解耦并迁移 Cloudflare DNS API Token 归属。
- **已确认决定（来源：Conflua 频道 `0S9AKJ92KZZFR` 消息 `#13`、`#14`）**：
  1. **白名单三端校验与存量项目首次体验**：后端对 HTTP / MCP / CLI 一律强制校验可用域名白名单；存量项目首次升级后进入 `/dns` 展示无可用域名空态，由用户通过链接进入域名管理页勾选一次（不做隐式全开兜底）。
  2. **域名管理页操作交互形式**：初始方案采用表格行内开关即时生效；经用户在 Conflua 频道 `0S9AKJ92KZZFR` 消息 `#17` 调整，移除 `AppSwitch`，改为状态列 `AppBadge` + 操作列文字按钮「启用 / 禁用 / 移除」（即时生效，单行防重入与失败提示，样式对齐同组 `RoutePage.vue`）；页内模态窗交互留待阶段 2 承载 Cloudflare API Token 配置。

## Risks and review / 风险与审查记录

- **风险与关注点**：
  - 存量已配置 Gateway DNS Token 且正在通过 MCP/CLI 自动化调用 DNS 工具的项目，在开启严格白名单后首次使用前需在域名管理页勾选对应域名；需在文档与错误提示中清晰告知。
  - Cloudflare 上游某 Zone 被移除或 Token 缩权后，本地白名单可能残留孤立 `zone_id`；域名管理页需能展示该失效条目并允许取消勾选清理，`/dns` 则仅取“已启用 ∩ CF 当前可访问”的交集。
  - 外部 Cloudflare 请求继续遵循禁止持有数据库写事务的原则：域名管理页拉取 CF 列表与本地白名单读写严格分离事务边界。
- **记录与来源**：
  - 需求提出与方案对齐：Conflua 频道 `0S9AKJ92KZZFR` 消息 `#2`、`#5`、`#6`、`#11`。
  - 意图确认与实施授权：Conflua 频道 `0S9AKJ92KZZFR` 消息 `#13`、`#14`（确认上述 2 项决定并授权拉起 `antigravity` + `gemini-helium` 成员实施阶段 1）。
  - 关联频道任务：父任务 `T5`，子任务 `T6`（`T01`）、`T8`（`T02`）、`T9`（`T03`）。
