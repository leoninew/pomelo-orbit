# Task / 子任务 T01：schema-dead-cols-fk-indexes

最后修改时间: 2026-12-30 15:28:30

## Review status / 审查状态

Accepted

## Scope and plan / 范围与方案

- 总意图与总计划：`docs/intent/20261230-schema-cleanup-fk-indexes.md`、`docs/plan/20261230-schema-cleanup-fk-indexes.md`（Rev 1，父任务 `T6`，本任务 `T8`）
- 交付目标与验收：完成三库正向/回滚迁移 `000078`、死列与死过滤清理、8 条强所有权物理外键与 6 条高频索引补齐、sqlc 重生成与迁移/外键一致性单测，覆盖 `A01`、`A02`、`A03`。
- 可写范围与前置依赖：
  - 可写范围：`sql/migration/{sqlite,mysql,postgres}/000078_schema_cleanup_fk_indexes.{up,down}.sql`、`sql/schema/mysql.sql`、`sqlc.yaml`、`sql/query/{repository,repository_credential,artifact_registry,project}/**`、`internal/gen/sqlc/**`、`internal/repository/impl/sqlc/project/**`、`internal/infrastructure/database/{mysql_foreign_key_parity_test.go,schema_cleanup_fk_indexes_migration_test.go}`（以及必要的历史迁移测试版本钉死适配，严禁修改 `000001`–`000077` 迁移文件与 `web/**`）。
  - 前置依赖：无。
- 实施步骤与检查入口：
  1. 核对三库现有表结构与外键命名（含 `mysql_foreign_key_parity_test.go` 当前 `56` 条外键校验逻辑），编写 `000078` 上下迁移并同步 `sql/schema/mysql.sql`：
     - 删除 5 死列：`repository.project_id`、`repository_credential.project_id`、`pipeline_run_output.{image_ref, local_image_sha256, source_output_id}` 及对应死索引/死外键，重建 `idx_repository_credential_type(type, id)`；
     - 建约束前幂等清理孤儿数据，补齐 8 条强所有权物理外键；
     - 补齐 6 条高频组合/单列索引（`background_task`、`pipeline_stage_run`、`service` ×2、`route`、`deployment`）。
  2. 删除 17 处 `project_id IS NULL` 死过滤及 `project.sql` / `project/repository.go` 中 3 条死清理语句，执行 `task sqlc`。
  3. 更新 `mysql_foreign_key_parity_test.go` 断言，新增 `schema_cleanup_fk_indexes_migration_test.go`（覆盖含孤儿数据的存量库从 `77` 升 `78`、死列移除、新索引与外键生效、`pragma_foreign_key_check = 0`、以及 `down` 迁移回滚验证）。
  4. 检查命令：`task sqlc`、`./bin/golangci-lint run ./internal/repository/... ./internal/infrastructure/database/...`、`go test -count=1 ./sql ./internal/infrastructure/database/... ./internal/repository/...`。

## Delivery and evidence / 交付与验证证据

- 工作区与基线：`d:/sourcecodes/mywork/pomelo-orbit`，基线 `c43be05b`（未修改 `000001`–`000077` 历史迁移与 `web/**`）。
- 实际变更与偏差：
  - 新增三库迁移：`sql/migration/{sqlite,mysql,postgres}/000078_schema_cleanup_fk_indexes.{up,down}.sql` 并同步 `sql/schema/mysql.sql`：
    - 清理 5 个死列（`repository.project_id`、`repository_credential.project_id`、`pipeline_run_output.{image_ref, local_image_sha256, source_output_id}`）、3 条旧外键（`fk_repository_project`、`fk_repository_credential_project`、`fk_pipeline_run_output_source`）及 `idx_repository_project_id`，并将 `idx_repository_credential_type` 重建为 `(type, id)`；
    - 建约束前幂等清理孤儿数据（含 `user_role`、`project_member`、可恢复/孤儿 `service` 及其子表、孤儿 `environment` 及其子表、`environment.gateway_application_id`、`pipeline_stage_run`、`pipeline_run_version_binding`、`pipeline.project_id`），补齐 8 条强所有权物理外键（净增 5 条，总计 61 条；未对历史审计表加业务主体外键）；
    - 补齐 6 条高频索引：`idx_background_task_poll`、`idx_pipeline_stage_run_run_id`、`idx_service_project_app`、`idx_service_version_id`、`idx_route_service_id`、`idx_deployment_service_id_id`。
  - 清理 `sql/query/repository/repository.sql`、`sql/query/repository_credential/repository_credential.sql`、`sql/query/artifact_registry/artifact_registry.sql` 中全部 `project_id IS NULL` 死过滤，删除 `sql/query/project/project.sql` 与 `internal/repository/impl/sqlc/project/repository.go` 中 3 条死清理语句，清理 `sqlc.yaml` 无引用 `source_output_id` 映射并重新执行 `task sqlc`。
  - 最小必要联动适配（偏差说明）：
    - `pipeline_run_output` 移除 3 个死列后，`ListPipelineRunOutputsByRun` 覆盖全表列，sqlc 直接复用 `pipelinerunsqlc.PipelineRunOutput`（不再生成 `ListPipelineRunOutputsByRunRow`），同步适配 `internal/repository/impl/sqlc/pipeline_run/repository.go` 1 行签名；
    - 8 条新物理外键与删除 `repository_credential.project_id` 暴露出 11 处既有 SQLite 集成/仓储测试夹具缺少父表种子行（`user`/`project`/`application`/`pipeline_run`）或写入已删 `project_id` 列，已逐一补齐父行或清理废弃断言（`migration_test.go`、`repository/impl/sqlc/{application,artifact_registry,environment,environment_credential,pipeline,service}/repository_test.go`、`application/{application,environment,route,service}/usecase/*_test.go`）。
  - 更新 `internal/infrastructure/database/mysql_foreign_key_parity_test.go`（校验 61 条三库一致外键 + 8 条新增 + 3 条移除），新增 `internal/infrastructure/database/schema_cleanup_fk_indexes_migration_test.go`（覆盖含孤儿数据的 `77 -> 78 -> 77 -> 78` 迁移、死列移除、新索引与外键生效、级联删除、历史审计表解耦与 `PRAGMA foreign_key_check = 0`）。
- 检查结果：
  - `task sqlc`：exit code 0
  - 静态扫描 `project_id IS NULL`（`repository`/`repository_credential`/`artifact_registry`）与 `source_output_id`/3 条死语句（`sql/schema`、`sql/query`、`internal/gen/sqlc`、`internal/repository`）：均为 `0` 命中
  - `./bin/golangci-lint fmt` & `./bin/golangci-lint run ./internal/repository/... ./internal/infrastructure/database/... ./internal/application/...`：`0 issues.`
  - `go test -count=1 ./sql ./internal/infrastructure/database/... ./internal/repository/... ./internal/application/application/usecase ./internal/application/environment/usecase ./internal/application/route/usecase ./internal/application/service/usecase ./cmd/...`：全部通过（exit code 0，其中 `internal/infrastructure/database` 耗时 `9.730s`）
- 风险与阻塞：无。可立即衔接 `T02`（`T11` DB 测试提速）。
