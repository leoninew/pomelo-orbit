# Verification: 20261220-secrets-encryption-and-minimization

最后修改时间: 2026-12-20 15:18:00

## 结论
- **验收状态**: `Accepted`
- **基线提交**: `develop @ d06bff37`
- **范围**: M11（深水区第二轮首模块）— 敏感凭证全链路 Fernet 落库加密、启动期幂等密文回填、Handover/日志/Compose 加固、Proto 秘密最小化与前端写专用 UX 适配。

## 代码审查与关键不变量核验
1. **A01（`IsFernetToken` + 三方言 `000073` + 启动期幂等回填）**：
   - `internal/common/crypto/fernet.go` 新增 `IsFernetToken(value string) bool`（校验 URL/RawURL Base64、最短 73 字节及首字节 `0x80`）并补单测。
   - 新增三方言迁移 `sql/migration/{sqlite,mysql,postgres}/000073_gateway_token_column_text.{up,down}.sql`（MySQL `gateway_config.dns_api_token` 由 `VARCHAR(255)` 扩为 `TEXT NOT NULL` 且 `.down.sql` 对称恢复，SQLite/PG 为 `SELECT 1;`），同步 `sql/schema/mysql.sql:554`；历史迁移 `000001`–`000072` 零修改。
   - 新增 `internal/infrastructure/database/secrets_backfill.go` 接入 `internal/bootstrap/database.go:runStartupMigrations`（覆盖 `migrate`/`serve`/`worker`）：单事务幂等加密 `gateway_config.dns_api_token` 与 `route.cert_key` 存量明文（依赖既有 `postgresPlaceholderConnector` 三方言兼容）；对 `DecryptString` 失败但 `IsFernetToken == true` 的密文 fail-fast 报错回滚防止错误密钥二次加密；剥离历史 `deployment.options_json` 中 `gateway_config.DNSApiToken`；`secrets_backfill_test.go` 验证幂等重跑与错密钥回滚。
2. **A02（仓储边界透明加解密、`json:"-"` 与 Worker 活读）**：
   - `model.GatewayConfig.DNSApiToken` 与 `model.Route.CertKey` 均已标注 `json:"-"`。
   - `gatewayrepo.NewRepository(db, secretKey)` 与 `routerepo.NewRepository(db, secretKey)` 写入自动 Fernet 加密非空秘密、读取严格解密（零明文降级兜底），经 `bootstrap/stores.go:newDomainStores(database, secretKey)` 统一装配并同步 `http`/`worker`/`cli` 与测试夹具。
   - `deploymentport.ExecutionStore` 新增 `GatewayConfig(ctx, applicationId)`（`bootstrap/worker.go` 嵌入 `stores.gateway`）；`deployment_execution.go:executeUp` 在 `isGatewayCarrier && (dns || http-dns)` 时于 `enrichGatewayPlan` 前活读解密 `DNSApiToken`，`gateway_token_live_read_test.go` 验证 `options_json` 零泄露且 `verifyDeploymentPlanHash` 通过。
3. **A03（Handover / 日志 / Compose 加固）**：
   - `GatewayDefinition.EncryptedDNSApiToken` 与 `RouteDefinitionInput.EncryptedCertKey` 在 `project_handover/usecase/crypto.go` 导出加密并清明文、导入 `decryptPackageSecrets` 无条件解密 Gateway/Route 秘密（SSH 私钥保持按 `OverrideEnvironment` 门控）。
   - `internal/api/http/middleware/logging.go` `privateKeyJSONField` 补充 `pem_content` 脱敏及单测。
   - `internal/infrastructure/runner/{ssh,local}/runtime.go` `docker-compose.yml` 权限收紧为 `0o600` 并补单测。
4. **A04–A05（Proto 秘密最小化 + 前端写专用表单）**：
   - `GatewayResp` 以 `reserved 22;` + `bool has_dns_api_token = 30;` 替换 `dns_api_token`；`ProjectInitializationDefaults` 以 `reserved 10;` + `bool has_default_dns_api_token = 17;` 替换 `dns_api_token`；`ProjectInitializationGatewayReq` 新增 `bool use_default_dns_api_token = 12;`；后端 handler/dto/usecase 与生成物同步完成。
   - 前端 `GatewayDetail.vue` 移除 `<SensitiveValue>` 明文展示改为状态 `<AppBadge>`；`gatewayConfigForm.ts`/`GatewayConfigEditDialogs.vue` 支持编辑留空保原值（省略 `dns_api_token` 键）；`ProjectInitializationPage.vue`/`InitializationStepGateway.vue` 消费 `has_default_dns_api_token` 并提交 `use_default_dns_api_token`；密码/令牌框全量补 `autocomplete="new-password"` 与 `spellcheck="false"`（含 `UserFormDialog.vue`）；`zh-CN`/`en-US` 对称新增文案。
   - 零残留检索 `defaults.dns_api_token|gateway.dns_api_token|SensitiveValue`（Gateway/Initialization 目录）均返回 0 条。

## 主责独立门禁实跑结果
- `task check`：**exit 0**（`vue-tsc` 0 errors、`eslint` 0 errors/warnings、`prettier --check` 全通过、`golangci-lint` `0 issues.`，56s）
- `go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`：**exit 0**（全包通过，42s）
- `Set-Location web; corepack pnpm test --reporter=default --silent=false --no-color`：**exit 0**（`177 passed (177)`，`580 passed (580)`，**0 warnings**，8.55s）
- `git diff --check`：**exit 0**（无输出）
