# Task / 子任务 T02：backend-execution-lifecycle-api

最后修改时间: 2026-12-15 11:48:00

## Review status / 审查状态

Accepted（已派发 `T02-r1-20261215-1148` 给 `开发（0SHJKGNS403QV）`，授权 `seq: 11`）

## Parent and scope / 父任务与范围

- 总意图与权威总计划：[意图](../../intent/20261215-registry-based-artifacts.md)、[总计划](../../plan/20261215-registry-based-artifacts.md)，任务 `T02`，方案修订 1。
- 交付与验收：交付 `A02`、`A03` 及后端 `A04`——远端 `remote_digest` 采集、执行器运行输出/仓库制品分流、本地镜像版本派生兼容、删除生命周期保护、新 HTTP 路由与 MCP 工具适配。
- 工作范围与直接依赖：直接前置 `T01` accepted（消费新迁移、SQLC、Proto、Model 与仓储接口）。可写文件：
  - `internal/application/pipeline_run/{port,dto,usecase}/`
  - `internal/application/application/{port,usecase}/`（`BuildVersionComponentUpdate.ArtifactId` 改为 `*string`）
  - `internal/infrastructure/runner/pipeline/`、`internal/infrastructure/runner/ssh/`
  - `internal/api/http/routes/`、`internal/api/http/handler/{pipeline_run,artifact_registry}/`
  - `internal/api/mcp/orbit/`
  - `internal/bootstrap/`（如接线调整）
  - 对应 Go 单元测试文件
  - 禁止改动 `web/src`、`sql/`、`proto/` 及生成文件（若发现契约缺口须回报主责由 `T01` 修订）。
- 技术方案与检查：
  1. **远端 `remote_digest` 采集**：
     - `pipelinerunport.ImagePublisher.PublishImage` 返回 `(PublishImageResult, error)`，内含 `RemoteDigest string`。
     - 本机 `DockerRunner` 与 SSH `pipelineDockerRunner` 共享 `PublishWithDocker` 逻辑：推送日志仍写入 `input.LogWriter`，同时解析 `digest: sha256:...` 行；若未匹配，可尝试 `docker image inspect --format '{{json .RepoDigests}}'` 匹配 `<address>@sha256:...`；提取失败不阻断推送。
  2. **执行器分流与版本派生**：
     - `Executor.saveArtifacts`：`file`、`command`、未绑定归档目标的 `docker_image` 写入 `pipeline_run_output`；绑定归档目标的 `docker_image` 推送成功后写入 `registry_artifact`（带仓库坐标、仓库快照、`remote_digest`、`source_commit_sha`）。
     - `Executor.forkBuildVersion` 同时读取 `registry_artifact` 与 `pipeline_run_output`（`docker_image`）完成组件映射；推送制品写 `ArtifactId = &artifact.Id`，未绑定仓库的本地镜像写 `ArtifactId = nil` 且完整写入 `Image` / `ArtifactName` / `LocalImageSha256` / `SourceCommitSha`。
  3. **删除生命周期与只读台账**：
     - 核对 `DeletePipelineRun` 仅删运行输出与运行元数据、完整保留 `registry_artifact` 及其提交与版本血缘。
     - 核对 `DeleteArtifactRegistry` 保留活跃流水线绑定保护，有历史制品记录时不阻断、不操作外部镜像且保留历史制品快照。
     - 确保不存在任何手动删除仓库制品记录的 Service/HTTP/MCP 入口。
  4. **HTTP API 与 MCP 适配**：
     - 路由切换为 `GET /api/ci/artifact`（支持 `artifact_registry_id`、`repository_id`、`pipeline_id`、`image_name`、`search`）、`GET /api/ci/artifact/:artifact_id` 与 `GET /api/pipeline-run/:run_id/output`（返回 `outputs` 与 `artifacts`）；移除旧 `/api/pipeline-run/artifact*` 路由。
     - 更新 MCP `orbit_list_artifacts`、`orbit_get_artifact`、`orbit_list_pipeline_run_artifacts`（含运行输出与仓库制品）及相关 schema/mapper 单测。
  5. 补齐并更新轻量单测（远端 digest 提取、推送落库与本地镜像派生、删 Run 保留仓库制品与版本血缘、删仓库保留快照、按仓库筛选与搜索、MCP 输出），运行定向 `go test -count=1` 与 `golangci-lint`。

## Handoff and reception / 交接与接收

- 分配与授权：分配编号 `T02-r1-20261215-1148`，频道任务 `T2`（`0SHJPEVNM01CB`），执行者 `开发（0SHJKGNS403QV）`，授权依据 `seq: 11`。
- 工作区、基线和前置版本：`d:/sourcecodes/mywork/pomelo-orbit`，依赖 `T01` accepted 交付基线。
- 回报位置与渠道：写入本文「进展与交付」节并在频道 `0SGBMEFXR02HR` 回报主责。
- 接收记录：2026-12-15 11:48，`开发（0SHJKGNS403QV）` 接收 `T02-r1-20261215-1148`，已将频道任务 `T2`（`0SHJPEVNM01CB`）置为 `in_progress` 并完成交付待审查。

## Progress and submission / 进展与交付

- 进展与阻塞：已完成 `T02` 全部后端执行、远端 digest 采集、本地镜像版本派生兼容、HTTP 路由切换、MCP 适配与单元测试，无阻塞；待主责审查验收。
- 交付：
  - **远端 `remote_digest` 采集**：
    - `internal/application/pipeline_run/port/port.go`：新增 `PublishImageResult{RemoteDigest string}`，`ImagePublisher.PublishImage` 签名更新为 `(PublishImageResult, error)`。
    - `internal/infrastructure/runner/pipeline/docker.go` 与 `internal/infrastructure/runner/ssh/pipeline.go`：本机 `DockerRunner` 与 SSH `pipelineDockerRunner`（Linux/Windows）共享升级后的 `PublishWithDocker`；推送日志经线程安全 `syncWriter` 实时写入 `input.LogWriter`，同时捕获 `docker push` 输出优先提取 `digest: sha256:<64hex>`（小写归一化），未命中时静默回退 `docker image inspect --format '{{json .RepoDigests}}'` 匹配 `<address>@sha256:...`（兼容 `docker.io/library/` 省略前缀），采集失败不阻断推送。
  - **执行器分流与本地镜像版本派生**：
    - `internal/application/application/port/version_forker.go` 与 `internal/application/application/usecase/version_fork.go`：`BuildVersionComponentUpdate.ArtifactId` 改为 `*string`；仓库制品写入 `&id`，未绑定仓库的本地镜像写入 `nil` 且保留完整 `Image` / `ArtifactName` / `LocalImageSha256` / `SourceCommitSha` 快照。
    - `internal/application/pipeline_run/usecase/executor.go`：`file`、`command` 及 `target == nil` 的本地 `docker_image` 写入 `pipeline_run_output`；`target != nil` 的 `docker_image` 推送成功后写入 `registry_artifact`（含仓库坐标、仓库快照、`remote_digest`、`local_image_sha256`、`source_commit_sha`）；`forkBuildVersion` 同时读取本次运行的 `pipeline_run_output`（`docker_image`）与 `registry_artifact` 匹配组件映射，推送制品传 `&artifact.Id`、本地镜像传 `nil`。
    - `internal/application/pipeline_run/dto/pipeline_run.go`、`internal/application/pipeline_run/usecase/{artifact.go,service.go,execution_service.go}` 与 `internal/bootstrap/{http.go,worker.go}`：补齐 `RegistryArtifactStore` 接线，提供 `ListArtifacts`（支持 `artifact_registry_id`/`repository_id`/`pipeline_id`/`image_name`/`search`）、`ArtifactForUser`、`ListPipelineRunOutputs`（返回 `Outputs` 与 `Artifacts`），绝不暴露任何删除仓库制品的方法。
  - **HTTP 路由与 MCP 适配**：
    - `internal/api/http/routes/pipeline_run.go` 与 `internal/api/http/handler/pipeline_run/{artifact.go,pipeline_run.go,mapper.go}`：切换至 `GET /api/ci/artifact`、`GET /api/ci/artifact/:artifact_id`、`GET /api/pipeline-run/:run_id/output`；移除旧 `GET /api/pipeline-run/artifact*` 与 `GET /api/pipeline-run/:run_id/artifact` 路由；不存在任何 `DELETE /api/ci/artifact*` 路由。
    - `internal/api/mcp/orbit/{types.go,ci_mapper.go,ci_run_tools.go}`：更新 `orbit_list_artifacts`（增 `artifact_registry_id`、`image_name` 筛选，输出仓库制品全字段含 `remote_digest`、`pipeline_run_exists`）、`orbit_get_artifact`、`orbit_list_pipeline_run_artifacts`（返回 `artifacts` 与 `outputs`）。
  - **单测更新与补充**：
    - `internal/infrastructure/runner/pipeline/docker_test.go`、`internal/infrastructure/runner/ssh/pipeline_test.go`
    - `internal/application/application/usecase/{version_fork_test.go,version_definition_integration_test.go}`
    - `internal/application/pipeline_run/usecase/{executor_test.go,artifact_test.go,windows_remote_test.go,windows_remote_e2e_test.go,shared_resource_integration_test.go}`
    - `internal/api/http/routes/pipeline_run_test.go`、`internal/api/http/handler/pipeline_run/mapper_test.go`、`internal/api/mcp/orbit/ci_run_tools_test.go`。
- 版本和证据：基于 `e4e13827` + `T01` accepted 共享工作区的未提交变更（`T02-r1-20261215-1148`），严格未触碰 `web/src/**`、`sql/`、`proto/`、`internal/gen/**`。
- 检查和验收：
  - `go test -count=1 -p 4 ./cmd/... ./internal/... ./sql`：exit 0，全仓所有 Go 测试包 PASS。
  - `go test -count=1 ./internal/api/http/handler/pipeline_run/...`（修复 `copylocks` 后复跑）：PASS。
  - `go test -tags=unit -count=1 ./internal/application/... ./internal/model/... ./internal/common/... ./internal/queue/...`：全部 PASS。
  - `./bin/golangci-lint fmt --diff ./cmd/... ./internal/... ./sql`：exit 0，无 diff。
  - `./bin/golangci-lint run ./...`：exit 0，`0 issues.`。
  - `git diff --check`：exit 0，无空白/格式问题。
- 风险与未完成项：
  - 本机无真实外部 OCI Registry 与远端 SSH 主机，推送与远端 digest 采集已通过本机伪 `docker` 脚本、内存 SSH/SFTP 替身及 `PublishWithDocker` 单元测试覆盖，未做真实外部 Registry 联调。
  - 全仓 `task check` / `task test`（含前端）留待 `T03` 完成后在 `T04` 统一收口验收。
