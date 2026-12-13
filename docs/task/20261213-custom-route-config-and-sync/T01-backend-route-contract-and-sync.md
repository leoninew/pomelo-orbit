# Task / 子任务 T01：backend-route-contract-and-sync

最后修改时间: 2026-12-13 18:25:00

## Review status / 审查状态

Accepted

## Parent and scope / 父任务与范围

- 总意图与权威总计划：`docs/intent/20261213-custom-route-config-and-sync.md`、`docs/plan/20261213-custom-route-config-and-sync.md`（`T01`、`rev-1`）
- 交付与验收：交付后端全链路契约（三库迁移 `000065`、SQLC/Proto 生成物、Route/Traefik/HTTP/MCP 生产代码），覆盖 `A01`–`A06` 后端与契约部分，保证 `go build ./...` 及代码生成物干净无错，为 `T02`（前端）与 `T03`（后端测试与活文档）提供稳定基线。
- 工作范围与直接依赖：
  - **可写范围**：
    - `sql/migration/{sqlite,mysql,postgres}/000065_route_sync_baseline.{up,down}.sql`（**禁止修改 `000001`–`000064`**）
    - `sql/schema/{sqlite,mysql}.sql`、`sql/query/route/route.sql` 及 `task sqlc` 生成的 `internal/gen/sqlc/route/`
    - `proto/orbit/v1/route/{route,traefik}.proto` 及 `task proto` 生成的 `internal/gen/proto/orbit/v1/route/`、`web/src/gen/proto/orbit/v1/route/`
    - `internal/model/route.go`
    - `internal/repository/route.go`、`internal/repository/impl/sqlc/route/repository.go`
    - `internal/application/route/{dto,port,usecase}/`（非测试文件）
    - `internal/infrastructure/external/traefik/{publication,route}.go`（及必要同包非测试文件）
    - `internal/api/http/handler/route/{mapper,route}.go`、`internal/api/http/routes/route.go`、`internal/bootstrap/http.go`
    - `internal/api/mcp/orbit/{types,cd_ingress_tools,cd_mapper}.go`
    - 以及本任务文档 `Progress and submission` 章节
  - **不写范围**：不修改 `web/src/` 手写业务代码（由 `T02` 负责，仅允许 `task proto` 自动更新 `web/src/gen/proto/orbit/v1/route/`）；测试文件修改留待 `T03`（除非少量测试因签名变动需要留在 `T03` 统一适配，本任务以 `go build ./cmd/... ./internal/...` 和生成物完整为验收线）。
  - **前置依赖**：无（基于 `ed46de3c`）。
- 技术方案与检查：
  1. 新增三库迁移 `000065_route_sync_baseline`（`synced_config_hash`、`synced_at`），更新 `sql/schema/` 与 `sql/query/route/route.sql`（含 `UpdateRouteSyncBaseline`，移除 `UpdateRouteCertificate`），运行 `task sqlc`。
  2. 更新 `proto/orbit/v1/route/{route,traefik}.proto`：
     - `TraefikConfigResp` 新增 `http01_available`、`dns01_available`、`acme_challenge_hint`；
     - `RouteResp` 新增 `sync_status`、`synced_at`、`cert_summary`（`RouteCertificateSummaryResp`）；
     - `RouteCreateReq` 新增 `https_mode`、`pem_content`；`RouteUpdateReq` 新增 `https_mode`、`pem_content`、`regenerate_cert`；
     - 移除 `RouteSyncChange`、`RouteLetsEncryptEnableReq`、`RouteMkcertEnableReq`、`RouteSyncPreviewReq.changes`、`RouteSyncConfirmReq.changes`、`RouteSyncResultResp.business_save`；
     - `RouteSyncPlanItemResp` 新增 `external_file_changed`；`RouteSyncConfirmReq` 新增 `force_overwrite`；
     - 新增 `RouteStatusCheckItemResp` 与 `RouteStatusCheckResp`；
     - 运行 `task proto`。
  3. 后端实现：
     - `RouteConfigHash` 与 `sync_status`（`not_synced` / `pending` / `synced`）计算，及 `ParseCertificateSummary` 本地 X.509 解析（`VerifyHostname(route.Domain)`）。
     - `CreateRoute` / `UpdateRoute` 整合 `https_mode` / `pem_content` / `regenerate_cert`；`internal/bootstrap/http.go` 将 `"/api/route"`、 `"/api/route/:route_id"` 加入 `MutatingUnitOfWork` 例外并移除 `"/api/route/:route_id/mkcert"`；`mkcert` 生成在事务外执行，落库注意乐观并发防覆盖。移除 4 个冗余独立证书端点与 usecase 方法。
     - `PreviewRouteSync` 填充 `external_file_changed`；`ConfirmRouteSync` 移除草稿保存逻辑，透传 `force_overwrite` 到 `PublishRoute`，发布成功后通过 `UpdateRouteSyncBaseline` 回写基线。
     - `traefik/publication.go` 实现 `forceOverwrite`：仅允许覆盖当前路由已登记的被外部修改文件，备份当前磁盘真实 `oldBody` 且 `PreviousFingerprint = digest(oldBody)`，跳过 `publicationUnchanged` 捷径；仍拒绝未登记/他人文件。
     - 新增 `CheckRouteStatus`（`GET /api/route/status-check`，注册在 `/api/route/:route_id` 之前）：单次 `OpenSession` + 1 轮 Traefik API（`ListRouters` + `ListServices`）全项目 `@file` 资源比对，输出 `consistent` / `not_effective` / `drifted` / `orphan` / `invalid_config`、`expected_rule`、`observed_rule`、`differences`。
     - 同步更新 MCP 工具（`orbit_create_route`、`orbit_update_route`、`orbit_preview_route_sync`、`orbit_confirm_route_sync`、新增 `orbit_check_route_status`，移除 4 个冗余证书工具，更新 `routeOutput`）。
  4. 遵循 `AGENTS.md`（不留兼容层、API 单数、缩写首字母大写 `Id`/`Url`/`Api` 与协议全大写 `HTTP`/`HTTPS`/`TCP`/`TLS`/`PEM`/`ACME`/`DNS`）。
  5. 检查命令：`task sqlc`、`task proto`、`go build ./cmd/... ./internal/...`、`git diff --check`。

## Handoff and reception / 交接与接收

- 分配与授权：权威计划 `docs/plan/20261213-custom-route-config-and-sync.md`（`rev-1`），分配编号 `A-T01-1`，执行者 `后端开发（0SH11DTPW035K）`，授权依据频道 `0SH0SE6H002CP` `messageSeq: 7`。
- 工作区、基线和前置版本：`d:/sourcecodes/mywork/pomelo-orbit`，HEAD `ed46de3c`。
- 回报位置与渠道：本文件 `Progress and submission` 章节 + Conflua 频道 `0SH0SE6H002CP` 调 `message_publish` `@产品`。
- 接收记录：2026-12-13 18:26 后端开发（`0SH11DTPW035K`）接收任务 `A-T01-1`（基线 `ed46de3c`），频道任务 `T2` 已置为 `in_progress`。

## Progress and submission / 进展与交付

- 进展与阻塞：已完成 `T01`（`A-T01-1`）全部后端与契约改动，无阻塞。
- 交付：
  1. **三库迁移与 SQLC**：
     - 新增 `sql/migration/{sqlite,mysql,postgres}/000065_route_sync_baseline.{up,down}.sql`（`synced_config_hash`、`synced_at`），未修改 `000001`–`000064`；
     - 更新 `sql/schema/{sqlite,mysql}.sql` 与 `sql/query/route/route.sql`（`ListAllRoutes`、`ListEnabledRoutesByProjectId`、`RouteById`、`RouteByProjectIdAndDomain` 补齐 `synced_config_hash, synced_at`；新增 `UpdateRouteIfUnchanged`、`UpdateRouteSyncBaseline`；移除 `UpdateRouteCertificate`）；
     - 运行 `task sqlc` 重新生成 `internal/gen/sqlc/`。
  2. **Proto 与代码生成**：
     - 更新 `proto/orbit/v1/route/traefik.proto`（`TraefikConfigResp` 新增 `http01_available`、`dns01_available`、`acme_challenge_hint`）；
     - 更新 `proto/orbit/v1/route/route.proto`（新增 `RouteCertificateSummaryResp`、`RouteStatusCheckItemResp`、`RouteStatusCheckResp`；`RouteResp` 新增 `sync_status`/`synced_at`/`cert_summary`；`RouteCreateReq`/`RouteUpdateReq` 整合 `https_mode`/`pem_content`/`regenerate_cert`；`RouteSyncPlanItemResp` 新增 `external_file_changed`；`RouteSyncConfirmReq` 新增 `force_overwrite`；移除 `RouteSyncChange`、`RouteLetsEncryptEnableReq`、`RouteMkcertEnableReq`、`RouteSyncPreviewReq.changes`、`RouteSyncConfirmReq.changes`、`RouteSyncResultResp.business_save`）；
     - 运行 `task proto` 重新生成 `internal/gen/proto/orbit/v1/route/` 与 `web/src/gen/proto/orbit/v1/route/`。
  3. **Model / Repository / Usecase / Traefik**：
     - `internal/model/route.go`：新增 `SyncedConfigHash`、`SyncedAt`、`SyncStatus`、`RouteCertificateSummary`、`RouteConfigHash`、`RouteSyncStatus`、`ParseCertificateSummary`（`VerifyHostname(route.Domain)`），提取共享 `HTTPRouteMatchRule` 与 `RouteCertResolver`；
     - `internal/repository/route.go` & `internal/repository/impl/sqlc/route/repository.go`：映射基线字段，提供 `UpdateRouteIfUnchanged` 与 `UpdateRouteSyncBaseline`，移除 `UpdateRouteCertificate`；
     - `internal/application/route/{dto,port,usecase}/`：
       - `CreateRoute` / `UpdateRoute` 统一处理 `http` / `letsencrypt_http` / `letsencrypt_dns` / `mkcert` / `manual` 配置与校验，`mkcert` 外部生成在事务外执行并使用 `UpdateRouteIfUnchanged` 防并发覆盖；
       - `ListRoutes`（单次加载 Gateway 配置防 N+1）、`RouteForUser`、`CreateRoute`、`UpdateRoute`、`EnableRoute`、`DisableRoute` 统一填充 `sync_status`、`synced_at`、`cert_summary` 与 ACME 能力；`TraefikRouteConfig` 填充 ACME 可用性；
       - 移除 `RouteSyncChange` 草稿保存与 4 个冗余证书方法（`sync.go`、`sync_change.go`、`sync_orphan.go`）；`PreviewRouteSync` 填充 `external_file_changed`；`ConfirmRouteSync` 透传 `force_overwrite` 并在发布成功后调用 `UpdateRouteSyncBaseline` 回写基线；
       - 新增 `internal/application/route/usecase/status_check.go`（`CheckRouteStatus`）：单次 `OpenSession` + 1 轮 Traefik API（`ListRouters` + `ListServices`）全项目 `@file` 资源比对，输出 `consistent`/`not_effective`/`drifted`/`orphan`/`invalid_config`，上游失效单独标 `invalid_config` 不中断整轮检查；
     - `internal/infrastructure/external/traefik/{publication,route}.go`：`PublishRoute(..., forceOverwrite bool)` 支持显式强制覆盖当前路由已登记的被修改文件（备份磁盘真实 `oldBody` 并设置 `PreviousFingerprint = digest(oldBody)` 与 `item.Previous.Fingerprint = item.PreviousFingerprint` 保证回滚链完整，跳过 `publicationUnchanged` 捷径），仍拒绝覆盖未登记或他人文件。
  4. **HTTP / Bootstrap / MCP**：
     - `internal/api/http/routes/route.go` & `internal/api/http/handler/route/{mapper,route}.go`：注册 `GET /api/route/status-check` 于 `GET /api/route/:route_id` 之前，移除 4 个冗余证书端点，对齐全部 DTO/Proto 映射；
     - `internal/bootstrap/http.go`：`MutatingUnitOfWork` 例外移除 `"/api/route/:route_id/mkcert"`，加入 `"/api/route"` 与 `"/api/route/:route_id"`；`routesvc.New` 移除未使用的 `transactionRunner`；
     - `internal/api/mcp/orbit/{types,cd_ingress_tools,cd_mapper}.go`：更新 `orbit_create_route`/`orbit_update_route`（改为 `addExternalWriteTool` 并整合 HTTPS 参数）、`orbit_get_traefik_route_config`、`orbit_preview_route_sync`、`orbit_confirm_route_sync` 与 `routeOutput`，新增只读 `orbit_check_route_status`，移除 4 个冗余证书工具。
- 版本和证据：
  - 基于基线 `ed46de3c`（工作区仅含 `T01` 授权范围内生产代码、迁移、Schema 与 SQLC/Proto 生成物，未修改 `web/src/` 手写业务代码及 `*_test.go`）。
- 检查和验收：
  - `task sqlc`：通过（exit code 0）
  - `task proto`：通过（exit code 0）
  - `go build ./cmd/... ./internal/...`：通过（exit code 0）
  - `git diff --check`：通过（exit code 0）
  - `./bin/golangci-lint fmt --diff`（针对本次修改的 Go 生产文件）：通过（无格式差异）
- 风险与未完成项：
  - **测试适配交接（`T03`）**：因 `PublishRoute` 新增 `forceOverwrite` 参数、移除 `RouteSyncChange`、`routesvc.New` 移除 `transactionRunner` 及移除 4 个独立证书方法，以下现有测试文件需在 `T03` 统一适配与补强：`internal/infrastructure/external/traefik/publication*_test.go`、`internal/application/route/usecase/{certificate_integration,service_integration,publication*,fixtures}_test.go`、`internal/api/http/handler/route/route_test.go`、`internal/bootstrap/http_transaction_test.go`、`internal/api/mcp/orbit/{registry,cd_ingress_contract,route_tools}_test.go`。
  - **前端适配交接（`T02`）**：`web/src/gen/proto/orbit/v1/route/{route,traefik}.ts` 已由 `task proto` 更新；因移除了 `RouteSyncChange` 等旧字段，`web/src/` 手写代码需在 `T02` 按新契约同步改造。
  - **实机验证边界**：本次未连接真实远程 SSH/Docker Traefik 容器或 MySQL/PostgreSQL 实例。
