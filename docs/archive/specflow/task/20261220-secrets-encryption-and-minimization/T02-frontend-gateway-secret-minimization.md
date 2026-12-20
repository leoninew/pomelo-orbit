# Task T02: 20261220-secrets-encryption-and-minimization — 前端 Gateway & ProjectInitialization 秘密最小化 UX 适配

最后修改时间: 2026-12-20 15:18:00

## 元信息
- **状态**: `Accepted`
- **负责人**: `@前端开发`
- **关联 Plan**: [20261220-secrets-encryption-and-minimization.md](../../plan/20261220-secrets-encryption-and-minimization.md)

## 写范围（严格限制在 `web/` 非生成文件内，严禁触碰后端与 `web/src/gen/proto/**`）
- `web/src/views/gateway/GatewayDetail.vue`（+ `GatewayDetail.test.ts`）
- `web/src/components/gateway/{gatewayConfigForm,gatewayConfigForm.test}.ts`、`GatewayConfigEditDialogs.{vue,test.ts}`、`GatewayOperationDialogs.test.ts`（同步 `GatewayResp` 夹具）
- `web/src/views/project/ProjectInitializationPage.{vue,test.ts}`、`web/src/views/project/components/InitializationStepGateway.vue`
- `web/src/api/project/initialization.test.ts`（如需同步 mock 字段）
- `web/src/views/user/components/UserFormDialog.vue`
- `web/src/i18n/locales/{zh-CN,en-US}.ts`

## 验收条款（A05–A06）

### A05. Gateway & ProjectInitialization 写专用秘密最小化表单
1. `GatewayDetail.vue`：移除 `dns_api_token` 的 `<SensitiveValue>` 明文展示，基于 `gateway.has_dns_api_token` 展示已配置/未配置状态（绝不回显明文）。
2. `gatewayConfigForm.ts` & `GatewayConfigEditDialogs.vue`：
   - `gatewayConfigFormFromResponse` 始终初始化 `dns_api_token: ''`；
   - 编辑态当 `hasStoredToken === true` 时允许 `dns_api_token` 留空，且 `gatewaySectionUpdateRequest('routeCertificates', form)` 留空时省略 `dns_api_token`（`undefined`）；未曾配置时切换 DNS-01 仍强制必填；
   - `#gateway-edit-dns-api-token` 补 `autocomplete="new-password"`、`spellcheck="false"`，已配置时隐藏 `*` 并使用 `t('common.emptyKeepUnchanged')` 占位。
3. `ProjectInitializationPage.vue` & `InitializationStepGateway.vue`：
   - 消费 `defaults.has_default_dns_api_token`（零 `defaults.dns_api_token` 残留），初始化表单 `dns_api_token: ''`；
   - 当 `defaults.has_default_dns_api_token === true` 且输入框留空时校验放行并提交 `use_default_dns_api_token: true`（用户输入新值时提交 `dns_api_token` 且 `use_default_dns_api_token: false`）；输入框补 `autocomplete="new-password"`、`spellcheck="false"` 与使用默认令牌占位提示。
4. `UserFormDialog.vue`：密码框补 `autocomplete="new-password"`。
5. `zh-CN.ts` 与 `en-US.ts` 新增文案完全对称；同步更新全部相关轻量单测。

### A06. 必跑验证
- `Set-Location web; corepack pnpm lint:fix; corepack pnpm typecheck; corepack pnpm test --reporter=default --silent=false --no-color`（全绿、**0 warnings**）
- 仓根：`task check`（`0 issues.`）、`git diff --check`

## 交付与自验记录
- **完成时间**: `2026-12-20 15:15:01`
- **分配编号 / 频道任务**: `M11-T02-r1-20261220-1515` / `0SK7PMXRG02QC`（保持 `in_progress` 待 `@产品` 验收后置 `done`）

### 变更摘要
1. **`web/src/views/gateway/GatewayDetail.vue`**（+ `GatewayDetail.test.ts`）：移除 `dns_api_token` 的 `<SensitiveValue>` 明文回显与无用导入，改为基于 `gateway.has_dns_api_token` 展示 `<AppBadge variant="pill">` 状态（`gateway.dnsApiTokenStatus.{configured,notConfigured}`，`success` / `default`）。
2. **`web/src/components/gateway/gatewayConfigForm.ts`** & **`GatewayConfigEditDialogs.vue`**（+ `gatewayConfigForm.test.ts` / `GatewayConfigEditDialogs.test.ts` / `GatewayOperationDialogs.test.ts`）：
   - `gatewayConfigFormFromResponse` 与 `gatewayConfigFormFromDefaults` 始终初始化 `dns_api_token: ''`；
   - `validateGatewayConfigForm` 增加可选参数 `{ hasStoredDnsApiToken?: boolean }`，`validateGatewayConfigSection` 传入 `gateway.has_dns_api_token`，已存令牌时允许留空，未曾配置时切换 DNS-01 仍强制必填；
   - `gatewaySectionUpdateRequest('routeCertificates', form)` 在 DNS Profile 下留空时省略 `dns_api_token` 键（不覆盖服务端已存令牌），输入新值时提交 trimmed 值，切回非 DNS Profile 时提交 `dns_api_token: ''` 清空；
   - `gatewayInitializeRequestFromForm(form, hasDefaultDnsApiToken)` 在 DNS Profile 且留空且 `hasDefaultDnsApiToken === true` 时提交 `use_default_dns_api_token: true`、`dns_api_token: ''`，否则 `use_default_dns_api_token: false`；
   - `#gateway-edit-dns-api-token` 补齐 `autocomplete="new-password"`、`spellcheck="false"`，已配置时隐藏必填 `*` 并使用 `t('common.emptyKeepUnchanged')` 占位。
3. **`web/src/views/project/ProjectInitializationPage.vue`** & **`InitializationStepGateway.vue`**（+ `ProjectInitializationPage.test.ts`）：
   - 消费 `defaults.has_default_dns_api_token`（零 `defaults.dns_api_token` 残留），向 `InitializationStepGateway` 透传 `:has-default-dns-api-token`，在 `createGateway` 中将 `hasDefaultDnsApiToken` 传入校验与请求构建；
   - `#initialization-gateway-dns-token` 补齐 `autocomplete="new-password"`、`spellcheck="false"`，存在系统默认令牌时隐藏必填 `*` 并展示 `t('gateway.placeholders.dnsApiTokenDefaultConfigured')` 占位提示。
4. **`web/src/views/user/components/UserFormDialog.vue`**：密码输入框补齐 `autocomplete="new-password"`。
5. **`web/src/i18n/locales/{zh-CN,en-US}.ts`**：对称新增 `gateway.dnsApiTokenStatus.{configured,notConfigured}` 与 `gateway.placeholders.dnsApiTokenDefaultConfigured`（零硬编码中文、无非代码 12px）。

### 实跑验证证据（A06）
- `rg -n "defaults\.dns_api_token|gateway\.dns_api_token" web/src/ --glob '!**/gen/**'`：**0 条**（exit 1）
- `web/` `corepack pnpm lint:fix`：**exit 0（0 errors, 0 warnings）**
- `web/` `corepack pnpm typecheck`：**exit 0（0 errors）**
- `web/` `corepack pnpm test --reporter=default --silent=false --no-color`：**177 passed (177), 580 passed (580)，0 warnings，Duration 10.00s**
- 仓根 `task check`：**exit 0**（Prettier `All matched files use Prettier code style!`、`golangci-lint` `0 issues.`）
- 仓根 `git diff --check`：**exit 0**

### 写边界自检
- 仅修改 `web/` 下 13 个指定非生成文件及本任务单交付记录（`13 files changed, 238 insertions(+), 28 deletions(-)`）；未触碰后端代码、`proto/`、`web/src/gen/proto/**`，未新开分支、未提交/推送。
