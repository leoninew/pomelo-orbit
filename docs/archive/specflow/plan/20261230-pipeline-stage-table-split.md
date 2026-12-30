# Plan / 计划：20261230-pipeline-stage-table-split

最后修改时间: 2026-12-30 15:28:30

## Review status / 审查状态

Accepted

## Intent basis / 意图依据

- 意图文档：`docs/intent/20261230-pipeline-stage-table-split.md`（状态 `Accepted`）
- 验收编号：`A01`、`A02`、`A03`、`A04`、`A05`
- 前置依赖：Wave S1（`T6` / `20261230-schema-cleanup-fk-indexes`，已提交 `000078` 迁移）

## Technical decisions / 技术设计与决策

1. **目标表设计（`000079_pipeline_stage_table_split`）**：
   - **`pipeline_stage_template`**（9 列）：
     - `id VARCHAR(64) PRIMARY KEY`
     - `name VARCHAR(255) NOT NULL UNIQUE`
     - `image VARCHAR(512) NOT NULL`
     - `script TEXT NOT NULL`
     - `description TEXT NOT NULL`
     - `version INT NOT NULL DEFAULT 1`
     - `artifacts TEXT NOT NULL`
     - `created_at TIMESTAMP NOT NULL`
     - `updated_at TIMESTAMP NOT NULL`
   - **`pipeline_stage_node`**（15 列）：
     - `id VARCHAR(64) PRIMARY KEY`
     - `pipeline_id VARCHAR(64) NOT NULL REFERENCES pipeline(id) ON DELETE CASCADE`
     - `source_template_stage_id VARCHAR(64) NULL`（无 FK，确保删除全局模板后已冻结阶段快照继续留存）
     - `source_template_stage_name VARCHAR(255) NULL`
     - `source_template_stage_version INT NULL`
     - `source_template_stage_description TEXT NULL`
     - `name VARCHAR(255) NOT NULL`
     - `image VARCHAR(512) NOT NULL`
     - `script TEXT NOT NULL`
     - `description TEXT NOT NULL`
     - `artifacts TEXT NOT NULL`
     - `depends_on TEXT NOT NULL`
     - `sort_order INT NOT NULL DEFAULT 0`
     - `created_at TIMESTAMP NOT NULL`
     - `updated_at TIMESTAMP NOT NULL`
     - `UNIQUE(pipeline_id, name)` + `INDEX idx_pipeline_stage_node_pipeline_sort(pipeline_id, sort_order, id)` + `INDEX idx_pipeline_stage_node_source_template(source_template_stage_id)`
   - **`pipeline_stage_registry` 外键重指**：
     - 将 `pipeline_stage_registry.stage_id` 外键从旧表重指至 `pipeline_stage_node(id) ON DELETE CASCADE`（SQLite 采用重建表迁移）。
2. **数据迁移映射（Up & Down）**：
   - `Up`：
     1. 建 `pipeline_stage_template`、`pipeline_stage_node`。
     2. 回填 `pipeline_stage WHERE kind = 'template'` → `pipeline_stage_template`。
     3. 回填 `pipeline_stage WHERE kind = 'application'` → `pipeline_stage_node`（保留 `id`、`pipeline_id`、来源模板冻结字段与顺序）。
     4. 回填 `pipeline_stage_reference` → `pipeline_stage_node`（保留 `id`、`pipeline_id`、来源模板冻结字段与顺序，确保 `pipeline_stage_registry.stage_id` 100% 命中）。
     5. 重指 `pipeline_stage_registry.stage_id` 外键至 `pipeline_stage_node(id) ON DELETE CASCADE`。
     6. `DROP TABLE pipeline_stage_reference` 与 `DROP TABLE pipeline_stage`。
   - `Down`：依据 `pipeline.kind` 将 `pipeline_stage_template` 还原为 `pipeline_stage(kind='template')`、`pipeline_stage_node` 分别还原回 `pipeline_stage(kind='application')` 与 `pipeline_stage_reference`，并恢复 `pipeline_stage_registry` 外键。
3. **模型、仓储与用例层统一**：
   - `internal/model/pipeline.go`：将混淆的阶段实体明确拆分为 `PipelineStageTemplate` 与 `PipelineStageNode`（或与既有领域命名对齐的清晰双模型），移除 `PipelineStageReference` 及 `PipelineStageKind`。
   - `sql/query/pipeline/pipeline.sql` 与 `internal/repository/impl/sqlc/pipeline/**`：仅维护面向 `pipeline_stage_template` 与 `pipeline_stage_node` 的单轨查询，执行 `task sqlc`。
   - `internal/application/pipeline/usecase/**`：合并 `stage_node*.go`、`validation*.go`、`pipeline*.go`、`template_update.go` 中针对模板流水线/应用流水线的重复阶段节点增删改查、依赖校验与模板更新预览/应用逻辑（直接收口 `OBS-12`），`pipeline_run/usecase` 同步切换至新仓储接口。
   - **对外契约零破坏**：`internal/api/handler/pipeline*`、`internal/api/mcp/orbit/*`、`proto/**` 与 `web/**` 对外 JSON/Proto 字段、错误码与业务语义保持 100% 不变。

## Implementation steps / 实施步骤

1. **T01（三库迁移 `000079` + SQL + 模型/仓储）**：编写三库 `000079` 迁移与 `sql/schema/mysql.sql`，重写 `sql/query/pipeline/pipeline.sql` 并执行 `task sqlc`，更新 `internal/model/pipeline.go`、`internal/repository/pipeline.go`、`internal/repository/impl/sqlc/pipeline/**`、`mysql_foreign_key_parity_test.go` 与新增 `pipeline_stage_table_split_migration_test.go`（同时确保历史迁移测试通过 `MigrateTo` 正常通过）。
2. **T02（用例层双轨统一，依赖 T01）**：重构 `internal/application/pipeline/usecase/**`、`internal/application/pipeline_run/usecase/**` 及必要调用方适配（如 `internal/bootstrap/`、`internal/api/` 内部适配，不改对外契约），补齐/更新单测并通过全仓 Go 测试。
3. **T03（独立验收，依赖 T02）**：核对真实 diff、三库迁移无损与回滚验证、双轨残留清零、对外契约零变动及全量只读门禁，产出 `docs/verification/20261230-pipeline-stage-table-split.md`。

## Tasks and dependencies / 任务拆解与依赖

- 方案修订与授权依据：Rev 1，工作目录 `d:/sourcecodes/mywork/pomelo-orbit`，Conflua 频道 `0SM6GTQ4G0A1R` 父任务 `T7`（`0SPEVHDJG09HV`，前置依赖 Wave S1 `T6`），意图授权消息 `messageSeq: 104`（已由用户 messageSeq: 106 批准实施、验收与逐波提交）。

| ID | 频道任务 | 任务文档 | 直接前置依赖 | 预期交付与验收归属 |
| --- | --- | --- | --- | --- |
| T01 | T12 | `docs/task/20261230-pipeline-stage-table-split/T01-stage-tables-migration-and-sqlc.md` | Wave S1 (`T6`) | 三库迁移 `000079`、sqlc、模型/仓储层重构与迁移测试（`A01`, `A02`） |
| T02 | T15 | `docs/task/20261230-pipeline-stage-table-split/T02-pipeline-usecase-unification.md` | T01 (`T12`) | `pipeline` / `pipeline_run` 用例双轨统一与全链路单测（`A03`, `A04`） |
| T03 | T18 | `docs/task/20261230-pipeline-stage-table-split/T03-verification.md` | T02 (`T15`) | 独立 diff 审查、全量只读门禁与验证报告（`A01`–`A05`） |

- 集成顺序与责任：待 Wave S1 验收并提交后，主责（`产品`）按 `T01 → T02 → T03` 顺序推进，全部完成后汇总提交。

## Checks and review / 检查与审查记录

- 必跑检查入口：
  - `task sqlc`
  - `task check`
  - `task test`
  - `go test -count=1 ./cmd/... ./internal/... ./sql`
  - `git diff --check`
- 审查状态：待用户确认计划后置为 `Accepted` 并排入执行序列。
