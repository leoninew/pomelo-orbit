# Task / 子任务 T03：frontend-token-modal-and-gateway-ui

最后修改时间: 2026-12-23 16:57:00

## Review status / 审查状态

Accepted

## Scope and plan / 范围与方案

- 总意图与总计划：`docs/intent/20261223-dns-token-decoupling.md`、`docs/plan/20261223-dns-token-decoupling.md`（`rev1`），对应 Conflua 频道 `0S9AKJ92KZZFR` 任务 **`T12`**（父任务 `T7`）。
- 交付目标与验收：在域名管理页新增 Cloudflare API Token 页内模态窗管理能力，统一 `/dns` 未配置 Token 引导至域名管理页，改造网关详情与编辑弹窗移除 Token 录入改为只读状态 + 跳转域名管理链接，适配项目初始化页与中英文文案及前端轻量单测，覆盖 **`A02`、`A03`、`A05`**。
- 可写范围与前置依赖：
  - 直接前置依赖：`T02`（频道 `T11`，依赖新生成的 `dns.ts` / `gateway.ts` Proto 类型与后端接口）。
  - 可写文件边界：
    - `web/src/api/dns/{dns.ts,dns.test.ts}`
    - `web/src/views/dns/{DNSPage.vue,DNSDomainsPage.vue,dnsTokenForm.ts,dnsTokenForm.test.ts}`、`web/src/views/dns/components/DNSTokenDialog.vue`
    - `web/src/views/gateway/GatewayDetail.vue`
    - `web/src/components/gateway/{GatewayConfigEditDialogs.vue,GatewayConfigEditDialogs.test.ts,gatewayConfigForm.ts,gatewayConfigForm.test.ts}`
    - `web/src/views/project/{ProjectInitializationPage.vue,components/InitializationStepGateway.vue}`
    - `web/src/i18n/locales/{zh-CN.ts,en-US.ts}`
  - **关键约束**：
    - `DNSDomainsPage.vue` 延续单行 `<AppToolbar class="app-toolbar-simple">` 列表页风格（不加独立标题行、面包屑或刷新按钮），右侧工具栏放「API Token」按钮（打开模态窗）+「前往 Cloudflare 管理域名」+「返回」；
    - 复用共享组件（`AppDialog`、`AppDialogActions`、`AppInput`、`AppBadge` 等），无裸 `reka-ui` primitives，无 12px 常规文字，Zone ID 完整展示；
    - 前端只写轻量单测（API、表单/校验纯函数等），不新增整页挂载或集成测试。
- 实施步骤与检查入口：
  1. 扩展 `web/src/api/dns/dns.ts`（`getConfig` / `updateToken` / `clearToken`）并补充 `dns.test.ts`。
  2. 新增 `dnsTokenForm.ts`（+ `dnsTokenForm.test.ts`）与 `web/src/views/dns/components/DNSTokenDialog.vue`：展示当前配置状态（`AppBadge`）与权限提示；支持保存/更换 Token（密码框+显隐切换，校验非空/长度/无换行）及已配置时的清空操作（内联二次确认）；处理 `dns_token_in_use_by_gateway` 拦截提示；更换成功且 `gateway_uses_dns01 === true` 时 toast 提醒重部署网关。
  3. 改造 `DNSDomainsPage.vue`：工具栏右侧新增「API Token」按钮打开弹窗；加载页面时拉取配置状态与域名列表，`dns_not_configured` 空态直接提供打开弹窗按钮，保存/清空后自动刷新列表。
  4. 改造 `DNSPage.vue`：`dns_not_configured` 空态链接改为跳转 `/p/:projectId/dns/domains`（「前往域名管理配置 Token」）。
  5. 改造 `GatewayDetail.vue`、`GatewayConfigEditDialogs.vue` 与 `gatewayConfigForm.ts`：卡片只读展示 Token 状态 +「前往域名管理配置」链接；编辑弹窗移除 Token 输入框，选 `dns`/`http-dns` 时提示当前状态与跳转链接并在未配置时校验阻止；切回 `http`/未启用不再发送 `dns_api_token`；更新相关单测。
  6. 核对 `ProjectInitializationPage.vue` / `InitializationStepGateway.vue` 文案与提交载荷，补齐 `zh-CN.ts` / `en-US.ts` 并清理不再使用的旧键；必跑 `cd web && corepack pnpm lint:fix && corepack pnpm format:fix && corepack pnpm typecheck && corepack pnpm test`。

## Delivery and evidence / 交付与验证证据

- 工作区与基线：`d:/sourcecodes/mywork/pomelo-orbit`，分支 `develop` @ `5e5c55e5`（未提交）。
- 实际变更与偏差：
  - `web/src/api/dns/{dns.ts,dns.test.ts}`：新增 `getConfig`、`updateToken`、`clearToken`（`/api/dns/config`）及单测。
  - 新增 `web/src/views/dns/{dnsTokenForm.ts,dnsTokenForm.test.ts}`（纯校验：非空、≤4096、无换行）与 `web/src/views/dns/components/DNSTokenDialog.vue`（复用 `AppDialog`/`AppDialogActions`/`AppInput`/`AppBadge`；显隐切换、当前状态与更新时间、内联二次确认清空、`dns_token_in_use_by_gateway` 冲突错误提示、更换且 `gateway_uses_dns01 === true` 时 `toast.warning` 提醒重部署网关；无裸 `reka-ui` primitives、无 12px 常规文字）。
  - `web/src/views/dns/DNSDomainsPage.vue`：延续单行 `<AppToolbar class="app-toolbar-simple">` 列表页风格（无标题/面包屑/刷新按钮，空搜索重载列表，操作列文字按钮，Zone ID 完整展示）；右侧工具栏新增「API Token」按钮（`KeyRound`）打开模态窗；加载时通过 `Promise.allSettled` 并行获取 `getConfig` 与 `domains`；`dns_not_configured` 空态直接提供打开弹窗按钮，保存/清空后自动刷新列表。
  - `web/src/views/dns/DNSPage.vue`：`dns_not_configured` 空态链接改跳 `/p/:projectId/dns/domains`。
  - `web/src/views/gateway/GatewayDetail.vue`、`web/src/components/gateway/{GatewayConfigEditDialogs.vue,GatewayConfigEditDialogs.test.ts,gatewayConfigForm.ts,gatewayConfigForm.test.ts}`：证书详情与编辑弹窗移除 Token 录入，改为只读状态徽标 +「前往域名管理配置」链接；编辑模式下未配置项目 Token 时阻止切换 `dns`/`http-dns`；`gatewaySectionUpdateRequest('routeCertificates', ...)` 永不携带 `dns_api_token`。
  - `web/src/views/project/components/InitializationStepGateway.vue`：保留快捷输入/系统默认 Token 体验，补充提示说明初始化 Token 将保存为项目级 Cloudflare DNS 凭据。
  - `web/src/i18n/locales/{zh-CN.ts,en-US.ts}`：更新 `dns.tokenMissing`、`dns.configureToken`，新增模态窗/网关跳转/初始化提示等中英文文案。
  - 偏差说明：无需求偏差。
- 检查结果：
  - `cd web && corepack pnpm lint:fix && corepack pnpm format:fix && corepack pnpm typecheck && corepack pnpm test`：全部通过（exit 0，**130 个测试文件 / 436 条用例通过**）。
  - `task check` 与 `git diff --check`：通过（0 issues）。
- 风险与阻塞：无；`T12` 保持 `in_progress`，待 `@产品` 审查 diff 后置 `done`。
