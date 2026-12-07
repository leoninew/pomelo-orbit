# Task / 子任务 T01：backend-contract-migration

最后修改时间: 2026-12-07 11:04:18

## Review status / 审查状态

Accepted（已派发 `T01-r1-20261207-1045` 给 `后端开发（0SEZZAKSC00ZP）`，授权 `seq: 13`）

## Parent and scope / 父任务与范围

- 总意图与权威总计划：[意图](../../intent/20261207-ci-image-push.md)、[总计划](../../plan/20261207-ci-image-push.md)，任务 `T01`，方案修订 1。
- 交付与验收：交付 `A01`——三库迁移 `000062_artifact_registry_lineage`、SQLC/Proto 生成契约、`CredentialStore.RegistryCredential`、`RunArchiveTarget.RegistryName` 以及 `ArtifactConfigResp` / `PipelineRunResp` / `ArtifactResp` 读接口补全。
- 工作范围与直接依赖：无前置任务。可写文件：
  - `sql/migration/{sqlite,mysql,postgres}/000062_artifact_registry_lineage.{up,down}.sql`
  - `sql/schema/{sqlite,mysql}.sql`、`sqlc.yaml`（补 `artifact_registry_id → ArtifactRegistryId` 映射）
  - `sql/query/{repository_credential,pipeline_run,artifact_registry}/`
  - `proto/orbit/v1/{pipeline/pipeline_stage.proto,pipeline_run/pipeline_run.proto,pipeline_run/artifact.proto}`
  - `internal/gen/**`、`web/src/gen/**`（仅经 `task proto`、`task sqlc` 生成）
  - `internal/model/{pipeline,pipeline_run}.go`
  - `internal/repository/{credential.go,artifact_registry.go,impl/sqlc/credential/,impl/sqlc/artifact_registry/,impl/sqlc/pipeline_run/}`
  - `internal/application/pipeline/{dto,usecase}/`（注入 `ArtifactRegistryReader` 补齐 `ArtifactConfigResp` 仓库元数据）
  - `internal/application/pipeline_run/{dto,usecase/archive.go,usecase/service.go}`（`RunArchiveTarget.RegistryName` 与详情 DTO 透出 `ArchiveTargets`）
  - `internal/api/http/handler/{pipeline,pipeline_run}/`、`internal/bootstrap/http.go`
  - 对应迁移、仓储与用例测试
  - 禁止改动 `scripts/merge_orbit_databases.{md,py}` 与 `web/src` 非生成文件。
- 技术方案与检查：
  1. 新增三库迁移 `000062_artifact_registry_lineage`（`artifact.artifact_registry_id` 可空外键 `ON DELETE SET NULL` + 索引、`artifact.artifact_registry_name` 可空）并同步 `sql/schema/`。
  2. 新增 `RegistryCredentialById` SQLC 查询与 `CredentialStore.RegistryCredential` 方法；更新 `pipeline_run` 制品插入与查询语句，读写 `artifact_registry_id` 与 `artifact_registry_name`。
  3. 扩展 Proto：`ArtifactConfigResp` 增 `registry_name/registry_host/registry_namespace`；`PipelineRunResp` 增 `repeated RunArchiveTargetResp archive_targets`（不含 `credential_id`）；`ArtifactResp` 增 `artifact_registry_id/artifact_registry_name`。运行 `task proto`、`task sqlc`。
  4. `pipelinesvc.New` 接收 `repository.ArtifactRegistryReader`，在返回阶段节点详情时批量解析已绑定仓库的 `name/host/namespace`；`freezeArchiveTargets` 填充 `RegistryName`；HTTP mapper 完整映射新增字段。
  5. 运行 SQLite 迁移往返测试、仓储/用例定向 `-count=1` Go 测试及 `task check`。

## Handoff and reception / 交接与接收

- 分配与授权：分配编号 `T01-r1-20261207-1045`，执行者 `后端开发（0SEZZAKSC00ZP）`，授权依据 `seq: 13`。
- 工作区、基线和前置版本：`D:/SourceCodes/mywork/pomelo-orbit`，基线 `72b9e95c`。
- 回报位置与渠道：写入本文进展与交付节并在频道 `0SEZCP96M03Q4` 回报主责。
- `后端开发` 已按频道 `seq: 14` 接手 T2。`seq: 17` 确认可写批量仓库查询与 SQLC 命名配置。`seq: 19` 确认新迁移使用 `000062`，原 `000061` 已用于 UDP 端点迁移。

## Progress and submission / 进展与交付

- `T01-r1-20261207-1045` 实施完成，交付位于基线 `72b9e95c` 上的共享工作区 diff，供主责复核 A01。
- 三库 `000062_artifact_registry_lineage`、SQL schema 和制品读写已同步。制品记录推送时的仓库名称，删除仓库时仅外键置空。`RegistryCredential` 只读取全局 `registry` 凭据。
- 阶段详情按流水线单次查询绑定仓库并返回名称、主机与命名空间。运行列表与详情返回冻结目标（含仓库名称），制品列表、运行制品与详情都返回来源 ID 和名称。Go 和 TypeScript Proto、SQLC 已重新生成。
- SQLite 内存测试覆盖 `61→62→61`、历史行与删除仓库后的快照保留。定向 Go 测试覆盖凭据类型和作用域过滤、多阶段元数据、运行目标冻结与公开字段映射、制品溯源读写。
- `task proto`、`task sqlc`、相关包 `go test -count=1`、`task check`（0 issues）和 `git diff --check` 通过。全量 Go 测试首次返回非零，随后的 `go test ./cmd/... ./internal/... ./sql` 与全量 `-count=1` 复跑均通过。
- MySQL、PostgreSQL 的迁移脚本已交付，真实实例升级与回滚仍待验证。
