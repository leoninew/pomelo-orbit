# Verification / 验证：schema-cleanup-fk-indexes

最后修改时间: 2026-12-30 16:02:00

## Review status / 审查状态

Accepted

## Scope and integration / 范围与集成

- **意图与计划基线**：`docs/intent/20261230-schema-cleanup-fk-indexes.md`（`A01`–`A06`）、`docs/plan/20261230-schema-cleanup-fk-indexes.md`（Rev 1），起始基线 `develop` `c43be05b`。
- **实际变更范围核对**：
  - 历史迁移 `sql/migration/{sqlite,mysql,postgres}/000001`–`000077`：**0 修改**。
  - 新增三库迁移 `000078_schema_cleanup_fk_indexes.{up,down}.sql` 并同步 `sql/schema/mysql.sql`、`sqlc.yaml`、`sql/query/{artifact_registry,project,repository,repository_credential}/`、`internal/gen/sqlc/**`、`internal/repository/impl/sqlc/{project,pipeline_run}/repository.go`。
  - 测试适配与提速：`T01` 联动补齐 11 处测试夹具父行种子或清理废弃 `project_id` 断言（无断言弱化），新增 `schema_cleanup_fk_indexes_migration_test.go` 并更新 `mysql_foreign_key_parity_test.go`；`T02` 新增 `sqlite_template_test.go` 并对 `internal/infrastructure/database/*_test.go` 安全并行化。
  - 前端解耦（`T03`）：新增 `web/src/utils/archiveImageRef.ts` 与 `archiveImageRef.test.ts`，`archiveBindings.ts` 保留重导出，`PipelineRunStagesCard.vue` 切换至 `@/utils/archiveImageRef`。
  - 工作区中 Wave S2–S4 规划文档（`docs/{intent,plan,task}/20261230-*`）属预期保留，未影响本波审查边界。
- **首轮缺陷闭环（`D01` 已修复并复验通过）**：
  - 首轮审查发现 `sql/schema/mysql.sql` 原第 `36`、`46` 行重复插入了 2 条 `CREATE INDEX idx_background_task_poll ON background_task(status, target_node_id, available_at);`；二轮复验确认两条冗余语句已删除，仅保留第 `25` 行紧邻 `background_task` 表的定义，全文件 21 条顶层 `CREATE [UNIQUE] INDEX` 零重复（6 条新增索引均各出现 1 次），其余业务/测试文件与首轮零变动。

## Acceptance results / 验收结果

| 验收 ID | 结果 | 证据或未满足原因 |
| --- | --- | --- |
| A01 | 通过 | 三库 `000078.{up,down}.sql` 对齐、历史迁移 `000001`–`000077` 零改动、`TestMySQLForeignKeyParityWithSQLiteAndSchema` 校验 61 条外键（+8 / -3）通过、历史审计表未误加业务主体外键；二轮复验确认 `sql/schema/mysql.sql` 无重复索引并严格对齐三库迁移。 |
| A02 | 通过 | 5 个死列已删除；`sql/query/{repository,repository_credential,artifact_registry}/` 中 17 处 `project_id IS NULL` 死过滤归 `0`（仅 `pipeline.sql` 保留合法模板过滤）；`project.sql` 与 `project/repository.go` 中 3 条死语句与 `source_output_id` 全仓清零；`TestSchemaCleanupFKIndexesMigrationRoundTrip` 覆盖含孤儿数据 `77 -> 78 -> 77 -> 78` 往返及 `PRAGMA foreign_key_check = 0`。 |
| A03 | 通过 | 6 条高频索引（`idx_background_task_poll`、`idx_pipeline_stage_run_run_id`、`idx_service_project_app`、`idx_service_version_id`、`idx_route_service_id`、`idx_deployment_service_id_id`）在 SQLite/MySQL/PostgreSQL `000078.up.sql` 与 `sql/schema/mysql.sql` 均各落地 1 次，并在 `000078.down.sql` 对称删除。 |
| A04 | 通过 | `archiveImageRef.ts` 与原实现逐字等价，`archiveBindings.ts` 保留重导出，`PipelineRunStagesCard.vue` 改从 `@/utils/archiveImageRef` 导入，新增 6 条单测；静态扫描 `web/src`（362 个非 `gen/`、非测试文件）：跨视图导入 `0`、循环依赖 `0`、反向导入 `0`、`utils -> stores` `0`、`reka-ui` 外泄 `0`。 |
| A05 | 通过 | `internal/infrastructure/database` 顶层测试数由基线 `49` 增至 `50`（`0` 删除、`0` `t.Skip`）；`sqlite_template_test.go` 基于 `sync.Once` + `VACUUM INTO` 按字节克隆至独立 `t.TempDir()`，不跨用例共享可变连接；含 `t.Chdir` 的 `TestOpenSQLiteUrlPaths` 保持非并行；连续独立无缓存实测 `8.26s` / `6.69s` / 二轮 `5.32s`（均远低于 `<50s`）。 |
| A06 | 通过 | `git diff --check c43be05b`、`task check`、`task test`、`go test -count=1 ./cmd/... ./internal/... ./sql` 与二轮复测 `go test -count=1 ./sql ./internal/infrastructure/database/...`、`golangci-lint` 全部 exit 0 通过。 |

## Check results / 检查结果

| 命令或检查 | 实际结果或未运行原因 |
| --- | --- |
| `git diff --check c43be05b`（二轮复验） | PASS（exit 0） |
| `go test -count=1 ./internal/infrastructure/database/...`（首轮连续 2 次） | PASS（第 1 次 `8.26s`：`database 6.051s` / `tx 1.987s`；第 2 次 `6.69s`：`database 5.608s` / `tx 2.036s`） |
| `go test -count=1 ./sql ./internal/infrastructure/database/...`（二轮复验） | PASS（exit 0，`5.32s`：`database 4.609s` / `tx 1.778s`） |
| `./bin/golangci-lint run ./internal/infrastructure/database/...`（二轮复验） | PASS（exit 0，`0 issues.`） |
| `task check`（首轮；二轮仅删 `mysql.sql` 2 行重复索引） | PASS（exit 0，`236.33s`：`vue-tsc --noEmit`、`eslint src --cache`、`prettier src --check`、`golangci-lint` `0 issues.`） |
| `task test`（首轮；二轮业务/测试零变动） | PASS（exit 0，`129.65s`：Vitest `136 files / 464 tests` `57.95s` + Go `-tags=unit` 全绿） |
| `go test -count=1 ./cmd/... ./internal/... ./sql`（首轮；二轮业务/测试零变动） | PASS（exit 0，`74.06s`，较基线 `~179.90s` 下降 `58.8%`；其中 `internal/infrastructure/database` 在全仓并发竞争下 `22.475s`，较基线 `138.55s` 下降 `83.8%`） |
| 前端静态依赖扫描（`web/src`，362 文件） | PASS（`CROSS_VIEW=0`、`CYCLES=0`、`UTILS_TO_STORES=0`、`REV_TO_VIEWS=0`、`REKA_LEAKS=0`） |
| 真实 MySQL / PostgreSQL 实例 `000078` 上下迁移执行 | 未运行（本机无 MySQL/PostgreSQL 实例；已通过 `TestMySQLForeignKeyParityWithSQLiteAndSchema` 与人工逐行核验 MySQL/PG 列类型、FK 名称及删建顺序） |

## Risks and conclusion / 风险与结论

- **结论**：**通过（Accepted）**。`A01`–`A06` 全部达标，首轮缺陷 `D01` 已修复闭环，可由主责执行 Wave S1 提交。
- **非阻塞观察**：SQLite/MySQL 历史迁移已存在 `idx_service_version(version_id)` 及 `uq_pipeline_stage_run_run_stage(pipeline_run_id, stage_id)`，本次严格按计划补建 `idx_service_version_id` 与 `idx_pipeline_stage_run_run_id`（无功能风险，仅作记录）。
- **剩余风险**：真实 MySQL / PostgreSQL 实例上的 `000078` 上下迁移执行需在集成环境或 CI 数据库阶段实测覆盖。
