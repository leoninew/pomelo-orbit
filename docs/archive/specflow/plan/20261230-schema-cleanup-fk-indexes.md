# Plan / 计划：20261230-schema-cleanup-fk-indexes

最后修改时间: 2026-12-30 15:28:30

## Review status / 审查状态

Accepted

## Intent basis / 意图依据

- 意图文档：`docs/intent/20261230-schema-cleanup-fk-indexes.md`（状态 `Accepted`）
- 验收编号：`A01`、`A02`、`A03`、`A04`、`A05`、`A06`
- 起始代码基线：`develop` 分支 `c43be05b`

## Technical decisions / 技术设计与决策

1. **三库迁移 `000078_schema_cleanup_fk_indexes` 策略**：
   - **死列清理（5 列）**：
     - `repository`：删除 `idx_repository_project_id`、外键与 `project_id` 列；
     - `repository_credential`：将 `idx_repository_credential_type(project_id, type, id)` 替换为 `(type, id)`，删除外键与 `project_id` 列；
     - `pipeline_run_output`：删除自引用外键 `fk_pipeline_run_output_source` 与 `image_ref`、`local_image_sha256`、`source_output_id` 三列。
   - **孤儿数据前置清理（幂等）**：
     - 建外键前清理 `user_role`（无对应 `user`）、`project_member`（无对应 `user`）、`pipeline_stage_run`（无对应 `pipeline_run`）、`pipeline_run_version_binding`（无对应 `pipeline_run`）孤儿行，并将悬空的 `environment.gateway_application_id` 与 `pipeline.project_id` 置空（或按强归属校验删除孤儿记录），保证存量库升级不因脏数据阻断。
   - **8 条强所有权物理外键**：
     - `user_role(user_id) -> user(id) ON DELETE CASCADE`
     - `project_member(user_id) -> user(id) ON DELETE CASCADE`
     - `service(project_id) -> project(id)`
     - `environment(project_id) -> project(id)`
     - `environment(gateway_application_id) -> application(id)`
     - `pipeline_stage_run(pipeline_run_id) -> pipeline_run(id) ON DELETE CASCADE`
     - `pipeline_run_version_binding(pipeline_run_id) -> pipeline_run(id) ON DELETE CASCADE`
     - `pipeline(project_id) -> project(id)`
   - **6 条高频索引**：
     - `idx_background_task_poll` ON `background_task(status, target_node_id, available_at)`
     - `idx_pipeline_stage_run_run_id` ON `pipeline_stage_run(pipeline_run_id)`
     - `idx_service_project_app` ON `service(project_id, application_id)`
     - `idx_service_version_id` ON `service(version_id)`
     - `idx_route_service_id` ON `route(service_id)`
     - `idx_deployment_service_id_id` ON `deployment(service_id, id)`
   - **SQLite 重建约束**：SQLite 涉及删除带 FK 列与为旧表补 FK，需遵循既有 `PRAGMA foreign_keys = OFF` + 建新表回填 + 删旧表改名 + 重建索引 + `PRAGMA foreign_keys = ON` 范式；历史迁移 `000001`–`000077` 严禁改动。
   - **SQL 与仓储清理**：同步删除 `sql/query/repository/repository.sql`（7 处）、`sql/query/repository_credential/repository_credential.sql`（9 处）、`sql/query/artifact_registry/artifact_registry.sql`（1 处）中的 `project_id IS NULL` 过滤；删除 `sql/query/project/project.sql` 与 `internal/repository/impl/sqlc/project/repository.go` 中的 `ClearProjectPipelineRunOutputSourceReferences`、`DeleteProjectRepositories`、`DeleteProjectRepositoryCredentials`；清理 `sqlc.yaml` 中已无引用的 `source_output_id` 重命名项（若历史查询不再引用）并运行 `task sqlc`。
2. **`database` 测试套件提速策略**：
   - 保持所有既有测试函数名称、断言与覆盖度 100% 不变（零删除、零 `t.Skip`）。
   - 对独立创建 `:memory:` SQLite 的测试函数与子测试启用 `t.Parallel()`；对仅在最新 Schema 上做只读检查/独立事务回滚的测试，使用 `sync.Once` 预建一份已迁移至最新版本的 SQLite 模板字节（通过 `VACUUM INTO` 或共享内存备份）快速克隆，避免同一进程内重复跑 77 次 DDL 迁移。
   - 历史版本升级测试（`MigrateTo(N)`）继续独立建库并并行执行，确保无共享可变状态。
3. **前端跨视图导入清零**：
   - 将 `archiveImageRef`（及配套最小类型/纯函数）从 `web/src/views/pipeline/archiveBindings.ts` 下沉至 `web/src/utils/archiveImageRef.ts`。
   - `web/src/views/pipeline/archiveBindings.ts` 保留同名重导出以保证现有消费零改动；`web/src/views/pipeline_run/components/PipelineRunStagesCard.vue` 改从 `@/utils/archiveImageRef` 导入。
4. **回退策略**：三库提供配套 `000078_schema_cleanup_fk_indexes.down.sql`；代码提交按 Wave 独立落库，出现异常可直接回滚单次提交。

## Implementation steps / 实施步骤

1. **T01（后端 Schema/SQL/仓储）**：编写三库 `000078` 迁移并同步 `sql/schema/mysql.sql`；清理 17 处死过滤与 `project.sql` 3 条死语句；执行 `task sqlc`；同步更新 `internal/repository/impl/sqlc/project/`、`mysql_foreign_key_parity_test.go` 及新增 `schema_cleanup_fk_indexes_migration_test.go`；通过相关 Go 单测与 `golangci-lint`。
2. **T03（前端跨视图清零，可与 T01 并行）**：抽离 `web/src/utils/archiveImageRef.ts`，更新 `archiveBindings.ts` 与 `PipelineRunStagesCard.vue`，补充轻量单测并通过前端门禁及跨视图扫描。
3. **T02（`database` 测试并行化提速，依赖 T01）**：审计 `internal/infrastructure/database/*_test.go`，安全启用 `t.Parallel()` 与只读模板复用，实测 `go test -count=1 ./internal/infrastructure/database/...` 耗时 `<50s` 且 `-count=1` 连续两次全绿。
4. **T04（独立验收，依赖 T02 与 T03）**：核对真实 diff、三库一致性、死列/死过滤清零、前端 0 跨视图导入、DB 测试实测耗时及全量只读门禁，产出 `docs/verification/20261230-schema-cleanup-fk-indexes.md`。

## Tasks and dependencies / 任务拆解与依赖

- 方案修订与授权依据：Rev 1，工作目录 `d:/sourcecodes/mywork/pomelo-orbit`，Conflua 频道 `0SM6GTQ4G0A1R` 父任务 `T6`（`0SPEVGBRC085X`），意图授权消息 `messageSeq: 104`（已由用户 messageSeq: 106 批准实施、验收与逐波提交）。

| ID | 频道任务 | 任务文档 | 直接前置依赖 | 预期交付与验收归属 |
| --- | --- | --- | --- | --- |
| T01 | T8 | `docs/task/20261230-schema-cleanup-fk-indexes/T01-schema-dead-cols-fk-indexes.md` | 无 | 三库迁移 `000078`、Schema/SQL/sqlc/仓储清理与迁移单测（`A01`, `A02`, `A03`） |
| T02 | T11 | `docs/task/20261230-schema-cleanup-fk-indexes/T02-db-test-speedup.md` | T01 (`T8`) | `internal/infrastructure/database/*_test.go` 并行提速至 `<50s`（`A05`） |
| T03 | T9 | `docs/task/20261230-schema-cleanup-fk-indexes/T03-web-cross-view-decouple.md` | 无 | `archiveImageRef` 下沉 `web/src/utils/`，全仓跨视图导入清零（`A04`） |
| T04 | T14 | `docs/task/20261230-schema-cleanup-fk-indexes/T04-verification.md` | T02 (`T11`), T03 (`T9`) | 独立 diff 审查、全量只读门禁与验证报告（`A01`–`A06`） |

- 集成顺序与责任：主责（`产品`）先并行派发 `T01`（后端）与 `T03`（前端），文件边界完全隔离；`T01` 完成后派发 `T02`（避免 `internal/infrastructure/database/*_test.go` 冲突）；`T02` 与 `T03` 均完成后交由 `验收` 执行 `T04`。

## Checks and review / 检查与审查记录

- 必跑检查入口：
  - `task sqlc`
  - `task check`
  - `task test`
  - `go test -count=1 ./internal/infrastructure/database/...`（记录无缓存实测耗时）
  - `go test -count=1 ./cmd/... ./internal/... ./sql`
  - `git diff --check`
- 审查状态：待用户确认计划后置为 `Accepted` 并启动实施。
