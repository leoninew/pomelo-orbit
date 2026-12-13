# Task / 子任务 T04：后端彻底移除批量同步、单条孤儿清理与免盲扫优化

最后修改时间: 2026-12-13 19:12:00

## Coordination metadata / 协调信息

- **Task ID**：`T04`（频道任务 `T6`）
- **Plan basis**：[Plan `rev-2`](../../plan/20261213-custom-route-config-and-sync.md)
- **Authoritative root**：`d:/sourcecodes/mywork/pomelo-orbit`
- **Owner / Assignee**：`后端开发（0SH11DTPW035K）`
- **Assignment ID**：`A-T04-1`
- **Status**：`in_progress`
- **Depends on**：`T03`（`rev-1` 已验收）
- **Coverage**：`A02`、`A04`、`A06`（`rev-2` 后端、Proto 生成、Go 测试与活文档）

## Goal and scope / 目标与范围

依据用户 2026-12-13 在 Conflua 频道 `0SH0SE6H002CP`（`messageSeq: 18`、`19`）拍板的方案 A，彻底移除自定义路由的批量同步（`scope=project` 与多路由数组契约），将同步预览/确认完全收敛为单条路由契约并原生支持单条孤儿路由清理，同时优化 `FindPublicationOwners` 避免无目标文件时盲扫 `.orbit/route-publication` 全目录，最后完成全量 Go 测试与活文档更新。

### 1. Proto 与代码生成（`proto/orbit/v1/route/route.proto`）
- 彻底收敛为纯单条同步契约（直接实现当前设计，不保留旧字段或兼容层）：
  - `RouteSyncPreviewReq`:
    ```protobuf
    message RouteSyncPreviewReq {
      string route_id = 1;
      string orphan_route_name = 2;
    }
    ```
  - `RouteSyncPreviewResp`:
    ```protobuf
    message RouteSyncPreviewResp {
      RouteSyncPlanItemResp item = 1;
    }
    ```
  - `RouteSyncConfirmReq`:
    ```protobuf
    message RouteSyncConfirmReq {
      string route_id = 1;
      string business_hash = 2;
      string publication_hash = 3;
      bool force_overwrite = 4;
    }
    ```
  - `RouteSyncConfirmResp`:
    ```protobuf
    message RouteSyncConfirmResp {
      string message = 1;
      string code = 2;
      RouteSyncResultResp result = 3;
      string request_id = 4;
    }
    ```
- 运行 `task proto` 同步重新生成 `internal/gen/proto/orbit/v1/route/` 与 `web/src/gen/proto/orbit/v1/route/`。

### 2. DTO / Port / Usecase 收敛与单条孤儿清理
- `internal/application/route/dto/route.go`：
  - `RouteSyncPreviewInput { RouteId string; OrphanRouteName string }`
  - `RouteSyncPreview { Item RouteSyncPlanItem }`
  - `RouteSyncConfirmInput { RouteId string; BusinessHash string; PublicationHash string; ForceOverwrite bool }`
  - `RouteSyncConfirmResult { Code string; Result RouteSyncResult }`
- `internal/application/route/port/port.go`：
  - 从 `RouteConfigPublisher` 移除仅用于 `scope=project` 的 `ListPublicationRouteIds`。
- `internal/application/route/usecase/{sync,sync_change,sync_orphan}.go`：
  - `syncPlan` 收敛为单条结构（`route`, `original`, `deleted bool`, `publication *routeport.Publication`, `withdrawal *routeport.Publication`, `gateway`, `dependencies`）。
  - `PreviewRouteSync`：
    - 校验 `route_id` 与 `orphan_route_name` 必须二选一互斥（均为空或同时提供返回 `apperror.KindValidation`）。
    - 当提供 `route_id` 时：加载单条路由（若 DB 已删且存在受管发布记录也允许加载以支持直接撤下；若均不存在返回 `KindNotFound`），调用 `InspectPublication`，仅在 `!plan.deleted` 且尚未以当前 `Name` 处于启用发布态时调用 `planOrphanWithdrawals` 检查同名已删孤儿撤下前置。
    - 当提供 `orphan_route_name` 时：
      1. 校验名称非空且合法；
      2. 检查项目当前活路由（`ListAllRoutes`），若已存在同名活路由，返回 `KindConflict` 提示直接同步该路由；
      3. 调用 `FindPublicationOwners(ctx, projectId, gateway, []string{orphanName})`；
      4. 逐个核对 owner 是否仍在 DB 中存在：若均为活路由，返回 `apperror.NewWithCode(apperror.KindConflict, "route_sync_orphan_owned_by_live_route", "This gateway file is still owned by an existing Route in Orbit. Sync that Route instead.")`；若无任何已删受管发布记录，返回 `apperror.NewWithCode(apperror.KindConflict, "route_sync_orphan_unmanaged", "This orphan route file is not registered in Orbit publication records and cannot be withdrawn automatically.")`；若多条已删记录争抢同一文件，返回 `route_sync_publication_ownership_conflict`；
      5. 命中唯一已删记录时以 `Enabled=false`、`deleted=true` 构建单条撤下计划（`item.RouteId = pub.Route.Id`、`item.RouteName = pub.Route.Name`、`item.Action = "withdraw"`，并保留 `ExternalFileChanged` 与冻结哈希）。
    - `previewSyncPlan` 同时检查 `plan.publication` 与 `plan.withdrawal` 的外部文件修改状态，设置 `item.ExternalFileChanged`。
  - `ConfirmRouteSync`：
    - 校验 `route_id`、`business_hash`、`publication_hash` 必填。
    - 按单条 `route_id` 复建 `syncPlan`（对孤儿撤下同样直接经 `InspectPublication` 加载，不需二次目录扫描），比对 `preview.Item.BusinessHash` 与 `preview.Item.PublicationHash`（不一致返回 `route_sync_preview_expired`）。
    - 执行 `verifySyncRoute` -> `publishSyncRoute(..., input.ForceOverwrite)` -> 若成功且 `!plan.deleted` 则回写 `UpdateRouteSyncBaseline`；保持现有失败错误码分类与 `Code`（`"route_sync_completed"` / `"route_sync_incomplete"`）及结构化 `Result`。
  - `prepareSyncRoute` 针对单条启用路由校验规则/证书/TCP 端口（TCP 端口通过 `ensureTCPListenerAvailable` 或现有 `componentPortConflict` 检查）。

### 3. Traefik `FindPublicationOwners` 免盲扫优化
- `internal/infrastructure/external/traefik/publication.go` & `publication_owners.go`：
  - 将 `ListPublicationRouteIds` 改为包内私有辅助方法 `listPublicationRouteIds`（或保留仅包内调用，确保 `RouteConfigPublisher` 接口不含该方法）。
  - 在 `FindPublicationOwners` 中，解析 `target, files, base` 后先调用一次 `files.ListFiles(ctx, target, path.Join(base, "gateway", "dynamic"))`，仅保留磁盘上实际存在 `model.GatewayRouteResourceName(name)+".yaml"` 的目标 `activeNames`；若 `len(activeNames) == 0`，立即返回空 map，完全跳过 `.orbit/route-publication` 列举与所有 `state.json` 读取。

### 4. HTTP Handler 与 MCP 工具收敛
- `internal/api/http/handler/route/{route,mapper}.go`：适配单条 `RouteSyncPreviewReq/Resp` 与 `RouteSyncConfirmReq/Resp`。
- `internal/api/mcp/orbit/{cd_ingress_tools,types}.go`：
  - `orbit_preview_route_sync` 改为接受 `route_id` / `orphan_route_name`，输出 `{"project_id": projectId, "item": preview.Item}`；
  - `orbit_confirm_route_sync` 改为接受 `route_id`、`publication_hash`、`business_hash`、`force_overwrite`，输出 `writeResult("confirm_route_sync", map[string]string{"project_id": projectId, "route_id": input.RouteId}, map[string]any{"code": result.Code, "result": result.Result})`；
  - 更新工具描述，说明支持单条路由同步与由 `orbit_check_route_status` 发现的孤儿路由单条清理，彻底移除 `scope` 与批量描述。

### 5. 后端测试适配、新增边界单测与活文档更新
- 适配受影响的既有测试（`internal/application/route/usecase/*_test.go`、`internal/infrastructure/external/traefik/*_test.go`、`internal/api/http/handler/route/route_test.go`、`internal/api/mcp/orbit/*_test.go`），移除已删除的 `scope=project` / 多路由批量断言，不得保留死分支。
- 新增真实边界单测：
  - `FindPublicationOwners` 在 `gateway/dynamic/` 不存在目标 `.yaml` 时跳过 `.orbit/route-publication` 扫描与 `state.json` 读取；
  - `PreviewRouteSync(OrphanRouteName)` + `ConfirmRouteSync`：正常撤下已删受管孤儿（含 `external_file_changed` + `force_overwrite`）、拒绝未登记未知文件（`route_sync_orphan_unmanaged`）、拒绝活路由改名占用文件（`route_sync_orphan_owned_by_live_route`）、拒绝同名活路由直接走孤儿清理、多条已删冲突（`route_sync_publication_ownership_conflict`）；
  - `PreviewRouteSync` 参数校验（`route_id` 与 `orphan_route_name` 均空或同时提供）。
- 更新活文档：`docs/handbook/guides/routes.md` 与 `docs/handbook/reference/mcp.md`（去除批量同步/`scope=project` 描述，补充单条孤儿清理与同步完成流程）。

## Writable files / 可写范围

- `proto/orbit/v1/route/route.proto`
- `internal/gen/proto/orbit/v1/route/`、`web/src/gen/proto/orbit/v1/route/`（仅由 `task proto` 生成）
- `internal/application/route/`、`internal/infrastructure/external/traefik/`、`internal/api/http/handler/route/`、`internal/api/mcp/orbit/`（含对应 `*_test.go`）
- `docs/handbook/guides/routes.md`、`docs/handbook/reference/mcp.md`
- 本任务文档 `docs/task/20261213-custom-route-config-and-sync/T04-backend-single-route-sync-and-orphan-cleanup.md` 的 `Progress and submission` 章节
- **禁止修改**：`web/src/` 下除 `web/src/gen/` 以外的任何前端手写业务代码与测试；`sql/migration/` 已执行迁移。

## Verification / 验证命令

- `task proto`
- `go test -count=1 ./cmd/... ./internal/... ./sql`
- `./bin/golangci-lint fmt --diff ./cmd/... ./internal/... ./sql`
- `./bin/golangci-lint run ./cmd/... ./internal/... ./sql`
- `git diff --check -- cmd/ internal/ proto/ docs/handbook/`

## Progress and submission / 进度与提交

### 实际改动摘要

1. **Proto 与代码生成**
   - `proto/orbit/v1/route/route.proto`：收敛为纯单条同步契约，移除 `scope`、`route_ids`、`items`、`results` 与汇总哈希：
     - `RouteSyncPreviewReq`：`route_id` / `orphan_route_name`
     - `RouteSyncPreviewResp`：`item`（`RouteSyncPlanItemResp`）
     - `RouteSyncConfirmReq`：`route_id`、`business_hash`、`publication_hash`、`force_overwrite`
     - `RouteSyncConfirmResp`：`message`、`code`、`result`（`RouteSyncResultResp`）、`request_id`
   - 已运行 `task proto` 重新生成 `internal/gen/proto/orbit/v1/route/route.pb.go` 与 `web/src/gen/proto/orbit/v1/route/route.ts`。

2. **单条同步与孤儿清理应用层（`internal/application/route/`）**
   - `dto/route.go`：`RouteSyncPreviewInput`（`RouteId` / `OrphanRouteName`）、`RouteSyncPreview`（`Item`）、`RouteSyncConfirmInput`（`RouteId` / `BusinessHash` / `PublicationHash` / `ForceOverwrite`）、`RouteSyncConfirmResult`（`Code` / `Result`）。
   - `port/port.go`：从 `RouteConfigPublisher` 接口移除 `ListPublicationRouteIds`。
   - `usecase/sync.go`、`sync_change.go`、`sync_orphan.go`：
     - 彻底移除 `scope=project` 与多路由循环逻辑，改为单条 `syncPlan`。
     - `PreviewRouteSync` 校验 `route_id` 与 `orphan_route_name` 互斥二选一；`orphan_route_name` 校验路由编码格式、拒绝同名活路由（`KindConflict`）、拒绝未登记未知文件（`route_sync_orphan_unmanaged`）、拒绝活路由占用的孤儿项（`route_sync_orphan_owned_by_live_route`）、拒绝多条已删记录冲突（`route_sync_publication_ownership_conflict`），命中唯一已删记录时以 `Enabled=false`、`deleted=true` 构建单条撤下预览（`item.RouteId` 返回该已删记录 ID，保留 `external_file_changed`）。
     - `previewSyncPlan` 同时检测 `plan.publication` 与 `plan.withdrawal` 的外部文件修改标志 `ExternalFileChanged`。
     - `ConfirmRouteSync` 凭单条 `route_id` + `business_hash` + `publication_hash` 复核并执行 `publishSyncRoute(..., ForceOverwrite)`，仅在 `!plan.deleted` 时回写 `UpdateRouteSyncBaseline`。
     - `prepareSyncRoute` 针对单条启用路由校验域名/路径/目标、证书及 TCP 端口冲突。

3. **Traefik `FindPublicationOwners` 免盲扫优化（`internal/infrastructure/external/traefik/`）**
   - `publication.go`：将 `ListPublicationRouteIds` 收敛为包内私有方法 `listPublicationRouteIds`。
   - `publication_owners.go`：`FindPublicationOwners` 先调用一次 `files.ListFiles(ctx, target, path.Join(base, "gateway", "dynamic"))`，筛选出磁盘上真实存在 `model.GatewayRouteResourceName(name)+".yaml"` 的目标名 `activeNames`；若为空直接返回空 map，完全跳过 `.orbit/route-publication` 列举与 `state.json` 读取。

4. **HTTP & MCP 契约对齐**
   - `internal/api/http/handler/route/{route,mapper}.go`：对齐单条 `RouteSyncPreviewReq/Resp` 与 `RouteSyncConfirmReq/Resp` 映射。
   - `internal/api/mcp/orbit/cd_ingress_tools.go`：
     - `orbit_preview_route_sync` 接收互斥 `route_id` / `orphan_route_name`，返回 `{"project_id": projectId, "item": preview.Item}`；
     - `orbit_confirm_route_sync` 接收 `route_id`、`business_hash`、`publication_hash`、`force_overwrite`，返回 `writeResult("confirm_route_sync", map[string]string{"project_id": projectId, "route_id": input.RouteId}, map[string]any{"code": result.Code, "result": result.Result})`。

5. **测试适配、新增边界单测与活文档**
   - 适配 `internal/application/route/usecase/{fixtures,publication,publication_integration,service_integration,sync_orphan,unified_config}_test.go`、`internal/infrastructure/external/traefik/publication_test.go`、`internal/api/http/handler/route/route_test.go`、`internal/api/mcp/orbit/route_tools_test.go`，清理已删除的 `scope=project` 与批量同步断言。
   - 新增 `internal/infrastructure/external/traefik/publication_owners_test.go`：`TestPublicationOwnerLookupSkipsPublicationStoreWhenDynamicYamlMissing` 验证动态 YAML 不存在时仅列举 `gateway/dynamic`、零 `.orbit/route-publication` 扫描、零 `state.json` 读取。
   - 新增 `internal/application/route/usecase/sync_orphan_test.go`：`TestOrphanRouteNamePreviewConfirmAndRejections` 覆盖互斥参数校验、同名活路由拒绝、未登记未知文件（`route_sync_orphan_unmanaged`）、活路由改名占用（`route_sync_orphan_owned_by_live_route`）、多已删冲突（`route_sync_publication_ownership_conflict`）、外部修改强制覆盖撤下且不写基线；并在 `publication_integration_test.go` 增加 SQLite 集成路径 `TestOrphanRouteNameWithdrawsDeletedPublishedRoute`。
   - 更新 `docs/handbook/guides/routes.md` 与 `docs/handbook/reference/mcp.md`。

### 检查命令结果

- `task proto`：通过（重新生成 Go 与 TS Proto）。
- `go test -count=1 ./cmd/... ./internal/... ./sql`：全部通过（所有含测试包 `ok`，退出码 0）。
- `go test -tags=unit -count=1 ./internal/application/route/...`：通过。
- `./bin/golangci-lint fmt --diff ./cmd/... ./internal/... ./sql`：无格式差异，退出码 0。
- `./bin/golangci-lint run ./cmd/... ./internal/... ./sql`：`0 issues.`，退出码 0。
- `git diff --check -- cmd/ internal/ proto/ docs/handbook/`：无空白/行尾异常，退出码 0。

### 供 `T05` 使用的 TS Proto 交接说明

`web/src/gen/proto/orbit/v1/route/route.ts` 已按方案 `rev-2` 更新为纯单条契约，前端可直接消费以下新接口：
- `RouteSyncPreviewReq`：`{ route_id: string; orphan_route_name: string }`（调用单条路由同步时传 `route_id` 并将 `orphan_route_name` 置 `""`；清理状态检查发现的 `orphan` 项时传 `orphan_route_name` 并将 `route_id` 置 `""`）。
- `RouteSyncPreviewResp`：`{ item: RouteSyncPlanItemResp | undefined }`（已移除 `route_ids`、`business_hash`、`publication_hash`、`items`）。
- `RouteSyncConfirmReq`：`{ route_id: string; business_hash: string; publication_hash: string; force_overwrite: boolean }`（字段均取自 `preview.item`，清理孤儿时 `route_id` 使用 `preview.item.route_id` 即已删记录 ID）。
- `RouteSyncConfirmResp`：`{ message: string; code: string; result: RouteSyncResultResp | undefined; request_id: string }`（已移除 `results`）。
