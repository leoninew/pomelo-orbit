# Verification: 下沉纯 ComposePlan 模型、消除读放大 N+1 与清理仓储驱动直导（20261220-composeplan-and-n1-elimination）

最后修改时间: 2026-12-20 13:30:00

- **审查状态**: Accepted
- **验收人**: `@产品`（Lead，`0SJ0T41HW03P3`）
- **基线**: `develop` @ `8def3289`
- **关联文档**:
  - Intent: [20261220-composeplan-and-n1-elimination.md](../intent/20261220-composeplan-and-n1-elimination.md)
  - Plan: [20261220-composeplan-and-n1-elimination.md](../plan/20261220-composeplan-and-n1-elimination.md)
  - Tasks: [T01-backend-composeplan-and-n1.md](../task/20261220-composeplan-and-n1-elimination/T01-backend-composeplan-and-n1.md) (`0SK6YCV9M02GT`), [T02-lead-review-and-gates.md](../task/20261220-composeplan-and-n1-elimination/T02-lead-review-and-gates.md) (`0SK6YHKG002SZ`)

## 一、逐文件 Diff 审查结论
1. **纯 ComposePlan 下沉 `internal/model`（零内部依赖、零兼容壳）**：
   - `BuildVersionPreviewPlan`、`BuildEffectiveServicePlan`、`MergeServiceComponent`、`EffectiveServicePlanHash` 与占位符解析迁至 `internal/model/effective_service_plan.go`；新增 `model.BuildEffectiveServiceEndpoints` 共享 overlay 校验但不求值 `ServiceEnv` 占位符。
   - `deployment/usecase/{effective_service_plan.go,env_policy.go}` 已彻底删除，`service/usecase` 对 `deploymentsvc` 导入为 0，`gateway/usecase/exposure.go` 重复 `buildGatewayEffectivePlan` 与 `route/usecase/tcp.go` 重复循环均已收口。
2. **读放大 N+1 消除（跨 SQLite / MySQL / PostgreSQL，零 Schema 迁移）**：
   - `application/version.sql` + `applicationrepo.hydrateVersionComponents`：`VersionComponentsByVersion` 与 `VersionComponentsByVersions` 降至常数 10 条 SQL（空版本 1 条），索引指针仅在切片构造完成后建立，无悬垂指针风险。
   - `service/service.sql` + `servicerepo.hydrateServiceComponents`：`ServiceComponentsByService` 与 `ServiceComponentsByServices` 降至常数 5 条 SQL 并去除 4 处冗余 `EXISTS`；新增 `ServiceEnvByServices` 与 `ListServicesByProjectAndKindAndStatus`（保序 `a.id DESC, s.code ASC`）。
   - `deployment/deployment.sql` + `deploymentrepo`：从 `service s` 驱动新增 `ActiveDeploymentServiceIds` 与 `LatestSuccessfulDeploymentPlanHashesByServices`，SQLC 生成物强类型、零 `ColumnN` / 无异常 `interface{}` 字段；全部 `sqlc.slice` 方法 Go 层先去重且空切片短路。
   - `servicesvc.ListServices` 与 `gatewaysvc.listActiveGatewayExposures` 均已收口为 O(1) 批量读，`serviceView` 消除每条服务 2 次冗余 `Application`/`Version` 查询。
3. **9 仓储驱动直导清理与零残留**：
   - 9 个 SQLC 仓储已全部移除直接 `modernc.org/sqlite` 导入与重复 helper，统一复用 `sqlcommon.IsUniqueViolation(err)`；扫描 `internal/repository/impl/sqlc/` 非测试文件数据库驱动直导为 0。

## 二、Lead 独立复跑全量门禁结果

| 门禁 | 命令 | 结果 |
| --- | --- | --- |
| 静态检查与格式 | `task check`（`vue-tsc` + `eslint` + `prettier --check` + `golangci-lint`） | **PASS**（`0 issues.`，1m0s） |
| 全量 Go 单测 | `go test -p 4 -count=1 ./cmd/... ./internal/... ./sql` | **PASS**（全绿，49s） |
| 全量前端零警告单测 | `Set-Location web; corepack pnpm test --reporter=default --silent=false --no-color` | **PASS**（**172 files / 566 tests**，**0 warnings**，11.73s） |
| 空白/补丁与零残留规范 | `git diff --check` + `rg` 扫描 | **PASS**（exit 0，全 0 残留） |

## 三、验收结论
- **Accepted**：核心解耦、O(1) 读放大治理、驱动直导清零与 4 项全量门禁 100% 通过，准予单模块提交至 `develop`。
