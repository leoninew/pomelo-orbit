# Intent / 意图：20261230-schema-cleanup-fk-indexes

最后修改时间: 2026-12-30 15:24:00

## Review status / 审查状态

Accepted

## Background and goals / 背景与目标

- 经过前 5 轮架构熵减（截至基线 `c43be05b`），前后端代码结构与表单/弹窗契约已收敛，但数据库 Schema、查询索引、前端跨视图边界与数据库单测耗时仍存在历史演进遗留债：
  1. `repository` 与 `repository_credential` 已升级为全局资产，但 `project_id` 死列及 17 处 `project_id IS NULL` 死过滤、2 条死项目删除语句仍残留在 Schema 与 SQL 中；`pipeline_run_output` 的 `image_ref` / `local_image_sha256` / `source_output_id` 死列在制品迁移至 `registry_artifact` 后已零生产读写，仅残留 1 条死置空语句。
  2. 8 处强所有权业务关系缺失物理外键（如 `user_role.user_id`、`project_member.user_id`、`service.project_id`、`environment.project_id`、`environment.gateway_application_id`、`pipeline_stage_run.pipeline_run_id`、`pipeline_run_version_binding.pipeline_run_id`、`pipeline.project_id`），且 6 处高频查询路径缺少组合/单列索引。
  3. 前端 `web/src/views/pipeline_run/components/PipelineRunStagesCard.vue` 仍保留全仓最后 1 处跨视图域导入（引入 `@/views/pipeline/archiveBindings`）。
  4. `internal/infrastructure/database` 单测套件串行重复执行 77 个 SQLite 迁移，单包耗时约 `127s`（占全仓无缓存 Go 测试总耗时约 70%），显著拖慢后续 Schema 重构的回归验证节奏。
- 目标：通过正向三库迁移 `000078` 一次性清理死列/死过滤并补齐强所有权外键与高频组合索引，清零前端跨视图导入，并在不删除/不跳过任何测试的前提下将 `database` 包无缓存耗时压缩至 `<50s`。

## Scope / 范围

- 纳入范围：
  - 新增三库迁移 `sql/migration/{sqlite,mysql,postgres}/000078_schema_cleanup_fk_indexes.{up,down}.sql` 并同步 `sql/schema/mysql.sql`、`sqlc.yaml` 与 `internal/gen/sqlc/**`。
  - 删除 5 个死列：`repository.project_id`、`repository_credential.project_id`、`pipeline_run_output.{image_ref, local_image_sha256, source_output_id}` 及对应死外键/死索引（`idx_repository_project_id`、`fk_pipeline_run_output_source`；`idx_repository_credential_type` 收敛为 `(type, id)`）。
  - 清理 17 处 `project_id IS NULL` 死过滤及 `sql/query/project/project.sql` 与 `internal/repository/impl/sqlc/project/repository.go` 中的 3 条死清理语句（`ClearProjectPipelineRunOutputSourceReferences`、`DeleteProjectRepositories`、`DeleteProjectRepositoryCredentials`）。
  - 补齐 8 条强所有权物理外键（迁移前幂等清理孤儿数据）与 6 条高频索引，同步更新 `mysql_foreign_key_parity_test.go` 并新增 `000078` 迁移测试。
  - 前端将 `archiveImageRef` 下沉至 `web/src/utils/archiveImageRef.ts`，清零 `views/` 间最后 1 处跨视图导入。
  - 对 `internal/infrastructure/database/*_test.go` 安全引入 `t.Parallel()` 与只读迁移模板复用以提速。
- 明确不纳入：
  - 不修改任何已执行历史迁移（`000001`–`000077`）。
  - 不为历史审计表（`deployment`、`pipeline_run`、`pipeline_snapshot`、`registry_artifact`）新增指向 `application`/`service`/`version` 的级联或限制外键，避免破坏逻辑解耦与历史审计留存。
  - 不变更任何对外 HTTP / MCP / Proto 契约或前端视觉交互；不包含 `pipeline_stage` 拆表（归 Wave S2）与 N+1 消除（归 Wave S3）。

## Acceptance criteria / 验收标准

- A01：三库迁移 `000078` 上下迁移可执行且无报错，`sql/schema/mysql.sql` 与 SQLite/MySQL/PostgreSQL 迁移结果严格一致，`TestMySQLForeignKeyParityWithSQLiteAndSchema` 通过且覆盖新增 8 条强所有权外键与删除的 3 条旧外键（净增 5 条）。
- A02：5 个死列、17 处 `repository`/`repository_credential`/`artifact_registry` 中的 `project_id IS NULL` 死过滤及 `project.sql` 中 3 条死语句全部清零；`000078` 迁移测试验证存在孤儿数据时可安全清理并建约束，且 `pragma_foreign_key_check` 归零。
- A03：6 条高频索引在三库迁移与 `sql/schema/mysql.sql` 中均已落地，对应热点查询不再依赖缺失索引的全表扫描。
- A04：全仓前端 `web/src/views/**` 静态扫描跨视图导入为 `0`（同时维持 `0` 循环依赖、`0` 反向导入、`0` `utils -> stores`）。
- A05：`go test -count=1 ./internal/infrastructure/database/...` 在不删除、不跳过任何测试用例的前提下实测总耗时 `<50s` 且连续运行零竞态/零失败。
- A06：全量质量门禁 `task check`、`task test`、`go test -count=1 ./cmd/... ./internal/... ./sql` 与 `git diff --check` 全部通过。

## Workload and decomposition / 工作量与拆分

- 涉及三库 Schema 迁移/sqlc、数据库测试并行提速、前端工具下沉与独立验收 4 类工作，按可写文件边界拆为 4 个子任务（`T01` 迁移与 SQL/仓储、`T02` database 测试提速依赖 `T01` 避免测试文件冲突、`T03` 前端跨视图清零与 `T01` 并行、`T04` 独立验收依赖 `T02` 与 `T03`）。

## Questions and decisions / 未决问题与决定

- 已决：历史审计表（`deployment`、`pipeline_run`、`pipeline_snapshot`、`registry_artifact`）不补对业务主体的强外键，以保留已删对象后的历史追溯记录。
- 已决：不顺带扩展 `service`/`gateway_config`/`version` 乐观锁与 `Home.vue` 聚合接口（均未纳入本次 4 波范围）。

## Risks and review / 风险与审查记录

- 风险：存量数据库可能存在历史遗留的孤儿 `user_role` / `project_member` / `pipeline_stage_run` / `pipeline_run_version_binding` 或悬空 `environment.gateway_application_id`；缓解：在 `000078` 建外键前执行幂等清理/置空语句，并在迁移单测构造脏数据验证。
- 风险：`database` 测试并行化若误共享文件句柄或全局状态可能引入偶发失败；缓解：仅对独立 `:memory:` SQLite 或只读快照模板用例开启 `t.Parallel()`，并验证 `-count=1` 稳定通过。
- 用户授权来源：Conflua 频道 `0SM6GTQ4G0A1R` 消息 `messageSeq: 104`（人类成员 `用户 0SM6GTQPM0B47` 明确接受并要求记录为 4 个 `conflua:flow` 意图并拆分任务）。
