# Verification / 验证：域名管理与 DNS 可用域名白名单（阶段 1）

最后修改时间: 2026-12-23 16:54:00

## Review status / 审查状态

Accepted

## Scope and integration / 范围与集成

- **基线与工作区**：`d:/sourcecodes/mywork/pomelo-orbit`，分支 `develop` @ `46baf187`（`v0.374.18`）。
- **意图与计划对齐**：完整落地 [20261223-dns-domain-management.md](../intent/20261223-dns-domain-management.md) 与 [Plan](../plan/20261223-dns-domain-management.md)（`rev1`）全部范围：
  - 未修改 `000001`–`000074` 历史迁移；未改变 `gateway_config.dns_api_token` 归属（留待阶段 2）；未新增左侧导航菜单项；未启动/重启开发服务器或执行 `git commit`。
- **子任务审查与主责微调**：
  - `T01`（频道 `T6`，`DNS开发`）：三库 `000075_project_dns_zone` 迁移、`sql/schema/mysql.sql`、`sql/query/dns`、`sqlc` 仓储、Cloudflare `Zone` 元数据、Proto/HTTP/MCP/CLI 白名单强制校验与后端单测审查通过。偏差说明合理：`dnsport.ZoneStore` 直接复用 `model.ProjectDNSZone`；`EnableZone` 在事务内先查后写规避 MySQL `affected_rows == 0` 陷阱。
  - `T02`（频道 `T8`，`DNS开发`）：前端 `/p/:projectId/dns/domains` 子页、`navigation.ts` `startsWith('/dns/')`、`DNSPage.vue` 入口与三种空态、i18n 与轻量单测审查通过；已按用户在 Conflua 消息 `#17` 的要求将行内 `AppSwitch` 调整为「启用状态」徽标 + 操作列文字按钮（`启用` / `禁用` / `移除`，样式对齐 `RoutePage.vue`），并按消息 `#19`/`#20`/`#23`/`#25` 对齐列表页规范：移除独立标题行、面包屑与独立「刷新」按钮，采用 `space-y-6` + 单行 `<AppToolbar class="app-toolbar-simple">`（左侧 `SearchControl` 搜索/回车/清空均重新请求 `GET /api/dns/domain` 刷新并过滤，带单行提交防重入禁用；右侧「前往 Cloudflare 管理域名」与「返回」）。
  - `T03`（频道 `T9`，主责 `产品`）：真实 diff 审查发现并顺手修复——① `DNSPage.vue` 在 `loadErrorCode === 'dns_zone_not_enabled'` 时点击重试改为调用 `loadProject()` 刷新可用域名列表而非重试失效 `zoneId`；② 清理 `zh-CN.ts` / `en-US.ts` 中已废弃的 `dns.noZones` 死键；同步更新 `docs/handbook/guides/dns.md`、`docs/handbook/reference/{cli,mcp}.md` 与 `docs/README.md`。

## Acceptance results / 验收结果

| 验收 ID | 结果 | 证据或未满足原因 |
| --- | --- | --- |
| A01 | 通过 | 三库 `000075_project_dns_zone.{up,down}.sql` 与 `sql/schema/mysql.sql` 落地并通过 `TestMySQLForeignKeyParityWithSQLiteAndSchema`（SQLite 53 条外键与 MySQL 迁移及 Schema 一致）；`TestDNSZoneRepositoryLifecycleAndCascadeDelete` 验证启用/重命名/幂等停用/项目隔离与删除项目级联清理。 |
| A02 | 通过 | `cloudflare.Client` 解析 `status`/`account.id` 并新增 `Zone()`；`dnssvc.Service` 实现 `ListZones`（已启用 ∩ CF 可访问，空启用返回空切片不调 CF）、`ListManagedDomains`（CF 全量 + 失效本地项）、`SetDomainEnabled`（启用走 `provider.Zone` 校验、停用幂等含失效项清理）及记录读写统一校验 `dns_zone_not_enabled`；HTTP（`GET /api/dns/domain`、`PUT /api/dns/domain/:zone_id`）、MCP 与 CLI 单测全绿。 |
| A03 | 通过 | `web/src/navigation.ts` 未新增侧栏菜单项，补充 `subPath.startsWith('/dns/')` 并通过 `navigation.test.ts` 24 项用例；`DNSPage.vue` 在「新增解析」右侧提供「域名管理」按钮，有 `activeProjectId` 且非提交中始终可点，点击进入 `/p/:projectId/dns/domains` 保持 `menuKey: 'dns'`。 |
| A04 | 通过 | `DNSDomainsPage.vue` 展示域名、完整 Zone ID（无截断无 12px）、CF 状态、启用状态与操作列文字按钮（启用/禁用/移除，单行防重入与失败提示）及精准 CF 外链；`DNSPage.vue` 清晰区分未配 Token（跳 `/gateway`）、无可用域名（空态 + 跳转域名管理启用链接）、`dns_zone_not_enabled`（跳转域名管理 + 刷新可用域名列表）与无记录空态。 |
| A05 | 通过 | 活文档 `docs/handbook/guides/dns.md`、`docs/handbook/reference/{cli,mcp}.md`、`docs/README.md` 已同步更新；全量 Go 测试、前端 Vitest（零警告）、`task check`（0 issues）与 `git diff --check` 均通过。 |

## Check results / 检查结果

| 命令或检查 | 实际结果或未运行原因 |
| --- | --- |
| `task check`（含 `vue-tsc`、`eslint`、`prettier --check`、`golangci-lint config verify / fmt --diff / run`） | 通过（exit 0，`0 issues.`，最终代码树复验通过） |
| `go test -count=1 ./cmd/... ./internal/... ./sql` | 通过（exit 0，全包通过，含 `internal/infrastructure/database`、`internal/repository/impl/sqlc/dns`、`internal/infrastructure/external/cloudflare`、`internal/application/dns/usecase`、`internal/api/http/handler/dns`、`internal/api/mcp/orbit`、`internal/api/cli`） |
| `cd web && corepack pnpm test` | 通过（exit 0，`129 passed (129)` / `431 passed (431)`，零警告） |
| `git diff --check` | 通过（exit 0） |
| 浏览器手工/真实 Cloudflare API 联调 | 未运行（未启动开发服务器且不操作真实 Cloudflare 账号；外部协议交互由适配器模拟单测覆盖） |

## Risks and conclusion / 风险与结论

- **剩余风险**：
  - 存量项目升级后首次进入 `/dns` 将展示无可用域名空态（MCP/CLI 访问未启用 Zone 返回 `dns_zone_not_enabled`），需在域名管理页启用一次（符合已确认的纯白名单语义）。
  - 浏览器视觉与真实 Cloudflare 账号联调未在本地启动服务执行，建议部署或开发联调时抽检一次无可用域名空态与启用/禁用交互。
- **结论**：阶段 1（`A01`–`A05`）全部通过验收，可按用户授权进入 Git 提交及下一阶段（阶段 2：`docs/intent/20261223-dns-token-decoupling.md`）。
