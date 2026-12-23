# Plan / 计划：Cloudflare DNS API Token 归属解耦与统一接入（阶段 2）

最后修改时间: 2026-12-23 16:57:00

## Review status / 审查状态

Accepted

## Intent basis / 意图依据

- 意图文档：`docs/intent/20261223-dns-token-decoupling.md`（状态：`Accepted`）
- 基线与工作区：`d:/sourcecodes/mywork/pomelo-orbit`，分支 `develop` @ `5e5c55e5`（阶段 1 已验收提交）
- 授权来源：Conflua 频道 `0S9AKJ92KZZFR` 消息 `#27`
- 覆盖验收标准：`A01`、`A02`、`A03`、`A04`、`A05`、`A06`

## Technical decisions / 技术设计与决策

1. **数据库 Schema、三库正向迁移与静态加密收敛（对应 A01）**
   - 新增迁移 `000076_project_dns_config.{up,down}.sql`（SQLite / MySQL / PostgreSQL 三库齐备），并同步更新 `sql/schema/mysql.sql`：
     - 新建 `project_dns_config` 表：
       - **SQLite**：
         ```sql
         CREATE TABLE project_dns_config (
             project_id TEXT PRIMARY KEY,
             provider TEXT NOT NULL DEFAULT 'cloudflare',
             api_token TEXT NOT NULL DEFAULT '',
             created_at DATETIME NOT NULL DEFAULT (datetime('now')),
             updated_at DATETIME NOT NULL DEFAULT (datetime('now')),
             FOREIGN KEY (project_id) REFERENCES project(id) ON DELETE CASCADE
         );
         ```
       - **MySQL**：
         ```sql
         CREATE TABLE project_dns_config (
             project_id VARCHAR(26) PRIMARY KEY,
             provider VARCHAR(32) NOT NULL DEFAULT 'cloudflare',
             api_token TEXT NOT NULL,
             created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
             updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
             CONSTRAINT fk_project_dns_config_project FOREIGN KEY (project_id) REFERENCES project(id) ON DELETE CASCADE
         );
         ```
       - **PostgreSQL**：
         ```sql
         CREATE TABLE project_dns_config (
             project_id TEXT PRIMARY KEY REFERENCES project(id) ON DELETE CASCADE,
             provider TEXT NOT NULL DEFAULT 'cloudflare',
             api_token TEXT NOT NULL DEFAULT '',
             created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
             updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
         );
         ```
     - **存量数据搬迁与移除旧列**（三库 `.up.sql` 顺序一致）：
       ```sql
       INSERT INTO project_dns_config (project_id, provider, api_token, created_at, updated_at)
       SELECT e.project_id, 'cloudflare', gc.dns_api_token, gc.created_at, gc.updated_at
       FROM environment e
       INNER JOIN gateway_config gc ON gc.application_id = e.gateway_application_id
       INNER JOIN application a ON a.id = gc.application_id AND a.project_id = e.project_id
       WHERE TRIM(gc.dns_api_token) <> '';

       ALTER TABLE gateway_config DROP COLUMN dns_api_token;
       ```
     - **降级迁移（`.down.sql`）**：向 `gateway_config` 恢复 `dns_api_token` 列（MySQL 先 `ADD COLUMN dns_api_token TEXT NULL`、回填空串与存量 token 再 `MODIFY COLUMN dns_api_token TEXT NOT NULL`），将 `project_dns_config.api_token` 写回对应绑定网关，再 `DROP TABLE IF EXISTS project_dns_config;`。
     - **外键一致性校验**：`sql/schema/mysql.sql` 同步新增 `project_dns_config`（带 `fk_project_dns_config_project` `ON DELETE CASCADE`）并移除 `gateway_config.dns_api_token`；`internal/infrastructure/database/mysql_foreign_key_parity_test.go` 中 SQLite 外键计数更新为 `54`，并补充 `000076` 迁移搬迁/回滚单测。
     - **历史明文加密回填（`internal/infrastructure/database/secrets_backfill.go`）**：将原 `gateway_config.dns_api_token` 扫描目标切换为 `project_dns_config.api_token`（`project_id` 主键），保证从更早未回填库升级后先搬迁再由启动期 `BackfillEncryptedSecrets` 幂等加密；同步更新 `secrets_backfill_test.go`。
   - **SQLC 与仓储**：
     - 在 `sql/query/dns/dns.sql` 新增 `GetProjectDNSConfig`、`InsertProjectDNSConfig`、`UpdateProjectDNSConfig`、`DeleteProjectDNSConfig`；在 `sql/query/gateway/gateway.sql` 移除 `dns_api_token` 列读写；运行 `task sqlc`。
     - 扩展 `internal/model/dns.go` 新增 `ProjectDNSConfig { ProjectId, Provider, ApiToken string; CreatedAt, UpdatedAt time.Time }`（`ApiToken` 标 `json:"-"`）；从 `internal/model/gateway.go` 的 `GatewayConfig` 移除 `DNSApiToken` 字段。
     - 扩展 `internal/repository/dns.go` 与 `internal/repository/impl/sqlc/dns/repository.go`（注入 `secretKey string`，Fernet 加密写入、严格解密读取，与 `gatewayrepo` 既有加密行为一致）；`internal/repository/impl/sqlc/gateway/repository.go` 移除 `secretKey` / `dns_api_token` 加解密逻辑（若已无其他加密字段可精简构造参数并同步 `bootstrap/stores.go` 及单测）。

2. **项目级 DNS 凭据读写用例、HTTP 与 MCP 契约（对应 A01、A02）**
   - `internal/application/dns/port/port.go`：
     - 扩展 `DNSStore`（或拆分为 `ConfigStore` + `ZoneStore`）：`DNSConfigByProject(ctx, projectId) (model.ProjectDNSConfig, error)`、`UpsertDNSConfig(ctx, model.ProjectDNSConfig) error`、`DeleteDNSConfig(ctx, projectId) error`；
     - `GatewayReader` 仍用于判断网关是否处于 `dns` / `http-dns` ACME profile（清空拦截与更换 Token 后提示重部署网关）。
   - `internal/application/dns/usecase/service.go`：
     - `tokenForUser` 改为读取 `project_dns_config.api_token`（不再从 `gateway_config` 读取）；未配置时仍返回错误码 `dns_not_configured`（文案更新为指向域名管理配置 Cloudflare DNS API Token）；
     - 新增 `GetConfig(ctx, userId, projectId) (dnsdto.ConfigStatus, error)`：返回 `{ Provider: "cloudflare", Configured: bool, GatewayUsesDNS01: bool, UpdatedAt }`（绝不回传明文 Token）；
     - 新增 `UpdateToken(ctx, userId, projectId, rawToken string) (dnsdto.ConfigStatus, error)`：校验成员权限、`token := strings.TrimSpace(rawToken)` 非空、`len(token) <= 4096` 且不含 `\r\n`，加密落库后返回最新 `ConfigStatus`（其中 `GatewayUsesDNS01` 告知前端是否需提示重新部署网关）；
     - 新增 `ClearToken(ctx, userId, projectId) (dnsdto.ConfigStatus, error)`：校验成员权限；若当前项目存在网关且其 `AcmeProfile` 为 `"dns"` 或 `"http-dns"`，返回 `apperror.NewWithCode(apperror.KindConflict, "dns_token_in_use_by_gateway", "Gateway ACME profile currently uses DNS-01; switch the Gateway ACME profile before clearing the Cloudflare DNS API token")`；否则幂等删除配置并返回 `Configured: false`。
   - **Proto 与 HTTP 单数路由（`proto/orbit/v1/dns/dns.proto`、`internal/api/http/routes/dns.go`、`handler/dns/dns.go`）**：
     - 新增消息：`DNSConfigResp { string provider = 1; bool configured = 2; bool gateway_uses_dns01 = 3; string updated_at = 4; }`、`DNSConfigUpdateReq { string api_token = 1; }`；
     - 新增路由：`GET /api/dns/config`、`PUT /api/dns/config`、`DELETE /api/dns/config`（单数路径，复用 `CurrentUser` + 项目成员鉴权）。
   - **MCP / CLI**：
     - 保持 `orbit_list_dns_zones` / `orbit_*_dns_record` 与 `cli dns` 全部现有工具/命令名不变，更新描述中“Gateway DNS token”为“project Cloudflare DNS API token”；
     - `orbit_update_gateway` 移除 `dns_api_token` 入参（不再通过网关写入 Token）；`orbit_get_gateway` / `orbit_list_gateways` 继续只读返回 `has_dns_api_token`（基于项目级 DNS 配置计算）。

3. **全链路消费切换（Gateway / Deployment / Route / 项目初始化 / 项目移交）（对应 A02、A03、A04）**
   - **Gateway（`internal/application/gateway/`、`proto/orbit/v1/gateway/gateway.proto`、`handler/gateway/`）**：
     - `GatewayUpdateReq` 移除 `dns_api_token` 字段（`reserved 10;` 保持 proto wire 卫生）；`GatewayResp` 保留只读 `bool has_dns_api_token = 30;`。
     - `gateway` 用例注入窄只读接口 `DNSConfigReader`（`HasDNSApiToken(ctx, projectId) (bool, error)` 或 `DNSConfigByProject`）：
       - `CreateGateway` / `UpdateGateway` 在 `acme_profile` 为 `"dns"` / `"http-dns"` 时校验项目已配置 DNS Token（未配置返回明确验证错误，不再从 Gateway 入参读取 Token）；
       - 切换 `acme_profile` 为 `""` 或 `"http"` **绝不清空** `project_dns_config`；
       - `GatewayView` 增加 `HasDNSApiToken bool` 派生字段供 HTTP/MCP mapper 输出。
   - **Deployment（`internal/application/deployment/usecase/`）**：
     - `deployment` 注入 `DNSConfigReader`（在 `Service` 和 `ExecutionService` 各自窄端口补充 `DNSConfigByProject`）；
     - `enrichGatewayPlan(plan *model.EffectiveServicePlan, dnsApiToken string)` 改为显式接收 `dnsApiToken` 参数（`model.GatewayConfig` 不再持有任何 Token 字段，从结构上杜绝序列化泄露至 `options_json`）；
     - 在部署入队计算 `effective_plan_hash`（`command.go`）、Compose 预览（`runtime_query.go`）及 Worker 执行（`deployment_execution.go`）中，当 `isGatewayCarrier(plan)` 且 `AcmeProfile ∈ {"dns", "http-dns"}` 时实时从 `project_dns_config` 读取并注入 `CF_DNS_API_TOKEN`；若缺失则明确报错。
   - **Route（`internal/application/route/usecase/service.go`）**：
     - 注入 `DNSConfigReader`，`applyGatewayACMECapabilities` 与 `validateGatewayACMECapability` 改为检查 `gatewaySupportsDNS01(gateway.AcmeProfile) && hasDNSToken`；缺失时提示在域名管理中配置 Cloudflare DNS API Token。
   - **项目初始化（`internal/application/project_initialization/`）**：
     - `CreateGateway` 保持接收可选 `DNSApiToken` 与 `UseDefaultDNSApiToken`（若使用全局默认 `s.defaults.Gateway.DNSApiToken`），在 `acme_profile` 为 `dns`/`http-dns` 时通过同一事务先调用项目级 DNS 配置写入 `project_dns_config`，再调用 `gateways.CreateGateway(...)`（网关内部即可校验项目 DNS Token 已就绪）。
   - **项目移交（`internal/application/project_handover/`）**：
     - `handoverdto.Package` 新增可选 `DNS *DNSDefinition`（含 `Provider`、`ApiToken`、`EncryptedApiToken`、`EnabledZones []EnabledZoneDefinition`）；移除 `GatewayDefinition.EncryptedDNSApiToken`；
     - 导出时读取项目 `project_dns_config`（Fernet 加密到 `EncryptedApiToken`）与 `project_dns_zone` 白名单；
     - 校验时若网关使用 `dns`/`http-dns` 或路由使用 `letsencrypt` + `dns`，校验 `pkg.DNS` 中存在非空 Token；
     - 导入时在统一事务内先解密并写入 `project_dns_config` 与 `project_dns_zone`，再创建网关与路由。

4. **前端域名管理模态窗与相关页面适配（对应 A02、A03、A05）**
   - **API 封装（`web/src/api/dns/dns.ts` + `dns.test.ts`）**：
     - 新增 `getConfig(projectId, signal?)`（`GET /api/dns/config`）、`updateToken(projectId, apiToken, signal?)`（`PUT /api/dns/config`）、`clearToken(projectId, signal?)`（`DELETE /api/dns/config`）。
   - **新增页内模态窗 `web/src/views/dns/components/DNSTokenDialog.vue`（+ 校验/状态轻量单测）**：
     - 使用 `AppDialog` + `AppDialogActions` + `AppInput`（密码框 + 显隐按钮 `Eye`/`EyeOff`）+ `AppBadge`（已配置/未配置）；
     - 支持保存/更换 Token（校验非空、<= 4096、无换行）与已配置时的清空操作（内联二次确认防误点）；
     - 捕获 `dns_token_in_use_by_gateway` 展示明确错误提示并引导先调整网关 ACME profile；保存成功且 `gateway_uses_dns01 === true` 时 toast 提醒重新部署网关以刷新 Traefik `CF_DNS_API_TOKEN`。
   - **更新 `web/src/views/dns/DNSDomainsPage.vue`**：
     - 延续列表页单行 `<AppToolbar class="app-toolbar-simple">` 风格（不添加标题行、面包屑或独立刷新按钮）；
     - 右侧按钮组新增「API Token」按钮（`KeyRound` 图标，点击打开 `DNSTokenDialog`），与「前往 Cloudflare 管理域名」「返回」并列；
     - 并行/联动加载 `dnsApi.getConfig` 与 `dnsApi.domains`：当未配置 Token（`dns_not_configured`）时，在空态内直接展示「配置 Cloudflare API Token」按钮打开页内模态窗（不再引导去 `/gateway`）；保存/清空 Token 后自动刷新域名列表。
   - **更新 `web/src/views/dns/DNSPage.vue`**：
     - `dns_not_configured` 空态提示与链接改指向 `/p/:projectId/dns/domains`（「前往域名管理配置 Token」）。
   - **更新 `web/src/views/gateway/GatewayDetail.vue`、`web/src/components/gateway/GatewayConfigEditDialogs.vue` 与 `gatewayConfigForm.ts`（+ 单测）**：
     - `GatewayDetail.vue`「自定义 Route 证书」卡片在 `usesDNSProfile` 时（或始终）只读展示 Cloudflare DNS API Token 状态徽标 + `router-link`「前往域名管理配置」（指向 `/p/:projectId/dns/domains`）；
     - `GatewayConfigEditDialogs.vue` 移除 `dns_api_token` 输入框，选择 `dns`/`http-dns` 时展示当前项目 Token 只读状态与跳转域名管理链接；若未配置则校验拦截并提示先去域名管理配置；切回 `http`/未启用不再发送 `dns_api_token: ''`；
     - `ProjectInitializationPage.vue` / `InitializationStepGateway.vue` 保持快捷初始/默认 Token 体验，更新文案说明其将保存为项目 Cloudflare DNS 凭据。
   - **中英文文案与活文档**：同步更新 `web/src/i18n/locales/{zh-CN,en-US}.ts`、`docs/handbook/guides/{dns,gateway,certificates}.md`、`docs/handbook/reference/{cli,mcp}.md`、`docs/README.md`。

5. **回滚与恢复策略**
   - `000076_project_dns_config` 提供完整三库上下行迁移（回滚时将项目级 Token 写回对应 `gateway_config.dns_api_token` 后删表）；业务代码回退配合降级迁移即可无损恢复。

## Implementation steps / 实施步骤

1. **T01（频道 `T10`：项目级 DNS 凭据迁移、加密仓储与 DNS 配置读写接口）**：完成三库 `000076_project_dns_config` 迁移、`sql/schema/mysql.sql`、`secrets_backfill.go`、`sql/query/{dns,gateway}` + `task sqlc`、`dnsrepo` 加密仓储、`proto/orbit/v1/dns/dns.proto` + `task proto`、`dnssvc.Service` 改读新表并新增 `GetConfig`/`UpdateToken`/`ClearToken`、`GET/PUT/DELETE /api/dns/config` 及单测。
2. **T02（频道 `T11`：Gateway / Deployment / Route / 初始化 / 移交与 MCP/CLI 全链路切换）**：清理 `model.GatewayConfig.DNSApiToken` 与 `GatewayUpdateReq.dns_api_token`，运行 `task proto`；改造 `gateway`、`deployment`、`route`、`project_initialization`、`project_handover`、`bootstrap` 与 MCP/CLI 消费项目级 DNS 凭据并补齐全量后端单测。
3. **T03（频道 `T12`：前端域名管理页 Token 模态窗与网关/DNS/初始化页适配）**：新增 `DNSTokenDialog.vue` 与 `dnsApi.{getConfig,updateToken,clearToken}`，改造 `DNSDomainsPage.vue`、`DNSPage.vue`、`GatewayDetail.vue`、`GatewayConfigEditDialogs.vue`、`gatewayConfigForm.ts` 及初始化页文案，补齐中英文文案与前端轻量单测。
4. **T04（频道 `T13`：主责审查、活文档更新与全量质量验证）**：主责审查真实 `git diff` 与三库迁移，更新活文档并独立运行全量门禁，沉淀 `docs/verification/20261223-dns-token-decoupling.md`。

## Tasks and dependencies / 任务拆解与依赖

- 方案修订与授权依据：`rev1` / `d:/sourcecodes/mywork/pomelo-orbit` / Conflua 频道 `0S9AKJ92KZZFR` 消息 `#27`（基于 `5e5c55e5`）

| ID | 频道任务 | 任务文档 | 直接前置依赖 | 预期交付与验收归属 |
| --- | --- | --- | --- | --- |
| T01 | T10 | `docs/task/20261223-dns-token-decoupling/T01-dns-config-migration-and-api.md` | 阶段 1 `T9`（已完成） | 三库 `000076` 迁移与回填、SQLC 加密仓储、DNS 配置 Proto/HTTP 接口与单测（`A01`、`A02`） |
| T02 | T11 | `docs/task/20261223-dns-token-decoupling/T02-backend-consumers-switch.md` | T01（T10） | Gateway/Deployment/Route/初始化/移交与 MCP/CLI 全链路切换及后端单测（`A02`、`A03`、`A04`） |
| T03 | T12 | `docs/task/20261223-dns-token-decoupling/T03-frontend-token-modal-and-gateway-ui.md` | T02（T11） | 域名管理页 Token 模态窗、`/dns` 引导与网关/初始化页适配、i18n 与轻量单测（`A02`、`A03`、`A05`） |
| T04 | T13 | `docs/task/20261223-dns-token-decoupling/T04-stage2-verification-and-docs.md` | T03（T12） | 活文档同步、真实 diff 与迁移审查、全量门禁与验证报告（`A01`–`A06`） |

- 集成顺序与责任：复用当前频道空闲的 **`DNS开发`**（`antigravity` / `gemini-helium` / `high`）按 `T10 -> T11 -> T12` 顺序连续实施并自测；交付后由主责（`产品`）执行 `T13` 独立审查真实 diff、更新活文档与全量验收。

## Checks and review / 检查与审查记录

- 后端必跑：`task sqlc`、`task proto`、`go test -count=1 ./cmd/... ./internal/... ./sql`、`task check`。
- 前端必跑：`cd web && corepack pnpm lint:fix && corepack pnpm typecheck && corepack pnpm test`。
- 仓库基线检查：`git diff --check`、`git status -sb`。
- 实际证据与偏差回填于 `T01`–`T04` 任务文档及最终 `docs/verification/20261223-dns-token-decoupling.md`。
