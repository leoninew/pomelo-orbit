# Task / 子任务 T02：runner-image-push

最后修改时间: 2026-12-07 11:43:35

## Review status / 审查状态

Accepted（随总计划接受，等待 T01 accepted 后派发）

## Parent and scope / 父任务与范围

- 总意图与权威总计划：[意图](../../intent/20261207-ci-image-push.md)、[总计划](../../plan/20261207-ci-image-push.md)，任务 `T02`，方案修订 1。
- 交付与验收：交付 `A02`——后端执行侧托管镜像推送（本机 + SSH Linux/Windows）、制品记录远端 tag 地址与仓库溯源、派生版本自动关联可读远端地址，并清理闲置的 `dockerpush/`。
- 工作范围与直接依赖：直接前置 `T01` accepted（使用 `CredentialStore.RegistryCredential`、`model.Artifact.ArtifactRegistryId/Name`、`model.RunArchiveTarget.RegistryName`）。可写文件：
  - `internal/application/pipeline_run/port/port.go`
  - `internal/application/pipeline_run/usecase/{archive.go,execution.go,executor.go,service.go,stage_resolve.go}` 及对应 `*_test.go`
  - `internal/infrastructure/runner/pipeline/{docker.go,docker_test.go}`
  - `internal/infrastructure/runner/ssh/{pipeline.go,pipeline_test.go,pipeline_posix_test.go}`
  - 删除 `internal/infrastructure/runner/dockerpush/`
  - 禁止修改 `proto/`、`sql/`、`internal/gen/`、`web/` 及 `scripts/merge_orbit_databases.{md,py}`。
- 技术方案与检查：
  1. 在 `pipelinerunport` 新增 `ImagePublisher` 接口与 `PublishImageInput`（`RunId`、`ImageId`、`TargetRef`、`RegistryHost`、`Username`、`Password`、`LogWriter`）。
  2. `pipelineExecutionStore` 与 `stores` 补充 `RegistryCredential(ctx, id)`。冻结校验与推送引用共用 `archiveImageAddress`，登录主机和镜像地址共用 `archiveRegistryHost`。
  3. 修正 `resolveStages` 与 `ArchiveTargets` 的匹配：在 `execution.go` 渲染阶段前建立 `(stageId, artifactIndex)` 到 `RunArchiveTarget` 的映射，避免 `artifact.Name` 含 Liquid 变量时失配。
  4. 本机 `DockerRunner.PublishImage`：`os.MkdirTemp` 建临时配置目录 + `defer os.RemoveAll`；依次执行 `docker --config <dir> login --username <user> --password-stdin <host>`、`docker tag <imageId> <targetRef>`、`docker --config <dir> push <targetRef>`（输出写入 `LogWriter`）。
  5. SSH `pipelineDockerRunner.PublishImage`（Linux/Windows）：SFTP 在 `runs/<runId>/` 下建临时目录 `docker-config-<id>`，`defer` 使用 `context.WithoutCancel(ctx)` 删除目录内文件与目录；通过 SSH 会话执行 `docker --config <dir> login`（stdin 传密码）、`docker tag`、`docker --config <dir> push`（输出写入 `LogWriter`）。
  6. `Executor.archiveContainerImageArtifact`：先 `ImageId` 校验本地镜像；命中归档目标时加载并解密 `type='registry'` 凭据（按首个 `:` 拆分），调用 `PublishImage`；推送失败直接返回错误（阶段失败、不创建对应制品、不派生版本，同阶段已成功制品保留）；成功后写入 `ImageRef = targetRef`、`ArtifactRegistryId = target.RegistryId`、`ArtifactRegistryName = target.RegistryName`、`LocalImageSha256 = imageId`；`forkBuildVersion` 自然写入远端 tag 地址。
  7. 删除 `internal/infrastructure/runner/dockerpush/`。
  8. 运行 `pipeline_run`、`runner/pipeline`、`runner/ssh` 目标包 `-count=1` 单测及 `task check`。

## Handoff and reception / 交接与接收

- 分配与授权：分配编号 `T02-r1-20261207-1107`，执行者 `后端开发（0SEZZAKSC00ZP）`，授权依据 `seq: 13`。
- 工作区、基线和前置版本：`D:/SourceCodes/mywork/pomelo-orbit`，基线 `72b9e95c` + `T01` accepted 共享工作区 diff。
- 回报位置与渠道：写入本文进展与交付节并在频道 `0SEZCP96M03Q4` 回报主责。
- 后端开发在频道消息 `seq: 21` 接手 T3，基线包含主责已接受的 T01 变更。

## Progress and submission / 进展与交付

- `T02-r1-20261207-1107` 已交付在 `72b9e95c` + T01 的共享工作区 diff。执行器在 Liquid 渲染前按阶段和输出位置绑定冻结目标，按目标读取凭据并将镜像 ID 与远端 tag 交给本机或 SSH Runner。
- 每次推送使用独立 Docker 配置和 stdin 登录。执行器仅在成功后保存制品的远端 tag、本地镜像 ID 和仓库来源。推送失败会使阶段失败并保留此前成功的制品，版本仅在流水线所有阶段成功后派生。
- 两个 `dockerpush` 源文件均已从 Git 工作树删除。本机仍有空目录，自动审批拒绝了移除空目录的命令。
- `go test -count=1 ./internal/application/pipeline_run/... ./internal/infrastructure/runner/pipeline/... ./internal/infrastructure/runner/ssh/...`、`task check`（0 issues）及 `git diff --check` 均通过。
- 用例覆盖变量输出名、成功与部分成功、首个推送失败、无绑定输出和派生版本引用。Runner 测试用本地 Docker CLI 替身与回环 SSH/SFTP 服务验证两种平台的命令、日志与清理。SSH 推送与取消清理用例连续五次通过。
- 真实 OCI Registry 推送、真实 Linux 与 Windows SSH 主机联调待验证。

## P1 返工

- 根据审查消息 `seq: 31` 与返工授权 `seq: 32`，冻结判重、长度校验和实际推送地址共用 `archiveImageAddress`，登录使用同一主机规范。无命名空间的 Docker Hub 短镜像名解析为 `docker.io/library/<image>:run-<runId>`。
- 回归测试覆盖 `docker.io`、`index.docker.io` 及大写别名，还验证隐式 `library` 和显式 `library` 的同名输出会被判重。
- `go test -count=1 ./internal/application/pipeline_run/... ./internal/infrastructure/runner/...` 和 `git diff --check` 通过。首次 `task check` 停在并行返工的 `PipelineRunDetail.vue` 格式检查，Go 格式与 lint 独立通过。前端格式更新后 `task check` 复跑通过（0 issues）。
