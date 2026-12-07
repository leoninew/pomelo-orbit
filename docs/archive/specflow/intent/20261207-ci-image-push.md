# Intent / 意图：CI 镜像制品推送闭环与可视收尾

最后修改时间: 2026-12-07 10:45:30

## Review status / 审查状态

Accepted（频道 `0SEZCP96M03Q4` 用户消息 `seq: 13` 授权主责推进完成）

## Background and goals / 背景与目标

- 现状（提交 `53e5e5cc` 基线）：已引入全局制品仓库（`000059_artifact_registry`）与流水线输出绑定/运行冻结（`000060_pipeline_archive_binding`），但执行侧尚未消费 `PipelineRun.ArchiveTargets`，`docker_image` 收集器仍仅检查本地镜像 ID；同时，「镜像输出归档」被放在「编辑阶段」模态窗内，破坏了通用 Stage 表单同质性，且流水线阶段列表、运行记录和制品列表均无法直观看到推送配置与结果，整体呈黑箱状态。
- 目标：采用「收尾可用」策略补齐 CI 侧制品仓库推送闭环——保持所有 Stage 编辑表单同质，将镜像推送配置收口到流水线级独立卡片；接通本机与 SSH（Linux/Windows）收集器阶段托管推送；推送后制品与关联应用版本使用可读的远端 tag 地址（`run-<runId>`）；补齐数据库制品仓库溯源字段与全链路可视化。
- 原则：直接实现当前收尾设计，不引入差异化 Stage 类型与编辑表单重构，不添加兼容层或新旧并存逻辑，不修改已执行迁移（`000001`–`000061`）。

## Scope / 范围

- **纳入本轮**：
  - 数据库三库迁移 `000062_artifact_registry_lineage`（`artifact` 表新增 `artifact_registry_id` 与 `artifact_registry_name`）及 SQLC/Proto 契约更新。
  - 后端执行器与双端 Runner（本机 + SSH Linux/Windows）在 `docker_image` 收集阶段实现临时隔离 `docker --config` 登录、按本地 `imageId` 打 `run-<runId>` tag、推送、日志输出与临时目录清理；推送成功后 `artifact.image_ref` 写入远端 tag 地址，关联应用版本派生时自动采用该可读远端地址；清理闲置的 `internal/infrastructure/runner/dockerpush/`。
  - 前端将「镜像输出归档」移出「编辑阶段」弹窗，改为应用流水线详情页独立的「镜像推送」卡片（支持多阶段/多输出各自绑定不同仓库与目标地址预览）；运行记录详情页展示各阶段冻结推送目标与制品输出地址；制品列表与详情页展示镜像地址及来源制品仓库跳转。
- **非目标**：
  - 差异化 Stage 类型（如独立 `publish_image` 节点）与变量/模板引擎重构。
  - CD 侧环境拉取凭据与部署时 Docker 登录拉取（另行规划）。
  - `@sha256:...` digest 引用、自定义 tag 模板、日志脱敏处理。

## Acceptance criteria / 验收标准

- A01 数据模型与契约：三库迁移 `000062_artifact_registry_lineage`（up/down）与 SQLC/Proto 生成通过；`artifact` 持久化可空 `artifact_registry_id`（`ON DELETE SET NULL`）与 `artifact_registry_name`；`RunArchiveTarget` 包含 `registry_name`；`ArtifactConfigResp` 返回绑定仓库元数据（名称、host、namespace），`PipelineRunResp` 返回 `archive_targets`，`ArtifactResp` 返回 `artifact_registry_id` 与 `artifact_registry_name`。
- A02 后端托管推送与版本关联：绑定归档目标的 `docker_image` 输出在阶段脚本成功后，由执行器在同执行机通过临时隔离 `docker --config` 登录（stdin 传密码）、按本地 `imageId` 打 tag `<lowercase(host)>/[<namespace>/]<image_name>:run-<runId>` 并推送，推送输出写入阶段日志，无论成功/失败/取消均清理临时配置目录；推送失败则阶段失败、不创建对应制品、不派生版本，同阶段已成功制品保留；推送成功后 `artifact.image_ref` 记录该远端 tag 地址并写入 `artifact_registry_id/name`，关联应用版本派生时组件 `image` 与 `artifact_image_ref` 自动采用该远端 tag 地址；未绑定归档目标保持现有本地收集语义；闲置 `dockerpush/` 已移除。
- A03 前端交互归位与全链路可视：「编辑阶段」弹窗恢复所有阶段同质（不含镜像归档表单）；应用流水线页通过独立「镜像推送」卡片集中展示并逐行配置所有 `docker_image` 输出（清晰覆盖 Stage A → 仓库 X、Stage B → 仓库 Y），编辑弹窗实时预览目标地址；`PipelineRunDetail.vue` 阶段表展示冻结推送目标、制品表展示输出地址；`ArtifactPage.vue` 与 `ArtifactDetail.vue` 展示镜像地址及来源制品仓库链接（`/artifact-registry/:id`）。
- A04 质量验证：`task check`、`task test`、`go test ./cmd/... ./internal/... ./sql`、前端 `corepack pnpm lint:fix` 与 `corepack pnpm typecheck` 通过。

## Workload and decomposition / 工作量与拆分

- 涉及三库迁移、Proto/SQLC 契约生成、后端执行器与本机/SSH Runner、前端 4 个视图页面及测试，按共享契约与文件写入边界拆为 4 个子任务：
  - `T01`（后端迁移、Proto/SQLC 契约与读接口）：先行落地共享契约与生成文件。
  - `T02`（后端执行侧推送与版本关联）：依赖 `T01`，与 `T03` 并行。
  - `T03`（前端交互归位与全链路可视化）：依赖 `T01` 生成的 TS Proto，与 `T02` 并行。
  - `T04`（集成审查与全量质量验证）：依赖 `T02`、`T03`。

## Questions and decisions / 未决问题与决定

- 推送时机：认可放在 `docker_image` 收集器阶段由平台托管推送（频道 `0SEZCP96M03Q4` `seq: 5`）。
- Tag 与版本引用：沿用现有 `run-<runId>` tag 策略；推送后关联应用版本采用可读的推送镜像地址，不采用 `@sha256:...` digest 引用（`seq: 5`）。
- 日志脱敏：项目用于个人研究，日志脱敏属极低优先级，不做额外脱敏处理（`seq: 5`）。
- 前端归位：采用「收尾可用」策略，但「编辑阶段」弹窗不承载差异化归档表单，改由流水线级独立卡片统一配置与展示；允许必要的数据迁移（`seq: 9`、`seq: 11`）。

## Risks and review / 风险与审查记录

- 工作区已有未提交改动 `scripts/merge_orbit_databases.{md,py}`，实施全程不得触碰。
- 本机无真实外部 OCI Registry 与远端 SSH Windows/Linux 实例时，Runner 推送行为以单元/命令构造/清理测试验证，并在验证报告如实注明未覆盖的外部联调项。
- 历史 `docs/intent|plan|task/20261120-image-registry*` 保留作追溯，本轮 CI 收尾以本组 `20261207-ci-image-push` 为当前权威依据。
