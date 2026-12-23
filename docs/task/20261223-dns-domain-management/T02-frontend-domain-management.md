# Task / 子任务 T02：frontend-domain-management

最后修改时间: 2026-12-23 16:07:00

## Review status / 审查状态

Accepted

## Scope and plan / 范围与方案

- 总意图与总计划：`docs/intent/20261223-dns-domain-management.md`、`docs/plan/20261223-dns-domain-management.md`（`rev1`），对应 Conflua 频道 `0S9AKJ92KZZFR` 任务 **`T8`**（父任务 `T5`）。
- 交付目标与验收：完成「域名管理」子页（不加侧栏导航，行内 `AppSwitch` 勾选即时生效 + 精准跳转 CF 控制台外链）与 `/dns` 页面改造（新增解析右侧始终可点入口、仅加载可用域名、三种空态清晰区分）、中英文文案与前端轻量单测，覆盖意图验收标准 **`A03`、`A04`、`A05`（前端部分）**。
- 可写范围与前置依赖：
  - 直接前置依赖：`T01`（频道 `T6`，依赖新生成的 `web/src/gen/proto/orbit/v1/dns/dns.ts` 与后端 `/api/dns/domain` 接口契约）。
  - 可写文件边界：
    - `web/src/api/dns/{dns.ts,dns.test.ts}`
    - `web/src/router/index.ts`、`web/src/navigation.ts`（及对应导航单测）
    - `web/src/views/dns/{DNSPage.vue,DNSDomainsPage.vue,dnsDomain.ts,dnsDomain.test.ts,dnsZone.ts,dnsZone.test.ts}`
    - `web/src/i18n/locales/{zh-CN.ts,en-US.ts}`
  - **关键约束**：
    - 严禁在 `web/src/navigation.ts` 的 `deploymentNavigation` 添加新侧栏菜单项；
    - 必须补齐 `getNavigationScope` 中 `subPath.startsWith('/dns/')` 判定，保证侧栏高亮和项目切换；
    - 遵循 `AGENTS.md` 与 `docs/frontend-design.md`：复用共享组件（`DetailPageHeader`、`AppSwitch`、`AppBadge`、`AppEmptyState`、`AppLoadingState`、`SearchControl` 等），不散落底层 `reka-ui` primitives；ID 列（Zone ID）完整展示、不使用截断组件；页面正常文字使用 14px，不使用 12px；
    - 前端只保留轻量单测（纯函数、`dnsApi` 契约、导航作用域等），不做整页挂载/集成/并发测试。
- 实施步骤与检查入口：
  1. 扩展 `web/src/api/dns/dns.ts` 新增 `domains` 与 `setDomainEnabled` 方法（全路径段 `encodeURIComponent`，支持 `AbortSignal`），同步补齐 `web/src/api/dns/dns.test.ts`。
  2. 新增 `web/src/views/dns/dnsDomain.ts` 与 `dnsDomain.test.ts`（CF 控制台/单域名 URL 构造、本地搜索过滤、状态徽标映射）。
  3. 在 `web/src/router/index.ts` 注册 `path: 'dns/domains'`（`name: 'DNSDomains'`，`meta: { menuKey: 'dns' }`），并在 `web/src/navigation.ts` 补齐 `subPath.startsWith('/dns/')` 与导航单测。
  4. 新增 `web/src/views/dns/DNSDomainsPage.vue`：使用 `DetailPageHeader` 返回 `/dns`，右上角提供刷新与跳入 Cloudflare 控制台管理域名按钮；表内提供行内 `AppSwitch` 勾选即时保存（单行提交中防重入、失败回滚+toast、支持关闭上游失效项）、完整 Zone ID、状态徽标与单域名 CF 跳转链接；完整处理切换项目/卸载 `AbortController` 清理。
  5. 改造 `web/src/views/dns/DNSPage.vue`：在「新增解析」右侧新增「域名管理」按钮（只要已选项目且 `!busy` 始终可点）；清晰区分 `dns_not_configured`（跳 `/gateway`）、`zones.length === 0`（展示空态 + 跳转 `/dns/domains` 勾选链接）、`dns_zone_not_enabled` 与无记录空态。
  6. 补齐 `web/src/i18n/locales/{zh-CN.ts,en-US.ts}` 中英文键并运行：`cd web && corepack pnpm lint:fix && corepack pnpm typecheck && corepack pnpm test`。

## Delivery and evidence / 交付与验证证据

- 工作区与基线：`d:/sourcecodes/mywork/pomelo-orbit`，分支 `develop` @ `46baf187`（紧接 `T01`/`T6` 完成后实施，未启动/重启开发服务器，未做 `git commit`）。
- 实际变更与偏差：
  - API 契约与单测：扩展 `web/src/api/dns/{dns.ts,dns.test.ts}`，新增 `domains(projectId, signal?)` 与 `setDomainEnabled(projectId, zoneId, enabled, signal?)`（`zoneId` 路径编码，显式传 `{ enabled }`，支持 `AbortSignal`）。
  - 路由与导航：在 `web/src/router/index.ts` 注册 `/p/:projectId/dns/domains`（`name: 'DNSDomains'`，`meta: { menuKey: 'dns' }`）；**未**在 `deploymentNavigation` 新增侧栏菜单项；在 `web/src/navigation.ts` 的 `getNavigationScope` 补充 `subPath.startsWith('/dns/')`，并在 `web/src/navigation.test.ts` 新增范围分类与项目切换单测。
  - 域名管理子页：新增 `web/src/views/dns/{dnsDomain.ts,dnsDomain.test.ts,DNSDomainsPage.vue}`。布局严格对齐同组列表页（`RoutePage` / `RepositoryPage` / `ApplicationPage`）：外层 `space-y-6`，无独立标题行、无面包屑、无刷新按钮；单行 `<AppToolbar class="app-toolbar-simple">` 左侧放置 `SearchControl`（点击搜索/回车/清空均重新拉取后端 `GET /api/dns/domain` 并按 `appliedSearch` 本地过滤，空文本框搜索等同刷新，对齐 `RepositoryPage`/`RoutePage`/`ApplicationPage`/`DNSPage`），右侧放置 `前往 Cloudflare 管理域名` 外链与 `返回` 按钮（回到 `/dns`）。表内展示域名/完整 Zone ID（无截断组件、无 12px）/Cloudflare 状态徽标/项目启用状态徽标（`AppBadge`）；操作列采用与 `RoutePage.vue` 一致的文字按钮（启用 `app-link-success` / 禁用 `app-link-warning` / 移除失效项 `app-link-danger`，保留单行 `togglingZoneIds` 防重入与失败提示）及单域名 CF 精准外链；完整处理切换项目/卸载 `AbortController` 清理。
  - DNS 解析页改造：修改 `web/src/views/dns/DNSPage.vue`，在「新增解析」右侧新增「域名管理」按钮（有 `activeProjectId` 且 `!busy` 时始终可点，不受 `!zoneId` 禁用）；明确区分 `dns_not_configured`（跳 `/gateway`）、`dns_zone_not_enabled`（含跳转域名管理链接与重试）、`zones.length === 0`（展示空态 + 跳转 `/dns/domains` 启用链接）与无记录空态。
  - 中英文文案：同步更新 `web/src/i18n/locales/{zh-CN,en-US}.ts`。
  - 偏差说明：按 Conflua 消息 `#17`、`#19`、`#20`、`#23`、`#25` 反馈，已移除原计划中的行内 `AppSwitch`、`DetailPageHeader` 标题与面包屑、以及「刷新」按钮，完全对齐现有列表页工具条（`AppToolbar.app-toolbar-simple` + `SearchControl` 支持空搜索等同刷新 + 右侧操作按钮）及 `RoutePage.vue` 操作列文字按钮风格。未使用裸 `reka-ui` primitives，未使用 `12px` / `text-xs`，Zone ID 完整展示。
- 检查结果：
  - `cd web && corepack pnpm lint:fix && corepack pnpm format:fix && corepack pnpm typecheck && corepack pnpm test`：exit 0，129 个测试文件 / 431 用例全部通过。
  - `task check`（包含前端 `typecheck`、`lint`、`format` 及 Go 检查）：exit 0，0 issues。
  - `git diff --check`：exit 0。
- 风险与阻塞：无阻塞。未执行浏览器手工/E2E 联调，待 `T03`/`T9` 审查与验收。
