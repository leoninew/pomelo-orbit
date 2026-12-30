# Task / 子任务 T01：backend-domain-whitelist

最后修改时间: 2026-12-23 16:07:00

## Review status / 审查状态

Accepted

## Scope and plan / 范围与方案

- 总意图与总计划：`docs/intent/20261223-dns-domain-management.md`、`docs/plan/20261223-dns-domain-management.md`（`rev1`），对应 Conflua 频道 `0S9AKJ92KZZFR` 任务 **`T6`**（父任务 `T5`）。
- 交付目标与验收：完成项目级可用域名白名单存储与三库迁移、Cloudflare Zone 元数据扩展、Proto/HTTP 契约及后端全链路（HTTP / MCP / CLI）白名单强制校验与单测，覆盖意图验收标准 **`A01`、`A02`、`A05`（后端部分）**。
- 可写范围与前置依赖：
  - 前置依赖：无（基线 `develop` @ `46baf187`）。
  - 可写文件边界：
    - `sql/migration/{sqlite,mysql,postgres}/000075_project_dns_zone.{up,down}.sql`、`sql/schema/mysql.sql`、`sql/query/dns/dns.sql`、`sqlc.yaml`、`internal/gen/sqlc/dns/*`
    - `proto/orbit/v1/dns/dns.proto`、`internal/gen/proto/orbit/v1/dns/*`、`web/src/gen/proto/orbit/v1/dns/*`
    - `internal/repository/dns.go`、`internal/repository/impl/sqlc/dns/*`
    - `internal/infrastructure/external/cloudflare/{client.go,client_test.go}`
    - `internal/application/dns/{dto,port,usecase}/*`
    - `internal/api/http/{routes/dns.go,handler/dns/*}`
    - `internal/api/mcp/orbit/{types.go,cd_ingress_tools.go,dns_tools_test.go}`
    - `internal/api/cli/{dns.go,dns_test.go}`
    - `internal/bootstrap/{stores.go,http.go,cli.go,cli_test.go}`（及必要的测试桩适配）
    - `internal/infrastructure/database/*test.go`（如补充 `000075` 迁移测试）
  - **严禁改动**：已执行的 `000001`–`000074` 历史迁移、`gateway_config.dns_api_token` 归属与 Gateway/Deployment/Route 业务逻辑。
- 实施步骤与检查入口：
  1. 编写三库 `000075_project_dns_zone` 上下行迁移、同步 `sql/schema/mysql.sql`（确保满足 `mysql_foreign_key_parity_test.go` 外键一致性检查），新增 `sql/query/dns/dns.sql` 与 `sqlc.yaml` 配置并运行 `task sqlc`。
  2. 实现 `internal/repository/dns.go` 与 `internal/repository/impl/sqlc/dns/repository.go`（含仓储单测），接入 `internal/bootstrap/{stores.go,http.go,cli.go}`。
  3. 扩展 `cloudflare.Client`（`ListZones` 补充 `status` / `account.id`，新增 `Zone(ctx, token, zoneId)`）并补齐适配器单测。
  4. 更新 `proto/orbit/v1/dns/dns.proto` 并运行 `task proto` 重新生成 Go/TS 代码。
  5. 扩展 `dnssvc.Service`：`ListZones` 返回“已启用 ∩ CF 可访问”；新增 `ListManagedDomains`（CF 全量 + 本地失效已选项）与 `SetDomainEnabled`（启用前 `provider.Zone` 校验并写入，停用幂等删除含失效项清理）；在 `ListRecords`/`CreateRecord`/`UpdateRecord`/`DeleteRecord` 强制校验已启用白名单，未启用返回 `apperror.KindValidation` + 错误码 `dns_zone_not_enabled`。
  6. 在 `internal/api/http/routes/dns.go` 与 `handler/dns/dns.go` 新增 `GET /api/dns/domain` 与 `PUT /api/dns/domain/:zone_id`（`enabled == nil` 返回 400）；更新 MCP/CLI 描述并补充白名单拒绝单测。
  7. 必跑检查：`go test -count=1 ./internal/infrastructure/database/... ./internal/infrastructure/external/cloudflare/... ./internal/repository/impl/sqlc/dns/... ./internal/application/dns/... ./internal/api/http/handler/dns/... ./internal/api/mcp/orbit/... ./internal/api/cli/... ./internal/bootstrap/... ./sql` 与 `task check`。

## Delivery and evidence / 交付与验证证据

- 工作区与基线：`d:/sourcecodes/mywork/pomelo-orbit`，分支 `develop` @ `46baf187`（保留既有 Flow 文档 `docs/{intent,plan,task}/20261223-*`，未修改 `000001`–`000074` 历史迁移与 `gateway_config.dns_api_token` 归属，未做 `git commit`）。
- 实际变更与偏差：
  - 迁移与 SQLC：新增 `sql/migration/{sqlite,mysql,postgres}/000075_project_dns_zone.{up,down}.sql`、`sql/query/dns/dns.sql`，更新 `sql/schema/mysql.sql`、`sqlc.yaml` 并执行 `task sqlc` 生成 `internal/gen/sqlc/dns/*`。同步将 `internal/infrastructure/database/mysql_foreign_key_parity_test.go` 中 SQLite 外键总数断言从 `52` 更新为 `53`（三处外键集合校验通过）。
  - 模型与仓储：新增 `internal/model/dns.go`（`ProjectDNSZone`）、`internal/repository/dns.go`（`DNSZoneStore`）及 `internal/repository/impl/sqlc/dns/{repository.go,repository_test.go}`；在 `internal/bootstrap/{stores,http,cli}.go` 注入 `dnsZone`。为避免 MySQL 未启用 `clientFoundRows` 时同名重启用返回 `affected_rows == 0`，`EnableZone` 在事务内先查 `GetProjectDNSZone`，存在且名称变化时更新、不存在时插入、名称一致时幂等返回。
  - Cloudflare 与 Proto：扩展 `internal/infrastructure/external/cloudflare/{client.go,client_test.go}`（`ListZones` 解析 `status`/`account.id`，新增 `Zone(ctx, token, zoneId)`）；更新 `proto/orbit/v1/dns/dns.proto` 并执行 `task proto` 重新生成 `internal/gen/proto/orbit/v1/dns/dns.pb.go` 与 `web/src/gen/proto/orbit/v1/dns/dns.ts`。将 `dns.proto` 原有 CRLF 换行统一为 LF 以通过 `git diff --check`。
  - 应用用例、HTTP、MCP 与 CLI：更新 `internal/application/dns/{dto,port,usecase}/*`，实现 `ListZones`（已启用 ∩ CF 可访问，空启用直接返回空切片不调 CF）、`ListManagedDomains`（CF 全量 + 本地失效已选项，稳定排序）、`SetDomainEnabled`（启用走 `provider.Zone` 校验并写入权威名，停用无需 Token 幂等删除含失效项），以及 `ListRecords`/`CreateRecord`/`UpdateRecord`/`DeleteRecord` 强制校验白名单（错误码 `dns_zone_not_enabled`）；在 `internal/api/http/{routes/dns.go,handler/dns/{dns.go,dns_test.go}}` 新增 `GET /api/dns/domain` 与 `PUT /api/dns/domain/:zone_id`（`enabled == nil` 返回 400 `"enabled is required"`）；更新 `internal/api/mcp/orbit/{cd_ingress_tools.go,dns_tools_test.go}` 与 `internal/api/cli/{dns.go,dns_test.go}` 描述与拒绝路径单测。
  - 偏差说明：`dnsport.ZoneStore` 直接复用 `model.ProjectDNSZone` 以遵守仓储→模型分层约定，未额外引入冗余的 `dnsdto.EnabledZone`；其余与计划一致。
- 检查结果：
  - `task sqlc && task proto`：exit 0。
  - 定向测试：`go test -count=1 ./internal/infrastructure/database/... ./internal/infrastructure/external/cloudflare/... ./internal/repository/impl/sqlc/dns/... ./internal/application/dns/... ./internal/api/http/handler/dns/... ./internal/api/mcp/orbit/... ./internal/api/cli/... ./internal/bootstrap/... ./sql` 通过（首次 `cli` 新增用例期望子串误写全等，修正后复跑 `ok internal/api/cli 1.954s`）。
  - 全量 Go 测试：`go test -count=1 ./cmd/... ./internal/... ./sql` 全部通过。
  - `task check`：`golangci-lint config verify`、`golangci-lint fmt --diff`、`golangci-lint run` 0 issues。
  - `git diff --check`：exit 0（修正 `proto/orbit/v1/dns/dns.proto` CRLF 后）。
- 风险与阻塞：无阻塞。存量项目升级后首次使用需在域名管理页勾选可用域名；若自动化脚本（MCP/CLI）直接访问未启用 Zone 将收到 `dns_zone_not_enabled`。
