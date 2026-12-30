# Task / 子任务 T01：stage-tables-migration-and-sqlc

最后修改时间: 2026-12-30 15:28:30

## Review status / 审查状态

Accepted

## Scope and plan / 范围与方案

- 总意图与总计划：`docs/intent/20261230-pipeline-stage-table-split.md`、`docs/plan/20261230-pipeline-stage-table-split.md`（Rev 1，父任务 `T7`，本任务 `T12`）
- 交付目标与验收：落地三库无损迁移 `000079`（`pipeline_stage_template` + `pipeline_stage_node` + `pipeline_stage_registry` 外键重指 + 删旧表）、重写 `sql/query/pipeline/pipeline.sql` 与模型/仓储层，补齐迁移与仓储单测，覆盖 `A01`、`A02`。
- 可写范围与前置依赖：
  - 可写范围：`sql/migration/{sqlite,mysql,postgres}/000079_pipeline_stage_table_split.{up,down}.sql`、`sql/schema/mysql.sql`、`sqlc.yaml`、`sql/query/pipeline/**`、`internal/gen/sqlc/pipeline/**`、`internal/model/pipeline.go`、`internal/repository/pipeline.go`、`internal/repository/impl/sqlc/pipeline/**`、`internal/infrastructure/database/{mysql_foreign_key_parity_test.go,pipeline_stage_table_split_migration_test.go}`（以及必要的历史迁移测试版本钉死适配；严禁改动 `000001`–`000078` 迁移与 `proto/**`、`web/**`）。
  - 前置依赖：Wave S1（`T6`）完成并合入基线。
- 实施步骤与检查入口：
  1. 编写 SQLite / MySQL / PostgreSQL `000079_pipeline_stage_table_split.{up,down}.sql` 并同步 `sql/schema/mysql.sql`。
  2. 重写 `sql/query/pipeline/pipeline.sql`，彻底删除针对 `pipeline_stage` 与 `pipeline_stage_reference` 的旧查询，统一为 `pipeline_stage_template` 与 `pipeline_stage_node` 查询；运行 `task sqlc`。
  3. 更新 `internal/model/pipeline.go`、`internal/repository/pipeline.go` 与 `internal/repository/impl/sqlc/pipeline/**` 及其仓储测试。
  4. 新增 `pipeline_stage_table_split_migration_test.go`：构造 `78` 版本存量数据（全局阶段模板、模板流水线阶段引用、应用流水线阶段、已删模板留下的冻结引用、`pipeline_stage_registry` 绑定），升至 `79` 验证无损迁移、`UNIQUE(name)`、`UNIQUE(pipeline_id, name)`、`ON DELETE CASCADE`、`pragma_foreign_key_check = 0` 及 `down` 回滚。
  5. 检查命令：`task sqlc`、`go test -count=1 ./sql ./internal/infrastructure/database/... ./internal/repository/impl/sqlc/pipeline/...`。

## Delivery and evidence / 交付与验证证据

- 工作区与基线：`d:/sourcecodes/mywork/pomelo-orbit`，起始基线 `2d284011`。
- 实际变更与偏差：
  - 新增三库无损迁移 `sql/migration/{sqlite,mysql,postgres}/000079_pipeline_stage_table_split.{up,down}.sql` 并同步 `sql/schema/mysql.sql`：建 `pipeline_stage_template`（9 列，`name UNIQUE`）与 `pipeline_stage_node`（15 列，`pipeline_id NOT NULL REFERENCES pipeline(id) ON DELETE CASCADE`、`UNIQUE(pipeline_id, name)`、双索引 `idx_pipeline_stage_node_pipeline_sort` / `idx_pipeline_stage_node_source_template`，`source_template_stage_id` 无级联/限制外键以保留冻结快照），无损回填历史数据，重指 `pipeline_stage_registry.stage_id` 至 `pipeline_stage_node(id) ON DELETE CASCADE`，删旧表 `pipeline_stage_reference` 与 `pipeline_stage`；`down` 迁移按 `pipeline.kind` 完整还原旧双表及外键。
  - 重写 `sql/query/pipeline/pipeline.sql` 统一至 `pipeline_stage_template` / `pipeline_stage_node` 单轨查询；因 `sql/query/artifact_registry/artifact_registry.sql:30` 原关联 `pipeline_stage`（阻断 `task sqlc`），同步改连 `pipeline_stage_node` 并适配 `internal/repository/impl/sqlc/artifact_registry/{repository.go,repository_test.go}`（`pipeline_stage_node.pipeline_id NOT NULL` 令参数收窄为非空 `string`）；重新运行 `task sqlc` 更新 `internal/gen/sqlc/{pipeline,artifact_registry}/**`。
  - 重构 `internal/model/pipeline.go`（`PipelineStageTemplate` + 持久化 `PipelineStageNode`，删除旧 `PipelineStage` / `PipelineStageReference` / `PipelineStageKind*`）、`internal/repository/pipeline.go` 与 `internal/repository/impl/sqlc/pipeline/{repository.go,repository_test.go}`（统一单轨节点读写与全局阶段模板方法，零兼容层）。
  - 更新 `internal/infrastructure/database/sqlite_template_test.go`（新增 `78` 检查点）、`mysql_foreign_key_parity_test.go`（三库与 `mysql.sql` 外键数同步为 `60` 并校验新旧外键）、历史迁移测试版本钉死（`000069` / `000077`）与最新种子断言；新增 `pipeline_stage_table_split_migration_test.go` 覆盖 `78 -> 79 -> 78 -> 79` 往返、冻结快照、唯一约束、`ON DELETE CASCADE` 与 `PRAGMA foreign_key_check = 0`。
- 检查结果：
  - `task sqlc`：通过，生成物已同步；`sql/schema/mysql.sql` 无重复 `CREATE INDEX`。
  - `./bin/golangci-lint fmt` & `./bin/golangci-lint run ./internal/model/... ./internal/repository/... ./internal/infrastructure/database/...`：通过（`0 issues`）。
  - `go test -count=1 ./sql ./internal/infrastructure/database/... ./internal/repository/impl/sqlc/pipeline/... ./internal/repository/impl/sqlc/artifact_registry/...`：全部通过（`internal/infrastructure/database` `4.732s`，`pipeline` `1.738s`，`artifact_registry` `1.031s`）。
  - `go test -count=1 ./internal/repository/...`：全量 21 个仓储包全部通过（`11s`）。
- 风险与阻塞：无；`internal/application/pipeline*` 与 `internal/api/**` 将在下游 `T15` 统一适配新模型与 `PipelineStore` 接口。
