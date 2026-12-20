# Intent: 下沉纯 ComposePlan 模型、消除读放大 N+1 与清理仓储驱动直导（20261220-composeplan-and-n1-elimination）

最后修改时间: 2026-12-20 13:16:00

- **审查状态**: Accepted
- **工作区 / 基线**: `D:/SourceCodes/mywork/pomelo-orbit`，分支 `develop` @ `8def3289`（工作树干净）
- **背景与核心问题**:
  1. **`service ↔ deployment ↔ gateway` 循环耦合与重复实现**：`servicesvc` 直接导入 `deploymentsvc` 调用 `BuildEffectiveServicePlan`，而 `deploymentsvc` 回调 `servicesvc` 且依赖 `gatewaysvc`，导致 `gateway/usecase/exposure.go` 为避免 Go 循环导入被迫复制一套 `buildGatewayEffectivePlan`（`route/usecase/tcp.go` 亦复制了相同的 overlay 索引与端点合并逻辑）。
  2. **严重读放大 N+1 瓶颈（无需改 Schema 即可根治）**：
     - `applicationrepo.VersionComponentsByVersion` 每组件发 9 条子查询（`1 + 9N`）；
     - `servicerepo.ServiceComponentsByService` 每组件发 4 条含 `EXISTS` 关联子查询的 SQL（`1 + 4N`）；
     - `servicesvc.ListServices` 每服务发 7 次仓储调用（含 2 次冗余 `Application`/`Version` 回查），20 个服务 × 3 组件一页高达 **924 条 SQL**；
     - `gatewaysvc.listActiveGatewayExposures` 每次 `GetGateway`/`ListGateways` 全量分页扫描标准应用并逐服务查库（50 应用 / 15 运行中服务高达 **667 条 SQL**）。
  3. **9 个 SQLC 仓储残留直接驱动导入**：M1 已将 `SQLITE_CONSTRAINT_PRIMARYKEY` 收敛入 `sqlcommon.IsUniqueViolation`，其余 9 个仓储仍直接导入 `modernc.org/sqlite` 并重复实现去重辅助函数。

## 目标与验收标准
1. **打破核心域耦合（零兼容别名）**：
   - 将纯 `BuildEffectiveServicePlan`、`BuildVersionPreviewPlan`、`MergeServiceComponent`、`EffectiveServicePlanHash` 与环境变量占位符解析下沉至无依赖的 `internal/model`，删除 `deployment/usecase/{effective_service_plan.go,env_policy.go}`；
   - 在 `internal/model/service_component_endpoints.go` 新增 `BuildEffectiveServiceEndpoints`（共享 overlay 索引校验，严格不求值 `ServiceEnv` 占位符，避免破坏含 `${VAR:?required}` 服务的网关暴露读取），替换 `gateway/usecase/exposure.go` 的 `buildGatewayEffectivePlan` 与 `route/usecase/tcp.go` 的 `serviceEndpointComponents`；
   - `internal/application/service/` 对 `deploymentsvc` 导入为 0。
2. **读放大 N+1 降为 O(1) 常数级查询（严格跨 SQLite / MySQL / PostgreSQL）**：
   - `VersionComponentsByVersion` / `VersionComponentsByVersions`：10 条常量 SQL（空版本 1 条）；
   - `ServiceComponentsByService` / `ServiceComponentsByServices`：5 条常量 SQL（去除每条子查询里的冗余 `EXISTS`）；
   - `servicesvc.serviceView` 直接复用 `ServiceListItem` 已有 `Application`/`Version` 字段消除 2 次冗余查询；`ListServices` 批量化将 20 服务页从 **~924 SQL → ~22 SQL**；`ListServiceViewsByApplication` 批量查询活跃部署；
   - `gatewaysvc.listActiveGatewayExposures` 通过 `ListServicesByProjectAndKindAndStatus` + 批量 `VersionComponentsByVersions` + `ServiceComponentsByServices` 将查询从 **~667 SQL → ≤16 SQL**（0 运行中服务仅 1 条 SQL），且保持 `ORDER BY a.id DESC, s.code ASC` 确定性顺序。
3. **100% 清除 SQLC 仓储层直接数据库驱动导入**：
   - 清理全部 9 个仓储对 `modernc.org/sqlite` 的直接导入与重复辅助函数，统一走 `sqlcommon.IsUniqueViolation(err)`；扫描 `internal/repository/impl/sqlc/` 非测试文件驱动直导为 0。

## 控制边界与保护不变量
- 零数据库 Schema 迁移，不动 `sql/migration/`、`sql/schema/`、`proto/`、`web/`。
- `sqlc.slice('...')` 全部在 Go 层先去重且空切片直接短路返回空 map（绝不发 `IN (NULL)`）；生成 SQLC 字段强类型（零 `interface{}`），通过 `TestSQLCStatementsDoNotMixNamedAndAnonymousParameters` 与 `TestSQLCOptionalParametersHaveTypeContext`。
- 不改变任何对外 HTTP/MCP 响应契约、计划哈希值或端点排序语义。
