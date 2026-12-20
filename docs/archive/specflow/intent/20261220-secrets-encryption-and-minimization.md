# Intent: 20261220-secrets-encryption-and-minimization

最后修改时间: 2026-12-20 15:00:00

## 背景与问题
仓库其余敏感凭据（`repository_credential.encrypted_data`、`environment_credential.encrypted_private_key`、`mcp_access_token.encrypted_token`、`project_handover` SSH 私钥）已统一采用内置 Fernet 原语（`internal/common/crypto/fernet.go` + 启动校验的 `jwt.secret_key`）加密存储，但 Gateway、Route、Deployment 与 Handover 仍存在 6 处真实明文泄漏与截断缺陷：
1. **数据库明文存储 + MySQL 长度截断缺陷**：`gateway_config.dns_api_token` 与 `route.cert_key` 仍以明文落库；且 MySQL 中 `gateway_config.dns_api_token` 仅为 `VARCHAR(255)`，而业务校验允许最大 4096 字节（明文长令牌或 Fernet 密文均会在 MySQL 报错/截断）。
2. **`deployment.options_json` 持久化并经 HTTP 原样返回明文 `DNSApiToken`**：Gateway 部署/重启将完整 `GatewayConfig`（含明文 `DNSApiToken`）序列化至 `deployment.options_json`，而 HTTP `deployment/mapper.go` 直接透出原始 `OptionsJson`。
3. **`project_handover` 导出明文泄漏且条件解密遗漏**：导出 JSON 仅加密 SSH 私钥，将 `Gateway.Config.DNSApiToken` 与 `Routes[*].Route.CertKey` 明文写入导出包；且导入仅在 `OverrideEnvironment == true` 时解密，未覆盖始终导入的 Gateway 与 Route。
4. **HTTP 请求日志泄漏 `pem_content`**：`middleware/logging.go` 脱敏了 `dns_api_token` 与 `cert_key`，但漏掉了 `RouteCreateReq`/`RouteUpdateReq` 中的 `pem_content`（含私钥）。
5. **落盘 `docker-compose.yml` 权限过宽**：`ssh/runtime.go` 与 `local/runtime.go` 以 `0o644` 写入可能含 `CF_DNS_API_TOKEN` 与服务环境变量的 `docker-compose.yml`。
6. **HTTP Proto 与前端明文回显 `dns_api_token`**：MCP 已只返 `has_dns_api_token`，但 HTTP `GatewayResp.dns_api_token`（被 `GatewayDetail` 与 `RouteDetail` 拉取）及 `ProjectInitializationDefaults.dns_api_token` 仍在向浏览器返回明文，且网关/初始化/用户密码表单缺少完整秘密最小化与 `autocomplete="new-password"` 属性（`route.cert_key` 前端已天然满足秘密最小化）。

## 目标与价值
- 复用仓库既有 `security.EncryptString`/`DecryptString`（`jwt.secret_key`），**零新增运维环境变量**，实现 `gateway_config.dns_api_token` 与 `route.cert_key` 在仓储边界的透明落库加密（无运行期明文降级兜底），并在 `runStartupMigrations` 幂等加密存量明文 + 错密钥 fail-fast（`IsFernetToken`）+ 清理历史 `deployment.options_json` 明文 `DNSApiToken`。
- 通过 `json:"-"` 从根源阻断 `GatewayConfig.DNSApiToken` 与 `Route.CertKey` 序列化进入 `deployment.options_json`/`state.json`/日志，Worker 执行 Gateway 部署前按需从 `gateway_config` 读取活解密值（保持 `EffectiveServicePlanHash` 漂移校验有效）。
- `project_handover` 导入/导出全量加密 `DNSApiToken` 与 `CertKey`；HTTP 日志脱敏 `pem_content`；`docker-compose.yml` 收紧至 `0o600`。
- HTTP Proto 与前端全面对齐 MCP 与 Credential/Settings 秘密最小化规范：`GatewayResp` 用 `has_dns_api_token` 替代 `dns_api_token`；`ProjectInitializationDefaults` 用 `has_default_dns_api_token` 替代 `dns_api_token`（`ProjectInitializationGatewayReq` 增加 `use_default_dns_api_token` 服务端回填默认令牌）；前端 `GatewayDetail`、`GatewayConfigEditDialogs`、`ProjectInitializationPage`、`InitializationStepGateway` 切为写专用表单。

## 范围与控制边界
- **包含**：
  - `T01（@后端开发）`：三方言迁移 `000073_gateway_token_column_text.{up,down}.sql` + `sql/schema/mysql.sql`；`internal/common/crypto/fernet.go` 新增 `IsFernetToken`；`internal/infrastructure/database/secrets_backfill.go` + `bootstrap/database.go`；`gatewayrepo`/`routerepo` 透明加密 + `bootstrap/stores.go`；`model.{GatewayConfig,Route}` `json:"-"` + Worker `deployment_execution.go` 活读 `DNSApiToken`；`project_handover` 加解密；`middleware/logging.go` 补 `pem_content`；`ssh/local runtime.go` `0o600`；`gateway.proto` & `project_initialization.proto` 更新 + `task proto` + `task sqlc` + 后端全量单测。
  - `T02（@前端开发，依赖 T01）`：消费 `T01` 刷新后的 TS Proto 契约，更新 `GatewayDetail.vue`、`GatewayConfigEditDialogs.vue`、`gatewayConfigForm.ts`、`ProjectInitializationPage.vue`、`InitializationStepGateway.vue`、`UserFormDialog.vue`、双语 locale 与前端单测。
  - `T03（@产品 Lead，依赖 T02）`：双端逐文件审查 + 独立复跑全部 4 项全量门禁 + 验收提交。
- **不包含**：
  - 不修改任何历史迁移 `000001`–`000072`；
  - 不改动 CI `VariableDeclaration.Secret` JSON 存储模型（另案规划）；
  - 不保留新旧 Proto 字段并存（直接 `reserved` 废弃旧明文字段）。

## 成功标准
1. MySQL `gateway_config.dns_api_token` 扩为 `TEXT NOT NULL` 且 `000073` 三方言对称可逆；存量明文在 `runStartupMigrations` 自动幂等加密且错密钥 fail-fast，历史 `deployment.options_json` 清除 `DNSApiToken`。
2. `gateway_config.dns_api_token` 与 `route.cert_key` 落库全为 Fernet 密文（非空时绝不明文落库、读路径不降级接受明文）；`deployment.options_json` 永不写入 `DNSApiToken`，Worker 执行仍校验 plan hash 通过；`project_handover` 导出 JSON 零明文 `dns_api_token`/`cert_key`。
3. HTTP 响应、HTTP 日志（含 `pem_content`）、前端内存/表单均不再暴露 `dns_api_token` 明文；`docker-compose.yml` 权限为 `0o600`。
4. 全量四项门禁零错误零警告通过：`task check`、`go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`、`web` Vitest（0 warnings）、`git diff --check`。
