# Plan: 20261220-secrets-encryption-and-minimization

最后修改时间: 2026-12-20 15:00:00

## 关联文档
- Intent: [20261220-secrets-encryption-and-minimization.md](../intent/20261220-secrets-encryption-and-minimization.md)
- Tasks:
  - [T01-backend-secrets-encryption-and-proto.md](../task/20261220-secrets-encryption-and-minimization/T01-backend-secrets-encryption-and-proto.md)
  - [T02-frontend-gateway-secret-minimization.md](../task/20261220-secrets-encryption-and-minimization/T02-frontend-gateway-secret-minimization.md)
  - [T03-lead-review-and-gates.md](../task/20261220-secrets-encryption-and-minimization/T03-lead-review-and-gates.md)

## 架构设计方案

### 后端部分（`T01` — `@后端开发`）

#### A01. Fernet 检测原语、Schema `000073` 与启动期幂等回填
1. **`internal/common/crypto/fernet.go`**：新增导出函数 `IsFernetToken(value string) bool`（解 URL-safe/RawURL base64，校验长度 `>= 1+8+fernetIVSize+aes.BlockSize+fernetHMACSize` 且首字节 `== fernetVersion (0x80)`），补齐单测。
2. **三方言迁移 `000073_gateway_token_column_text.{up,down}.sql`** + 同步 `sql/schema/mysql.sql:554`：
   - **MySQL `.up.sql`**：`ALTER TABLE gateway_config MODIFY COLUMN dns_api_token TEXT NOT NULL;`
   - **MySQL `.down.sql`**：`ALTER TABLE gateway_config MODIFY COLUMN dns_api_token VARCHAR(255) NOT NULL DEFAULT '';`
   - **SQLite / PostgreSQL `.up.sql` & `.down.sql`**：`SELECT 1;`（均已是 `TEXT NOT NULL DEFAULT ''`）。
3. **启动/迁移幂等回填 `internal/infrastructure/database/secrets_backfill.go`**：
   - 导出 `BackfillEncryptedSecrets(ctx context.Context, database *sql.DB, secretKey string, logger *slog.Logger) error`，在 `internal/bootstrap/database.go:runStartupMigrations`（覆盖 `cmd/migrate`、`serve`、`worker`）执行完 `RunMigrations` 后立即调用（单事务原子提交）：
     - **`gateway_config`**：遍历 `dns_api_token <> ''` 行——若 `DecryptString` 成功则跳过；否则若 `IsFernetToken(raw)` 为真直接报错（防错误 `jwt.secret_key` 二次加密）；否则 `EncryptString` 并更新。
     - **`route`**：遍历 `cert_key IS NOT NULL AND cert_key <> ''` 行——同上规则。
     - **`deployment`**：遍历 `options_json IS NOT NULL AND options_json LIKE '%DNSApiToken%'` 行——解析 JSON map 删除 `gateway_config.DNSApiToken` 键并写回。
   - 补齐 `secrets_backfill_test.go`（覆盖明文加密、幂等重跑、错密钥 fail-fast、历史 `deployment.options_json` 剥离）。

#### A02. 仓储边界透明加解密 + `json:"-"` + Worker 活读 `DNSApiToken`
1. **模型防泄漏标签**：
   - `internal/model/gateway.go:29`：`DNSApiToken string \`db:"dns_api_token" json:"-"\``
   - `internal/model/route.go:57`：`CertKey *string \`db:"cert_key" json:"-"\``
2. **仓储透明加密（零明文降级兜底）**：
   - `internal/repository/impl/sqlc/gateway/repository.go`：`NewRepository(db *sql.DB, secretKey string)`；`UpsertGatewayConfig` 非空 `DNSApiToken` 经 `security.EncryptString` 落库；`gatewayFrom` 返回 `(model.GatewayConfig, error)`，非空密文严格经 `security.DecryptString` 解密。
   - `internal/repository/impl/sqlc/route/repository.go`：`NewRepository(db *sql.DB, secretKey string)`；`CreateRoute`/`UpdateRoute`/`UpdateRouteIfUnchanged` 非空 `CertKey` 经 `security.EncryptString` 落库；`routeFromModel` 返回 `(model.Route, error)`，非空密文严格经 `security.DecryptString` 解密。
   - `internal/bootstrap/stores.go`：`newDomainStores(database *sql.DB, secretKey string)` 透传 `cfg.Jwt.SecretKey`（更新 `bootstrap/{http,worker,cli}.go` 3 处调用与 4 个集成测试文件）。
3. **Worker 活读 `DNSApiToken`**：
   - `internal/application/deployment/port/port.go`：`ExecutionStore` 增 `GatewayConfig(ctx context.Context, applicationId string) (model.GatewayConfig, error)`；`internal/bootstrap/worker.go` 的 `deploymentExecutionStore` 嵌入 `stores.gateway`（及测试 fake 同步实现）。
   - `internal/application/deployment/usecase/deployment_execution.go`（`executeUp` 中 `enrichGatewayPlan(&plan)` 之前）：当 `isGatewayCarrier(plan)` 且 `AcmeProfile` 为 `"dns"`/`"http-dns"` 时，调用 `s.executionStore.GatewayConfig(ctx, plan.Gateway.ApplicationId)` 填充 `plan.Gateway.DNSApiToken` 后再执行 `enrichGatewayPlan` 与 `verifyDeploymentPlanHash`。
   - 保留或精简 MCP `sanitizeDeploymentOptionsJSON` 防御，同时确保 HTTP `deployment` 响应与数据库 `deployment.options_json` 均永不含 `DNSApiToken`。

#### A03. `project_handover` 加密 + 日志脱敏 `pem_content` + `docker-compose.yml` `0o600`
1. **`project_handover`**：
   - `internal/application/gateway/dto/gateway.go`：`GatewayDefinition` 新增 `EncryptedDNSApiToken string \`json:"encrypted_dns_api_token,omitempty"\``；
   - `internal/application/route/dto/route.go`：`RouteDefinitionInput` 新增 `EncryptedCertKey string \`json:"encrypted_cert_key,omitempty"\``；
   - `internal/application/project_handover/usecase/crypto.go` + `export.go` + `import.go`：导出时同步加密 `Gateway.Config.DNSApiToken` → `EncryptedDNSApiToken`（清空明文）与 `Routes[i].Route.CertKey` → `EncryptedCertKey`（清空明文）；导入时**无条件**解密 Gateway 与 Route 秘密（不仅限于 `OverrideEnvironment == true`），仅 SSH 私钥保持按 `OverrideEnvironment` 门控；补齐 `project_handover` 单测验证导出 JSON 不含明文且导入完整还原。
2. **HTTP 日志脱敏**：`internal/api/http/middleware/logging.go:35` 的 `privateKeyJSONField` 正则增加 `pem_content`，补齐 `logging_test.go` 断言。
3. **Compose 文件权限**：`internal/infrastructure/runner/ssh/runtime.go:141` 与 `internal/infrastructure/runner/local/runtime.go:118` 写入 `docker-compose.yml` 权限改为 `0o600` 并更新对应单测。

#### A04. Proto 秘密最小化升级 + `task proto` + Go 全量验证
1. **`proto/orbit/v1/gateway/gateway.proto`**：`GatewayResp` 删除 `string dns_api_token = 22;`（加 `reserved 22;`），新增 `bool has_dns_api_token = 30;`；`internal/api/http/handler/gateway/mapper.go` 映射 `HasDnsApiToken: strings.TrimSpace(cfg.DNSApiToken) != ""`。
2. **`proto/orbit/v1/project_initialization/project_initialization.proto`**：
   - `ProjectInitializationDefaults` 删除 `string dns_api_token = 10;`（加 `reserved 10;`），新增 `bool has_default_dns_api_token = 17;`；
   - `ProjectInitializationGatewayReq` 新增 `bool use_default_dns_api_token = 12;`；
   - `internal/application/project_initialization/dto/`、`usecase/service.go`（`defaultValues()` 设 `HasDefaultDNSApiToken: strings.TrimSpace(s.defaults.Gateway.DNSApiToken) != ""` 且不再填充明文 `DNSApiToken`；`CreateGateway` 在 `use_default_dns_api_token && strings.TrimSpace(input.DNSApiToken) == ""` 时服务端注入 `strings.TrimSpace(s.defaults.Gateway.DNSApiToken)`）、`handler/project_initialization/initialization.go` 及单测同步更新。
3. 运行 `task proto` 与 `task sqlc` 刷新 Go/TS 绑定，并运行全量 Go 检查与单测（注：`web/` 业务消费文件交由 `T02` 衔接修改，故 `T01` 仅运行 Go lint/fmt/test 与 `git diff --check`）。

---

### 前端部分（`T02` — `@前端开发`，严格等待 `T01` 完成后启动）

#### A05. Gateway & ProjectInitialization 秘密最小化 UX + `UserFormDialog` 补齐
1. **`web/src/views/gateway/GatewayDetail.vue`**：移除 `dns_api_token` 的 `<SensitiveValue>` 明文回显，改为基于 `gateway.has_dns_api_token` 展示已配置/未配置状态文案（绝不暴露明文）。
2. **`web/src/components/gateway/gatewayConfigForm.ts`** & **`GatewayConfigEditDialogs.vue`**：
   - `gatewayConfigFormFromResponse` 始终初始化 `dns_api_token: ''`；
   - `validateGatewayConfigForm` / `validateGatewayConfigSection` 在编辑态允许 `dns_api_token` 留空当且仅当 `hasStoredToken === true`（未曾配置时切换至 `dns`/`http-dns` 仍必填）；
   - `gatewaySectionUpdateRequest('routeCertificates', form)` 在 `usesDNSProfile` 且 `dns_api_token` 留空时省略 `dns_api_token`（`undefined`）以保留服务端加密令牌；
   - `GatewayConfigEditDialogs.vue` 密码输入框补齐 `autocomplete="new-password"`、`spellcheck="false"`、已配置时隐藏 `*` 并显示 `t('common.emptyKeepUnchanged')` 占位。
3. **`web/src/views/project/ProjectInitializationPage.vue`** & **`InitializationStepGateway.vue`**：
   - 消费 `defaults.has_default_dns_api_token`（不再读取已移除的 `defaults.dns_api_token`），初始化表单 `dns_api_token: ''`；
   - 当 `defaults.has_default_dns_api_token === true` 且用户未输入覆盖令牌时，校验放行并在 `createGateway` 提交 `use_default_dns_api_token: true`（用户输入新值时提交 `dns_api_token` 且 `use_default_dns_api_token: false`）；输入框补齐 `autocomplete="new-password"`、`spellcheck="false"` 与占位提示。
4. **`web/src/views/user/components/UserFormDialog.vue`**：为密码输入框补齐 `autocomplete="new-password"`。
5. **双语 locale 与轻量单测**：对称补充 `zh-CN.ts`/`en-US.ts` 所需键（如已配置默认令牌占位文案、已配置状态文案），更新 `gatewayConfigForm.test.ts`、`GatewayDetail.test.ts`、`GatewayConfigEditDialogs.test.ts`、`ProjectInitializationPage.test.ts`、`initialization.test.ts`，并运行全量前端 lint/typecheck/Vitest（0 warnings）及全仓 `task check`。

---

### 验收与收口（`T03` — `@产品` Lead）
- 逐文件审查 BE + FE + Proto + SQL 全部 diff，独立复跑 4 项全量门禁，落盘 Verification 并在 `develop` 上原子提交。
