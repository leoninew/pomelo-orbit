# Verification / 验证：backend-n1-elimination

最后修改时间: 2026-12-30 16:50:00

## Review status / 审查状态

Accepted

## Scope and integration / 范围与集成

- **意图与计划基线**：`docs/intent/20261230-backend-n1-elimination.md`（`A01`–`A06`）、`docs/plan/20261230-backend-n1-elimination.md`（Rev 1），起始基线 `develop` `f141e0b5`。
- **边界与外部契约核对**：
  - `sql/migration/**`、`sql/schema/**`、`proto/**`、`web/**` 均为 **0 改动**。
  - 无任何对外 HTTP / MCP 生产代码改动（仅 `internal/api/http/handler/user/handler_test.go` 测试桩补齐 `RolesByIds` 方法），对外路由、字段与错误语义 100% 不变。
  - 工作区中 Wave S4 未跟踪规划文档（`docs/{intent,plan,task}/20261230-monolith-convergence*`）属预期保留，未影响本波审查边界。
- **子任务交付审查与集成核对**：
  - `T01`（`T16`）：新增 `PipelineStageTemplatesByIds`、`PipelineStageNodesByPipelineIds`、`PipelineSnapshotsByPipelineAndVersions`、`RepositoriesByIds` 四条 `sqlc.slice` 查询并复用既有 `ArtifactRegistriesByIds`；新增 `pipeline_batch.go` 并将 `ListPipelines` 改造为 5 维度批量预取 + 内存索引组装，与单条 `pipelineDetailWithOptions` 共享 `assemblePipelineDetail`、`adoptedTemplateVariablesFromSnapshot`、`stageNodeDetailWithTemplate`、`applyArchiveRegistriesToNodes` 无 I/O 纯函数，仓储入口均具备去重与空切片短路。
  - `T02`（`T17`）：新增 `ListActiveSSHEnvironmentAccessesByNodeAndProjects`（3 表单条 `JOIN`）、`SharedLocalEnvironmentAccessNodeIds`、`SharedSSHEnvironmentAccessTargets` 与 `RolesByIds` 四条 `sqlc.slice` 查询；`environmentsvc.AccessService.List`、`environmentsvc.viewWithTargetWarnings` 与 `usersvc.SetRoles` 均收敛为 `O(1)` 批量读取与内存组装，补齐 SQLite 仓储边界测试与用例层调用计数测试。

## Acceptance results / 验收结果

| 验收 ID | 结果 | 证据或未满足原因 |
| --- | --- | --- |
| A01 | 通过 | `pipelinesvc.ListPipelines`（`pipeline_batch.go`）按 5 维度去重 + 空切片短路批量读取，`PipelineSnapshotsByVersions` 精确过滤 `(pipeline_id, pipeline_version)`、`PipelineStageNodesByPipelineIds` 保留项目/全局隔离守卫，共享无 I/O 装配逻辑保持无快照/已删模板冻结节点/缺失仓库报错语义等价；`TestListPipelinesBatchesAllAssociationsInConstantQueries` 断言 5 维度批量读均 `== 1`、逐条读均 `== 0`、空页均 `== 0`。 |
| A02 | 通过 | `sql/query/environment/environment.sql:81-91` 通过单条 3 表 `JOIN` 一次读取 `(node_id, project_ids...)` 活跃 SSH 接入；`access.go:32` 与仓储层均对空 `nodeId` / 空项目短路并保持 `Code ASC` 排序；`TestAccessInventoryListsOnlySSHWithoutCredentialsProbeOrActiveProject`、`TestAccessListBatchesMultipleProjectsAndSortsByCode`、`TestAccessListShortCircuitsWithoutNodeIdOrProjects` 断言批量 `=1`、逐条 `=0`、空输入 `=0`。 |
| A03 | 通过 | `SharedEnvironmentAccessTargets` 按去重本地 `local_node_id` 与 SSH `(host, port)` 批量查询并排除同项目与停用项目（`e.project_id <> ? AND p.is_active = TRUE`），对 SSH 返回结果按精确 `wantedSSH[key]` 过滤防止 `(hostA, portB)` 笛卡尔积误报；`view.go:30-45` 无有效目标时短路跳过；`TestViewWithTargetWarningsComputesTargetMayBeShared` 断言 `sharedTargetsCalls == 1 && accessByTargetCalls == 0`、未认领本地短路 `== 0`。 |
| A04 | 通过 | `usersvc.SetRoles`（`internal/application/user/usecase/service.go:204-214`）对已去重 `normalizedRoleIds` 空切片短路、非空单次调用 `s.roles.RolesByIds`，保持缺失角色返回 `KindNotFound` 与 `"Role <id> not found"` 文案不变；`TestSetRolesValidatesMultipleRolesInSingleBatchQuery` 断言 `RolesByIds == 1 && RoleById == 0`、空列表 `== 0`。 |
| A05 | 通过 | 新增全部 `sqlc.slice` 查询均通过 `TestSQLCStatementsDoNotMixNamedAndAnonymousParameters` / `TestSQLCOptionalParametersHaveTypeContext` 校验；`TestPipelineBatchReadsHandleEmptyDuplicatesPartialAndScope`、`TestRepositoriesByIdsHandlesEmptyDuplicatesPartialAndCredentials`、`TestListActiveSSHEnvironmentAccessesByNodeAndProjects`、`TestSharedEnvironmentAccessTargets`、`TestRolesByIds` 完整覆盖 SQLite 空切片、重复值、部分命中、跨组合防误报与跨项目隔离边界；零 Schema/迁移/Proto/HTTP/Web 改动。 |
| A06 | 通过 | `git diff --check f141e0b5`、`task check`、`task test`、`go test -count=1 ./cmd/... ./internal/... ./sql` 全部 exit 0 通过。 |

## Check results / 检查结果

| 命令或检查 | 实际结果或未运行原因 |
| --- | --- |
| `git diff --check f141e0b5` | PASS（exit 0） |
| 变更边界静态核查 | PASS（`sql/migration/**`、`sql/schema/**`、`proto/**`、`web/**` 均 0 改动） |
| `task check` | PASS（exit 0，`73.57s`：`vue-tsc --noEmit`、`eslint src --cache`、`prettier src --check`、`golangci-lint` `0 issues.`） |
| `task test` | PASS（exit 0，`24.17s`：Vitest `136 files / 464 tests` `11.61s` + Go `-tags=unit` 全绿） |
| `go test -count=1 ./cmd/... ./internal/... ./sql` | PASS（exit 0，`65.97s`，含 `internal/infrastructure/database` `8.915s`（含 `TestSQLC`）、4 个变更仓储包、`pipeline`/`environment`/`user` 用例包及 `internal/test/e2e` `1.866s` 全绿） |
| 真实 MySQL / PostgreSQL 实例批量 `IN` 查询执行 | 未运行（本机无 MySQL/PostgreSQL 实例；已通过 `sqlc.slice` 代码生成与 `TestSQLC*` 方言/参数约束校验） |

## Risks and conclusion / 风险与结论

- **结论**：**通过（Accepted）**。`A01`–`A06` 全部达标，零阻断缺陷，4 处 N+1 热点均已收敛为 `O(1)` 批量查库并由单测永久锁死回归，可由主责执行 Wave S3 提交。
- **剩余风险**：真实 MySQL / PostgreSQL 实例下的 `sqlc.slice` 动态展开查询需在集成环境或 CI 数据库阶段实测覆盖；本波无 Schema 或外部契约变更，回滚成本极低。
