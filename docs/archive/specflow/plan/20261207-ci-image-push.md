# Plan / 计划：CI 镜像制品推送闭环与可视收尾

最后修改时间: 2026-12-07 10:45:45

## Review status / 审查状态

Accepted（频道 `0SEZCP96M03Q4` 用户消息 `seq: 13` 授权主责推进完成）

## Intent basis / 意图依据

- 意图文档：[20261207-ci-image-push](../intent/20261207-ci-image-push.md)
- 验收归属：`A01`–`A04`。

## Technical decisions / 技术设计与决策

1. **数据库迁移 `000062_artifact_registry_lineage`（SQLite / MySQL / PostgreSQL）**
   - `artifact` 表新增两列：
     - `artifact_registry_id`（SQLite/PG：`TEXT REFERENCES artifact_registry(id) ON DELETE SET NULL`；MySQL：`VARCHAR(26) NULL` + `CONSTRAINT fk_artifact_registry FOREIGN KEY (artifact_registry_id) REFERENCES artifact_registry(id) ON DELETE SET NULL`）及索引 `idx_artifact_registry`。
     - `artifact_registry_name`（SQLite/PG：`TEXT`；MySQL：`VARCHAR(255) NULL`），保存推送时的仓库名称快照，避免仓库后续改名或解绑删除后历史制品丧失可读来源。
   - 仅当 `docker_image` 制品完成远端推送时写入两列；本地镜像及 `file` / `command` 制品保持 `NULL`。

2. **共享契约与读接口（Proto / SQLC / Model / HTTP）**
   - `model.RunArchiveTarget` 增加 `RegistryName string`（`json:"registry_name"`），`freezeArchiveTargets` 直接从已加载的 `ArtifactRegistry` 填充。
   - `proto/orbit/v1/pipeline/pipeline_stage.proto`：`ArtifactConfigResp` 增加 `optional string registry_name = 9`、`optional string registry_host = 10`、`optional string registry_namespace = 11`；`pipelinesvc.Service` 注入 `repository.ArtifactRegistryReader`，在构建应用流水线阶段详情时批量补齐仓库元数据（不依赖前端分页列表）。
   - `proto/orbit/v1/pipeline_run/pipeline_run.proto`：`PipelineRunResp` 增加 `repeated RunArchiveTargetResp archive_targets = 22`（包含 `stage_id`、`artifact_name`、`registry_id`、`registry_name`、`host`、`namespace`、`image_name`、`tag`，不含凭据 ID 与秘密）。
   - `proto/orbit/v1/pipeline_run/artifact.proto`：`ArtifactResp` 增加 `optional string artifact_registry_id = 26`、`optional string artifact_registry_name = 27`。
   - `repository.CredentialStore` 新增 `RegistryCredential(ctx, id)`（SQLC 查询 `WHERE id = ? AND project_id IS NULL AND type = 'registry'`），与既有 `GitCredential` 对称。

3. **执行侧托管推送与匹配修正（`pipeline_run` + `runner`）**
   - **原始输出名对齐**：在 `execution.go` 调用 `resolveStages` 渲染 Liquid 前，提取每个 stage 各 artifact 的原始 `Name`（或按 `(stage.Id, artifactIndex)` 预先绑定 `RunArchiveTarget`），彻底避免 `artifact.Name` 含变量时无法匹配冻结目标。
   - **目标地址构造**：公共纯函数 `ArchiveImageRef(target model.RunArchiveTarget) string`：将 `target.Host` 转为小写，按 `Namespace` 是否为空拼出 `<host>/<namespace>/<image_name>:<tag>` 或 `<host>/<image_name>:<tag>`；`docker login` 目标仍为 `strings.ToLower(target.Host)`。
   - **推送端口**：`pipelinerunport.ImagePublisher`：
     `PublishImage(ctx context.Context, input PublishImageInput) error`，输入含 `RunId`、`ImageId`、`TargetRef`、`RegistryHost`、`Username`、`Password`、`LogWriter`。
   - **本机 Runner**（`internal/infrastructure/runner/pipeline/docker.go`）：`os.MkdirTemp("", "pomelo-orbit-docker-config-*")` 建隔离配置目录，`defer os.RemoveAll` 清理；顺序执行 `docker --config <dir> login --username <user> --password-stdin <host>`（密码经 stdin）、`docker tag <imageId> <targetRef>`、`docker --config <dir> push <targetRef>`（stdout/stderr 写入 `LogWriter`）。
   - **SSH Runner**（`internal/infrastructure/runner/ssh/pipeline.go`）：Linux 与 Windows 共用流程——经 SFTP 在 `runs/<runId>/` 下创建独立临时目录 `docker-config-<id>`，`defer` 使用 `context.WithoutCancel(ctx)` 递归删除临时目录；通过 SSH 会话 `remoteCommand` 执行 `docker --config <dir> login --username <user> --password-stdin <host>`（`session.Stdin` 传密码）、`docker tag <imageId> <targetRef>`、`docker --config <dir> push <targetRef>`（输出写入 `LogWriter`）。
   - **执行器与版本派生**（`internal/application/pipeline_run/usecase/executor.go`）：
     - `archiveContainerImageArtifact` 先 `ImageId` 校验本地镜像；若命中归档目标，读取并解密 `RegistryCredential`（按首个 `:` 拆 `username:password`），调用 `ImagePublisher.PublishImage`；推送失败直接返回错误（阶段失败、不创建该制品、不派生版本；同阶段此前已成功的制品保持保留）；
     - 推送成功后，`created.ImageRef = &targetRef`，`created.ArtifactRegistryId = &target.RegistryId`，`created.ArtifactRegistryName = &target.RegistryName`，`created.LocalImageSha256 = &imageId`；
     - `forkBuildVersion` 沿用 `*artifact.ImageRef`，自然把可读的远端 tag 地址写入派生版本组件 `image` 和 `artifact_image_ref`。
   - **移除死代码**：删除未使用的 `internal/infrastructure/runner/dockerpush/`。

4. **前端交互归位与全链路可视**
   - **`PipelineDetail.vue`**：
     - 从「编辑阶段」模态窗彻底移除「镜像输出归档」区域，恢复所有阶段完全一致的通用表单（排序、名称、说明、依赖阶段）。
     - 在应用流水线详情页新增独立的「镜像推送」`DetailInfoCard`（仅当 `!isTemplate` 且存在 `docker_image` 输出时显示），以表格列出所有 `(构建阶段, 制品名, 制品仓库, 目标镜像名, 目标地址)`，支持逐行「配置」弹窗（选择仓库 + 填写目标镜像名 + 实时目标地址预览 `<host>/[<namespace>/]<image_name>:run-<runId>`）与「清除」，提交仍复用现有 `UpdatePipelineStageNode` 的 `archive_bindings` 契约（整组替换单阶段归档绑定）。
   - **`PipelineRunDetail.vue`**：
     - 阶段列表新增「制品推送」列，展示本次运行 `run.archive_targets` 中该阶段冻结的推送目标（仓库名 + 完整 `host/[ns/]image:run-<runId>`）。
     - 底部「制品」表新增「输出」列（`docker_image` 显示 `image_ref`，`file` 显示 `location`，`command` 显示 `value` 摘要）。
   - **`ArtifactPage.vue` & `ArtifactDetail.vue`**：
     - `ArtifactPage.vue` 表格展示制品输出/镜像地址摘要；
     - `ArtifactDetail.vue` 的「镜像与源码」卡片在存在来源制品仓库时展示「制品仓库」（有 `artifact_registry_id` 时可跳转 `/artifact-registry/:id`，否则显示历史名称快照）。

## Implementation steps / 实施步骤

1. `T01`：完成三库迁移 `000062`、SQL schema/query、Proto 定义、生成代码、仓储与 HTTP 读接口，并验证迁移与目标包 Go 测试。
2. `T02` 与 `T03` 并行：
   - `T02`：实现 `ImagePublisher` 端口、本机与 SSH（Linux/Windows）Runner 推送、Executor 托管推送与版本关联、移除 `dockerpush/` 并补齐单测。
   - `T03`：将镜像归档配置移出「编辑阶段」弹窗改为流水线级「镜像推送」卡片，补齐 `PipelineRunDetail` / `ArtifactPage` / `ArtifactDetail` 可视化与轻量单测。
3. `T04`：合流审查完整 diff，运行全量质量门禁并写入 `docs/verification/20261207-ci-image-push.md`。

## Tasks and coordination / 子任务与协调

- 方案修订、权威协调根与主责：修订 1；权威协调根 `D:/SourceCodes/mywork/pomelo-orbit`；主责 `架构（0SEZCWPDR01BM）`。
- 阶段授权：频道 `0SEZCP96M03Q4` 用户消息 `seq: 13` 授权主责（Lead）推进完成全链路，主要成员使用 `codex` + `group/gpt-6.1`（`xhigh`）。

| ID | 任务文档 | 直接前置任务与版本要求 | 预期交付与验收归属 |
| --- | --- | --- | --- |
| T01 | [后端契约与迁移](../task/20261207-ci-image-push/T01-backend-contract-migration.md) | 无 | `000062` 三库迁移、Proto/SQLC 生成、仓储与读接口（A01） |
| T02 | [执行侧镜像推送](../task/20261207-ci-image-push/T02-runner-image-push.md) | T01 accepted | `ImagePublisher`、本机/SSH 推送、Executor 集成与版本关联、移除 `dockerpush/`（A02） |
| T03 | [前端交互归位与可视](../task/20261207-ci-image-push/T03-frontend-visibility.md) | T01 accepted（消费生成 TS Proto） | 阶段弹窗去差异化、独立「镜像推送」卡片、运行/制品页可视化（A03） |
| T04 | [集成复核与质量验证](../task/20261207-ci-image-push/T04-checks-verification.md) | T02、T03 accepted | 全量 Go/Web 检查与 `docs/verification/20261207-ci-image-push.md`（A04） |

| ID | 执行状态 | 执行者 | 分配编号 | 工作基线或交付位置 | 审查结论或阻塞 |
| --- | --- | --- | --- | --- | --- |
| T01 | accepted | 后端开发（`0SEZZAKSC00ZP`） | `T01-r1-20261207-1045` | `72b9e95c` + 共享工作区 diff | 主责核对真实 diff 并复跑定向 `-count=1` 通过，接受 A01 |
| T02 | accepted | 后端开发（`0SEZZAKSC00ZP`） | `T02-r1-20261207-1107` | `72b9e95c` + T01/T02 共享工作区 diff | P1 地址规范化返工（`seq: 35`）已通过独立复审（`seq: 37`），接受 A02 |
| T03 | accepted | 前端开发（`0SEZZAN0W02NZ`） | `T03-r1-20261207-1107` | `72b9e95c` + T01/T03 共享工作区 diff | P1+P2 返工（`seq: 34`）已通过独立复审（`seq: 37`），接受 A03 |
| T04 | accepted | 主责接手（原 `测试` 会话异常） + `审查` 复审 | `T04-r1-20261207-1124` | `72b9e95c` + 全量合流共享工作区 | `task check`、`task test`、`go test -count=1`、`git diff --check` 全过；详见 [验证报告](../verification/20261207-ci-image-push.md) |

- 集成顺序与责任：`T01` 完成后，`T02`（仅改 Go 后端执行/runner）与 `T03`（仅改 `web/src` 非生成文件）文件零重叠，可并行实施；主责负责审查 diff、合流校验和 `T04` 收口。
- 分配历史：
  - 2026-12-07 10:45，派发 `T01`（`T01-r1-20261207-1045`）至 `后端开发（0SEZZAKSC00ZP）`，依据 `seq: 13`。
  - 2026-12-07 11:07，接受 `T01`，并行派发 `T02`（`T02-r1-20261207-1107`）至 `后端开发（0SEZZAKSC00ZP）` 与 `T03`（`T03-r1-20261207-1107`）至 `前端开发（0SEZZAN0W02NZ）`，依据 `seq: 13`。
  - 2026-12-07 11:24，接受 `T02`、`T03`，派发 `T04`（`T04-r1-20261207-1124`）至 `测试（0SEZZAP4W032X）`，依据 `seq: 13`。

## Checks and review / 检查与审查记录

- 质量门禁：根目录 `task check`、`task test`、`go test ./cmd/... ./internal/... ./sql`；`web/` 下 `corepack pnpm lint:fix`、`corepack pnpm typecheck`；根目录 `git diff --check`。
- 禁止修改工作区已有的 `scripts/merge_orbit_databases.{md,py}`。
