# Task / 子任务 T02：environment-and-user-n1-batching

最后修改时间: 2026-12-30 15:28:30

## Review status / 审查状态

Accepted

## Scope and plan / 范围与方案

- 总意图与总计划：`docs/intent/20261230-backend-n1-elimination.md`、`docs/plan/20261230-backend-n1-elimination.md`（Rev 1，父任务 `T10`，本任务 `T17`）
- 交付目标与验收：消除 `environmentsvc.AccessService.List`、`environmentsvc.viewWithTargetWarnings` 与 `usersvc` 角色校验 3 处循环查库 N+1，新增批量 SQL 与端口调用计数单测，覆盖 `A02`、`A03`、`A04`、`A05`。
- 可写范围与前置依赖：
  - 可写范围：`sql/query/{environment,role}/**`、`internal/gen/sqlc/{environment,role}/**`、`internal/repository/{environment,role}.go`、`internal/repository/impl/sqlc/{environment,role}/**`、`internal/application/environment/usecase/**`、`internal/application/user/usecase/**`（严禁修改 `sql/migration/**`、`sql/schema/**`、`pipeline/**`、`repository/**`、`web/**`）。
  - 前置依赖：无（与 `T01` 包级完全隔离；均在 Wave S2 基线之后执行）。
- 实施步骤与检查入口：
  1. `environmentsvc.AccessService.List`：在 `sql/query/environment/` 新增单条 `JOIN` 批量查询并生成 sqlc，一次返回 `(node_id, project_ids...)` 对应活跃 SSH 接入，空项目集合短路返回空切片。
  2. `environmentsvc.viewWithTargetWarnings`：新增批量冲突目标查询（按本地 `local_node_id` 集合与 SSH `(host, port)` 集合），在内存中按接入项生成与原实现完全等价的共享目标告警。
  3. `usersvc` 角色校验：在 `sql/query/role/`、仓储接口与 sqlc 实现新增 `RolesByIds`，替换 `internal/application/user/usecase/service.go:205` 中的 `RoleById` 循环，保持缺失角色错误类型与文案不变。
  4. 为 3 处分别补充仓储 SQLite 边界测试（空切片、重复项、多值、部分缺失）与用例层端口调用计数单测（锁死 `O(1)` 查库次数）。
  5. 检查命令：`task sqlc`、`./bin/golangci-lint run ./internal/repository/... ./internal/application/environment/... ./internal/application/user/...`、`go test -count=1 ./internal/repository/impl/sqlc/environment/... ./internal/repository/impl/sqlc/role/... ./internal/application/environment/... ./internal/application/user/...`。

## Delivery and evidence / 交付与验证证据

- 工作区与基线：`d:/sourcecodes/mywork/pomelo-orbit`，基线 `develop` 分支 `f141e0b5`（叠加未提交的 `T01` 流水线批量化改动，未触碰 `T01` 文件）。
- 实际变更与偏差：
  1. **`environmentsvc.AccessService.List`（`A02`）**：
     - 在 `sql/query/environment/environment.sql` 新增单条 3 表关联批量查询 `ListActiveSSHEnvironmentAccessesByNodeAndProjects` 并生成 `internal/gen/sqlc/environment/*`；
     - 在 `internal/repository/environment.go` 与 `internal/repository/impl/sqlc/environment/repository.go` 新增 `ActiveSSHEnvironmentAccess` 及 `ListActiveSSHEnvironmentAccessesByNodeAndProjects`（`dbmodel.UniqueIds` 去重 + 空 `nodeId` / 空项目切片短路）；
     - 改造 `internal/application/environment/usecase/access.go` 的 `AccessService.List` 为单次批量查询 + 内存组装 + `Code ASC` 排序，替代原 3×N 循环；
     - 补充 SQLite 仓储边界测试 `TestListActiveSSHEnvironmentAccessesByNodeAndProjects` 及用例层端口调用计数测试 `TestAccessInventoryListsOnlySSHWithoutCredentialsProbeOrActiveProject`、`TestAccessListBatchesMultipleProjectsAndSortsByCode`、`TestAccessListShortCircuitsWithoutNodeIdOrProjects`（断言批量方法 `=1`、逐条方法 `=0`；空节点/空项目短路 `=0`）。
  2. **`environmentsvc.viewWithTargetWarnings`（`A03`）**：
     - 在 `sql/query/environment/environment.sql` 新增 `SharedLocalEnvironmentAccessNodeIds` 与 `SharedSSHEnvironmentAccessTargets` 并生成 sqlc；
     - 在 `internal/repository/environment.go` 与 `internal/repository/impl/sqlc/environment/repository.go` 新增 `EnvironmentSSHTargetKey`、`SharedEnvironmentTargets` 及 `SharedEnvironmentAccessTargets`（去重 + 空切片短路 + `(host, port)` 精确配对过滤，避免笛卡尔积误报）；
     - 改造 `internal/application/environment/usecase/view.go` 的 `viewWithTargetWarnings` 为单次批量查询 + 内存映射生成 `TargetMayBeShared`（无本地 nodeId 且无 SSH 接入时短路 `=0`）；
     - 补充 SQLite 仓储边界测试 `TestSharedEnvironmentAccessTargets`（含 `(hostA, portB)` 跨组合防误报、同项目排除、停用项目排除）及用例层计数断言 `TestViewWithTargetWarningsComputesTargetMayBeShared`（断言 `sharedTargetsCalls == 1 && accessByTargetCalls == 0`，未认领本地接入短路 `sharedTargetsCalls == 0`）。
  3. **`usersvc` 角色校验（`A04`）**：
     - 在 `sql/query/role/role.sql` 新增 `RolesByIds` 并生成 `internal/gen/sqlc/role/*`；
     - 在 `internal/repository/role.go` 与 `internal/repository/impl/sqlc/role/repository.go` 新增 `RolesByIds`（`dbmodel.UniqueIds` 去重 + 空切片短路）；
     - 改造 `internal/application/user/usecase/service.go` 的 `SetRoles` 使用单次 `s.roles.RolesByIds` 校验角色存在性，保持缺失角色错误类型 `KindNotFound` 与文案 `"Role <id> not found"` 不变；
     - 补充 SQLite 仓储边界测试 `TestRolesByIds`、用例层计数测试 `TestSetRolesValidatesMultipleRolesInSingleBatchQuery`（断言 `RolesByIds == 1 && RoleById == 0` 及空角色列表 `=0`），并最小补齐 `internal/api/http/handler/user/handler_test.go` 中 `handlerRoleStore.RolesByIds`。
  4. **偏差**：按任务说明对外部包单测 fake（`internal/api/http/handler/user/handler_test.go`）做了最小 `RolesByIds` 方法补齐；未改动任何迁移、Schema、`pipeline/**`、`proto/**` 或 `web/**`。
- 检查结果：
  - `task sqlc`：通过；
  - `./bin/golangci-lint fmt ./internal/... ./cmd/... && ./bin/golangci-lint run ./internal/... ./cmd/...`：通过（`0 issues.`）；
  - `go test -count=1 ./internal/infrastructure/database -run TestSQLC`：通过（`0.277s`）；
  - `go test -count=1 ./cmd/... ./internal/... ./sql`：全仓通过（`3m12s`，含 `environment` / `role` 仓储与 `environment` / `user` / `handler/user` 单测）。
- 风险与阻塞：无。
