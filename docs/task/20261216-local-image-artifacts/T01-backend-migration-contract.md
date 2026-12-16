# Task / 子任务 T01：后端迁移、Schema/SQLC/Proto 契约与仓储层

最后修改时间: 2026-12-16 12:55:00

## Review status / 审查状态

Accepted（已获频道 `0SHXCV9H8036B` `seq: 5` 授权拆解并派发）

## Parent and scope / 父任务与范围

- 总意图与权威总计划：
  - 总意图：[docs/intent/20261216-local-image-artifacts.md](../../intent/20261216-local-image-artifacts.md)
  - 权威总计划：[docs/plan/20261216-local-image-artifacts.md](../../plan/20261216-local-image-artifacts.md)（任务 ID：`T01`，方案修订：`r1`）
- 交付与验收：交付三库迁移 `000068_local_image_artifacts`、同步后的 Schema/SQLC/Proto 契约（含 Go 与 TS 生成代码）、`RegistryArtifact` 模型与仓储实现及迁移/仓储单元测试；覆盖意图验收项 `A01`（并为 `A02`、`A03`、`A04` 提供契约底座）。
- 工作范围与直接依赖：
  - 无前置任务，基于分支 `conflua/1216`（基线 `a6497946`）。
  - **可写文件**：
    - `sql/migration/sqlite/000068_local_image_artifacts.{up,down}.sql`（新增）
    - `sql/migration/mysql/000068_local_image_artifacts.{up,down}.sql`（新增）
    - `sql/migration/postgres/000068_local_image_artifacts.{up,down}.sql`（新增）
    - `sql/schema/sqlite.sql`、`sql/schema/mysql.sql`
    - `sql/query/artifact_registry/registry_artifact.sql`
    - `proto/orbit/v1/pipeline_run/artifact.proto`
    - 由 `task sqlc` 与 `task proto` 生成的代码（`internal/gen/sqlc/artifact_registry/*`、`internal/gen/proto/orbit/v1/pipeline_run/*`、`web/src/gen/proto/orbit/v1/pipeline_run/artifact.ts`）
    - `internal/model/artifact_registry.go`
    - `internal/repository/artifact_registry.go`
    - `internal/repository/impl/sqlc/artifact_registry/repository.go`
    - `internal/repository/impl/sqlc/artifact_registry/repository_test.go`
    - `internal/infrastructure/database/local_image_artifacts_migration_test.go`（新增）
    - 本文档的「Handoff and reception / 交接与接收（接收记录）」与「Progress and submission / 进展与交付」章节
  - **严禁修改**：已执行的迁移 `000001`–`000067`；`internal/application/...`、`internal/api/...`、`web/src/` 非生成文件（留待 `T02`、`T03`）；`git commit` / `git push`。
- 技术方案与检查：
  1. **三库迁移 `000068_local_image_artifacts.{up,down}.sql`**：
     - `up`：
       - 给 `registry_artifact` 新增 `storage_type` 列（SQLite/Postgres `TEXT NOT NULL DEFAULT 'registry' CHECK (storage_type IN ('registry', 'local'))`；MySQL `VARCHAR(16) NOT NULL DEFAULT 'registry'` + `CONSTRAINT chk_registry_artifact_storage_type CHECK (storage_type IN ('registry', 'local'))`）以及索引 `idx_registry_artifact_project_storage (project_id, storage_type, id)`。
       - 将 `pipeline_run_output` 中所有 `collector = 'docker_image'` 行迁入 `registry_artifact`（保留原 `id` 与 `created_at`，`storage_type = 'local'`，`artifact_registry_id = NULL`，`artifact_registry_name = ''`，`registry_host = ''`，`registry_namespace = ''`，`remote_digest = NULL`，`project_id = COALESCE(o.project_id, pr.project_id, (SELECT id FROM project ORDER BY id LIMIT 1))`，`source_commit_sha` 来自 `LEFT JOIN pipeline_run_output AS sa ON sa.id = o.source_output_id AND sa.value_format = 'git_object_id'`）。
       - `image_ref` 解析规则（三库一致）：先去掉 `@` 及之后的 digest；仅当最后一个 `:` 位于最后一个 `/` 之后时拆分 `tag` 与 `image_name`，否则 `tag = ''`、`image_name` 为去 digest 后的整串；若 `image_name` 为空则回退 `o.name`。确保正确处理 `app:dev`、`local/app:v1`、`localhost:5000/team/app:v1`、`localhost:5000/app`、`app`、`app@sha256:...`。
       - 回填 `version_component.artifact_id`：对 `artifact_id IS NULL AND artifact_local_image_sha256 IS NOT NULL` 的行，按 `pipeline_run_version_binding`（`b.generated_version_id = version_component.version_id`）关联 `registry_artifact`（`storage_type = 'local'`、`local_image_sha256`、`name`、`image_ref`）并取 `MIN(ra.id)`。
       - 删除 `pipeline_run_output` 中 `collector = 'docker_image'` 的行；保留 `pipeline_run_output` 原有列不删列。
     - `down`：
       - 将 `registry_artifact` 中 `storage_type = 'local'` 的行还原回 `pipeline_run_output`（`collector = 'docker_image'`，并通过同 `pipeline_run_id` 下 `collector = 'command' AND value_format = 'git_object_id' AND value = ra.source_commit_sha` 匹配还原 `source_output_id`）。
       - 将指向本地镜像的 `version_component.artifact_id` 置回 `NULL`。
       - 删除 `registry_artifact` 中 `storage_type = 'local'` 的行。
       - 删除 `idx_registry_artifact_project_storage`、MySQL 的 `CHECK chk_registry_artifact_storage_type` 以及 `storage_type` 列。
  2. **Schema 与 SQLC**：
     - 同步更新 `sql/schema/sqlite.sql` 与 `sql/schema/mysql.sql` 中的 `registry_artifact` 表定义和索引。
     - 更新 `sql/query/artifact_registry/registry_artifact.sql`：`InsertRegistryArtifact` 显式写入 `storage_type`；`CountRegistryArtifacts` 与 `ListRegistryArtifacts` 新增 `(CAST(sqlc.narg(storage_type) AS CHAR) IS NULL OR ra.storage_type = sqlc.narg(storage_type))`；`ListRegistryArtifacts`、`ListRegistryArtifactsByRun`、`RegistryArtifactById` 返回 `ra.storage_type`。
     - 运行 `task sqlc`。
  3. **Proto**：
     - `proto/orbit/v1/pipeline_run/artifact.proto` 的 `ArtifactResp` 新增 `string storage_type = 31;`。
     - 运行 `task proto`（生成 Go 与 TS 代码）。
  4. **Model 与 Repository**：
     - `internal/model/artifact_registry.go`：新增 `ArtifactStorageTypeRegistry = "registry"`、`ArtifactStorageTypeLocal = "local"`，并在 `RegistryArtifact` 中新增 `StorageType string`（同时更新注释说明覆盖远程与本地容器镜像）。
     - `internal/repository/artifact_registry.go`：`RegistryArtifactFilter` 新增 `StorageType string`。
     - `internal/repository/impl/sqlc/artifact_registry/repository.go`：透传 `StorageType` 过滤、写入与读取映射（直接传 `item.StorageType`，不做隐式默认值兜底）。
  5. **测试**：
     - 新增 `internal/infrastructure/database/local_image_artifacts_migration_test.go`：构造迁移至 `67` 的 SQLite 内存库数据（含已有远程制品、多形态 `image_ref` 的本地 `docker_image` 输出 + `git_object_id` 命令输出 + `file` 输出 + 被置空 `artifact_id` 的 `version_component` + `pipeline_run_version_binding`），验证 `67 -> 68 -> 67 -> 68` 往返迁移、解析结果、版本血缘回填、回滚还原与 `PRAGMA foreign_key_check`；确保现有 `000066` 迁移测试不受影响。
     - 更新 `internal/repository/impl/sqlc/artifact_registry/repository_test.go`：补全已有测试数据的 `StorageType`，新增 `local` 镜像制品创建/查询、`StorageType`（`registry` / `local` / 空）过滤与关联版本血缘断言。
  - **检查入口**：
    - `task sqlc`
    - `task proto`
    - `go test -count=1 ./internal/infrastructure/database/... ./internal/repository/impl/sqlc/artifact_registry/... ./internal/repository/impl/sqlc/pipeline_run/...`
    - 注意：在 `T01` 完成后，`web/src/views/pipeline_run/artifactOutput.test.ts` 尚未补齐新字段 `storage_type`，属 `T03` 范围，本任务无需触碰前端非生成文件。

## Handoff and reception / 交接与接收

- 分配与授权：权威登记见 [docs/plan/20261216-local-image-artifacts.md](../../plan/20261216-local-image-artifacts.md)；分配编号 `T01-r1-20261216-1255`；执行者 `后端开发（0SHXJ2A3R00VA）`；授权依据为频道 `0SHXCV9H8036B` 用户消息 `seq: 5`。
- 工作区、基线和前置版本：工作区 `d:/sourcecodes/mywork/pomelo-orbit-1216`，分支 `conflua/1216`，基线 `a6497946`，无前置任务。
- 回报位置与渠道：执行者仅回填本文档「接收记录」与「Progress and submission / 进展与交付」章节；开始前更新频道任务状态为 `in_progress`，完成后在频道 `0SHXCV9H8036B` 通过 `message_publish` `@产品（0SHXCXVQM00W5）` 提交真实变更清单与命令验证结果。
- 接收记录：2026-12-16 12:55，执行者 `后端开发（0SHXJ2A3R00VA）`，分配编号 `T01-r1-20261216-1255`，已核对 `AGENTS.md`、总意图、权威总计划 `r1` 与本任务文档及基线 `a6497946`，频道任务 `0SHXK06Q4016G` 已更新为 `in_progress`。

## Progress and submission / 进展与交付

- 进展与阻塞：已完成 `T01` 全部实现、代码生成与验证，无阻塞，提交等待验收。
- 交付：
  - 时间：2026-12-16 13:01
  - 分配编号：`T01-r1-20261216-1255`
  - 实际新增文件：
    - `sql/migration/sqlite/000068_local_image_artifacts.up.sql`
    - `sql/migration/sqlite/000068_local_image_artifacts.down.sql`
    - `sql/migration/mysql/000068_local_image_artifacts.up.sql`
    - `sql/migration/mysql/000068_local_image_artifacts.down.sql`
    - `sql/migration/postgres/000068_local_image_artifacts.up.sql`
    - `sql/migration/postgres/000068_local_image_artifacts.down.sql`
    - `internal/infrastructure/database/local_image_artifacts_migration_test.go`
  - 实际修改文件：
    - `sql/schema/sqlite.sql`
    - `sql/schema/mysql.sql`
    - `sql/query/artifact_registry/registry_artifact.sql`
    - `proto/orbit/v1/pipeline_run/artifact.proto`
    - `internal/model/artifact_registry.go`
    - `internal/repository/artifact_registry.go`
    - `internal/repository/impl/sqlc/artifact_registry/repository.go`
    - `internal/repository/impl/sqlc/artifact_registry/repository_test.go`
    - 生成产物（`task sqlc`）：`internal/gen/sqlc/artifact_registry/registry_artifact.sql.go` 及共享 `sql/schema/mysql.sql` 的 17 个 `internal/gen/sqlc/*/models.go`（`application`、`auth`、`deployment`、`dialogue`、`environment`、`environment_credential`、`gateway`、`pipeline`、`pipeline_run`、`project`、`repository`、`repository_credential`、`role`、`route`、`service`、`task`、`user`；每文件仅 `RegistryArtifact` 结构新增 `StorageType string` 字段）
    - 生成产物（`task proto`）：`internal/gen/proto/orbit/v1/pipeline_run/artifact.pb.go`、`web/src/gen/proto/orbit/v1/pipeline_run/artifact.ts`
    - `docs/task/20261216-local-image-artifacts/T01-backend-migration-contract.md`
  - 范围偏差：无（未改动历史迁移 `000001`–`000067`、`internal/application/...`、`internal/api/...`、`web/src/` 非生成文件，未执行 `git commit` 或 `git push`；额外 17 个 `internal/gen/sqlc/*/models.go` 为 `task sqlc` 基于共享 `sql/schema/mysql.sql` 自动生成的正常同步产物）。
- 版本和证据：基于分支 `conflua/1216` @ `a6497946`；工作区 diff 28 个已跟踪文件修改（+145/-23 行）+ 7 个新增代码/迁移文件；`git diff --check` 无告警。
- 检查和验收：
  - `task sqlc`：通过（退出码 0）
  - `task proto`：通过（退出码 0，生成 Go 与 TS Proto 契约）
  - `go test -v -count=1 ./internal/infrastructure/database/... ./internal/repository/impl/sqlc/artifact_registry/... ./internal/repository/impl/sqlc/pipeline_run/...`：全部通过（退出码 0）
    - `internal/infrastructure/database`：PASS（2.693s，含新增 `TestLocalImageArtifactsMigrationRoundTrip` `67 -> 68 -> 67 -> 68` 往返/外键/CHECK 约束验证、原 `TestRegistryBasedArtifactsMigrationRoundTrip`、`TestDatabaseMigrationFilesAlign` 及 SQLC 参数校验测试）
    - `internal/infrastructure/database/tx`：PASS（0.960s）
    - `internal/repository/impl/sqlc/artifact_registry`：PASS（0.449s，覆盖 `registry` + `local` 创建、空 `StorageType` 拒绝、`StorageType` 过滤、按运行查询、版本血缘与删除 `PipelineRun`/删除 `ArtifactRegistry` 生命周期）
    - `internal/repository/impl/sqlc/pipeline_run`：PASS（0.700s）
  - `go build ./cmd/... ./internal/... ./sql`：通过（退出码 0）
  - `./bin/golangci-lint run ./internal/infrastructure/database/... ./internal/model/... ./internal/repository/...`：通过（0 issues）
  - `git diff --check`：通过（退出码 0）
  - 未运行项与原因：MySQL 与 PostgreSQL 迁移 `000068` 本机无对应数据库实例，已做三库对齐测试（`TestDatabaseMigrationFilesAlign`）及逐行 SQL 语法/MySQL Error 1093 静态审查，未做 MySQL/PostgreSQL 实库运行；全量后端应用单测与前端 `typecheck/test` 待 `T02`（补齐 `StorageType` 写入）与 `T03`（补齐前端新字段 `storage_type`）完成后统一验证。
- 风险与未完成项：
  - 供 `T02` 注意：`CreateRegistryArtifact` 严格透传 `item.StorageType`（不做隐式默认值兜底），数据库 `CHECK (storage_type IN ('registry', 'local'))` 会拒绝空值或非法值；所有写路径及测试夹具在 `T02` 中均须显式传入 `model.ArtifactStorageTypeRegistry` 或 `model.ArtifactStorageTypeLocal`。
  - 供 `T03` 注意：`web/src/gen/proto/orbit/v1/pipeline_run/artifact.ts` 的 `ArtifactResp` 已新增必填字段 `storage_type: string`，前端单测夹具（如 `web/src/views/pipeline_run/artifactOutput.test.ts`）须在 `T03` 补齐该字段。
