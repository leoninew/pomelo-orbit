# Task / 子任务 T01：dns-config-migration-and-api

最后修改时间: 2026-12-23 16:57:00

## Review status / 审查状态

Accepted

## Scope and plan / 范围与方案

- 总意图与总计划：`docs/intent/20261223-dns-token-decoupling.md`、`docs/plan/20261223-dns-token-decoupling.md`（`rev1`），对应 Conflua 频道 `0S9AKJ92KZZFR` 任务 **`T10`**（父任务 `T7`）。
- 交付目标与验收：完成 `000076_project_dns_config` 三库正向/回滚迁移与存量 Token 搬迁、`secrets_backfill.go` 切换、SQLC 与 Fernet 加密仓储、DNS Proto/HTTP 配置接口（`GET/PUT/DELETE /api/dns/config`）以及 `dnssvc.Service` 改读项目级凭据与清空拦截校验，覆盖 **`A01`、`A02`（后端部分）**。
- 可写范围与前置依赖：
  - 前置依赖：阶段 1 `T9`（已完成并提交于 `5e5c55e5`）。
  - 可写文件边界：
    - `sql/migration/{sqlite,mysql,postgres}/000076_project_dns_config.{up,down}.sql`、`sql/schema/mysql.sql`、`sql/query/{dns/dns.sql,gateway/gateway.sql}`、`internal/gen/sqlc/{dns,gateway}/*`
    - `internal/infrastructure/database/{secrets_backfill.go,secrets_backfill_test.go,mysql_foreign_key_parity_test.go,migration_test.go}`
    - `internal/model/{dns.go,gateway.go}`、`internal/repository/{dns.go,gateway.go}`、`internal/repository/impl/sqlc/{dns,gateway}/*`
    - `proto/orbit/v1/dns/dns.proto`、`internal/gen/proto/orbit/v1/dns/*`、`web/src/gen/proto/orbit/v1/dns/*`
    - `internal/application/dns/{dto,port,usecase}/*`
    - `internal/api/http/{routes/dns.go,handler/dns/*}`
  - **严禁改动**：历史迁移 `000001`–`000075`；注意 `gateway_config` 移除 `dns_api_token` 列会同步影响 `T02` 消费方编译，建议紧接连续实施 `T01` 与 `T02` 后统一通过全仓 Go 编译与测试。
- 实施步骤与检查入口：
  1. 编写三库 `000076_project_dns_config.{up,down}.sql`（建表 → 从绑定 `environment` 的 `gateway_config` 搬迁非空 `dns_api_token` → `DROP COLUMN dns_api_token`），同步 `sql/schema/mysql.sql` 并更新 `mysql_foreign_key_parity_test.go`（SQLite FK `53 -> 54`），补充 `000076` 迁移搬迁/降级单测。
  2. 更新 `internal/infrastructure/database/secrets_backfill.go` 及 `secrets_backfill_test.go`，将原 `gateway_config.dns_api_token` 回填切换为 `project_dns_config.api_token`。
  3. 扩展 `sql/query/dns/dns.sql` 与清理 `sql/query/gateway/gateway.sql`，运行 `task sqlc`；在 `dnsrepo` 实现 `project_dns_config` Fernet 加密读写与删除，清理 `gatewayrepo` 的 `dns_api_token` 字段与加解密逻辑。
  4. 扩展 `proto/orbit/v1/dns/dns.proto`（`DNSConfigResp`、`DNSConfigUpdateReq`）并在 `dnssvc.Service` 实现 `GetConfig`、`UpdateToken`、`ClearToken`（网关处于 `dns`/`http-dns` 时返回错误码 `dns_token_in_use_by_gateway`）及 `tokenForUser` 改读新表；注册 `GET/PUT/DELETE /api/dns/config` 并补齐单测。

## Delivery and evidence / 交付与验证证据

- 工作区与基线：`d:/sourcecodes/mywork/pomelo-orbit`，分支 `develop` @ `5e5c55e5`（未提交，保留既有阶段 2 Flow 文档）。
- 实际变更与偏差：
  - 新增三库迁移 `sql/migration/{sqlite,mysql,postgres}/000076_project_dns_config.{up,down}.sql`，同步更新 `sql/schema/mysql.sql`（含 `fk_project_dns_config_project` `ON DELETE CASCADE`）；`mysql_foreign_key_parity_test.go` SQLite FK 断言更新为 `54`；`migration_test.go` 新增 `TestMigrateProjectDNSConfigSQLite` 覆盖 75→76 搬迁、删列、76→75 回滚恢复与再升级。
  - `internal/infrastructure/database/secrets_backfill.{go,test.go}` 从 `gateway_config.dns_api_token` 切换为 `project_dns_config.api_token`（日志字段 `dns_configs_encrypted`）。
  - 扩展 `sql/query/dns/dns.sql` 并清理 `sql/query/gateway/gateway.sql`，执行 `task sqlc` 重新生成 `internal/gen/sqlc/{dns,gateway}/*`；`model.ProjectDNSConfig` 与 `dnsrepo` 实现 Fernet 加密写入/严格解密读取/幂等删除（跨库先查后改避免 MySQL `ROW_COUNT()` 陷阱）；移除 `model.GatewayConfig.DNSApiToken` 及 `gatewayrepo` 的 `secretKey`/加解密逻辑。
  - 扩展 `proto/orbit/v1/dns/dns.proto`（`DNSConfigResp`、`DNSConfigUpdateReq`），执行 `task proto` 重新生成 Go/TS 类型；`dnssvc.Service` 新增 `GetConfig`/`UpdateToken`/`ClearToken`（网关处于 `dns`/`http-dns` 时返回 409 冲突错误码 `dns_token_in_use_by_gateway`），`tokenForUser` 改读新表；注册 `GET/PUT/DELETE /api/dns/config` 并补充 `logging.go` 对 `api_token` JSON 字段的脱敏正则与测试。
  - 补充 `dnsrepo/repository_test.go`、`gatewayrepo/repository_test.go`、`dnssvc/service_test.go`、`handler/dns/dns_test.go` 单测；无历史迁移（`000001`–`000075`）改动，无新旧兼容层。
- 检查结果：
  - `task sqlc && task proto`：通过（exit 0）。
  - `go test -count=1 ./cmd/... ./internal/... ./sql`：全部通过（exit 0，`internal/infrastructure/database`、`internal/repository/impl/sqlc/{dns,gateway}`、`internal/application/dns/usecase`、`internal/api/http/handler/dns`、`internal/api/http/middleware` 全绿）。
  - `task check`（含前端 typecheck/eslint/prettier 及 `golangci-lint` config verify/fmt/run）：通过（0 issues）。
  - `git diff --check`：无错误。
- 风险与阻塞：无；`T10` 保持 `in_progress`，待 `@产品` 审查 diff 后置 `done`。
