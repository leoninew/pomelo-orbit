# Task / 子任务 T05：后端架构与熵减收口（P0-1、P0-2、P1-4）

最后修改时间: 2026-12-16 15:31:00

## Review status / 审查状态

Accepted（已获频道 `0SHXCV9H8036B` `seq: 29`、`seq: 31` 授权在主目录 `D:/SourceCodes/mywork/pomelo-orbit` 分支 `feat/local-image-artifacts` 实施）

## Parent and scope / 父任务与范围

- 总意图与权威总计划：
  - 总意图：[docs/intent/20261216-local-image-artifacts.md](../../intent/20261216-local-image-artifacts.md)
  - 权威总计划：[docs/plan/20261216-local-image-artifacts.md](../../plan/20261216-local-image-artifacts.md)（任务 ID：`T05`，方案修订：`r2`）
- 交付与验收：在主目录 `D:/SourceCodes/mywork/pomelo-orbit` 完成 P0-1（清除 `PipelineRunOutput` 僵尸镜像字段与无用 SQL 自连接）、P0-2（清理版本派生过渡态抽象与死接口方法）、P1-4（筛选互斥校验、内部冗余兜底与测试装配边界收口）及配套 Go 单测/集成测更新；保持 `A01`–`A03` 全部契约完整。
- 工作范围与直接依赖：
  - **工作目录（务必核对）**：`D:/SourceCodes/mywork/pomelo-orbit`（分支 `feat/local-image-artifacts`，基线 `ef141e88`）。**严禁修改 `D:/SourceCodes/mywork/pomelo-orbit-1216`！**
  - **可写文件（均相对 `D:/SourceCodes/mywork/pomelo-orbit`）**：
    - `internal/model/pipeline_run.go`
    - `sql/query/pipeline_run/pipeline_run.sql`
    - `proto/orbit/v1/pipeline_run/artifact.proto`
    - 由 `task sqlc` 与 `task proto` 生成的产物（`internal/gen/sqlc/pipeline_run/*`、`internal/gen/proto/orbit/v1/pipeline_run/*`、`web/src/gen/proto/orbit/v1/pipeline_run/artifact.ts`）
    - `internal/repository/impl/sqlc/pipeline_run/repository.go`
    - `internal/repository/impl/sqlc/pipeline_run/repository_test.go`
    - `internal/application/pipeline_run/usecase/service.go`
    - `internal/application/pipeline_run/usecase/executor.go`
    - `internal/application/pipeline_run/usecase/executor_test.go`
    - `internal/application/pipeline_run/usecase/artifact.go`
    - `internal/application/pipeline_run/usecase/artifact_test.go`
    - `internal/application/application/port/version_forker.go`
    - `internal/application/application/usecase/version_fork.go`
    - `internal/application/application/usecase/version_fork_test.go`
    - `internal/application/application/usecase/version_definition_integration_test.go`
    - `internal/api/http/handler/pipeline_run/mapper.go`
    - `internal/api/http/handler/pipeline_run/mapper_test.go`
    - `internal/api/mcp/orbit/ci_mapper.go`
    - `internal/api/mcp/orbit/ci_run_tools_test.go`（如涉及断言调整）
    - 本文档的「接收记录」与「Progress and submission / 进展与交付」章节
  - **严禁修改**：数据库迁移文件 `sql/migration/*` 与表结构 `sql/schema/*`（保留物理表 `pipeline_run_output` 列以保证 `000068.down.sql` 可逆与 `merge_orbit_databases.py` 兼容）、`web/src/` 下除 `web/src/gen/proto/orbit/v1/pipeline_run/artifact.ts` 外的任何前端文件（留给 `T06` 并行，零写入重叠）；不要执行 `git commit` 或 `git push`。
- 技术方案与检查：
  1. **P0-1：清理 `PipelineRunOutput` 僵尸镜像字段与无用 SQL 自连接**：
     - `internal/model/pipeline_run.go`：更新 `PipelineRunOutput` 注释为仅记录运行级非镜像输出（`command`、`file`）；删除 `ImageRef`、`LocalImageSha256`、`SourceOutputId`、`SourceCommitSha` 四个死字段。
     - `sql/query/pipeline_run/pipeline_run.sql`：
       - `InsertPipelineRunOutput`：移除 `image_ref`、`local_image_sha256`、`source_output_id` 三个列与参数（数据库表保留物理列，新写入仅写非镜像列）。
       - `ListPipelineRunOutputsByRun`：移除 `o.image_ref`、`o.local_image_sha256`、`o.source_output_id`、`source_output.value AS source_commit_sha` 及整个无用的 `LEFT JOIN pipeline_run_output AS source_output ...` 自连接。
     - `proto/orbit/v1/pipeline_run/artifact.proto`：`PipelineRunOutputResp` 移除 `image_ref = 14`、`local_image_sha256 = 15`、`source_commit_sha = 16`（保留 `string created_at = 17;`，避免移动现有字段编号；如需符合 buf lint 可核对 `task proto` 输出）。
     - 在 `D:/SourceCodes/mywork/pomelo-orbit` 运行 `task sqlc` 与 `task proto`。
     - `internal/repository/impl/sqlc/pipeline_run/repository.go`：同步精简 `pipelineRunOutputParams` 与 `pipelineRunOutputModel`。
     - `internal/repository/impl/sqlc/pipeline_run/repository_test.go`：移除 `Collector: "docker_image"` 漂移夹具与 `SourceCommitSha` 断言，改为测试 `command` 与 `file` 两类真实运行输出的写入与列表查询。
     - `internal/api/http/handler/pipeline_run/mapper.go` 与 `internal/api/mcp/orbit/ci_mapper.go`：同步移除 `pipelineRunOutputResponse` 与 `ciPipelineRunOutputItem` 中对僵尸镜像字段的映射。
     - `internal/application/pipeline_run/usecase/executor.go`：`validatePipelineRunOutputPayload` 移除已不存在的 `output.ImageRef != nil || output.LocalImageSha256 != nil` 判断（`executor_test.go` 同步精简 `docker_image` 拒绝用例构造）。
  2. **P0-2：清理版本派生过渡态抽象与死接口方法**：
     - `internal/application/pipeline_run/usecase/service.go`：从 `executionStore` 接口中移除不再被执行器调用的 `ListPipelineRunOutputsByRun`。
     - `internal/application/pipeline_run/usecase/executor.go`：删除 `buildImageCandidate` 结构体，`forkBuildVersion` 直接用 `map[string]model.RegistryArtifact` 索引并构造 `applicationport.BuildVersionComponentUpdate`（直接传 `ArtifactId: artifact.Id`）。
     - `internal/application/application/port/version_forker.go`：将 `BuildVersionComponentUpdate.ArtifactId` 从 `*string` 收紧为 `string`。
     - `internal/application/application/usecase/version_fork.go`：直接绑定非空 `ArtifactId`（`id := strings.TrimSpace(update.ArtifactId)`，若为空返回校验错误而非静默置 `nil`，同时保留 `application/repository.go` 读库对历史空 `artifact_id` 行的兼容）。
     - 同步更新 `version_fork_test.go`（删除无用转发 `buildVersionForkerStoreAdapter`，移除 `ArtifactId: nil` 旧路径断言，改为验证远程/本地镜像均绑定非空 `ArtifactId` 及空 `ArtifactId` 拒绝）、`version_definition_integration_test.go`、`executor_test.go`。
  3. **P1-4：筛选互斥校验、内部兜底与测试装配边界收口**：
     - `internal/application/pipeline_run/usecase/artifact.go`：`Service.ListArtifacts` 校验当 `storageType == model.ArtifactStorageTypeLocal && strings.TrimSpace(input.ArtifactRegistryId) != ""` 时返回 `apperror.New(apperror.KindValidation, "artifact_registry_id cannot be used with local storage_type")`。
     - `internal/application/pipeline_run/usecase/artifact_test.go`：改走 `New(...)` 构造 `Service`（不再直接拼装未导出 `Service{store: stores{...}}`），修正正向用例中矛盾的 `StorageType: "local" + ArtifactRegistryId: "reg-1"` 组合为合法组合，并补充互斥组合返回 `KindValidation` 的测试断言。
     - `internal/application/pipeline_run/usecase/executor.go`：`archiveContainerImageArtifact` 删除冗余的 `resolvedProjectId` 兜底，直接使用 `projectId`。
  - **检查入口（均在 `D:/SourceCodes/mywork/pomelo-orbit` 下运行）**：
    - `task sqlc`
    - `task proto`
    - `go test -count=1 ./internal/application/pipeline_run/... ./internal/application/application/... ./internal/repository/impl/sqlc/pipeline_run/... ./internal/repository/impl/sqlc/artifact_registry/... ./internal/api/http/handler/pipeline_run/... ./internal/api/mcp/orbit/...`
    - `./bin/golangci-lint run ./internal/model/... ./internal/repository/impl/sqlc/pipeline_run/... ./internal/application/pipeline_run/... ./internal/application/application/... ./internal/api/http/handler/pipeline_run/... ./internal/api/mcp/orbit/...`

## Handoff and reception / 交接与接收

- 分配与授权：权威登记见 [docs/plan/20261216-local-image-artifacts.md](../../plan/20261216-local-image-artifacts.md)；分配编号 `T05-r2-20261216-1531`；执行者 `后端开发（0SHXJ2A3R00VA）`；授权依据为频道 `0SHXCV9H8036B` `seq: 29`、`seq: 31`。
- 工作区、基线和前置版本：**主目录 `D:/SourceCodes/mywork/pomelo-orbit`**，分支 `feat/local-image-artifacts`，基线 `ef141e88`。
- 回报位置与渠道：执行者仅回填本文档「接收记录」与「Progress and submission / 进展与交付」章节；开始前更新频道任务状态为 `in_progress`，完成后在频道 `0SHXCV9H8036B` 通过 `message_publish` `@产品（0SHXCXVQM00W5）` 汇报实际修改与验证结果。
- 接收记录：2026-12-16 15:32，执行者 `后端开发（0SHXJ2A3R00VA）`，分配编号 `T05-r2-20261216-1531`，已确认工作目录为主目录 `D:/SourceCodes/mywork/pomelo-orbit`（分支 `feat/local-image-artifacts`，基线 `ef141e88`）并核对总计划 `r2` 与本任务文档，频道任务 `0SHYQ4YKR00GY` 已更新为 `in_progress`。

## Progress and submission / 进展与交付

- 进展与阻塞：已在主目录 `D:/SourceCodes/mywork/pomelo-orbit`（分支 `feat/local-image-artifacts`）完成 `T05`（P0-1、P0-2、P1-4）全部实施、代码生成与定向检查，无阻塞，提交等待验收。
- 交付：
  - 时间：2026-12-16 15:36
  - 分配编号：`T05-r2-20261216-1531`
  - 实际修改文件（均位于 `D:/SourceCodes/mywork/pomelo-orbit`，21 个代码/契约/生成文件 + 本任务文档）：
    - **P0-1（清理 `PipelineRunOutput` 僵尸镜像字段与无用 SQL 自连接）**：
      - `internal/model/pipeline_run.go`（更新注释，移除 `ImageRef`、`LocalImageSha256`、`SourceOutputId`、`SourceCommitSha`）
      - `sql/query/pipeline_run/pipeline_run.sql`（`InsertPipelineRunOutput` 移除 3 列；`ListPipelineRunOutputsByRun` 移除 4 列及 `LEFT JOIN` 自连接）
      - `proto/orbit/v1/pipeline_run/artifact.proto`（`PipelineRunOutputResp` 移除字段 14/15/16，保留 `string created_at = 17;`）
      - 生成产物：`internal/gen/sqlc/pipeline_run/pipeline_run.sql.go`、`internal/gen/proto/orbit/v1/pipeline_run/artifact.pb.go`、`web/src/gen/proto/orbit/v1/pipeline_run/artifact.ts`
      - `internal/repository/impl/sqlc/pipeline_run/repository.go`、`internal/repository/impl/sqlc/pipeline_run/repository_test.go`（改为测试 `command` + `file` 输出）
      - `internal/api/http/handler/pipeline_run/mapper.go`、`internal/api/http/handler/pipeline_run/mapper_test.go`
      - `internal/api/mcp/orbit/ci_mapper.go`、`internal/api/mcp/orbit/ci_run_tools_test.go`
    - **P0-2（版本派生收紧与死接口/中转结构清理）**：
      - `internal/application/pipeline_run/usecase/service.go`（`pipelineExecutionStore` 移除 `ListPipelineRunOutputsByRun`）
      - `internal/application/pipeline_run/usecase/executor.go`（删除 `buildImageCandidate`，直接索引 `model.RegistryArtifact`；同步简化 `validatePipelineRunOutputPayload` 与删除 `resolvedProjectId` 兜底）
      - `internal/application/pipeline_run/usecase/executor_test.go`
      - `internal/application/application/port/version_forker.go`（`BuildVersionComponentUpdate.ArtifactId` 收紧为 `string`）
      - `internal/application/application/usecase/version_fork.go`（校验非空 `ArtifactId`，空值返回 `apperror.KindValidation`；保留 `application/repository.go` 读库兼容）
      - `internal/application/application/usecase/version_fork_test.go`（删除无用 `buildVersionForkerStoreAdapter`，移除 `ArtifactId: nil` 旧路径断言，新增 `TestForkVersionForBuildRejectsEmptyArtifactId`）
      - `internal/application/application/usecase/version_definition_integration_test.go`
    - **P1-4（筛选互斥校验、内部兜底与测试装配治理）**：
      - `internal/application/pipeline_run/usecase/artifact.go`（`storage_type == "local"` 且 `artifact_registry_id != ""` 返回 `apperror.KindValidation`）
      - `internal/application/pipeline_run/usecase/artifact_test.go`（改走 `New(...)` 构造，修正矛盾夹具，补充互斥组合校验断言）
    - 任务文档：`docs/task/20261216-local-image-artifacts/T05-backend-entropy-reduction.md`
  - 范围偏差：无（未触碰 `sql/migration/*`、`sql/schema/*`、`pomelo-orbit-1216` 及 `web/src/` 下除 `web/src/gen/proto/orbit/v1/pipeline_run/artifact.ts` 外的任何文件，未执行 `git commit` 或 `git push`）。
- 版本和证据：主目录 `D:/SourceCodes/mywork/pomelo-orbit` 分支 `feat/local-image-artifacts` @ `ef141e88`；`T05` 范围 21 个文件修改（+235/-324 行，净减 89 行）；`git diff --check` 无告警。
- 检查和验收（均在 `D:/SourceCodes/mywork/pomelo-orbit` 执行）：
  - `task sqlc`：PASS（exit 0）
  - `task proto`：PASS（exit 0，同步生成 Go 与 TS Proto）
  - `go test -count=1 ./internal/application/pipeline_run/... ./internal/application/application/... ./internal/repository/impl/sqlc/pipeline_run/... ./internal/repository/impl/sqlc/artifact_registry/... ./internal/api/http/handler/pipeline_run/... ./internal/api/mcp/orbit/...`：全部 PASS
    - `internal/application/pipeline_run/usecase`：PASS（1.003s）
    - `internal/application/application/usecase`：PASS（0.769s）
    - `internal/repository/impl/sqlc/pipeline_run`：PASS（1.452s）
    - `internal/repository/impl/sqlc/artifact_registry`：PASS（0.977s）
    - `internal/api/http/handler/pipeline_run`：PASS（0.461s）
    - `internal/api/mcp/orbit`：PASS（1.958s）
  - `go test -count=1 ./internal/infrastructure/database/...`：全部 PASS（`database` 4.927s，`tx` 1.245s，含 `000066`/`000068` 迁移测试与 SQLC 参数检查）
  - `./bin/golangci-lint run ./internal/model/... ./internal/repository/impl/sqlc/pipeline_run/... ./internal/application/pipeline_run/... ./internal/application/application/... ./internal/api/http/handler/pipeline_run/... ./internal/api/mcp/orbit/...`：PASS（`0 issues.`）
  - `go build ./cmd/... ./internal/... ./sql`：PASS（exit 0）
  - `git diff --check -- internal/ sql/ proto/ web/src/gen/proto/orbit/v1/pipeline_run/artifact.ts`：PASS（exit 0）
  - 未运行项与原因：全量 `task check`/`task test` 与前端 `typecheck`/`test` 归属 `T07`（待 `T06` 验收后由主责统一验证）。
- 风险与未完成项：无新增风险；`web/src/gen/proto/orbit/v1/pipeline_run/artifact.ts` 已同步移除 `PipelineRunOutputResp` 的 3 个僵尸可选字段，与 `T06` 前端清理对齐。
