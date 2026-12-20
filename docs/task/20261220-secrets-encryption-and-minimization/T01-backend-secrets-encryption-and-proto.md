# Task T01: 20261220-secrets-encryption-and-minimization — 后端 Fernet 落库加密、启动回填、Handover/日志/Compose 加固与 Proto 升级

最后修改时间: 2026-12-20 15:18:00

## 元信息
- **状态**: `Accepted`
- **负责人**: `@后端开发`
- **关联 Plan**: [20261220-secrets-encryption-and-minimization.md](../../plan/20261220-secrets-encryption-and-minimization.md)
- **基线提交**: `d06bff37`（分支 `develop`，不新开分支、不提交）

## 写范围（严格限制在后端、SQL 与 Proto 及其自动生成物，严禁手动修改 `web/src/{views,components,i18n,api}/`）
- `internal/common/crypto/fernet.go`（+ 单测）
- 新增：`sql/migration/{sqlite,mysql,postgres}/000073_gateway_token_column_text.{up,down}.sql`；修改：`sql/schema/mysql.sql`
- 新增：`internal/infrastructure/database/secrets_backfill.go`（+ `secrets_backfill_test.go`）；修改：`internal/bootstrap/{database,stores,http,worker,cli}.go`
- `internal/model/{gateway,route}.go`、`internal/repository/impl/sqlc/{gateway,route}/`
- `internal/application/deployment/{port/port.go,usecase/deployment_execution.go}` 及相关测试 fake
- `internal/application/{gateway/dto,route/dto,project_handover/usecase}/`
- `internal/api/http/middleware/{logging,logging_test}.go`
- `internal/infrastructure/runner/{ssh,local}/runtime*.go`
- `proto/orbit/v1/{gateway/gateway.proto,project_initialization/project_initialization.proto}`、`task proto` 刷新的 `internal/gen/proto/**` 与 `web/src/gen/proto/**`
- `internal/api/http/handler/{gateway,project_initialization}/`、`internal/application/project_initialization/{dto,usecase}/` 及对应测试

## 验收条款（A01–A04）

### A01. `IsFernetToken`、Schema `000073` 与启动期幂等回填
1. `internal/common/crypto/fernet.go` 新增 `IsFernetToken(value string) bool`（校验 base64 解码长度与首字节 `0x80`）并补单测。
2. 新增三方言迁移 `000073_gateway_token_column_text.{up,down}.sql`：MySQL 将 `gateway_config.dns_api_token` 由 `VARCHAR(255)` 扩为 `TEXT NOT NULL`（`.down.sql` 恢复 `VARCHAR(255) NOT NULL DEFAULT ''`）；SQLite/PG 写 `SELECT 1;`；同步 `sql/schema/mysql.sql:554`。
3. 新增 `internal/infrastructure/database/secrets_backfill.go`（`BackfillEncryptedSecrets`），接入 `internal/bootstrap/database.go:runStartupMigrations`（覆盖 `cmd/migrate`、`serve`、`worker`）：单事务幂等加密 `gateway_config.dns_api_token` 与 `route.cert_key` 存量明文（遇到无法用当前密钥解密但 `IsFernetToken == true` 的密文必须 **fail-fast 报错**，绝不二次加密），并清理历史 `deployment.options_json` 中的 `gateway_config.DNSApiToken`；补齐 `secrets_backfill_test.go`。

### A02. 仓储边界透明加解密、`json:"-"` 与 Worker 活读 `DNSApiToken`
1. `model.GatewayConfig.DNSApiToken` 与 `model.Route.CertKey` 均加 `json:"-"`。
2. `gatewayrepo.NewRepository(database, secretKey)` 与 `routerepo.NewRepository(database, secretKey)` 在写路径自动 Fernet 加密非空秘密，读路径严格解密（零明文降级兜底）；`bootstrap/stores.go:newDomainStores(database, secretKey)` 统一装配并更新 `bootstrap/{http,worker,cli}.go` 及全部直接调用测试。
3. `deploymentport.ExecutionStore` 增加 `GatewayConfig(ctx, applicationId)`（`bootstrap/worker.go` 嵌入 `stores.gateway`）；`deployment_execution.go:executeUp` 在 `enrichGatewayPlan` 前为 DNS-01 Gateway 部署活读解密 `DNSApiToken`（保持 `verifyDeploymentPlanHash` 校验完整通过）。

### A03. `project_handover` 加密、日志 `pem_content` 脱敏与 `docker-compose.yml` `0o600`
1. `GatewayDefinition` 新增 `EncryptedDNSApiToken`、`RouteDefinitionInput` 新增 `EncryptedCertKey`；`project_handover/usecase/crypto.go` 导出加密并清空明文，导入**无条件**解密 Gateway 与 Route 秘密（SSH 私钥保持按 `OverrideEnvironment` 门控）；补单测断言导出 JSON 零明文且导入还原正确。
2. `middleware/logging.go:35` `privateKeyJSONField` 增加 `pem_content` 并补 `logging_test.go`。
3. `runner/ssh/runtime.go:141` 与 `runner/local/runtime.go:118` 写入 `docker-compose.yml` 权限改为 `0o600` 并同步单测。

### A04. Proto 秘密最小化升级 + `task proto` + Go 全量验证
1. `proto/orbit/v1/gateway/gateway.proto`：`GatewayResp` 用 `reserved 22;` + `bool has_dns_api_token = 30;` 替换 `string dns_api_token = 22;`；更新 `handler/gateway/mapper.go` 及单测。
2. `proto/orbit/v1/project_initialization/project_initialization.proto`：`ProjectInitializationDefaults` 用 `reserved 10;` + `bool has_default_dns_api_token = 17;` 替换 `string dns_api_token = 10;`；`ProjectInitializationGatewayReq` 新增 `bool use_default_dns_api_token = 12;`；更新 `project_initialization/{dto,usecase,handler}`（`CreateGateway` 在 `use_default_dns_api_token && dns_api_token == ""` 时注入服务端默认 `DNSApiToken`）及单测。
3. 必跑命令（前端业务文件留给 `T02` 适配，故本任务仅验证 Go 全量门禁 + `task proto`）：
   - `task proto`
   - `task sqlc`
   - `./bin/golangci-lint config verify`
   - `./bin/golangci-lint fmt --diff ./cmd/... ./internal/... ./sql`
   - `./bin/golangci-lint run ./cmd/... ./internal/... ./sql`（`0 issues.`）
   - `go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`（全绿）
   - `git diff --check`

## 交付与自验记录

- **分配编号 / 频道任务**: `M11-T01-r1-20261220-1505` / `0SK7PJVE002D0`（保持 `in_progress` 待 `@产品` 验收）
- **基线与工作区**: `D:/SourceCodes/mywork/pomelo-orbit`，分支 `develop` @ `d06bff37`（未新开分支、未提交/推送）
- **变更统计**: `48 files changed, 565 insertions(+), 132 deletions(-)`（另新增 `secrets_backfill.go`、`secrets_backfill_test.go`、`gateway_token_live_read_test.go` 及三方言 `000073_gateway_token_column_text.{up,down}.sql` 共 9 个文件）
- **写范围核验**: `git diff --stat -- web/src/views/ web/src/components/ web/src/i18n/ web/src/api/` 输出为空；仅自动刷新 `web/src/gen/proto/orbit/v1/{gateway/gateway.ts,project_initialization/project_initialization.ts}`；未修改历史迁移 `000001`–`000072`。

### 交付摘要（A01–A04）
1. **A01（`IsFernetToken` + 迁移 `000073` + 启动期幂等回填）**：
   - `internal/common/crypto/fernet.go` 新增 `IsFernetToken(value string) bool`（URL-safe/RawURL base64 解码、长度与首字节 `0x80` 判定）并补齐 `TestIsFernetToken`。
   - 新增三方言 `sql/migration/{sqlite,mysql,postgres}/000073_gateway_token_column_text.{up,down}.sql`（MySQL `dns_api_token` 扩为 `TEXT NOT NULL`、down 恢复 `VARCHAR(255) NOT NULL DEFAULT ''`；SQLite/PG `SELECT 1;`），同步 `sql/schema/mysql.sql`。
   - 新增 `internal/infrastructure/database/secrets_backfill.go`（`BackfillEncryptedSecrets`）接入 `internal/bootstrap/database.go:runStartupMigrations`（覆盖 `migrate`/`serve`/`worker`）：单事务幂等加密 `gateway_config.dns_api_token` 与 `route.cert_key`（无法用当前密钥解密且 `IsFernetToken == true` 时 fail-fast 回滚，杜绝二次加密），并剥离历史 `deployment.options_json` 中 `gateway_config.DNSApiToken`；补齐 `secrets_backfill_test.go`；`internal/bootstrap/app_test.go` 补充测试 `Jwt.SecretKey`。
2. **A02（仓储透明加解密、`json:"-"` 与 Worker 活读 `DNSApiToken`）**：
   - `model.GatewayConfig.DNSApiToken` 与 `model.Route.CertKey` 增加 `json:"-"`。
   - `gatewayrepo.NewRepository(db, secretKey)` 与 `routerepo.NewRepository(db, secretKey)` 写路径自动 Fernet 加密非空秘密，读路径严格解密（零明文降级兜底）；经 `bootstrap/stores.go:newDomainStores(database, secretKey)` 统一装配并同步更新 `bootstrap/{http,worker,cli}.go` 与全部直接调用测试；`gatewayrepo`/`routerepo` 单测新增密文落库、`json:"-"` 防泄与明文拒读用例。
   - `deploymentport.ExecutionStore` 增加 `GatewayConfig(ctx, applicationId)`（`bootstrap/deployment_runtime.go` 嵌入 `repository.GatewayStore`、`bootstrap/worker.go` 注入 `stores.gateway`）；`deployment_execution.go:executeUp` 在 `enrichGatewayPlan` 前为 DNS-01 Gateway 部署活读解密 `DNSApiToken`；新增 `gateway_token_live_read_test.go` 验证 `options_json` 无令牌且 `verifyDeploymentPlanHash` 完整通过。
3. **A03（`project_handover` 加密、日志 `pem_content` 脱敏与 `docker-compose.yml` `0o600`）**：
   - `GatewayDefinition` 新增 `EncryptedDNSApiToken`、`RouteDefinitionInput` 新增 `EncryptedCertKey`；`project_handover/usecase/crypto.go` 导出加密并清明文，导入通过 `decryptPackageSecrets` **无条件**解密 Gateway 与 Route 秘密（SSH 私钥仍按 `OverrideEnvironment` 门控）；新增 `TestHandoverEncryptsAndUnconditionallyDecryptsGatewayAndRouteSecrets`。
   - `middleware/logging.go` `privateKeyJSONField` 增加 `pem_content` 并更新 `logging_test.go` 断言。
   - `runner/{ssh,local}/runtime.go` 写入 `docker-compose.yml` 权限改为 `0o600`，`local/runtime_test.go` 与 `ssh/runtime_test.go` 在非 Windows 下补齐 `0o600` 断言。
4. **A04（Proto 秘密最小化升级）**：
   - `proto/orbit/v1/gateway/gateway.proto`：`GatewayResp` 用 `reserved 22;` + `bool has_dns_api_token = 30;` 替换 `string dns_api_token = 22;`；同步 `handler/gateway/{mapper.go,mapper_test.go}`。
   - `proto/orbit/v1/project_initialization/project_initialization.proto`：`ProjectInitializationDefaults` 用 `reserved 10;` + `bool has_default_dns_api_token = 17;` 替换 `string dns_api_token = 10;`；`ProjectInitializationGatewayReq` 新增 `bool use_default_dns_api_token = 12;`；同步 `project_initialization/{dto,usecase,handler}` 及单测（验证 `needs_gateway` 返回 `has_default_dns_api_token: true` 且无明文，`use_default_dns_api_token` 留空时服务端注入默认令牌）。

### 实跑验证证据
- `task proto`：**exit 0**（刷新 Go/TS 绑定）
- `task sqlc`：**exit 0**
- `./bin/golangci-lint config verify && ./bin/golangci-lint fmt --diff ./cmd/... ./internal/... ./sql && ./bin/golangci-lint run ./cmd/... ./internal/... ./sql`：**exit 0**（`0 issues.`）
- `go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`：除初版 `gateway_token_live_read_test.go` 夹具缺 `ServiceComponent` 映射外其余全包通过（43s）；补全夹具后复跑 `go test -count=1 ./internal/application/deployment/usecase/...` **exit 0**（0.966s）且 `golangci-lint run ./internal/application/deployment/usecase/...` **`0 issues.`**
- `git diff --check`：**exit 0**（无输出）
