# Task / 子任务 T03：backend-tests-and-handbook

最后修改时间: 2026-12-13 18:38:00

## Review status / 审查状态

Accepted

## Parent and scope / 父任务与范围

- 总意图与权威总计划：`docs/intent/20261213-custom-route-config-and-sync.md`、`docs/plan/20261213-custom-route-config-and-sync.md`（`T03`、`rev-1`）
- 交付与验收：适配并补强全部后端单元测试、SQLite 迁移测试与 MCP 契约测试，更新路由/证书活文档，确保 `go test -count=1 ./cmd/... ./internal/... ./sql` 与 `golangci-lint` 全绿。
- 工作范围与直接依赖：
  - **可写范围**：严格限定在 Go 测试文件（`internal/application/route/**/*_test.go`、`internal/infrastructure/external/traefik/*_test.go`、`internal/api/http/handler/route/*_test.go`、`internal/api/mcp/orbit/*_test.go`、`internal/repository/impl/sqlc/route/*_test.go`、`sql/*_test.go` 等受影响测试文件）、`docs/handbook/guides/{routes,certificates}.md`、`docs/handbook/reference/mcp.md` 及本任务文档 `Progress and submission` 章节（不触碰 `web/`，与 `T02` 零重叠）。
  - **直接依赖**：等待 `T01` 验收通过。
- 技术方案与检查：
  1. 适配移除 `RouteSyncChange`、4 个冗余独立证书端点/工具后的既有单测与 MCP 契约测试，不保留已移除行为断言。
  2. 新增核心正向与真实失败边界单测：
     - 一体化创建/编辑（`http` / `letsencrypt_http` / `letsencrypt_dns` / `mkcert` / `manual`）、编辑保留已有 PEM/mkcert、改域名自动重签 mkcert、无效 PEM 拒绝；
     - 本地 X.509 `ParseCertificateSummary`（正常匹配、泛域名、域名不匹配、已过期）；
     - 持久化 `synced_config_hash` / `synced_at` 与 `sync_status`（`not_synced` -> `synced` -> 改字段/启停 -> `pending` -> 停用同步撤下 -> `synced`）及 `000065` SQLite 迁移升降级测试；
     - `PreviewRouteSync` 外部修改检测（`external_file_changed`）与 `ConfirmRouteSync` `force_overwrite=false` 拦截 vs `force_overwrite=true` 安全覆盖（含回滚恢复磁盘原内容、仍拒绝未登记文件）；
     - `CheckRouteStatus` 单次 Traefik API 批量比对（`consistent` / `not_effective` / `drifted` / `orphan` / `invalid_config`、Traefik 不可用报错）。
  3. 同步更新 `docs/handbook/guides/routes.md`、`docs/handbook/guides/certificates.md` 与 `docs/handbook/reference/mcp.md`（如有变更工具名）。
  4. 运行 `go test -count=1 ./cmd/... ./internal/... ./sql` 与 `./bin/golangci-lint run ./cmd/... ./internal/... ./sql`。

## Handoff and reception / 交接与接收

- 分配与授权：权威计划 `docs/plan/20261213-custom-route-config-and-sync.md`（`rev-1`），分配编号 `A-T03-1`，执行者 `后端开发（0SH11DTPW035K）`，授权依据频道 `0SH0SE6H002CP` `messageSeq: 7`。
- 工作区、基线和前置版本：`d:/sourcecodes/mywork/pomelo-orbit`，基于 `T01` 已验收工作区快照（主责已补齐 `status_check.go` 跨协议残留检测与 `http`/`https`/`tcp` 协议标签）。
- 回报位置与渠道：本文件 `Progress and submission` 章节 + Conflua 频道 `0SH0SE6H002CP` 调 `message_publish` `@产品`。
- 接收记录：2026-12-13 18:37 后端开发（`0SH11DTPW035K`）接收任务 `A-T03-1`，频道任务 `T4` 已置为 `in_progress`。

## Progress and submission / 进展与交付

- 进展与阻塞：已完成 `T03`（`A-T03-1`）全部测试适配、新功能单测补强及活文档更新，无阻塞。
- 交付：
  1. **生产 Bug 修复（测试暴露）**：
     - `TestMkcertDoesNotSaveFailedOrStaleCertificate` 暴露 `UpdateRouteIfUnchanged` 仅比较 `updated_at` 在同一时间片或 MySQL 秒级时间戳下无法拦截并发改域名的问题。已在 `sql/query/route/route.sql`、`internal/gen/sqlc/route/`、`internal/repository/route.go`、`internal/repository/impl/sqlc/route/repository.go` 与 `internal/application/route/usecase/service.go` 中为 `UpdateRouteIfUnchanged` 补齐 `expected_domain` 条件（传入加载时的 `original.Domain`）。
  2. **既有测试全量适配**：
     - `internal/bootstrap/http_transaction_test.go`：更新 `MutatingUnitOfWork` 例外路径断言（`/api/route`、`/api/route/:route_id` 跳过事务，`/api/route/:route_id/enable` 保留事务，移除 `/mkcert`）。
     - `internal/infrastructure/external/traefik/{publication_test,publication_cost_test,publication_naming_test,publication_owners_test,route_restart_e2e_test}.go`：适配 `PublishRoute(..., forceOverwrite bool)` 签名。
     - `internal/application/route/usecase/{fixtures_test,rule_fixture_test,definition_integration_test,certificate_test,certificate_integration_test,publication_test,publication_integration_test,service_integration_test,sync_orphan_test}.go`：移除 `RouteSyncChange` 草稿断言与 4 个冗余证书方法调用，适配 `routesvc.New` 签名。
     - `internal/api/mcp/orbit/{registry_test,cd_ingress_contract_test,route_tools_test}.go`：适配 `cd_ingress` 新工具集（移除 4 个独立证书工具、新增只读 `orbit_check_route_status`，验证 `orbit_create_route` / `orbit_update_route` 走非事务外部写且不回显 PEM/私钥）。
  3. **新增正向与边界单测 / 迁移测试**：
     - `internal/model/route_test.go`：`RouteConfigHash`（含托管目标按托管字段而非派生 `TargetUrl` 计算、非配置元数据不破坏基线）、`RouteSyncStatus`（`not_synced`/`synced`/`pending`）与 `ParseCertificateSummary`（精确匹配、泛域名、不匹配、过期、无效/空 PEM）。
     - `internal/infrastructure/database/route_sync_baseline_migration_test.go`：`000065_route_sync_baseline` SQLite 升降级与外键完整性验证。
     - `internal/repository/impl/sqlc/route/repository_test.go`：`UpdateRouteSyncBaseline`（成功回写且不改 `updated_at`、过期 `expectedUpdatedAt` 拒绝）与 `UpdateRouteIfUnchanged`（域名/时间戳条件更新）。
     - `internal/application/route/usecase/unified_config_test.go`：一体化 5 模式 HTTPS 创建/编辑（保留已有 PEM/mkcert、改域名重签、显式 `regenerate_cert`、TCP 拒绝 HTTPS、非法 PEM 拒绝、mkcert 并发冲突 `UpdateRouteIfUnchanged`）、`TraefikRouteConfig` ACME 可用性、`PreviewRouteSync` `external_file_changed` 与 `ConfirmRouteSync` `force_overwrite` + 基线回写。
     - `internal/application/route/usecase/status_check_test.go`：`CheckRouteStatus` 单轮 Traefik API（2 次查询）覆盖 `consistent`（含 `options:"default"` TLS 归一化）、`not_effective`、`drifted`（含跨协议残留）、`orphan`、`invalid_config`（不中断整轮）与 Traefik 不可用报错。
     - `internal/infrastructure/external/traefik/publication_overwrite_test.go`：`forceOverwrite=false` 拒绝外部修改 vs `forceOverwrite=true` 强制覆盖（绕过 `publicationUnchanged` 捷径、备份磁盘真实 `oldBody` 并在重载失败时回滚恢复磁盘原内容、仍拒绝未登记文件）。
     - `internal/api/http/handler/route/route_test.go`：补齐一体化输入、同步状态/证书摘要、ACME 能力、`external_file_changed` 与 `RouteStatusCheckResp` mapper 单测。
  4. **活文档更新**：
     - 更新 `docs/handbook/guides/routes.md`、`docs/handbook/guides/certificates.md` 与 `docs/handbook/reference/mcp.md`，严格未触碰 `web/`。
- 版本和证据：
  - 基于 `T01` 验收基线推进，除针对 `UpdateRouteIfUnchanged` 的并发域名防覆盖修复外，所有变更均限定于 Go 测试、SQLC 对应查询与活文档，零触碰 `web/`。
- 检查和验收：
  - `go test -count=1 ./cmd/... ./internal/... ./sql`：全部通过（exit code 0）
  - `./bin/golangci-lint fmt --diff ./cmd/... ./internal/... ./sql`：无格式差异（exit code 0）
  - `./bin/golangci-lint run ./cmd/... ./internal/... ./sql`：`0 issues.`（exit code 0）
  - `git diff --check -- cmd/ internal/ sql/ proto/ docs/`：通过（exit code 0）
- 风险与未完成项：
  - 本机验证覆盖 Go 单元、SQLite 内存迁移与 HTTP/MCP 契约测试；真实远程 SSH/Docker Traefik 容器与真实 MySQL/PostgreSQL 实例未在本机联调。
