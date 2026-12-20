# Task T01: 下沉纯 ComposePlan 模型、消除读放大 N+1 与清理仓储驱动直导

最后修改时间: 2026-12-20 13:27:30

- **状态**: Accepted
- **负责人**: `@后端开发` (`0SJ0T53Y8010Y`)
- **Conflua 任务 ID**: `0SK6YCV9M02GT`
- **分配编号**: `M4-T01-r1-20261220-1316`
- **计划参考**: [20261220-composeplan-and-n1-elimination.md](../../plan/20261220-composeplan-and-n1-elimination.md)

## 写文件范围（严格边界，禁止触碰 `web/`、`proto/`、`sql/migration/`、`sql/schema/`）
- `internal/model/{effective_service_plan.go,effective_service_plan_test.go,service_component_endpoints.go}`
- `internal/application/deployment/usecase/{effective_service_plan.go,env_policy.go}`（删除）及调用方/测试文件（`command.go`、`deployment_execution.go`、`runtime_query.go`、`gateway_enrichment.go`、`*_test.go`）
- `internal/application/service/usecase/{service.go,service_test.go}`
- `internal/application/gateway/{port/port.go,usecase/exposure.go,usecase/exposure_test.go,usecase/service_test.go}`
- `internal/application/route/usecase/tcp.go`
- `sql/query/{application/version.sql,service/service.sql,deployment/deployment.sql}` 及 `task sqlc` 生成的 `internal/gen/sqlc/{application,service,deployment}/**`
- `internal/repository/{application.go,service.go,deployment.go}`
- `internal/repository/impl/sqlc/{application,service,deployment}/{repository.go,version_component.go,repository_test.go}`
- `internal/repository/impl/sqlc/{artifact_registry,auth,credential,dialogue,pipeline_run,project,repository,role,user}/repository.go`（仅清理冗余 `modernc.org/sqlite` 导入与重复 helper）
- 本任务文档回填：`docs/task/20261220-composeplan-and-n1-elimination/T01-backend-composeplan-and-n1.md`

## 明确禁止修改
- `web/`、`proto/`、`sql/migration/`、`sql/schema/`、`docs/intent/`、`docs/plan/`、`docs/verification/`
- 不要新开 git 分支，不要 `git commit` 或 `git push`
- 不保留 `deploymentsvc.BuildEffectiveServicePlan` 等兼容别名或转发包装
- `BuildEffectiveServiceEndpoints` 严禁求值 `ServiceEnv` 占位符
- 所有 `sqlc.slice` 方法在 Go 层必须先去重且空切片短路返回空 map

## 实施清单（A01–A04）
详见 [20261220-composeplan-and-n1-elimination.md](../../plan/20261220-composeplan-and-n1-elimination.md)：
1. **A01**：下沉纯 `BuildEffectiveServicePlan`/`BuildVersionPreviewPlan`/`MergeServiceComponent`/`EffectiveServicePlanHash` 与 `BuildEffectiveServiceEndpoints` 至 `internal/model`，删 `deployment/usecase/{effective_service_plan,env_policy}.go`，收口 `service`/`deployment`/`gateway`/`route` 调用方并迁移单测。
2. **A02**：更新 `application/version.sql`、`service/service.sql`、`deployment/deployment.sql` 并跑 `task sqlc`（核查生成结构体无 `interface{}`），完成 3 仓储批量水合与批量状态/哈希查询。
3. **A03**：`servicesvc.serviceView` 去冗余 `Application`/`Version` 查库、`ListServices` 与 `ListServiceViewsByApplication` 批量化；`gatewaysvc.listActiveGatewayExposures` 切 O(1) 批量查询并删除死代码。
4. **A04**：清理 9 个 SQLC 仓储冗余 `modernc.org/sqlite` 导入与重复 helper；补齐 model/repo/usecase 轻量单测。

## 必跑自验命令
1. `task sqlc`
2. `task check`
3. `go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`
4. `rg -n "deploymentsvc" internal/application/service/`（0 条）
5. `rg -n "modernc\.org/sqlite" internal/repository/impl/sqlc/ -g '!*_test.go'`（0 条）
6. `git diff --check`

## 交付记录（由执行者回填）
- **接收时间**: 2026-12-20 13:16（基线 `develop` @ `8def3289`，未新开分支，未 `git commit`/`push`）
- **A01 — 纯 ComposePlan 下沉至 `internal/model`**:
  - `internal/model/effective_service_plan.go`：迁入 `BuildVersionPreviewPlan`、`BuildEffectiveServicePlan`、`MergeServiceComponent`、`EffectiveServicePlanHash` 与占位符解析/内部辅助（仅标准库，零内部依赖）；保留既有 `EffectiveServicePlan` 与 `EffectiveServiceComponent` 结构体定义。
  - `internal/model/service_component_endpoints.go`：新增 `BuildEffectiveServiceEndpoints`（复用 `indexServiceComponentOverlays` 与 `MergeServiceComponentEndpoints`，不求值 `ServiceEnv` 占位符）。
  - 删除 `internal/application/deployment/usecase/{effective_service_plan.go,env_policy.go}`（无兼容别名）；`cloneGatewayConfig` 移至 `gateway_enrichment.go`。
  - 调用方收口：`service/usecase/{service.go,service_test.go}` 移除 `deploymentsvc` 导入改调 `model.*`；`deployment/usecase/{command.go,deployment_execution.go,runtime_query.go,*_test.go}` 改调 `model.*`；`gateway/usecase/exposure.go` 改调 `model.BuildEffectiveServiceEndpoints`；`route/usecase/tcp.go` `serviceEndpointComponents` 改调 `model.BuildEffectiveServiceEndpoints`。
  - 单测迁移：7 个纯计划/哈希单测迁至 `internal/model/effective_service_plan_test.go` 并补齐 `BuildEffectiveServiceEndpoints` 测试；`deployment/usecase/effective_service_plan_test.go` 保留 3 个 Compose/Gateway 集成单测。
- **A02 — 跨方言 `sqlc.slice` 批量水合与 `task sqlc`**:
  - `sql/query/application/version.sql` & `internal/repository/impl/sqlc/application/version_component.go`：新增 `VersionComponentsByVersions`，9 条子表查询改为 `...ByComponents`（`sqlc.slice('component_ids')`，`Mounts` 保持 11 列不含 `content_masked`），统一 `hydrateVersionComponents`（`1+9N → 10`）。
  - `sql/query/service/service.sql` & `internal/repository/impl/sqlc/service/repository.go`：新增 `ServiceEnvByServices`、`ServiceComponentsByServices`、`ListServicesByProjectAndKindAndStatus`（`ORDER BY a.id DESC, s.code ASC`），4 条子表查询改为 `...ByComponents` 去冗余 `EXISTS`，统一 `hydrateServiceComponents`（`1+4N → 5`）。
  - `sql/query/deployment/deployment.sql` & `internal/repository/impl/sqlc/deployment/repository.go`：从 `service s` 驱动新增 `ActiveDeploymentServiceIds` 与 `LatestSuccessfulDeploymentPlanHashesByServices`（`s.id`/`ServiceId` 强类型 `string`、`EffectivePlanHash sql.NullString`，零 `interface{}` / `ColumnN` 字段）。
  - 全部 `sqlc.slice` 方法在 Go 层先去重、空切片直接短路返回空 map。
- **A03 — `servicesvc` & `gatewaysvc` 读路径批量化**:
  - `internal/application/service/usecase/service.go`：`serviceView` 直接从 `ServiceListItem` 构造 `Application`/`Version` 消除 2 次冗余查库；新增 `serviceViews` 与共享纯装配 `assembleServiceView`，`ListServices` 改用 O(1) 批量查询；`ListServiceViewsByApplication` 改用 `ActiveDeploymentServiceIds`。
  - `internal/application/gateway/{port/port.go,usecase/exposure.go}`：`ApplicationStore` 删除无用 `ListApplications` 并新增 `VersionComponentsByVersions`；`ServiceStore` 新增 `ListServicesByProjectAndKindAndStatus` 与 `ServiceComponentsByServices`；`listActiveGatewayExposures` 切为 O(1) 批量（0 条短路返回 `nil, nil`），删除 `gatewayExposureAppPageSize`、`listApplicationGatewayExposures`、`buildGatewayEffectivePlan`、`isActiveServiceStatus`。
- **A04 — 清理 9 仓储 `modernc.org/sqlite` + 补单测**:
  - 清理 `artifact_registry`、`auth`、`credential`、`dialogue`、`pipeline_run`、`project`、`repository`、`role`、`user` 9 个仓储的 `modernc.org/sqlite`、`modernc.org/sqlite/lib`（及无用 `errors`）导入与重复 `isUniqueOrPrimaryKeyViolation`/`isDuplicateViolation`，统一改调 `sqlcommon.IsUniqueViolation(err)`。
  - 补齐/更新单测：`internal/model/effective_service_plan_test.go`、`internal/repository/impl/sqlc/{application,service,deployment}/repository_test.go`、`internal/application/service/usecase/service_test.go`（断言 `ListServices` O(1) 批量、去重 `versionIds` 与零冗余 `Application`/`Version` 查库）、`internal/application/gateway/usecase/{exposure_test.go,service_test.go}`（批量 exposures、0 服务短路、非 exposure 路径跳过扫描）。
- **边界核对**: 未触碰 `web/`、`proto/`、`sql/migration/`、`sql/schema/`、`docs/{intent,plan,verification}/`。
- **实跑验证结果**:
  - `task sqlc`: **exit 0**（新生成批量结构均强类型，无 `interface{}` / `ColumnN` 字段）
  - `task check`: **exit 0**（`vue-tsc --noEmit`、`eslint`、`prettier --check`、`golangci-lint config verify/fmt --diff/run` 均为 `0 issues.`）
  - `go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`: **exit 0**（全量包通过）
  - `rg -n "deploymentsvc" internal/application/service/`: **0 条**
  - `rg -n "modernc\.org/sqlite" internal/repository/impl/sqlc/ -g '!*_test.go'`: **0 条**
  - `git diff --check`: **exit 0**（无输出）
