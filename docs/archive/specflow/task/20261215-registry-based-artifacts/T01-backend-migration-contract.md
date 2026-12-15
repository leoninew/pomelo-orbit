# Task / 子任务 T01：backend-migration-contract

最后修改时间: 2026-12-15 11:33:00

## Review status / 审查状态

Accepted（已派发 `T01-r1-20261215-1133` 给 `开发（0SHJKGNS403QV）`，授权 `seq: 11`）

## Parent and scope / 父任务与范围

- 总意图与权威总计划：[意图](../../intent/20261215-registry-based-artifacts.md)、[总计划](../../plan/20261215-registry-based-artifacts.md)，任务 `T01`，方案修订 1。
- 交付与验收：交付 `A01`——三库迁移 `000066_registry_based_artifacts`、Schema、SQLC、Proto 生成代码、领域 Model 与 SQLC 仓储读写层。
- 工作范围与直接依赖：无前置任务（基线 `e4e13827`）。可写文件：
  - `sql/migration/{sqlite,mysql,postgres}/000066_registry_based_artifacts.{up,down}.sql`
  - `sql/schema/{sqlite,mysql}.sql`、`sqlc.yaml`
  - `sql/query/pipeline_run/`、`sql/query/artifact_registry/`（按仓储归属放置 `registry_artifact` 与 `pipeline_run_output` 查询）
  - `proto/orbit/v1/pipeline_run/artifact.proto`（及按需拆分的新 proto 文件）
  - `internal/gen/**`、`web/src/gen/**`（仅经 `task proto`、`task sqlc` 生成）
  - `internal/model/{pipeline_run.go,artifact_registry.go,application.go}`
  - `internal/repository/{pipeline_run.go,artifact_registry.go,impl/sqlc/pipeline_run/,impl/sqlc/artifact_registry/}`
  - `internal/infrastructure/database/*migration_test.go` 及对应仓储单测
  - 禁止改动已执行迁移 `000001`–`000065` 与 `web/src` 非生成文件。
- 技术方案与检查：
  1. 编写三库 `000066_registry_based_artifacts.{up,down}.sql`：
     - 新建 `registry_artifact` 表（`project_id`、`artifact_registry_id ON DELETE SET NULL`、`artifact_registry_name`、`registry_host`、`registry_namespace`、`image_name`、`tag`、`image_ref`、`remote_digest`、`local_image_sha256`、`name`、`pipeline_run_id`、`repository_id/name`、`pipeline_id/name`、`pipeline_stage_id/stage_name`、`source_commit_sha`、`created_at` 及查询索引）。
     - 新建 `pipeline_run_output` 表（`command`/`file`/本地 `docker_image`，含 `source_output_id ON DELETE SET NULL`）。
     - 无损回迁旧 `artifact` 数据至两表（已推送记录补齐 `registry_host`/`registry_namespace`/`image_name`/`tag`/`source_commit_sha`；其余归入 `pipeline_run_output`），将 `version_component.artifact_id` 中指向非仓库制品的旧本地 ID 置 `NULL`，随后删除旧 `artifact` 表。
     - `down` 迁移可完整回滚至 `000065`。
  2. 同步更新 `sql/schema/{sqlite,mysql}.sql` 与 `sqlc.yaml` 标识符映射（如 `source_output_id` 等）。
  3. 编写 SQLC 查询与仓储实现：
     - `registry_artifact` 写入、按 Run 查询、按 `project_id + artifact_registry_id + repository_id + pipeline_id + image_name + search` 分页查询（`search` 覆盖 `image_name`、`tag`、`image_ref`、`name`、`stage_name`、`artifact_registry_name`）及单条详情查询；统一通过 `LEFT JOIN pipeline_run` 计算 `pipeline_run_exists`，通过 `version_component → version → application` 关联版本血缘。
     - `pipeline_run_output` 写入、按 Run 查询、按 `(run_id, stage_id, name)` 查 `command` 输出，并在 `DeletePipelineRun` 中仅删除 `pipeline_run_output`（不再删除 `registry_artifact`）。
  4. 更新 Proto 契约（`ArtifactResp` 携带完整仓库制品字段与 `pipeline_run_exists`、`PipelineRunOutputResp` / `PipelineRunOutputsResp` 携带运行输出与关联仓库制品），运行 `task proto`、`task sqlc`。
  5. 编写 SQLite 内存迁移 `65→66→65` 往返测试（覆盖已推送制品含仓库仍存/仓库已删、本地镜像、`command` 源码提交回填、`version_component.artifact_id` 清理）与仓储定向单测，运行定向 `go test -count=1`。

## Handoff and reception / 交接与接收

- 分配与授权：分配编号 `T01-r1-20261215-1133`，频道任务 `T1`（`0SHJPDW2001SH`），执行者 `开发（0SHJKGNS403QV）`，授权依据 `seq: 11`。
- 工作区、基线和前置版本：`d:/sourcecodes/mywork/pomelo-orbit`，基线 `e4e13827`。
- 回报位置与渠道：写入本文「进展与交付」节并在频道 `0SGBMEFXR02HR` 回报主责。
- 接收记录：2026-12-15 11:33，`开发（0SHJKGNS403QV）` 接收 `T01-r1-20261215-1133`，已将频道任务 `T1`（`0SHJPDW2001SH`）置为 `in_progress` 并完成交付待审查。

## Progress and submission / 进展与交付

- 进展与阻塞：已完成 `T01` 全部实现、生成代码与定向测试，无阻塞；待主责审查验收并放行 `T02` / `T03`。
- 交付：
  - **三库迁移（`000066`）**：新增 `sql/migration/{sqlite,mysql,postgres}/000066_registry_based_artifacts.{up,down}.sql`（未触碰 `000001`–`000065`）：
    - 新建 `registry_artifact` 表（含 `project_id NOT NULL REFERENCES project(id)`、`artifact_registry_id REFERENCES artifact_registry(id) ON DELETE SET NULL`、仓库快照 `artifact_registry_name`/`registry_host`/`registry_namespace`、镜像坐标 `image_name`/`tag`/`image_ref`、`remote_digest`、`local_image_sha256`、来源快照与 `source_commit_sha`、5 个查询索引）与 `pipeline_run_output` 表（含 `source_output_id REFERENCES pipeline_run_output(id) ON DELETE SET NULL` 与 3 个查询索引）。
    - 无损回迁旧 `artifact` 数据至两表：已推送记录优先关联 `artifact_registry` 回填 `registry_host`/`registry_namespace`（仓库已删时按 `image_ref` 解析 host/namespace/image_name/tag，Docker Hub 无 namespace 时剥离 `library/` 前缀）并经自关联 `source_artifact_id` 回填 `source_commit_sha`；其余 `command`/`file`/未推送本地 `docker_image` 迁入 `pipeline_run_output` 并回填 `source_output_id`；将 `version_component.artifact_id` 指向非仓库制品的旧本地 ID 置 `NULL` 后删除旧 `artifact` 表。
    - `down` 迁移重建旧 `artifact` 表及全部 6 个索引，将 `pipeline_run_output` 与 `registry_artifact` 无损回迁（含 `source_artifact_id` 回填）后删除两张新表。
  - **Schema、SQLC 与 Proto 契约**：
    - 同步 `sql/schema/{sqlite,mysql}.sql`、`sqlc.yaml`（将 `source_artifact_id` 映射替换为 `source_output_id: SourceOutputId`）。
    - 新增 `sql/query/artifact_registry/registry_artifact.sql`（`InsertRegistryArtifact`、`CountRegistryArtifacts`、`ListRegistryArtifacts`、`ListRegistryArtifactsByRun`、`RegistryArtifactById`；无任何 `DELETE` 语句；统一 `LEFT JOIN pipeline_run` 计算 `pipeline_run_exists`，经 `MIN(version_component.id)` 锚定 `version_component → generated_version → application / source_version` 防止后续手动 fork 造成行膨胀；支持 `project_id + artifact_registry_id + repository_id + pipeline_id + image_name + search` 大小写不敏感筛选）。
    - 更新 `sql/query/pipeline_run/pipeline_run.sql`（切换至 `DeletePipelineRunOutputs`、`InsertPipelineRunOutput`、`CommandOutputByRunStageAndName`、`ListPipelineRunOutputsByRun`（经 `source_output_id` 带出 `source_commit_sha`））。
    - 同步 `sql/query/project/project.sql` 与 `internal/repository/impl/sqlc/project/repository.go`（原 `DeleteProject` 引用已删除的旧 `artifact` 表，切换为清理 `pipeline_run_output` 与 `registry_artifact` 以通过 `sqlc generate` 与项目删除外键约束）。
    - 更新 `proto/orbit/v1/pipeline_run/artifact.proto`（`ArtifactResp`、`ArtifactPaginatedResp`、`PipelineRunOutputResp`、`PipelineRunOutputsResp`）并清理 `proto/orbit/v1/pipeline_run/pipeline_run.proto` 中已废弃的 `PipelineRunArtifactListResp`；运行 `task proto`、`task sqlc` 重新生成 `internal/gen/**` 与 `web/src/gen/**`。
  - **Model 与仓储实现**：
    - `internal/model/artifact_registry.go` 新增 `RegistryArtifact`；`internal/model/pipeline_run.go` 移除旧 `Artifact` 并新增 `PipelineRunOutput`；`internal/model/application.go` 更新 `VersionComponentArtifact` 注释。
    - `internal/repository/artifact_registry.go` 新增 `RegistryArtifactFilter` 与只增查的 `RegistryArtifactStore`；`internal/repository/impl/sqlc/artifact_registry/repository.go` 实现 `RegistryArtifactStore`。
    - `internal/repository/pipeline_run.go` 与 `internal/repository/impl/sqlc/pipeline_run/repository.go` 切换为 `CreatePipelineRunOutput` / `ListPipelineRunOutputsByRun` / `CommandOutputByRunStageAndName`，`DeletePipelineRun` 仅删运行输出与运行期元数据、不删 `registry_artifact`。
    - `internal/repository/impl/sqlc/application/repository.go` 修复 `componentFromRow`，当 `artifact_id IS NULL` 但存在镜像/提交快照列时仍正确构造 `component.Artifact`（支撑 `T02` 本地镜像派生版本）。
  - **新增/更新测试**：
    - `internal/infrastructure/database/registry_based_artifacts_migration_test.go`：SQLite 内存迁移 `65→66→65` 往返测试（覆盖仓库仍存带 namespace、Docker Hub 无 namespace、仓库已删、`command`/`file`/本地 `docker_image` 回填、`version_component.artifact_id` 清理与外键检查）。
    - `internal/repository/impl/sqlc/artifact_registry/repository_test.go`：覆盖 `RegistryArtifact` 持久化、全维度筛选与大小写不敏感搜索、分页、跨项目隔离、防 fork 重复行、删 `PipelineRun` 后 `pipeline_run_exists=false` 且提交/版本血缘不丢、删 `ArtifactRegistry` 后 `artifact_registry_id=nil` 且仓库快照保留。
    - `internal/repository/impl/sqlc/pipeline_run/repository_test.go`：更新为覆盖 `pipeline_run_output` 读写与 `DeletePipelineRun` 删除运行输出但保留 `registry_artifact`。
    - `internal/repository/impl/sqlc/application/repository_test.go`：新增 `TestVersionComponentLoadsLocalImageArtifactSnapshotWithoutArtifactId`。
- 版本和证据：基线 `e4e13827` 之上的工作区未提交变更（`T01-r1-20261215-1133`），未触碰 `docs/intent/20261215-cd-registry-pull-auth.md`、`web/src` 非生成文件及 `application`/`handler`/`mcp`。
- 检查和验收：
  - `task proto`：通过（Go 与 TypeScript Proto 生成成功）。
  - `task sqlc`：通过（零 `ColumnN` 字段）。
  - `go test -count=1 ./internal/infrastructure/database/... ./internal/repository/... ./sql/...`：全部 19 个含测试包 PASS（含 `TestDatabaseMigrationFilesAlign`、`TestRegistryBasedArtifactsMigrationRoundTrip`、`TestSQLCStatementsDoNotMixNamedAndAnonymousParameters`、`TestSQLCOptionalParametersHaveTypeContext`、`TestRegistryArtifactPersistenceFiltersAndLifecycle`、`TestDeletePipelineRunDeletesOutputsAndPreservesRegistryArtifacts`、`TestVersionComponentLoadsLocalImageArtifactSnapshotWithoutArtifactId`）。
  - `./bin/golangci-lint fmt --diff ./internal/infrastructure/database/... ./internal/model/... ./internal/repository/... ./sql/...`：无 diff。
  - `./bin/golangci-lint run ./internal/infrastructure/database/... ./internal/model/... ./internal/repository/... ./sql/...`：`0 issues.`
  - `git diff --check`：通过，无空白/格式问题。
- 风险与未完成项：
  - 下游 `internal/application/`、`internal/api/`、`internal/bootstrap/` 与 `web/src` 非生成页面按计划留待 `T02` / `T03` 适配，故全仓 `task check` 与全量 `go test ./cmd/...` 将在 `T02` / `T03` / `T04` 收口验证。
  - MySQL 与 PostgreSQL `000066` 迁移 SQL 已按方言核对（规避 MySQL 1093 同表 UPDATE 限制与 SQLite 相关子查询 `ORDER BY` 限制），但本机仅实跑了 SQLite 内存迁移往返测试，未直连外部 MySQL/PostgreSQL 实例。
