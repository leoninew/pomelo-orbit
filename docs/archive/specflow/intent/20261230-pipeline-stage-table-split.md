# Intent / 意图：20261230-pipeline-stage-table-split

最后修改时间: 2026-12-30 15:24:00

## Review status / 审查状态

Accepted

## Background and goals / 背景与目标

- 当前流水线阶段在数据库与用例层存在显著的双表镜像与单表过载问题（也是第 5 轮观察项 `OBS-12` 的根因）：
  1. `pipeline_stage` 表（18 列）同时承载“全局阶段模板”（`kind = 'template'`，`pipeline_id IS NULL`）与“应用流水线阶段节点”（`kind = 'application'`），导致 8 列条件可空，且 `UNIQUE(pipeline_id, name)` 在 `pipeline_id IS NULL` 时无法阻止全局模板重名。
  2. `pipeline_stage_reference` 表（15 列）与 `pipeline_stage` 的应用节点几乎完全镜像，只因历史演进中将“模板流水线引用的阶段节点”单独存了一张表。
  3. 由此导致 `sql/query/pipeline/pipeline.sql` 与 `internal/application/pipeline/usecase/{stage_node*,validation*,template_update.go,pipeline*}` 存在大量 `if kind == template` / `reference vs application` 双轨分支，维护成本高且极易漂移。
- 目标：在 Wave S1 之后通过正向三库无损迁移 `000079`，将 `pipeline_stage` 与 `pipeline_stage_reference` 重构为职责纯粹的两张表 `pipeline_stage_template`（全局阶段模板）与 `pipeline_stage_node`（流水线阶段节点，统一承载模板流水线与应用流水线的阶段），彻底消除双轨 SQL 与用例代码，同时保持对外 HTTP / MCP / Proto / Web 契约 100% 兼容。

## Scope / 范围

- 纳入范围：
  - 新增三库无损迁移 `sql/migration/{sqlite,mysql,postgres}/000079_pipeline_stage_table_split.{up,down}.sql` 并同步 `sql/schema/mysql.sql`、`sqlc.yaml`。
  - 建表 `pipeline_stage_template`（`id, name UNIQUE, image, script, description, version, artifacts, created_at, updated_at`）与 `pipeline_stage_node`（`id, pipeline_id NOT NULL REFERENCES pipeline(id) ON DELETE CASCADE, source_template_stage_id, source_template_stage_name, source_template_stage_version, source_template_stage_description, name, image, script, description, artifacts, depends_on, sort_order, created_at, updated_at, UNIQUE(pipeline_id, name)`）。
  - 迁移存量数据：`pipeline_stage(kind='template')` → `pipeline_stage_template`；`pipeline_stage(kind='application')` 与 `pipeline_stage_reference` → `pipeline_stage_node`；将 `pipeline_stage_registry.stage_id` 外键重指 `pipeline_stage_node(id) ON DELETE CASCADE`；删除旧表 `pipeline_stage_reference` 与 `pipeline_stage`。
  - 重写 `sql/query/pipeline/pipeline.sql`、`internal/gen/sqlc/pipeline/**`、`internal/model/pipeline.go`、`internal/repository/pipeline.go`、`internal/repository/impl/sqlc/pipeline/**`。
  - 统一 `internal/application/pipeline/usecase/**` 与 `internal/application/pipeline_run/usecase/**` 中与阶段节点、模板引用、校验、模板同步相关的双轨逻辑（收口 `OBS-12`），同步更新受影响的单元与仓储测试。
- 明确不纳入：
  - 不修改任何对外 HTTP / MCP / Proto 路径、请求/响应字段语义与前端 `web/**` 代码。
  - 不修改任何历史迁移（`000001`–`000078`）。
  - 不在本波实施 `ListPipelines` 批量 N+1 消除（归 Wave S3，在统一新表上一步到位实现）。

## Acceptance criteria / 验收标准

- A01：三库迁移 `000079` 上下迁移可执行，`pipeline_stage` 与 `pipeline_stage_reference` 已彻底移除，`pipeline_stage_template` 强制 `UNIQUE(name)`，`pipeline_stage_node` 强制 `pipeline_id NOT NULL ON DELETE CASCADE` 与 `UNIQUE(pipeline_id, name)`，`pipeline_stage_registry.stage_id` 指向 `pipeline_stage_node(id) ON DELETE CASCADE`，`TestMySQLForeignKeyParityWithSQLiteAndSchema` 通过。
- A02：新增 `000079` 无损迁移测试验证：全局阶段模板、模板流水线阶段引用、应用流水线阶段及关联 `pipeline_stage_registry` 均无损迁移；**且保留“模板删除后既有冻结阶段节点快照不丢失”历史语义**；`pragma_foreign_key_check = 0`；既有历史迁移测试通过 `MigrateTo` 保持全部通过。
- A03：`sql/query/pipeline/pipeline.sql` 与 `internal/application/pipeline/usecase/**` 彻底消除 `pipeline_stage_reference` 与 `kind='template'|'application'` 双轨分叉，无旧表/旧查询兼容层残留。
- A04：对外 HTTP / MCP / Proto 契约 100% 不变（`proto/**` 与 `web/**` 零改动），流水线创建、模板实例化、阶段节点导入/更新/删除、阶段模板同步预览/应用、流水线触发执行等全链路测试通过。
- A05：全量质量门禁 `task check`、`task test`、`go test -count=1 ./cmd/... ./internal/... ./sql` 与 `git diff --check` 全部通过。

## Workload and decomposition / 工作量与拆分

- 数据库拆表/SQL/仓储改造与用例层双轨统一存在明确上下游契约边界，拆为 3 个顺序子任务：`T01`（三库迁移 `000079` + sqlc + 模型/仓储）、`T02`（`pipeline`/`pipeline_run` 用例层统一，依赖 `T01`）、`T03`（独立 diff 审查与全量只读门禁，依赖 `T02`）。

## Questions and decisions / 未决问题与决定

- 已决：`pipeline_stage_node.source_template_stage_id` 保留可空且不建级联删除外键（或允许指向已删模板 ID），以严格保持“模板被删除后，已冻结在流水线中的阶段快照名称/版本/描述/脚本继续可用”的既有业务语义。
- 已决：本波不保留任何旧表视图或新旧仓储双写兼容层，直接切换至双新表。

## Risks and review / 风险与审查记录

- 风险：旧库中若存在重名全局模板（因原 `UNIQUE(pipeline_id, name)` 对 `NULL` 失效），新建 `UNIQUE(name)` 可能失败；缓解：迁移前核验或按既有应用层去重约束确认并在迁移测试覆盖正常与异常场景（若需幂等处理需明确记录）。
- 风险：历史迁移测试（如 `TestMigrateUpSQLitePreservesFrozenStageReferenceAfterTemplateDeletion`）若直接升级到最新版本可能查询旧表名；缓解：确认历史迁移测试使用 `MigrateTo(对应版本号)`，并新增 `000079` 专项迁移测试覆盖新表冻结快照语义。
- 用户授权来源：Conflua 频道 `0SM6GTQ4G0A1R` 消息 `messageSeq: 104`（人类成员 `用户 0SM6GTQPM0B47` 接受 4 波规划并要求建立意图与任务拆解）。
