# Task / 子任务 T01：pipeline-list-n1-batching

最后修改时间: 2026-12-30 15:28:30

## Review status / 审查状态

Accepted

## Scope and plan / 范围与方案

- 总意图与总计划：`docs/intent/20261230-backend-n1-elimination.md`、`docs/plan/20261230-backend-n1-elimination.md`（Rev 1，父任务 `T10`，本任务 `T16`）
- 交付目标与验收：消除 `pipelinesvc.ListPipelines` 循环查库 N+1，将多条流水线的阶段节点、模板引用、归档仓库、代码仓库与最新快照查询收敛为 `O(1)` 次批量查询，并用单测锁死调用次数，覆盖 `A01`、`A05`。
- 可写范围与前置依赖：
  - 可写范围：`sql/query/pipeline/**`、`sql/query/repository/**`、`internal/gen/sqlc/{pipeline,repository}/**`、`internal/repository/{pipeline,repository}.go`、`internal/repository/impl/sqlc/{pipeline,repository}/**`、`internal/application/pipeline/usecase/**`（严禁修改 `sql/migration/**`、`sql/schema/**`、`environment/**`、`user/**`、`role/**`、`web/**`）。
  - 前置依赖：Wave S2（`T7`）完成并合入基线。
- 实施步骤与检查入口：
  1. 复核项目既有批量 `IN` 查询风格与 `sqlc_parameter_test.go` 规则，在 `sql/query/pipeline/` 与 `sql/query/repository/` 新增批量读取查询并运行 `task sqlc`。
  2. 在 `pipeline` 与 `repository` 仓储实现批量方法（入口统一去重 + 空切片短路），并补充 SQLite 仓储单测覆盖空切片、重复 ID、部分命中与多值查询。
  3. 改造 `pipelinesvc.ListPipelines` 为批量预取 + 内存索引组装，与单条详情共享无 I/O 装配逻辑，确保无快照、已删模板、空仓库等边界 100% 等价。
  4. 新增端口调用计数轻量单测：构造含多条模板/应用流水线、多阶段节点与归档绑定的页数据，断言各批量读方法调用 `≤1` 次、循环逐条方法调用 `0` 次。
  5. 检查命令：`task sqlc`、`./bin/golangci-lint run ./internal/repository/... ./internal/application/pipeline/...`、`go test -count=1 ./internal/infrastructure/database -run TestSQLC ./internal/repository/impl/sqlc/pipeline/... ./internal/repository/impl/sqlc/repository/... ./internal/application/pipeline/...`。

## Delivery and evidence / 交付与验证证据

- 工作区与基线：`d:/sourcecodes/mywork/pomelo-orbit`，起始基线 `f141e0b5`。
- 实际变更与偏差：
  - 新增 4 条三库方言兼容 `sqlc.slice` 批量查询并运行 `task sqlc`：
    - `sql/query/pipeline/pipeline.sql`：`PipelineStageTemplatesByIds`、`PipelineStageNodesByPipelineIds`（保留项目/全局隔离守卫与 `ORDER BY pipeline_id, sort_order, id`）、`PipelineSnapshotsByPipelineAndVersions`；
    - `sql/query/repository/repository.sql`：`RepositoriesByIds`（保留 `git_credential_name` 左连接）。
  - 在 `internal/repository/{pipeline,vcs_repository}.go` 及 `internal/repository/impl/sqlc/{pipeline,repository}/repository.go` 补齐 `PipelineStageTemplatesByIds`、`PipelineStageNodesByPipelineIds`、`PipelineSnapshotsByVersions`（按 `PipelineSnapshotVersionKey{PipelineId, PipelineVersion}` 精确过滤）与 `RepositoriesByIds`，入口均实现去重与空切片短路（`len == 0` 直接返回空结果，不执行 `IN ()`）；归档制品仓库批量读取直接复用既有 `ArtifactRegistryReader.ArtifactRegistriesByIds`（无需新增表查询）。
  - 新增 `internal/application/pipeline/usecase/pipeline_batch.go` 并改造 `ListPipelines`（`pipeline.go`）、`pipeline_helpers.go`、`stage_node_view.go` 为批量预取 + 内存索引组装，与单条 `pipelineDetailWithOptions` 共享 `assemblePipelineDetail`、`adoptedTemplateVariablesFromSnapshot`、`stageNodeDetailWithTemplate` 与 `applyArchiveRegistriesToNodes` 无 I/O 纯函数，确保无快照、已删模板冻结节点、无归档仓库、缺失代码仓库报错等边界 100% 等价。
  - 补充仓储与用例单测：`TestPipelineBatchReadsHandleEmptyDuplicatesPartialAndScope`（`sqlc/pipeline`）、`TestRepositoriesByIdsHandlesEmptyDuplicatesPartialAndCredentials`（`sqlc/repository`）及 `TestListPipelinesBatchesAllAssociationsInConstantQueries`（`pipeline/usecase`，含 2 条模板 + 3 条应用流水线、已删模板、归档绑定、无快照与空页边界，断言 5 维度批量读均 `== 1`、逐条读均 `== 0`，空页批量读均 `== 0`）。
- 检查结果：
  - `task sqlc`：通过；`go test -count=1 ./internal/infrastructure/database -run TestSQLC`：通过（`0.242s`）。
  - `./bin/golangci-lint fmt` & `./bin/golangci-lint run ./internal/repository/... ./internal/application/pipeline/...`：通过（`0 issues`）。
  - `go test -count=1 ./internal/repository/impl/sqlc/pipeline/... ./internal/repository/impl/sqlc/repository/... ./internal/application/pipeline/...`：全部通过（`pipeline` 仓储 `1.798s`、`repository` 仓储 `1.270s`、`pipelinevariable` `1.130s`、`pipeline/usecase` `1.036s`）。
- 风险与阻塞：无；可立即衔接 `T17`。
