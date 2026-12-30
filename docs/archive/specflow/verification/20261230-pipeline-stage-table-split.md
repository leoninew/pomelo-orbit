# Verification / 验证：pipeline-stage-table-split

最后修改时间: 2026-12-30 16:31:00

## Review status / 审查状态

Accepted

## Scope and integration / 范围与集成

- **意图与计划基线**：`docs/intent/20261230-pipeline-stage-table-split.md`（`A01`–`A05`）、`docs/plan/20261230-pipeline-stage-table-split.md`（Rev 1），起始基线 `develop` `2d284011`。
- **边界与外部契约核对**：
  - 历史迁移 `sql/migration/{sqlite,mysql,postgres}/000001`–`000078`：**0 修改**；`proto/**`：**0 修改**；`web/**`：**0 修改**。
  - HTTP / MCP 适配仅涉及 `internal/api/http/handler/pipeline/mapper.go` 与 `internal/api/mcp/orbit/ci_mapper.go` 内部字段转换（显式映射 `Kind: model.PipelineKindTemplate`、`NodeType: detail.NodeType`、`stringOrEmpty`/`intOrZero`/`valueOrZero`），未更改任何路由路径、Proto/JSON 字段名、MCP 工具签名或错误语义。
  - 工作区中 Wave S3–S4 未跟踪规划文档（`docs/{intent,plan,task}/20261230-*`）属预期保留，未影响本波边界。
- **子任务交付审查与集成核对**：
  - `T01`（`T12`）：三库迁移 `000079_pipeline_stage_table_split.{up,down}.sql` 与 `sql/schema/mysql.sql` 严格对齐（`pipeline_stage_template` 9 列 `UNIQUE(name)`、`pipeline_stage_node` 15 列 `pipeline_id NOT NULL ON DELETE CASCADE`、`UNIQUE(pipeline_id, name)`、双索引 `idx_pipeline_stage_node_pipeline_sort` / `idx_pipeline_stage_node_source_template`、`source_template_stage_id` 无级联/限制外键、`pipeline_stage_registry.stage_id` 重指 `pipeline_stage_node(id) ON DELETE CASCADE`、删旧表 `pipeline_stage_reference` 与 `pipeline_stage`）；`sql/schema/mysql.sql` 23 条顶层 `CREATE [UNIQUE] INDEX` 零重复；`sql/query/pipeline/pipeline.sql` 与 `sql/query/artifact_registry/artifact_registry.sql` 已同步并重生成 sqlc；`internal/model/pipeline.go` 与 `internal/repository/{pipeline.go,impl/sqlc/pipeline/}` 收敛为 `PipelineStageTemplate` + `PipelineStageNode` 单轨接口；`mysql_foreign_key_parity_test.go`（外键 `61 -> 60`）与新增 `pipeline_stage_table_split_migration_test.go`、历史迁移版本钉死（`MigrateTo(69)` / `MigrateTo(77)`）均无断言弱化。
  - `T02`（`T15`）：`internal/application/pipeline/usecase/**`、`internal/application/pipeline_run/usecase/**`、`internal/application/pipeline/rule/pipelinevariable/**`、`internal/application/variableview/variableview.go` 完成双轨合并（完整收口 `OBS-12`），`pipeline_test.go` 新增 `TestFrozenStageNodesRemainReadableAfterStageTemplateDeletion` 验证冻结快照可读与预览 `Available=false`；静态复扫旧双轨符号零残留。

## Acceptance results / 验收结果

| 验收 ID | 结果 | 证据或未满足原因 |
| --- | --- | --- |
| A01 | 通过 | 三库 `000079.{up,down}.sql` 与 `sql/schema/mysql.sql` 严格对齐；`pipeline_stage` 与 `pipeline_stage_reference` 已彻底删除；`pipeline_stage_template` 强制 `UNIQUE(name)`；`pipeline_stage_node` 强制 `pipeline_id NOT NULL ON DELETE CASCADE`、`UNIQUE(pipeline_id, name)` 与双索引；`pipeline_stage_registry.stage_id` 指向 `pipeline_stage_node(id) ON DELETE CASCADE`；`sql/schema/mysql.sql` 23 条索引零重复；`TestMySQLForeignKeyParityWithSQLiteAndSchema` 校验 60 条外键全绿。 |
| A02 | 通过 | `TestPipelineStageTableSplitMigrationRoundTripAndConstraints` 覆盖 `78 -> 79 -> 78 -> 79` 无损往返、`COALESCE` 默认值、删除已引用模板后冻结阶段节点留存、`UNIQUE(name)` / `UNIQUE(pipeline_id, name)` / `ON DELETE CASCADE`（`pipeline -> pipeline_stage_node -> pipeline_stage_registry`）与 `PRAGMA foreign_key_check = 0`；历史迁移测试（`MigrateTo(69)` / `MigrateTo(77)`）与种子断言全部通过。 |
| A03 | 通过 | 静态复扫 `sql/query/`、`internal/model/`、`internal/repository/`、`internal/application/`、`internal/api/`、`internal/bootstrap/`、`internal/gen/sqlc/`、`cmd/`：`pipeline_stage_reference`、`PipelineStageReference`、`PipelineStageKind` 均为 **0 命中**（仅余 4 处对外变量来源枚举字符串 `"pipeline_stage"`）；`pipeline/usecase` 双轨分支彻底清零（净删 ~300 行重复逻辑）。 |
| A04 | 通过 | `000001`–`000078` 历史迁移、`proto/**` 与 `web/**` 均为 **0 改动**；`handler/pipeline/mapper.go` 与 `mcp/orbit/ci_mapper.go` 对外契约与错误语义 100% 等价；流水线创建、模板实例化、节点导入/更新/删除、模板同步预览/应用、冻结节点可读性、触发执行与端到端测试全绿。 |
| A05 | 通过 | `git diff --check 2d284011`、`task check`、`task test`、`go test -count=1 ./cmd/... ./internal/... ./sql` 全部 exit 0 通过。 |

## Check results / 检查结果

| 命令或检查 | 实际结果或未运行原因 |
| --- | --- |
| `git diff --check 2d284011` | PASS（exit 0） |
| 边界与双轨零残留静态扫描 | PASS（`000001`–`000078` / `proto/**` / `web/**` 均 0 改动；`sql/schema/mysql.sql` 23/23 唯一索引 0 重复；`pipeline_stage_reference` / `PipelineStageReference` / `PipelineStageKind` 0 命中） |
| `task check` | PASS（exit 0，`82.51s`：`vue-tsc --noEmit`、`eslint src --cache`、`prettier src --check`、`golangci-lint` `0 issues.`） |
| `task test` | PASS（exit 0，`31.44s`：Vitest `136 files / 464 tests` `16.82s` + Go `-tags=unit` 全绿） |
| `go test -count=1 ./cmd/... ./internal/... ./sql` | PASS（exit 0，`58.98s`，含 `internal/infrastructure/database` `8.957s`、`internal/test/e2e` `1.890s`，全仓无缓存全绿） |
| 真实 MySQL / PostgreSQL 实例 `000079` 上下迁移执行 | 未运行（本机无 MySQL/PostgreSQL 实例；已通过 `TestMySQLForeignKeyParityWithSQLiteAndSchema` 与人工逐行核验 MySQL/PG 建表列类型、约束名、索引与删建顺序） |

## Risks and conclusion / 风险与结论

- **结论**：**通过（Accepted）**。`A01`–`A05` 全部满足，零阻断缺陷，可由主责执行 Wave S2 提交。
- **剩余风险**：真实 MySQL / PostgreSQL 实例上的 `000079` 升级与回滚路径需在集成环境或 CI 数据库流水线实测覆盖；若历史存量库存在人工脏写入的重名全局阶段模板（因旧表 `UNIQUE(pipeline_id, name)` 对 `NULL` 失效），升级前需先做数据巡检去重（常规应用创建路径已受 `ensurePipelineStageTemplateNameAvailable` 唯一性保护）。
