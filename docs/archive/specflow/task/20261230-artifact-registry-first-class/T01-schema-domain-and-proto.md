# Task / 子任务 T01：schema-domain-and-proto

最后修改时间: 2026-12-30 12:04:00

## Review status / 审查状态

Accepted

## Scope and plan / 范围与方案

- 总意图与总计划：`docs/intent/20261230-artifact-registry-first-class.md`（`Accepted`）、`docs/plan/20261230-artifact-registry-first-class.md`（Rev 1，`Accepted`），对应频道任务 `T2`
- 交付目标与验收：完成 `A01`、`A02`、`A04` 的数据库迁移、代码生成、核心后端模型/仓储/应用用例、HTTP 路由与 MCP 契约
- 可写范围与前置依赖：
  - 前置依赖：无
  - 可写文件边界：`sql/**`、`sqlc.yaml`、`proto/**`、`internal/gen/**`、`web/src/gen/**`（仅 `task proto` 生成物）、`internal/model/**`、`internal/repository/**`、`internal/application/{artifact_registry,application,credential,pipeline,pipeline_run}/**`、`internal/api/http/**`、`internal/api/mcp/**`、`internal/bootstrap/http.go`、`internal/bootstrap/stores.go`、`internal/bootstrap/worker.go`（仅装配参数同步）
  - **禁止修改**：`web/src/views/**`、`web/src/components/**`、`web/src/api/**`、`internal/infrastructure/runner/**`、`internal/application/deployment/**`（仅保持编译通过所需的最小适配）
- 实施步骤与检查入口：
  1. 新增三库迁移 `000077_artifact_registry_first_class.{up,down}.sql`（SQLite/MySQL/PostgreSQL），同步 `sql/schema/mysql.sql` 与 `sqlc.yaml`。
     - `artifact_registry`：`credential_id` → 可空 `push_credential_id` + 可空 `pull_credential_id`（双外键 `ON DELETE RESTRICT` + 双索引，先正向回填两列为原 `credential_id` 再删旧列；SQLite 按安全建新表/迁数据/换表模式处理外键，注意先确保 `pipeline_stage_registry`、`registry_artifact` 外键完整通过 `go test ./sql`）。
     - `version_component`：新增可空 `artifact_registry_id`（外键 `artifact_registry(id)` `ON DELETE RESTRICT` + 索引 `idx_version_component_artifact_registry`、`idx_version_component_artifact_id`），仅当 `artifact_id` 对应 `storage_type='registry'` 且 `artifact_registry_id IS NOT NULL` 且 `image_ref = version_component.image` 时回填。
  2. 更新 `sql/query/artifact_registry/*.sql` 与 `sql/query/application/version.sql`，运行 `task sqlc`。
  3. 更新 `proto/orbit/v1/artifact_registry/artifact_registry.proto` 与 `proto/orbit/v1/application/version.proto`，运行 `task proto`（生成 Go 与 TS DTO）。
  4. 更新 `internal/model/`（`ArtifactRegistry` 双凭据、`NormalizedRegistryHost`/`RegistryImagePrefix`/`ValidateImageMatchesRegistry`、`VersionComponent.ArtifactRegistry*`、`EffectiveServiceComponent.ArtifactRegistryId` 纳入 `EffectiveServicePlanHash`）。
  5. 更新仓储层（`artifact_registry`、`application`、`repository` 接口）与用例层：
     - `artifactregistrysvc`：支持可选 `PushCredentialId` / `PullCredentialId`（传 `""` 清空），小写规范化 `Host`。
     - `pipelinesvc` / `pipelinerunsvc`：CI 归档绑定及冻结要求 `PushCredentialId != nil`；`forkBuildVersion` 透传 `ArtifactRegistryId`；新增跨项目共享 `storage_type='registry'` 制品查询（按 `project_member` 校验，`storage_type='local'` 仍严格限定当前项目）。
     - `applicationsvc`：注入 `ArtifactRegistryReader` / `RegistryArtifactReader`，支持显式绑定 `ArtifactRegistryId` 与 `ArtifactId`；托管仓库模式下强校验 `ValidateImageMatchesRegistry`；编辑组件更改 `image` 或 `artifact_registry_id` 偏离原制品时自动清空旧 `artifact_id`/`artifact_*`；`planDefinitionVersions` 保留 `ArtifactRegistryId`。
  6. 升级 HTTP 路由 `/api/artifact-registry`（含 `/:registry_id/artifact`）与 `/api/artifact`（支持 `scope=project|shared`），同步 Handler/Mapper 与 MCP 工具（`internal/api/mcp/orbit/`）及 `bootstrap` 装配。
  7. 补充/更新相关单元测试与仓储持久化测试，运行：
     - `go test -count=1 ./sql ./internal/model/... ./internal/repository/... ./internal/application/... ./internal/api/...`
     - `./bin/golangci-lint run ./cmd/... ./internal/... ./sql`

## Delivery and evidence / 交付与验证证据

- 工作区与基线：`d:/sourcecodes/mywork/pomelo-orbit`，基线 `c4e0f481`（已原样保留 `web/src/views/pipeline/components/PipelineImagePushCard.vue` 与 `PipelineImagePushCard.test.ts` 未提交改动；未修改 `web/src/views/**`、`web/src/components/**`、`web/src/api/**`、`internal/infrastructure/runner/**` 与 `internal/application/deployment/**`）。
- 实际变更与偏差：
  - **三库迁移与 Schema**：新增 `sql/migration/{sqlite,mysql,postgres}/000077_artifact_registry_first_class.{up,down}.sql`，同步更新 `sql/schema/mysql.sql` 与 `sqlc.yaml`（添加 `push_credential_id` / `pull_credential_id` 映射）；SQLite 采用 `PRAGMA foreign_keys = OFF` 事务内重建 `artifact_registry` 与 `version_component` 并重建索引，回填双凭据及符合 `storage_type='registry' AND artifact_registry_id IS NOT NULL AND image_ref = version_component.image` 条件的 `version_component.artifact_registry_id`。
  - **SQLC / Proto 代码生成**：更新 `sql/query/artifact_registry/{artifact_registry,registry_artifact}.sql` 与 `sql/query/application/version.sql`，新增 `ArtifactRegistriesByIds` 及基于 `project_member` 的跨项目共享查询（严格限制 `storage_type='registry'`）；更新 `proto/orbit/v1/artifact_registry/artifact_registry.proto` 与 `proto/orbit/v1/application/version.proto`，执行 `task sqlc` 与 `task proto` 生成 Go 及 TS DTO（`web/src/gen/proto/orbit/v1/artifact_registry/artifact_registry.ts`、`web/src/gen/proto/orbit/v1/application/version.ts`）。
  - **核心模型与仓储**：`model.ArtifactRegistry` 拆分为可空 `PushCredentialId` / `PullCredentialId` 并新增 `NormalizedRegistryHost`、`RegistryImagePrefix`、`ValidateImageMatchesRegistry`；`model.VersionComponent` 增加 `ArtifactRegistryId`/`Name`/`Host`/`Namespace`；`model.EffectiveServiceComponent.ArtifactRegistryId` 纳入 `EffectiveServicePlanHash`；同步更新 `repository.ArtifactRegistryReader`/`RegistryArtifactStore` 及 SQLC 实现。
  - **应用用例**：`artifactregistrysvc` 支持双凭据可选与 `""` 清空、小写规范化 `Host` 及 `ListArtifacts`；`pipelinesvc` 与 `pipelinerunsvc` 在阶段校验与归档冻结中强制要求 `PushCredentialId`，`forkBuildVersion` 透传 `ArtifactRegistryId`，`ListArtifacts` / `SharedArtifactForUser` 支持 `scope=project|shared`（`shared` 严格排除 `local`）；`applicationsvc` 注入 `ArtifactRegistryReader`/`RegistryArtifactReader`，支持按 `artifact_registry_id`（前缀强校验）或 `artifact_id`（本项 `local`/`registry` 或有权限跨项目 `registry`）绑定，`UpdateVersionComponentBasic` 在 `image` 或 `artifact_registry_id` 偏离原制品时自动清空旧 `artifact_id`/`artifact_*`，`planDefinitionVersions` 保留 `ArtifactRegistryId` 并清空 `ArtifactId`/`Artifact`。
  - **HTTP / MCP / 装配**：路由切换至 `/api/artifact-registry`（含 `/:registry_id/artifact`）与 `/api/artifact`（含 `scope=project|shared`），无 `/api/ci/*` 兼容别名；同步更新 HTTP Handler/Mapper、MCP 工具契约（`orbit_*_artifact_registry`、`orbit_list_artifacts`、`orbit_get_artifact`、`orbit_create_version`、`orbit_create_version_component`、`orbit_update_version_component_basic`）及 `internal/bootstrap/{http,worker}.go`。
  - **偏差说明（范围最小必要同步）**：为保障全仓迁移测试通过，额外更新了 `internal/infrastructure/database/` 下的两处历史断言（`artifact_registry_timestamps_migration_test.go` 固定 `MigrateTo(64)`、`mysql_foreign_key_parity_test.go` 外键数量从 `54` 更新至 `56`）并新增 `artifact_registry_first_class_migration_test.go` 验证 `000077` 回填、FK 保护及回滚。
- 检查结果：
  - `task sqlc && task proto`：通过（exit 0，11s）。
  - `go test -count=1 ./sql ./internal/model/... ./internal/repository/... ./internal/application/... ./internal/api/... ./internal/bootstrap/...`：全包通过（首轮失败的 5 个旧契约测试包与 `internal/api/mcp/orbit/schema_test.go` 均已更新并复跑通过）。
  - `go test -count=1 ./internal/api/mcp/orbit ./internal/infrastructure/database/...`：全通过（`internal/api/mcp/orbit` 2.297s，`internal/infrastructure/database` 50.268s，含 SQLite/MySQL/`sql/schema/mysql.sql` 外键一致性校验及 `000077` 回填/FK/回滚验证）。
  - `./bin/golangci-lint fmt ./cmd/... ./internal/... ./sql && ./bin/golangci-lint run ./cmd/... ./internal/... ./sql`：0 issues（exit 0）。
- 风险与阻塞：无；下游 `T02`（`dockerauth` + CD 部署）与 `T03`（前端视图与 `web/src/api/**`）可直接基于当前契约与 `web/src/gen/proto/**` 并行推进。
