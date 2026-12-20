# Plan / 计划：自定义路由配置一体化、单条主路径与分层状态检查

最后修改时间: 2026-12-13 19:26:00

## Review status / 审查状态

Accepted

## Intent basis / 意图依据

- 依据已接受的 [Intent](../intent/20261213-custom-route-config-and-sync.md)（`Review status: Accepted`，2026-12-13 频道 `0SH0SE6H002CP` `messageSeq: 7` 确认 Q1–Q4 均采纳推荐项 A；`messageSeq: 18`、`19` 确认采纳方案 A 彻底移除批量同步、补齐状态检查单条孤儿清理、同步成功弹出 toast 后自动关闭模态窗）。
- 覆盖全部验收项 `A01`–`A06`：路由与证书一体化表单与本地 X.509 摘要、彻底单条同步与单条孤儿清理（含 `FindPublicationOwners` 免盲扫优化）、DB 持久化同步基线与去除易失内存草稿、外部修改显式强制覆盖、基于单次 Traefik REST API 的显式「路由状态检查」、三库新迁移与全链路契约/质量门禁对齐。

## Technical decisions / 技术设计与决策

### 1. 数据模型与三库迁移（`000065_route_sync_baseline`）
- 不修改已执行迁移（`000001`–`000064`），新增三库迁移 `000065_route_sync_baseline`：
  - `sql/migration/sqlite/000065_route_sync_baseline.{up,down}.sql`：`synced_config_hash TEXT NOT NULL DEFAULT ''`、`synced_at DATETIME NULL`；
  - `sql/migration/mysql/000065_route_sync_baseline.{up,down}.sql`：`synced_config_hash VARCHAR(64) NOT NULL DEFAULT ''`、`synced_at DATETIME NULL`；
  - `sql/migration/postgres/000065_route_sync_baseline.{up,down}.sql`：`synced_config_hash TEXT NOT NULL DEFAULT ''`、`synced_at TIMESTAMP NULL`。
- 同步更新 `sql/schema/sqlite.sql`、`sql/schema/mysql.sql`、`sql/query/route/route.sql`，运行 `task sqlc`：
  - 所有 `route` SELECT 列增加 `synced_config_hash, synced_at`；
  - 新增条件更新 `UpdateRouteSyncBaseline :execrows`（`WHERE id = sqlc.arg(id) AND project_id = sqlc.arg(project_id) AND updated_at = sqlc.arg(expected_updated_at)`），仅写 `synced_config_hash` 与 `synced_at`，不改 `updated_at`，防止并发编辑覆盖同步基线；
  - 移除冗余的 `UpdateRouteCertificate` 查询（已被统一更新流程取代）。
- **配置指纹与同步状态（纯函数 `RouteConfigHash`）**：
  - 覆盖所有影响已发布 Traefik 文件的业务字段：`Name`、`Protocol`、`Domain`、`PathPrefix`、`TargetUrl`（托管目标按托管字段 `ServiceId`/`ComponentName`/`EndpointProtocol`/`EndpointContainerPort` 标识，自定义目标按 `TargetUrl`）、`ListenPort`、`Enabled`、`HTTPSEnabled`、`CertType`、`AcmeChallenge` 以及存储证书（`CertPEM` + `CertKey`）的 sha256。
  - `sync_status` 派生三态：
    - `not_synced`：`SyncedConfigHash == ""`（新建或迁移前存量路由，未建立基线）；
    - `synced`：`SyncedConfigHash != "" && SyncedConfigHash == RouteConfigHash(route)`；
    - `pending`：`SyncedConfigHash != "" && SyncedConfigHash != RouteConfigHash(route)`。
  - 每次 `ConfirmRouteSync` 对某条仍在 DB 中的路由执行成功（无论启用发布还是停用撤下）后，回写其 `synced_config_hash = RouteConfigHash(route)` 与 `synced_at = now`。

### 2. 路由与证书一体化契约 + 本地 X.509 摘要（Q1=A, Q4=A）
- **统一配置写入口（去除新旧双轨）**：
  - `RouteCreateReq` 新增 `optional string https_mode`（`""` 默认 `"http"`，枚举 `"http"` / `"letsencrypt_http"` / `"letsencrypt_dns"` / `"mkcert"` / `"manual"`）与 `optional string pem_content`；
  - `RouteUpdateReq` 新增 `optional string https_mode`、`optional string pem_content`、`optional bool regenerate_cert`；
  - 移除 4 个冗余独立证书写端点（`POST /api/route/:route_id/cert`、`DELETE /api/route/:route_id/https`、`POST /api/route/:route_id/letsencrypt`、`POST /api/route/:route_id/mkcert`）、对应 usecase 方法和 4 个零散 MCP 工具，统一收口至 `CreateRoute` / `UpdateRoute`（HTTP & MCP）；保留 `POST /api/route/:route_id/enable` 与 `POST /api/route/:route_id/disable` 供列表/详情一键更新期望启停状态。
  - 证书应用语义：
    - `tcp` 协议强制清空 HTTPS 与证书，拒绝指定非 `"http"` 的 `https_mode`；
    - `http` 模式清空 `HTTPSEnabled=false, CertPEM=nil, CertKey=nil, CertType="manual", AcmeChallenge="http"`；
    - `letsencrypt_http` / `letsencrypt_dns` 校验公开注册域名与 Gateway ACME 能力，清空 `CertPEM`/`CertKey`；
    - `manual` 提供 `pem_content` 时使用共享 `splitPEM` 拆分并调用 `tls.X509KeyPair` 校验配对；编辑已有 `manual` 路由且未传新 `pem_content` 时保留原证书，从非 `manual` 切换为 `manual` 时必传 `pem_content`；
    - `mkcert` 在新建、从非 `mkcert` 切换、域名变化或 `regenerate_cert=true` 时，在数据库事务外调用 `certificateGenerator.Generate(ctx, domain)`；编辑 `mkcert` 路由且域名未变且未请求重签时保留已有证书。
- **HTTP 写事务边界**：
  - `internal/bootstrap/http.go` 的 `MutatingUnitOfWork` 例外列表移除 `"/api/route/:route_id/mkcert"`，加入 `"/api/route"` 与 `"/api/route/:route_id"`，确保 `mkcert` 外部进程调用绝不持数据库事务；`CreateRoute` / `UpdateRoute` 在外部调用后用短操作/乐观并发条件落库。
- **本地 X.509 静态解析（`ParseCertificateSummary`）**：
  - 对携带 `CertPEM` 的路由，纯内存解析首个 `CERTIFICATE` block，输出 `RouteCertificateSummary`（`subject`、`dns_names`、`issuer`、`not_before`、`not_after`、`expired`、`matches_domain` — 后者使用 `x509.Certificate.VerifyHostname(route.Domain) == nil` 判断）。
- **ACME 能力统一返回**：
  - `TraefikConfigResp`（`GET /api/route/traefik/config`）新增 `http01_available`、`dns01_available`、`acme_challenge_hint`，供新建与编辑弹窗在零额外请求下判断 ACME 可选状态；
  - `ListRoutes`、`RouteForUser`、`CreateRoute`、`UpdateRoute`、`EnableRoute`、`DisableRoute` 统一填充 `sync_status`、`synced_at`、`cert_summary` 及 ACME 能力（列表页仅查一次 Gateway 配置复用，避免 N+1）。

### 3. 去易失草稿 + 外部修改显式「强制覆盖」（Q2=A, Q3=A）
- **移除 `RouteSyncChange`**：
  - Proto、DTO、Usecase（`sync.go` / `sync_change.go`）、HTTP Handler、MCP 与 Web 前端一并移除 `changes`（`RouteSyncChange`）与 `business_save`，彻底消除前端 `pendingEnabled` 内存草稿与 `pending_sync` / `pending_certificate` URL query。
- **外部修改检测与显式强制覆盖**：
  - `RouteSyncPlanItemResp` 新增 `bool external_file_changed`：当已登记发布记录满足 `Phase != "pending" && ActualFingerprint != "" && ActualFingerprint != Fingerprint` 时置为 `true`。
  - `RouteSyncConfirmReq` 新增 `bool force_overwrite`（默认 `false`），透传到 `RouteConfigPublisher.PublishRoute(..., forceOverwrite bool)`。
  - `forceOverwrite == false` 时维持现有防篡改冲突（`route_sync_file_changed`）；`forceOverwrite == true` 时允许覆盖当前路由已登记的被修改文件，同时用磁盘上实际读到的 `oldBody` 写入 `previous.yaml` 并设置 `item.PreviousFingerprint = digest(oldBody)` 以保障回滚链不断裂，且禁用 `publicationUnchanged` 捷径；**仍然拒绝覆盖未登记或归属其他路由的同名文件**。

### 4. L2 显式「路由状态检查」（`GET /api/route/status-check`）
- 新增单数只读路由 `GET /api/route/status-check?project_id=<id>`（注册在 `GET /api/route/:route_id` 之前，天然不进入 HTTP 写事务），及 MCP 只读工具 `orbit_check_route_status`。
- 执行逻辑（`internal/application/route/usecase/status_check.go`）：
  1. 鉴权 + 读取项目 Gateway 配置 + `ListAllRoutes`；
  2. 打开单次请求会话（`OpenSession`），仅调用 **1 轮** Traefik REST API（`ListRouters` + `ListServices`，零 SFTP 文件读取、零 `docker exec`/`docker inspect`）；
  3. 仅过滤 `provider == "file"` 且名称匹配平台受管命名约定 `route-<code>-route@file` / `route-<code>-service@file` 的资源；
  4. 对每条业务路由解析托管上游（若上游服务/组件已删除，不中断整轮检查，标为 `invalid_config`），复用与 `traefik` 同构的期望规则构造与字段比对逻辑，产出 `runtime_status`：
     - `consistent`（规则、入口、目标、TLS 与启停均一致）；
     - `not_effective`（期望启用但网关缺失对应 `@file` router/service）；
     - `drifted`（期望启用但 rule/entrypoints/target/tls/status 存在差异，或期望停用但网关仍存在对应资源）；
     - `orphan`（网关存在 `route-<code>-route@file` 但项目 DB 无对应编码记录）；
     - `invalid_config`（DB 启用但托管上游无效）。
  5. 返回 `RouteStatusCheckResp`（含 `route_id`、`route_name`、`protocol`、`recorded_enabled`、`sync_status`、`runtime_status`、`expected_rule`、`observed_rule`、`differences`）。

### 5. 前端交互与组件收敛（`web/`）
- 新建共享业务弹窗 `web/src/components/route/RouteFormDialog.vue`（创建/编辑共用，删除 `RouteCertificateDialog.vue` 及其旧测试），集成规则、启用开关、HTTPS/证书方式、PEM 读取、改域名提示、已有证书摘要，以及「保存」+「保存并同步」双动作。
- 改造 `RoutePage.vue`：移除内存草稿与顶部「全部同步」入口，工具栏仅保留「状态检查」与「创建路由」；新增列表同步状态徽章、行内单条「同步」按钮、一键落库「启用/停用」；为 `domain` 与 `path_prefix` 列补齐 `max-w-0` + `AppTruncatedText` 防止长路径溢出压列。
- 改造 `RouteDetail.vue`：移除内存草稿，展示同步状态、上次同步时间与 X.509 静态证书摘要（覆盖域名、到期时间、过期/域名不匹配提示），编辑证书复用 `RouteFormDialog`，单条同步复用 `RouteSyncDialog`（仅传 `routeId`）。
- 改造 `RouteSyncDialog.vue`：彻底收敛为单条同步弹窗（`routeId?: string` / `orphanRouteName?: string`，移除 `scope`、`routeIds` 及批量循环状态）；保留 `external_file_changed` 警告徽章与显式「强制覆盖外部修改的文件」复选框；同步成功后弹出 toast 并立即自动关闭模态窗（失败保留模态窗以便查看诊断与重新预览）。
- 新建 `web/src/views/route/components/RouteStatusCheckDialog.vue`（对齐 `ServiceStatusCheckDialog.vue` 样式与固定列宽），展示期望 vs 网关实态差异，行内对 `not_effective`/`drifted` 提供单条「同步」、对 `orphan` 提供单条「清理」，底部移除「同步异常项」批量按钮（仅保留「关闭」与「重新检查」）。

### 6. `rev-2` 彻底移除批量同步与单条孤儿清理设计（2026-12-13 `messageSeq: 18`–`19`）
- **Proto 与 HTTP/MCP 单条契约收敛**（移除 `scope`、`route_ids`、`items`、`results` 数组，不保留旧字段兼容）：
  - `RouteSyncPreviewReq { string route_id = 1; string orphan_route_name = 2; }`（二选一互斥，均为空或同时提供均返 `KindValidation`）。
  - `RouteSyncPreviewResp { RouteSyncPlanItemResp item = 1; }`。
  - `RouteSyncConfirmReq { string route_id = 1; string business_hash = 2; string publication_hash = 3; bool force_overwrite = 4; }`。
  - `RouteSyncConfirmResp { string message = 1; string code = 2; RouteSyncResultResp result = 3; string request_id = 4; }`。
  - MCP `orbit_preview_route_sync`（`route_id` / `orphan_route_name`）与 `orbit_confirm_route_sync`（`route_id` / `business_hash` / `publication_hash` / `force_overwrite`）同步收敛为单条契约。
- **单条孤儿路由清理语义（`orphan_route_name`）**：
  - `PreviewRouteSync` 收到 `orphan_route_name` 时：先确认项目 DB 中不存在同名活路由（存在则返回 `KindConflict`）；再调用 `FindPublicationOwners(ctx, projectId, gateway, []string{orphanName})`；过滤掉 DB 中仍存在的活路由（如因未同步改名导致原文件仍归活路由所有，则返回 `route_sync_orphan_owned_by_live_route`）；若无受管已删发布记录，返回 `route_sync_orphan_unmanaged`（绝不删除未登记的未知文件）；若多条已删记录争抢同一文件，返回 `route_sync_publication_ownership_conflict`；命中唯一已删记录时以 `Enabled=false`、`deleted=true` 构建单条撤下预览（含 `external_file_changed` 与冻结哈希，返回的 `item.route_id` 为该已删记录 ID）。
  - `ConfirmRouteSync` 仅凭 `route_id`（活路由或已删发布记录 ID）执行单条核验与 `PublishRoute(..., forceOverwrite)`，无需二次目录扫描，完整复用防篡改、强制覆盖备份与回滚安全边界。
- **`FindPublicationOwners` 免盲扫优化 & Port 收敛**：
  - `traefik.RouteManager.FindPublicationOwners` 先执行一次 `files.ListFiles(ctx, target, path.Join(base, "gateway", "dynamic"))`，仅保留磁盘实际存在 `route-<name>.yaml` 的目标名称；若无任何目标文件存在，直接返回空 map，完全跳过 `.orbit/route-publication` 目录列举与 `state.json` 串行 SFTP 读取。
  - 从 `routeport.RouteConfigPublisher` 接口移除仅用于 `scope=project` 的 `ListPublicationRouteIds`（`RouteManager` 内部改为私有辅助方法 `listPublicationRouteIds` 供 `FindPublicationOwners` 使用）。

## Implementation steps / 实施步骤

1. **T01（后端全链路契约与业务实现，`后端开发`）**：完成三库迁移 `000065`、Schema/SQLC 生成、Proto 定义与 Go/TS 生成、Model/Repo/Usecase（一体化配置、X.509 摘要、同步基线、去草稿、状态检查）、Traefik 强制覆盖、HTTP Handler/Routes/Bootstrap 及 MCP 工具更新，确保 `task sqlc`、`task proto`、`go build ./...` 通过。
2. **T02（前端 UI 改造与轻量单测，`前端开发`，依赖 T01）**：基于 T01 生成的 TS Proto 与后端契约，实现 `RouteFormDialog`、`RouteStatusCheckDialog`、改造 `RoutePage` / `RouteDetail` / `RouteSyncDialog` / `routeApi` / 双语文案，删除 `RouteCertificateDialog`，补齐前端轻量单测并通过 `corepack pnpm typecheck`、`lint:fix`、`test`。
3. **T03（后端测试适配与补强 + 活文档更新，`后端开发`，依赖 T01，与 T02 并行）**：适配并补齐 Route/Traefik/HTTP/MCP/SQL 迁移测试（遵循轻量正向与真实边界测试原则），同步更新 `docs/handbook/guides/routes.md` 与 `docs/handbook/guides/certificates.md`，确保 `go test -count=1 ./cmd/... ./internal/... ./sql` 与 `golangci-lint` 全绿。
4. **T04（`rev-2` 后端彻底移除批量同步、补齐单条孤儿清理与免盲扫优化 + Go 测试与活文档，`后端开发`）**：更新 Proto 与代码生成（含 TS Proto）、收口 `dto`/`port`/`usecase`/`traefik`/`http`/`mcp` 为纯单条同步 + `orphan_route_name` 孤儿清理 + `FindPublicationOwners` `gateway/dynamic` 预检、适配与补齐后端测试、更新 `docs/handbook/guides/routes.md` 与 `docs/handbook/reference/mcp.md`。
5. **T05（`rev-2` 前端彻底移除批量同步、单条同步成功自动关闭模态窗、孤儿行内清理与长路径截断修复，`前端开发`，依赖 T04）**：基于 T04 生成的 TS Proto 更新 `routeApi`、`RouteSyncDialog.vue`（纯单条 + 成功后 toast 并自动关闭）、`RoutePage.vue`（移除顶部「全部同步」、修复 `path_prefix` / `domain` 截断）、`RouteDetail.vue`、`RouteStatusCheckDialog.vue` & `routeStatusCheck.ts`（移除底部「同步异常项」、为 `orphan` 行增加「清理」按钮）、双语文案与轻量单测。
6. **主责合流审查与最终验收（`产品`，依赖 T04、T05）**：审阅全部真实 `git diff`、独立复跑 `task check`、`task test`、`go test -count=1 ./cmd/... ./internal/... ./sql`、`git diff --check`，更新验证记录并向用户交付最终验收结果。

## Tasks and coordination / 子任务与协调

- 方案修订、权威协调根与主责：`rev-2`，权威协调根 `d:/sourcecodes/mywork/pomelo-orbit`，主责 `产品（0SH0SGRXC03CN）`。
- 阶段授权：Conflua 频道 `0SH0SE6H002CP` `messageSeq: 7`（首轮实现授权）与 `messageSeq: 18`、`19`（`rev-2` 彻底移除批量同步与同步成功自动关闭弹窗授权）。

| ID | 任务文档 | 直接前置任务与版本要求 | 预期交付与验收归属 |
| --- | --- | --- | --- |
| T01 | `docs/task/20261213-custom-route-config-and-sync/T01-backend-route-contract-and-sync.md` | 无（基线 `ed46de3c`） | 三库迁移 `000065`、SQLC/Proto 生成物、Route/Traefik/HTTP/MCP 后端实现；覆盖 `A01`–`A06` 后端部分 |
| T02 | `docs/task/20261213-custom-route-config-and-sync/T02-frontend-route-ux-and-status-check.md` | `T01`（已审查接受，TS Proto 已生成） | `RouteFormDialog`、`RouteStatusCheckDialog`、`RoutePage`/`RouteDetail`/`RouteSyncDialog` 改造、双语文案与轻量单测；覆盖 `A01`–`A06` 前端部分 |
| T03 | `docs/task/20261213-custom-route-config-and-sync/T03-backend-tests-and-handbook.md` | `T01`（已审查接受） | 后端单测/迁移测试/MCP 契约测试全量适配与补强 + 路由/证书活文档更新；覆盖 `A01`–`A06` 后端验证与文档 |
| T04 | `docs/task/20261213-custom-route-config-and-sync/T04-backend-single-route-sync-and-orphan-cleanup.md` | `T03`（`rev-1` 已验收） | 后端彻底移除 `scope=project` 与多路由批量同步、补齐 `orphan_route_name` 单条孤儿清理与 `FindPublicationOwners` 预检优化、重新生成 Proto（Go & TS）、更新 Go 测试与活文档；覆盖 `rev-2` `A02`/`A04`/`A06` 后端部分 |
| T05 | `docs/task/20261213-custom-route-config-and-sync/T05-frontend-single-route-sync-and-ux-polish.md` | `T04`（已审查接受，最新 TS Proto 已生成） | 前端移除顶部「全部同步」与状态检查底部「同步异常项」、`RouteSyncDialog` 纯单条化与成功后 toast 自动关闭模态窗、状态检查 `orphan` 行单条「清理」、列表长路径截断修复与轻量单测；覆盖 `rev-2` `A02`/`A04`/`A06` 前端部分 |

| ID | 执行状态 | 执行者 | 分配编号 | 工作基线或交付位置 | 审查结论或阻塞 |
| --- | --- | --- | --- | --- | --- |
| T01 | accepted | 后端开发（`0SH11DTPW035K`） | `A-T01-1` | 共享工作区（基于 `ed46de3c`，已审查并由主责补齐 `status_check.go` 跨协议残留检测与协议标签） | 已验收，`go build` / `task sqlc` / `task proto` / `git diff --check` 全过 |
| T02 | accepted | 前端开发（`0SH11F0JR017V`） | `A-T02-1` | 共享工作区 `web/src/`（主责顺手收敛 `RouteSyncDialog.vue` `hasExternalFileChanged` 为检查当前 `preview.items`） | 已验收，web `typecheck`/`lint`/`format`/`test`（54 文件 244 用例）全过 |
| T03 | accepted | 后端开发（`0SH11DTPW035K`） | `A-T03-1` | 共享工作区 Go 测试、`sql/query` 并发域名保护修复与 `docs/handbook/` | 已验收，`go test -count=1 ./cmd/... ./internal/... ./sql` 与 `golangci-lint`（0 issues）全过 |
| T04 | accepted | 后端开发（`0SH11DTPW035K`） | `A-T04-1` | 共享工作区后端、`proto/`、`web/src/gen/`、`docs/handbook/` | 已验收，单条同步/孤儿清理/免盲扫优化/Go 全测/`golangci-lint`（0 issues）全过 |
| T05 | accepted | 前端开发（`0SH11F0JR017V`） | `A-T05-1` | 共享工作区 `web/src/`（主责顺手修正 `RouteSyncDialog.vue` 确认阶段直接通过 `syncRow.value` 赋值以确保 Vue 3 响应式更新） | 已验收，web `typecheck`/`lint`/`format`/`test`（55 文件 244 用例）与全量门禁全过 |

- 集成顺序与责任：`rev-2` 采用严格串行无冲突边界——`T04` 独占 `proto/`、后端 Go 代码与测试、`web/src/gen/` 与 `docs/handbook/`；`T04` 经主责审查通过后，再派发 `T05`（严格限定 `web/src/` 不含 `web/src/gen/`）；合流后由主责统一复跑全量门禁。
- 分配历史：
  - `2026-12-13 18:25`：`T01` 分配给 `后端开发（0SH11DTPW035K）`，编号 `A-T01-1`，依据频道 `0SH0SE6H002CP` `messageSeq: 7`。
  - `2026-12-13 18:38`：`T01` 审查验收通过；并行分配 `T02`（`A-T02-1`，`前端开发 0SH11F0JR017V`）与 `T03`（`A-T03-1`，`后端开发 0SH11DTPW035K`）。
  - `2026-12-13 18:47`：`T02`、`T03` 均经真实 diff 审查并验收通过；主责完成首轮门禁与验证报告 `docs/verification/20261213-custom-route-config-and-sync.md`。
  - `2026-12-13 19:12`：依据频道 `0SH0SE6H002CP` `messageSeq: 18`、`19`，方案修订至 `rev-2`，新增 `T04`（分配给 `后端开发 0SH11DTPW035K`，`A-T04-1`）与 `T05`（预留给 `前端开发 0SH11F0JR017V`，待 `T04` 验收后派发）。
  - `2026-12-13 19:21`：`T04` 经真实代码审阅与 Go 回归验收通过；立即派发 `T05`（`A-T05-1`，频道任务 `T7`）给 `前端开发（0SH11F0JR017V）`。
  - `2026-12-13 19:26`：`T05` 经真实代码审阅（顺手修正 `RouteSyncDialog.vue` `syncRow.value` 响应式赋值）并验收通过；主责完成 `rev-2` 全量质量门禁并更新验证报告。

## Checks and review / 检查与审查记录

- 必跑门禁（2026-12-13 19:25 `rev-2` 主责合流独立复跑）：`task check`（exit 0，`0 issues.`）、`task test`（exit 0，Web 55 文件 244 用例 + Go unit 全过）、`go test -count=1 ./cmd/... ./internal/... ./sql`（exit 0）、`git diff --check`（exit 0）。
- 验证记录：`docs/verification/20261213-custom-route-config-and-sync.md`。
- 已知环境边界：本机验证覆盖单元、SQLite 内存迁移与前端轻量测试；真实远程 SSH/Docker Traefik 容器、真实 MySQL/PostgreSQL 实例与实机浏览器操作留作后续验证，已在验收报告中如实注明。
