# Task / 子任务 T02：后端执行器、版本派生、HTTP API 与 MCP

最后修改时间: 2026-12-16 13:01:00

## Review status / 审查状态

Accepted（已获频道 `0SHXCV9H8036B` `seq: 5` 授权，`T01` 已验收并正式派发）

## Parent and scope / 父任务与范围

- 总意图与权威总计划：
  - 总意图：[docs/intent/20261216-local-image-artifacts.md](../../intent/20261216-local-image-artifacts.md)
  - 权威总计划：[docs/plan/20261216-local-image-artifacts.md](../../plan/20261216-local-image-artifacts.md)（任务 ID：`T02`，方案修订：`r1`）
- 交付与验收：交付执行器本地镜像统一落库、应用版本派生统一写入 `version_component.artifact_id`、`pipeline_run_output` 校验收敛、Usecase/HTTP/MCP 的 `storage_type` 字段与筛选支持、MCP 手册更新及全套 Go 单元测试；覆盖意图验收项 `A02`、`A03`。
- 工作范围与直接依赖：
  - **直接前置**：`T01`（`accepted`，使用 `T01` 产出的 Model、Repository、SQLC 与 Go Proto 契约）。
  - **可写文件**：
    - `internal/application/pipeline_run/dto/pipeline_run.go`
    - `internal/application/pipeline_run/usecase/executor.go`
    - `internal/application/pipeline_run/usecase/executor_test.go`
    - `internal/application/pipeline_run/usecase/windows_remote_test.go`（如涉及断言调整）
    - `internal/application/pipeline_run/usecase/artifact.go`
    - `internal/application/pipeline_run/usecase/artifact_test.go`
    - `internal/api/http/handler/pipeline_run/artifact.go`
    - `internal/api/http/handler/pipeline_run/mapper.go`
    - `internal/api/http/handler/pipeline_run/mapper_test.go`（及必要的 handler 单测）
    - `internal/api/mcp/orbit/ci_mapper.go`
    - `internal/api/mcp/orbit/ci_run_tools.go`
    - `internal/api/mcp/orbit/ci_run_tools_test.go`
    - `docs/handbook/reference/mcp.md`
    - 本文档的「接收记录」与「Progress and submission / 进展与交付」章节
  - **严禁修改**：`sql/`、`proto/`、`internal/gen/`、`internal/model/`、`internal/repository/`、`web/`（与 `T03` 严格零写入重叠）；不执行 `git commit` / `git push`。
- 技术方案与检查：
  1. **执行器本地镜像归位（`executor.go`）**：
     - 新增 `parseLocalImageRef(ref, fallbackName string) (imageName, tag string)`：先按首个 `@` 剥离 digest；仅在最后一个 `:` 位于最后一个 `/` 之后时拆分 `tag` 与 `imageName`，否则 `tag = ""`；空 `imageName` 回退 `strings.TrimSpace(fallbackName)`。
     - `archiveContainerImageArtifact`：统一写入 `registry_artifact`：
       - `target == nil`：设 `StorageType: model.ArtifactStorageTypeLocal`、`ArtifactRegistryId: nil`、`ArtifactRegistryName: ""`、`RegistryHost: ""`、`RegistryNamespace: ""`、`ImageName`/`Tag` 由 `parseLocalImageRef(artifact.Reference, artifact.Name)` 得出、`ImageRef: artifact.Reference`、`RemoteDigest: nil`、`LocalImageSha256: imageId`、`SourceCommitSha: sourceCommitSha`。
       - `target != nil`：设 `StorageType: model.ArtifactStorageTypeRegistry`，保留原有推送与仓库坐标写入。
     - `resolveSourceCommit` 简化为返回 `(*string, error)`，移除无用的 `sourceOutputId`。
  2. **版本派生收口（`executor.go`）**：
     - `forkBuildVersionStore` 移除 `ListPipelineRunOutputsByRun`；`forkBuildVersion` 仅通过 `ListRegistryArtifactsByRun` 匹配阶段组件镜像，远程与本地镜像均写入非空 `ArtifactId: &artifactId`。
  3. **运行输出校验收口（`executor.go`）**：
     - `validatePipelineRunOutputPayload` 仅允许 `file` 与 `command`，移除 `docker_image` 分支（`docker_image` 将命中 `default` 返回 `unsupported output collector`）。
  4. **Usecase / DTO 筛选与校验（`dto/pipeline_run.go`, `usecase/artifact.go`）**：
     - `ArtifactListInput` 新增 `StorageType string`。
     - `Service.ListArtifacts` 校验 `StorageType` 仅允许 `""`、`model.ArtifactStorageTypeRegistry`、`model.ArtifactStorageTypeLocal`，非法值返回 `apperror.New(apperror.KindValidation, ...)`，并透传至 `repository.RegistryArtifactFilter`。
  5. **HTTP 与 MCP 对齐**：
     - `GET /api/ci/artifact`（`handler/pipeline_run/artifact.go`）：读取 `query.Get("storage_type")` 传入 `ArtifactListInput.StorageType`。
     - `artifactResponse`（`handler/pipeline_run/mapper.go`）：映射 `StorageType: item.StorageType`。
     - `ciArtifactOutput`（`mcp/orbit/ci_mapper.go`）：新增 `"storage_type": item.StorageType`。
     - `orbit_list_artifacts`（`mcp/orbit/ci_run_tools.go`）：新增可选 `StorageType string \`json:"storage_type,omitempty"\``，并更新 `orbit_list_artifacts`、`orbit_get_artifact`、`orbit_list_pipeline_run_artifacts` 描述及 `docs/handbook/reference/mcp.md`。
  6. **测试覆盖**：
     - `executor_test.go`：验证未绑定仓库的 `docker_image` 写入 `registryArtifacts`（`StorageType == "local"`，校验 `ImageName`/`Tag`/`ImageRef`/`LocalImageSha256`/`SourceCommitSha`）而非 `outputs`；验证 `parseLocalImageRef` 边界用例（含端口 `:5000`、无 tag、带 `@sha256:...`、空 ref 回退）；验证 `forkBuildVersion` 为本地镜像与远程镜像均写入非空 `ArtifactId`；验证 `validatePipelineRunOutputPayload` 拒绝 `docker_image`。
     - `artifact_test.go`：验证 `StorageType` 透传（`registry` / `local` / 空）及非法值返回 `KindValidation`。
     - `mapper_test.go` & HTTP handler 测试：验证 `storage_type` query 绑定与响应序列化。
     - `ci_run_tools_test.go`：验证 `orbit_list_artifacts` 透传 `storage_type` 及所有 artifact MCP 工具输出包含 `storage_type`。
  - **检查入口**：
    - `go test -count=1 ./internal/application/pipeline_run/... ./internal/api/http/handler/pipeline_run/... ./internal/api/mcp/orbit/...`

## Handoff and reception / 交接与接收

- 分配与授权：权威登记见 [docs/plan/20261216-local-image-artifacts.md](../../plan/20261216-local-image-artifacts.md)；分配编号 `T02-r1-20261216-1301`；执行者 `后端开发（0SHXJ2A3R00VA）`；授权依据为频道 `0SHXCV9H8036B` 用户消息 `seq: 5`。
- 工作区、基线和前置版本：工作区 `d:/sourcecodes/mywork/pomelo-orbit-1216`，分支 `conflua/1216`（基线 `a6497946` + 已验收的 `T01-r1-20261216-1255` 产物）。
- 回报位置与渠道：执行者仅回填本文档「接收记录」与「Progress and submission / 进展与交付」章节；开始前更新频道任务 `0SHXK12P802M2` 状态为 `in_progress`，完成后在频道 `0SHXCV9H8036B` 通过 `message_publish` `@产品（0SHXCXVQM00W5）` 汇报结果。
- 接收记录：2026-12-16 13:02，执行者 `后端开发（0SHXJ2A3R00VA）`，分配编号 `T02-r1-20261216-1301`，已核对 `AGENTS.md`、总意图、权威总计划 `r1`、本任务文档与 `T01` 验收产物，频道任务 `0SHXK12P802M2` 已更新为 `in_progress`。

## Progress and submission / 进展与交付

- 进展与阻塞：已完成 `T02` 全部实现、文档更新与单测/Lint 验证，无阻塞，提交等待验收。
- 交付：
  - 时间：2026-12-16 13:06
  - 分配编号：`T02-r1-20261216-1301`
  - 实际修改文件（14 个代码/文档文件 + 本任务文档）：
    - `internal/application/pipeline_run/dto/pipeline_run.go`（`ArtifactListInput` 新增 `StorageType`）
    - `internal/application/pipeline_run/usecase/executor.go`（新增 `parseLocalImageRef`；`archiveContainerImageArtifact` 统一写入 `registry_artifact` 并显式设置 `StorageType = registry | local`；简化 `resolveSourceCommit` 为 `(*string, error)`；`forkBuildVersion` 移除 `ListPipelineRunOutputsByRun` 依赖并统一为远程与本地镜像写入非空 `ArtifactId`；`validatePipelineRunOutputPayload` 收敛为仅接受 `file` 与 `command`）
    - `internal/application/pipeline_run/usecase/artifact.go`（`Service.ListArtifacts` 校验 `StorageType` 仅允许空/`registry`/`local`，非法值返回 `apperror.KindValidation` 并透传至 `RegistryArtifactFilter`）
    - `internal/application/pipeline_run/usecase/executor_test.go`（补齐 `parseLocalImageRef` 边界用例、`ArchiveLocalImageRetainsSourceCommitSha`、`ExecuteArchivesImageOutputsInOrder` 本地镜像落库断言、`ForkBuildVersion` 本地镜像 `ArtifactId` 断言及 `validatePipelineRunOutputPayload` 拒绝 `docker_image` 断言）
    - `internal/application/pipeline_run/usecase/artifact_test.go`（补齐 `StorageType` 合法值透传与非法值 `KindValidation` 校验断言）
    - `internal/application/pipeline_run/usecase/windows_remote_test.go`、`internal/application/pipeline_run/usecase/windows_remote_e2e_test.go`（对齐本地 `docker_image` 落入 `registryArtifacts` 而 `outputs` 仅含 `file`/`command` 的断言）
    - `internal/api/http/handler/pipeline_run/artifact.go`（提取 `artifactListInputFromQuery` 并绑定 `storage_type` query 参数）
    - `internal/api/http/handler/pipeline_run/mapper.go`（`artifactResponse` 映射 `StorageType`）
    - `internal/api/http/handler/pipeline_run/mapper_test.go`（新增 `TestArtifactListInputFromQuery`，补齐 `registry` 与 `local` 的 `storage_type` 序列化断言及 `command` 输出断言）
    - `internal/api/mcp/orbit/ci_mapper.go`（`ciArtifactOutput` 新增 `"storage_type"`）
    - `internal/api/mcp/orbit/ci_run_tools.go`（`orbit_list_artifacts` 新增可选 `storage_type` 参数，更新 `orbit_list_pipeline_run_artifacts`/`orbit_list_artifacts`/`orbit_get_artifact` 工具描述）
    - `internal/api/mcp/orbit/ci_run_tools_test.go`（覆盖 `orbit_list_artifacts` 的 `storage_type` 透传及三项制品 MCP 工具的 `storage_type` 输出断言）
    - `docs/handbook/reference/mcp.md`（同步更新三项制品工具参数与语义说明）
    - `docs/task/20261216-local-image-artifacts/T02-backend-execution-api-mcp.md`
  - 范围偏差：无（严格限定在 `T02` 写入边界内，未触碰 `sql/`、`proto/`、`internal/gen/`、`internal/model/`、`internal/repository/` 与 `web/`，未执行 `git commit` 或 `git push`；同步调整 `windows_remote_e2e_test.go` 位于 `internal/application/pipeline_run/usecase/` 目录内以保持与 `windows_remote_test.go` 断言一致）。
- 版本和证据：基于 `conflua/1216`（基线 `a6497946` + 已验收 `T01` 产物）；`T02` 范围 14 文件修改（+306/-130 行），`git diff --check` 无告警。
- 检查和验收：
  - `go test -count=1 ./internal/application/pipeline_run/... ./internal/api/http/handler/pipeline_run/... ./internal/api/mcp/orbit/...`：全部 PASS
    - `internal/application/pipeline_run/usecase`：PASS（0.627s）
    - `internal/api/http/handler/pipeline_run`：PASS（0.208s）
    - `internal/api/mcp/orbit`：PASS（5.449s）
  - `./bin/golangci-lint run ./internal/application/pipeline_run/... ./internal/api/http/handler/pipeline_run/... ./internal/api/mcp/orbit/...`：PASS（`0 issues.`）
  - `go build ./cmd/... ./internal/... ./sql`：PASS（exit 0）
  - `git diff --check -- internal/application/pipeline_run internal/api/http/handler/pipeline_run internal/api/mcp/orbit docs/handbook/reference/mcp.md`：PASS（exit 0）
  - 未运行项与原因：`windows_remote_e2e_test.go` 需真实 SSH/Windows 远端环境变量（默认跳过）；全量 `task check`/`task test` 与前后端联调复核归属 `T04`（等待 `T03` 并行完成后由主责统筹运行）。
- 风险与未完成项：无新增风险；全局排查 `CreateRegistryArtifact` 全部生产与测试调用方均已显式设置 `StorageType`。
