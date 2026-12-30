# Plan / 计划：域名管理与 DNS 可用域名白名单（阶段 1）

最后修改时间: 2026-12-23 16:07:00

## Review status / 审查状态

Accepted

## Intent basis / 意图依据

- 意图文档：`docs/intent/20261223-dns-domain-management.md`（状态：`Accepted`）
- 基线与工作区：`d:/sourcecodes/mywork/pomelo-orbit`，分支 `develop` @ `46baf187`（`v0.374.18`）
- 已确认决定（Conflua 频道 `0S9AKJ92KZZFR` 消息 `#13`、`#14`）：
  1. 后端对 HTTP / MCP / CLI 一律强制校验项目可用域名白名单，存量项目首次升级后需进入域名管理页勾选一次（不做空表默认全开兜底）；
  2. 域名管理页采用操作列文字按钮「启用 / 禁用 / 移除」即时生效（经消息 `#17` 调整移除 `AppSwitch`，与同组 `RoutePage.vue` 风格保持一致）；
  3. 阶段 1 暂不改动 `gateway_config.dns_api_token` 归属（留待阶段 2 `20261223-dns-token-decoupling`）。
- 覆盖验收标准：`A01`、`A02`、`A03`、`A04`、`A05`

## Technical decisions / 技术设计与决策

1. **数据库 Schema、三库迁移与 SQLC 仓储（对应 A01）**
   - 新增迁移 `000075_project_dns_zone.{up,down}.sql`（SQLite / MySQL / PostgreSQL 三库齐备）并同步更新 `sql/schema/mysql.sql`：
     - **SQLite**（`sql/migration/sqlite/000075_project_dns_zone.up.sql`）：
       ```sql
       CREATE TABLE project_dns_zone (
           project_id TEXT NOT NULL,
           zone_id TEXT NOT NULL,
           zone_name TEXT NOT NULL DEFAULT '',
           created_at DATETIME NOT NULL DEFAULT (datetime('now')),
           PRIMARY KEY (project_id, zone_id),
           FOREIGN KEY (project_id) REFERENCES project(id) ON DELETE CASCADE
       );
       ```
     - **MySQL**（`sql/migration/mysql/000075_project_dns_zone.up.sql`）：
       ```sql
       CREATE TABLE project_dns_zone (
           project_id VARCHAR(26) NOT NULL,
           zone_id VARCHAR(64) NOT NULL,
           zone_name VARCHAR(255) NOT NULL DEFAULT '',
           created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
           PRIMARY KEY (project_id, zone_id),
           CONSTRAINT fk_project_dns_zone_project FOREIGN KEY (project_id) REFERENCES project(id) ON DELETE CASCADE
       );
       ```
     - **PostgreSQL**（`sql/migration/postgres/000075_project_dns_zone.up.sql`）：
       ```sql
       CREATE TABLE project_dns_zone (
           project_id TEXT NOT NULL REFERENCES project(id) ON DELETE CASCADE,
           zone_id TEXT NOT NULL,
           zone_name TEXT NOT NULL DEFAULT '',
           created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
           PRIMARY KEY (project_id, zone_id)
       );
       ```
     - 三库 `.down.sql` 均为 `DROP TABLE IF EXISTS project_dns_zone;`。
     - **关键校验不变量**：`internal/infrastructure/database/mysql_foreign_key_parity_test.go` 会比对 SQLite、MySQL 迁移与 `sql/schema/mysql.sql` 的全部外键集合，因此三处必须保持 `project_dns_zone.project_id -> project.id` 且 `ON DELETE CASCADE` 完全一致。
   - 新增 `sql/query/dns/dns.sql`，在 `sqlc.yaml` 的 `rename` 锚点补充 `zone_id: ZoneId` 并添加 `sql/query/dns` → `internal/gen/sqlc/dns`（package `dns`），运行 `task sqlc` 生成代码：
     - `ListProjectDNSZones`：按 `project_id` 查询并按 `zone_name ASC, zone_id ASC` 排序；
     - `GetProjectDNSZone`：按 `(project_id, zone_id)` 查询单行（跨三库可移植，避免方言差异的 `EXISTS` 布尔扫描）；
     - `UpdateProjectDNSZoneName` + `InsertProjectDNSZone`（仓储内 `tx.RunInTx` 先更新再插入实现跨三库幂等 upsert，沿用 `gatewayrepo.UpsertGatewayConfig` 模式）；
     - `DeleteProjectDNSZone`：按 `(project_id, zone_id)` 删除（幂等）。
   - 新增 `internal/repository/dns.go`（`DNSZoneStore` 接口，返回 `model.ProjectDNSZone` 或纯数据结构）、`internal/repository/impl/sqlc/dns/repository.go` 并在 `internal/bootstrap/stores.go` 装配 `dnsZone`，传入 `internal/bootstrap/http.go` 与 `internal/bootstrap/cli.go` 的 `dnssvc.New(...)`。

2. **Cloudflare 外部适配器扩展（对应 A02）**
   - `internal/infrastructure/external/cloudflare/client.go`：
     - `zone` 解析结构补充 `Status string`（`json:"status"`）与 `Account struct { Id string `json:"id"` }`（`json:"account"`），映射至 `dnsdto.Zone{Id, Name, Status, AccountId}`。
     - 新增 `Zone(ctx context.Context, token, zoneId string) (dnsdto.Zone, error)`：请求 `GET /zones/{zone_id}`，供启用单个域名时校验证书/Token 对该 Zone 具备 `Zone Read` 权限并获取权威 `name` / `status` / `account_id`，避免翻页全量拉取。

3. **DNS 应用用例、白名单强制边界与契约（对应 A01、A02）**
   - `internal/application/dns/port/port.go`：
     - `Provider` 新增 `Zone(ctx context.Context, token, zoneId string) (dnsdto.Zone, error)`；
     - 新增窄端口 `ZoneStore`（`ListEnabledZones`、`HasEnabledZone`、`EnableZone`、`DisableZone`）。
   - `internal/application/dns/dto/dns.go`：
     - `Zone` 增加 `Status string`、`AccountId string`；
     - 新增 `EnabledZone { ProjectId, ZoneId, ZoneName string }` 与 `ManagedDomain { Id, Name, Status, AccountId string; Enabled, Available bool }`。
   - `internal/application/dns/usecase/service.go`：
     - 构造签名：`New(project dnsport.ProjectReader, gateway dnsport.GatewayReader, zones dnsport.ZoneStore, provider dnsport.Provider) Service`（nil 检查同步覆盖 `s.zones`）。
     - **`ListZones(ctx, userId, projectId)`**（供 `/dns`、MCP `orbit_list_dns_zones`、CLI `dns zones`）：
       1. 调用 `tokenForUser` 校验项目成员权限与 Token 存在（未配 Token 仍返回 `dns_not_configured`）；
       2. 读取 `s.zones.ListEnabledZones(ctx, projectId)`；若为空直接返回空切片 `[]dnsdto.Zone{}`；
       3. 若非空，拉取 `s.provider.ListZones(ctx, token)` 并返回“已启用 ∩ CF 当前可访问”的交集（保留 `Id`/`Name`/`Status`/`AccountId`）。
     - **`ListManagedDomains(ctx, userId, projectId)`**（供域名管理页）：
       1. 调用 `tokenForUser`；
       2. 在无数据库写事务上下文下调用 `s.provider.ListZones(ctx, token)`；
       3. 读取 `s.zones.ListEnabledZones(ctx, projectId)` 合并生成 `[]dnsdto.ManagedDomain`：
          - CF 返回的每条 Zone：`Available: true`，`Enabled: enabledSet[zone.Id]`；
          - 本地已启用但未出现在 CF 返回中的记录（上游被删除或 Token 失权）：`Available: false`，`Enabled: true`，`Name: stored.ZoneName`（置后或按名称稳定排序，方便用户开关关闭清理）。
     - **`SetDomainEnabled(ctx, userId, projectId, zoneId, enabled)`**（供行内开关即时保存）：
       1. 校验成员权限与 `resourceIdPattern.MatchString(zoneId)`；
       2. 当 `enabled == false`：直接调用 `s.zones.DisableZone(ctx, projectId, zoneId)`（幂等；即使上游域名已失效或不存在也可关闭清理），返回 `ManagedDomain{Id: zoneId, Enabled: false, Available: false}` 或仅反映关闭态；
       3. 当 `enabled == true`：调用 `tokenForUser` 读取 Token，先在无写事务下调用 `s.provider.Zone(ctx, token, zoneId)` 校验该 Zone 存在且 Token 有权访问并获取权威 `Name`/`Status`/`AccountId`，再写入 `s.zones.EnableZone(ctx, projectId, zone.Id, zone.Name)`，返回 `ManagedDomain{Id: zone.Id, Name: zone.Name, Status: zone.Status, AccountId: zone.AccountId, Enabled: true, Available: true}`。
     - **全链路记录操作白名单强制校验**：
       - `ListRecords`、`CreateRecord`、`UpdateRecord`、`DeleteRecord` 在完成 `tokenForUser` 和 `zoneId` 格式校验后、请求 Cloudflare 之前，统一调用 `ensureEnabledZone(ctx, projectId, zoneId)` 检查 `s.zones.HasEnabledZone`；
       - 未启用时返回 `apperror.NewWithCode(apperror.KindValidation, "dns_zone_not_enabled", "This DNS zone is not enabled for the current project; enable it in Domain Management first")`。
       - 该校验位于用例层，自动覆盖 **HTTP、MCP（`orbit_*_dns_*`）与 CLI（`pomelo-orbit cli dns`）** 三端。

4. **Proto、HTTP、MCP 与 CLI 契约（对应 A02）**
   - `proto/orbit/v1/dns/dns.proto`（单数契约，运行 `task proto` 重新生成 Go 与 TS）：
     - `ZoneResp` 增加 `string status = 3;`、`string account_id = 4;`；
     - 新增 `ManagedDomainResp { string id = 1; string name = 2; string status = 3; string account_id = 4; bool enabled = 5; bool available = 6; }`；
     - 新增 `ManagedDomainListResp { repeated ManagedDomainResp items = 1; }`；
     - 新增 `ManagedDomainUpdateReq { optional bool enabled = 1; }`。
   - HTTP 路由（`internal/api/http/routes/dns.go`，单数风格）：
     - 保持既有 5 条 `/api/dns/zone...` 路由不变；
     - 新增 `GET /api/dns/domain` → `handler.ListManagedDomains`；
     - 新增 `PUT /api/dns/domain/:zone_id` → `handler.UpdateManagedDomain`（`req.Enabled == nil` 返回 `400 "enabled is required"`，与 `proxied` 一致）。
   - MCP 与 CLI：
     - `internal/api/mcp/orbit/cd_ingress_tools.go`、`internal/api/mcp/orbit/types.go` 及 `internal/api/cli/dns.go` 无需新增域管理写命令；更新工具/命令描述文字明确 `zones` 仅返回当前项目已在域名管理启用的域名，记录读写同样受白名单约束；补充/更新测试覆盖 `dns_zone_not_enabled` 拒绝路径。

5. **前端双页、导航与交互设计（对应 A03、A04）**
   - **路由与导航**：
     - `web/src/router/index.ts`：在 `/p/:projectId` 子路由下新增：
       - `path: 'dns/domains'`、`name: 'DNSDomains'`、`component: () => import('@/views/dns/DNSDomainsPage.vue')`、`meta: { menuKey: 'dns' }`。
     - `web/src/navigation.ts`：
       - 侧栏 `deploymentNavigation` **保持不变**（不新增菜单项）；
       - `getNavigationScope` 中将 `subPath === '/dns'` 扩展为 `subPath === '/dns' || subPath.startsWith('/dns/')`，确保侧栏高亮、页面标题与项目切换行为一致。
   - **API 封装（`web/src/api/dns/dns.ts`）**：
     - 新增 `domains(projectId, signal?)` → `GET /api/dns/domain?project_id=...`；
     - 新增 `setDomainEnabled(projectId, zoneId, enabled, signal?)` → `PUT /api/dns/domain/${encodeURIComponent(zoneId)}?project_id=...`（显式传 `{ enabled }`）。
   - **纯函数辅助（`web/src/views/dns/dnsDomain.ts` + 单测）**：
     - Cloudflare 控制台外链构造：`cloudflareDashboardUrl(domains)`（当可用域名存在且唯一 `account_id` 时返回 `https://dash.cloudflare.com/${accountId}`，否则 `https://dash.cloudflare.com/`）与 `cloudflareZoneUrl(domain)`（`account_id` 与 `name` 非空时返回 `https://dash.cloudflare.com/${encodeURIComponent(account_id)}/${encodeURIComponent(name)}`，否则 `https://dash.cloudflare.com/`）；
     - 域名搜索过滤（按 `name` 或 `id` 忽略大小写匹配）与状态徽标映射函数。
   - **改造 `web/src/views/dns/DNSPage.vue`**：
     - 工具栏右侧将「新增解析」按钮与新建的「域名管理」次级按钮（`router-link` 或 `button`，`.app-button` + `Globe` 图标，位于「新增解析」右侧）包裹于 `<div class="ml-auto flex items-center gap-2">`；
     - **可用性边界**：「新增解析」保持 `:disabled="!zoneId || zonesLoading || recordsLoading || busy"`；「域名管理」按钮只要 `projectStore.activeProjectId` 存在且 `!busy` 就始终可点击（在无可用域名、未配 Token 或加载失败时均可用）；
     - **三种空态清晰区分**：
       1. `loadErrorCode === 'dns_not_configured'` → 提示去网关配置 Token + 跳转 `/gateway` 链接；
       2. 其他 `loadError` → 展示错误信息（若 `dns_zone_not_enabled` 给出跳转域名管理链接与重试，其他错误保留重试）；
       3. `zones.length === 0` → 展示 `dns.noEnabledZones` 空态文案 + 跳转 `/p/:projectId/dns/domains` 的 `app-link`（「前往域名管理勾选可用域名」）；
       4. `records.length === 0` → 保持现有空态。
   - **新增 `web/src/views/dns/DNSDomainsPage.vue`**：
     - 顶栏使用 `DetailPageHeader`（面包屑回退到 `DNS 解析` `/p/:projectId/dns`，标题为 `域名管理`）+ 右侧操作区：「刷新」按钮与「前往 Cloudflare 管理域名」外链按钮（`target="_blank" rel="noopener noreferrer"`，`ExternalLink` 图标）；
     - 工具栏提供本地关键字搜索（`SearchControl`，按域名或 Zone ID 筛选）；
     - 表格使用 `.app-data-table` 与共享组件，列为：
       1. **启用解析**：行内 `AppSwitch`（即时提交 `setDomainEnabled`，使用 `togglingZoneIds` 集合维护单行提交中状态防重入；成功后就地更新该行；对 `!available` 失效项关闭开关后从列表中移除或转为未启用并提示；失败时回滚开关状态并用 `toast.error` 提示）；
       2. **域名**：展示 `domain.name`（若为空回退 `-`）；
       3. **Zone ID**：完整展示 `domain.id`（遵循 `AGENTS.md`，**不使用截断组件**，不使用 12px）；
       4. **状态**：`AppBadge`（`!available` → `warning/error`「上游不可用」；`active` → `success`；`pending` → `warning`；其他状态原文展示）；
       5. **操作**：可用域名展示「前往 Cloudflare」外链（`ExternalLink` 图标，打开单域名控制台页）；失效条目展示简明提示（如「请关闭开关以移除」）。
     - 完整处理切换项目/卸载时的 `AbortController` 取消与请求序号隔离；中英文文案同步维护于 `web/src/i18n/locales/{zh-CN,en-US}.ts`。

6. **回滚与恢复策略**
   - 数据库仅新增独立表 `project_dns_zone` 且提供三库 `.down.sql`，不修改历史迁移或存量表结构；如需回退可回退代码变更并执行 `000075` 降级迁移，不影响既有网关配置与 Cloudflare 上游记录。

## Implementation steps / 实施步骤

1. **T01（后端存储、Cloudflare 元数据、用例与三端契约）**：完成三库 `000075` 迁移与 `sql/schema/mysql.sql`、`sql/query/dns`、`sqlc.yaml` 与 `task sqlc`；完成仓储与 bootstrap 装配；扩展 `cloudflare.Client`、`proto/orbit/v1/dns/dns.proto` 与 `task proto`；更新 `dnssvc.Service`、HTTP 路由/Handler、MCP/CLI 描述与后端单测（含迁移与 FK parity 测试）。
2. **T02（前端域名管理子页与 `/dns` 改造）**：完成路由、导航作用域、`dnsApi`、`dnsDomain.ts`、`DNSDomainsPage.vue`、`DNSPage.vue`、中英文文案及前端轻量单测；运行 `corepack pnpm lint:fix`、`corepack pnpm typecheck`、`corepack pnpm test`。
3. **T03（主责审查、文档同步与全量质量验证）**：主责审查真实 `git diff`，同步更新 `docs/handbook/guides/dns.md`、`docs/README.md` 及 CLI/MCP 文档，独立运行 `task check`、`go test -count=1 ./cmd/... ./internal/... ./sql`、前端测试与 `git diff --check`，沉淀 `docs/verification/20261223-dns-domain-management.md`。

## Tasks and dependencies / 任务拆解与依赖

- 方案修订与授权依据：`rev1` / `d:/sourcecodes/mywork/pomelo-orbit` / Conflua 频道 `0S9AKJ92KZZFR` 消息 `#13`、`#14`

| ID | 频道任务 | 任务文档 | 直接前置依赖 | 预期交付与验收归属 |
| --- | --- | --- | --- | --- |
| T01 | T6 | `docs/task/20261223-dns-domain-management/T01-backend-domain-whitelist.md` | 无 | 三库迁移、SQLC 仓储、CF 元数据、Proto/HTTP/MCP/CLI 白名单校验与后端单测（`A01`、`A02`、`A05`） |
| T02 | T8 | `docs/task/20261223-dns-domain-management/T02-frontend-domain-management.md` | T01（T6） | 前端域名管理子页、路由/导航适配、`DNSPage.vue` 入口与三种空态、i18n 与前端轻量单测（`A03`、`A04`、`A05`） |
| T03 | T9 | `docs/task/20261223-dns-domain-management/T03-stage1-verification-and-docs.md` | T02（T8） | 手册文档同步、真实 diff 审查、全量质量门禁与验证报告（`A01`–`A05`） |

- 集成顺序与责任：由新拉起的 `antigravity` + `gemini-helium` 成员（`DNS开发`）在同一工作区按 `T01 -> T02` 顺序连续实施并自测，交付后由主责（`产品`）执行 `T03` 独立审查真实 diff、补齐/核对文档与全量门禁并完成阶段 1 收口。

## Checks and review / 检查与审查记录

- 后端必跑：`go test -count=1 ./cmd/... ./internal/... ./sql`、`task check`（含 `golangci-lint` fmt/run 与前端 typecheck/lint/format）。
- 前端必跑：在 `web/` 运行 `corepack pnpm lint:fix`、`corepack pnpm typecheck`、`corepack pnpm test`。
- 仓库基线检查：`git diff --check`、`git status -sb`。
- 实际检查结果与证据将在 `T01`、`T02`、`T03` 任务文档及最终 `docs/verification/20261223-dns-domain-management.md` 中如实记录。
