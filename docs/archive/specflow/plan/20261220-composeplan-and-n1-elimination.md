# Plan: 下沉纯 ComposePlan 模型、消除读放大 N+1 与清理仓储驱动直导（20261220-composeplan-and-n1-elimination）

最后修改时间: 2026-12-20 13:16:00

- **审查状态**: Accepted
- **关联意图**: [20261220-composeplan-and-n1-elimination.md](../intent/20261220-composeplan-and-n1-elimination.md)
- **协作分工**:
  - **T01（`@后端开发` / `0SJ0T53Y8010Y`，Conflua 任务 `0SK6YCV9M02GT`，模型 `antigravity + gemini-helium (high)`）**: 完整实施 A01–A04 并通过全部检查与单测。
  - **T02（`@产品` / `0SJ0T41HW03P3`，依赖 T01）**: 逐文件审阅真实 diff、零残留扫描、独立复跑 4 项全量门禁、落盘验证文档并单域提交至 `develop`。

## 技术方案与实施清单（A01–A04）

### A01 — 纯 ComposePlan 下沉至 `internal/model` 并消除循环依赖与重复构建
1. **`internal/model/effective_service_plan.go`**（保持零内部依赖，仅标准库）：
   - 迁入 `BuildVersionPreviewPlan`、`BuildEffectiveServicePlan`、`MergeServiceComponent`、`EffectiveServicePlanHash` 及内部辅助（`indexServiceComponentOverlays`、`serviceEnvironmentValues`、`resolveServiceEnvironment`、`effectiveComponentFromVersion`、`mergeServiceResources`、`cloneString`、`cloneStringSlice`、环境变量占位符解析）。
   - 直接删除 `internal/application/deployment/usecase/effective_service_plan.go` 与 `internal/application/deployment/usecase/env_policy.go`（无兼容转发函数）；`cloneGatewayConfig` 保留在 `deployment/usecase/gateway_enrichment.go`。
2. **`internal/model/service_component_endpoints.go`**：
   - 新增 `BuildEffectiveServiceEndpoints(service Service, declarations []VersionComponent, overlays []ServiceComponent) ([]EffectiveServiceComponent, error)`：复用 `indexServiceComponentOverlays` 校验后逐组件调用 `MergeServiceComponentEndpoints`（绝不求值 `ServiceEnv` 占位符）。
3. **调用方收口**：
   - `internal/application/service/usecase/service.go`：删除 `deploymentsvc` 导入，改调 `model.BuildEffectiveServicePlan`。
   - `internal/application/deployment/usecase/{command.go,deployment_execution.go,runtime_query.go}`：改调 `model.BuildEffectiveServicePlan` / `model.BuildVersionPreviewPlan` / `model.EffectiveServicePlanHash`。
   - `internal/application/gateway/usecase/exposure.go`：改调 `model.BuildEffectiveServiceEndpoints`，删除 `buildGatewayEffectivePlan`。
   - `internal/application/route/usecase/tcp.go`：`serviceEndpointComponents` 改调 `model.BuildEffectiveServiceEndpoints` 消除重复 overlay 索引合并循环。
4. **单测迁移**：
   - 7 个纯计划/哈希单测从 `deployment/usecase/effective_service_plan_test.go` 迁至 `internal/model/effective_service_plan_test.go`，并补齐 `BuildEffectiveServiceEndpoints` 单测；其余 3 个 Compose/Gateway 集成单测留在 `deployment/usecase/effective_service_plan_test.go` 并改调 `model.*`；同步更新受影响测试导入。

### A02 — SQLC 批量查询与 3 大仓储 N+1 消除（执行 `task sqlc`）
所有 `sqlc.slice` 批量方法在 Go 侧先去重并在 `len(ids) == 0` 时直接返回空 map（绝不发 `IN (NULL)`）：
1. **`sql/query/application/version.sql` & `internal/repository/impl/sqlc/application/version_component.go` & `internal/repository/application.go`**：
   - 新增 `VersionComponentsByVersions :many`（`WHERE version_component.version_id IN (sqlc.slice('version_ids')) AND EXISTS (... application.project_id = sqlc.arg(project_id)) ORDER BY version_component.version_id, version_component.name`）。
   - 将 9 条 `VersionComponent*ByComponent` 替换为 9 条 `VersionComponent*ByComponents :many`（`WHERE component_id IN (sqlc.slice('component_ids'))` 按原有序字段排序，`Mounts` 保持 11 列不含 `content_masked`）。
   - 抽离统一 `hydrateVersionComponents(ctx, q, rows)` 同时服务 `VersionComponent`、`VersionComponentsByVersion`（`1+9N → 10`）与 `VersionComponentsByVersions`（批量 `10`，按 `version_id` 分组返回 `map[string][]model.VersionComponent`）。
2. **`sql/query/service/service.sql` & `internal/repository/impl/sqlc/service/repository.go` & `internal/repository/service.go`**：
   - 新增 `ServiceEnvByServices :many`、`ServiceComponentsByServices :many`（JOIN `service s` 锁 `s.project_id = sqlc.arg(project_id)`）与 `ListServicesByProjectAndKindAndStatus :many`（JOIN `application a` + `version v`，`ORDER BY a.id DESC, s.code ASC`）。
   - 将 4 条 `ServiceComponent*ByComponent`（删冗余 `EXISTS`）替换为 4 条 `ServiceComponent*ByComponents :many`（`WHERE service_component_id IN (sqlc.slice('service_component_ids'))`）。
   - 抽离统一 `hydrateServiceComponents(ctx, q, rows)` 同时服务 `ServiceComponent`、`ServiceComponentsByService`（`1+4N → 5`）与 `ServiceComponentsByServices`（批量 `5`）。
3. **`sql/query/deployment/deployment.sql` & `internal/repository/impl/sqlc/deployment/repository.go` & `internal/repository/deployment.go`**：
   - 新增 `ActiveDeploymentServiceIds :many`（从 `service s` 驱动，过滤 `s.project_id` + `s.id IN (sqlc.slice('service_ids'))` + `s.current_deployment_id = d.id` + `d.status IN (waiting, running)`）。
   - 新增 `LatestSuccessfulDeploymentPlanHashesByServices :many`（从 `service s` 驱动，`INNER JOIN deployment d ON d.id = (SELECT d2.id FROM deployment d2 WHERE d2.service_id = s.id AND d2.project_id = s.project_id AND d2.status = 'ran_to_completion' AND d2.effective_plan_hash IS NOT NULL ORDER BY d2.finished_at DESC, d2.id DESC LIMIT 1)`，确保 `s.id` 强类型 `string`、`effective_plan_hash` 为 `sql.NullString`）。
   - 仓储实现 `ActiveDeploymentServiceIds`（`map[string]bool`）与 `LatestSuccessfulDeploymentPlanHashes`（`map[string]string`）。

### A03 — `servicesvc` 与 `gatewaysvc` 读路径批量化
1. **`internal/application/service/usecase/service.go`**：
   - `serviceView` 直接从 `model.ServiceListItem` 构造 `model.Application` 与 `model.Version`，消除每条服务 2 次冗余查库；
   - 新增 `serviceViews(ctx, projectId, items)` 与共享纯装配函数 `assembleServiceView`，让 `ListServices` 单页仅发 O(1) 批量查询（`ServiceEnvByServices`、`ServiceComponentsByServices`、`ActiveDeploymentServiceIds`、`VersionComponentsByVersions`、`LatestSuccessfulDeploymentPlanHashes`）；
   - `ListServiceViewsByApplication` 改用 `ActiveDeploymentServiceIds` 消除逐项 `HasActiveDeployment` 循环。
2. **`internal/application/gateway/{port/port.go,usecase/exposure.go}`**：
   - `gatewayport.ApplicationStore` 删除无用 `ListApplications`，新增 `VersionComponentsByVersions`；`gatewayport.ServiceStore` 新增 `ListServicesByProjectAndKindAndStatus` 与 `ServiceComponentsByServices`；
   - `listActiveGatewayExposures` 改为 1 次 `ListServicesByProjectAndKindAndStatus(projectId, standard, running)`（0 条直接短路返回 `nil, nil`）+ 1 次 `VersionComponentsByVersions` + 1 次 `ServiceComponentsByServices` + `model.BuildEffectiveServiceEndpoints` 内存装配；删除 `gatewayExposureAppPageSize`、`listApplicationGatewayExposures`、`buildGatewayEffectivePlan`、`isActiveServiceStatus`。

### A04 — 清理 9 个 SQLC 仓储冗余 `modernc.org/sqlite` 导入 + 全层单测
1. 删除以下 9 个文件中冗余的 `modernc.org/sqlite`、`modernc.org/sqlite/lib`（及无用 `errors`）导入与重复 `isUniqueOrPrimaryKeyViolation` / `isDuplicateViolation`，统一改调 `sqlcommon.IsUniqueViolation(err)`：
   - `artifact_registry`、`auth`、`credential`、`dialogue`、`pipeline_run`、`project`、`repository`、`role`、`user`（全部位于 `internal/repository/impl/sqlc/*/repository.go`）。
2. 补齐并更新单测：
   - `internal/model/effective_service_plan_test.go`（纯计划 + `BuildEffectiveServiceEndpoints`）；
   - `internal/repository/impl/sqlc/{application,service,deployment}/repository_test.go`（批量查询、空切片、多组件/多版本、项目隔离、tie-breaking）；
   - `internal/application/service/usecase/service_test.go`（断言 `ListServices` O(1) 批量调用、去重 `versionIds` 与零冗余 `Application`/`Version` 查库）；
   - `internal/application/gateway/usecase/{exposure_test.go,service_test.go}`（批量 exposures、0 服务短路、非 exposure 路径跳过扫描）。
