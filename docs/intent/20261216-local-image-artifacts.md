# Intent / 意图：本地镜像纳入一等镜像制品模型

最后修改时间: 2026-12-16 12:49:00

## Review status / 审查状态

Accepted（频道 `0SHXCV9H8036B` 用户消息 `seq: 5` 确认方向 A 并授权按 SpecFlow 记录拆解任务、拉起 `antigravity + gemini-4-neon` 成员推进实现与统筹验收）

## Background and goals / 背景与目标

- 现状（基线 `a6497946`，数据库迁移至 `000067`）：在迁移 `000066_registry_based_artifacts` 将旧 `artifact` 表拆分为 `registry_artifact` 与 `pipeline_run_output` 后，仅已绑定并成功推送到远程制品仓库的容器镜像写入 `registry_artifact`，而未关联远程制品仓库的本地 `docker_image` 与 `command`、`file` 一并落入 `pipeline_run_output`。这带来了三个实际问题：
  1. **本地镜像无独立展示入口**：顶层「制品」页（`/artifact`）、`GET /api/ci/artifact` 与 `orbit_list_artifacts` 仅查询 `registry_artifact`，不使用远程制品仓库、只在执行环境本机/SSH Docker 构建并就地部署的镜像完全不可见，只能在单次流水线运行记录的「运行输出」中查找痕迹。
  2. **详情与版本血缘断链**：未关联仓库的本地镜像没有独立制品详情页，派生应用版本时 `version_component.artifact_id` 被置为 `NULL`，无法从制品侧追溯关联应用、来源版本、生成版本与版本组件。
  3. **生命周期仍耦合于流水线记录**：删除 `PipelineRun` 会级联清理 `pipeline_run_output`，导致本地镜像产出记录随运行记录一并消失。
- 目标：采用方向 A，将未关联远程制品仓库的本地容器镜像重新纳入一等镜像制品模型（复用 `registry_artifact` 表并新增 `storage_type = 'registry' | 'local'`），使**全部容器镜像制品（远程 + 本地）**统一拥有独立于 `PipelineRun` 的生命周期、顶层列表/筛选/详情页以及完整的 `version_component.artifact_id` 版本血缘；同时让 `pipeline_run_output` 彻底回归纯粹的非镜像运行输出（仅 `command` 与 `file`）。
- 原则：直接实现当前目标设计，不添加新旧双轨兼容层；不修改已执行的数据库迁移（`000001`–`000067`）；仍不提供手动删除镜像制品记录的入口；继续聚焦容器镜像，不引入外部 OCI Registry 实时同步或通用文件制品仓库抽象。

## Scope / 范围

- **纳入本轮**：
  - **数据模型与三库迁移 `000068_local_image_artifacts`（SQLite / MySQL / PostgreSQL）**：
    - `registry_artifact` 表新增 `storage_type` 列（`NOT NULL DEFAULT 'registry'`，约束取值 `'registry' | 'local'`）与项目+存储类型索引 `(project_id, storage_type, id)`。
    - 历史数据无损迁移：已有 `registry_artifact` 行保持 `storage_type = 'registry'`；将 `pipeline_run_output` 中所有 `collector = 'docker_image'` 行迁入 `registry_artifact`（`storage_type = 'local'`，`artifact_registry_id = NULL`，`artifact_registry_name = ''`，`registry_host = ''`，`registry_namespace = ''`，`remote_digest = NULL`，从 `image_ref` 解析 `image_name`/`tag`，并从关联 `source_output_id` 回填 `source_commit_sha`）；尝试通过 `pipeline_run_version_binding` 与快照字段回填此前在 `000066` 中被置空的 `version_component.artifact_id`；删除已迁移的 `pipeline_run_output` 本地镜像行。
    - `down` 迁移支持将 `storage_type = 'local'` 制品无损回迁至 `pipeline_run_output`（含还原 `source_output_id` 与置空对应 `version_component.artifact_id`），随后移除新增索引与列。
  - **后端执行、版本派生、HTTP API 与 MCP（Go / SQLC / Proto）**：
    - `Executor.archiveContainerImageArtifact`：所有 `docker_image` 均写入 `registry_artifact`——绑定推送目标时写 `storage_type = 'registry'`，未绑定目标时写 `storage_type = 'local'`（从本地 `image_ref` 解析 `image_name`/`tag`，保留 `local_image_sha256` 与 `source_commit_sha`）。
    - `Executor.forkBuildVersion`：仅从 `ListRegistryArtifactsByRun` 匹配组件镜像（不再读取 `pipeline_run_output`），远程与本地镜像均统一向 `version_component.artifact_id` 写入真实制品 ID。
    - `validatePipelineRunOutputPayload` 收敛为仅接受 `file` 与 `command`（不再写入 `docker_image` 到 `pipeline_run_output`）。
    - `ArtifactResp` Proto 与 HTTP/MCP 契约新增 `storage_type` 字段；`GET /api/ci/artifact` 与 `orbit_list_artifacts` 新增可选 `storage_type` 筛选（仅允许空、`registry`、`local`，非法值返回校验错误）；`GET /api/pipeline-run/:run_id/output` 与 `orbit_list_pipeline_run_artifacts` 返回的 `artifacts` 包含本次运行的全部镜像制品（远程 + 本地），`outputs` 仅包含 `command` / `file`。
    - 生命周期保持一致：删除 `PipelineRun` 仅清理运行记录、阶段运行、版本绑定与 `pipeline_run_output`，远程与本地镜像制品记录均完整保留且血缘不断链；不提供手动删除镜像制品记录的入口。
  - **前端视图与筛选升级（`web/src`）**：
    - 顶层「制品」页（`ArtifactPage.vue`）：默认展示当前项目的全部镜像制品（远程 + 本地）；工具栏新增「存储类型」筛选（全部 / 远程仓库 / 本地镜像），与「制品仓库」筛选自然联动（选本地镜像时清空并禁用仓库选择，选具体仓库时退出本地镜像筛选）；列表「制品仓库」列明确区分三种状态——本地镜像显示「本地镜像」徽标、现存仓库显示仓库链接、已删除仓库显示名称快照 +「已删除」徽标，绝不把本地镜像误标为「已删除」。
    - 制品详情页（`ArtifactDetail.vue`）：清晰展示本地镜像状态（不显示「已删除」徽标与空白远端 Digest，空 Tag 显示 `—`），与远程镜像统一展示镜像名、Tag、镜像引用、本地 SHA256、构建来源（`pipeline_run_exists` 保护）与版本关联。
    - 制品仓库详情页（`ArtifactRegistryDetail.vue`）：仍仅展示推送到该具体仓库的制品记录。
    - 流水线运行详情页（`PipelineRunDetail.vue`）：将「仓库制品」卡片更新为「镜像制品」，统一展示本次运行的远程与本地镜像制品（均支持点击跳转 `/artifact/:id`，并正确区分本地镜像与远程/已删除仓库）；「运行输出」卡片仅展示 `command` 与 `file`。
- **非目标**：
  - 修改历史迁移 `000001`–`000067` 或重命名 `registry_artifact` 物理表名（避免对既有数据库合并工具与既有外键语义引入无必要扰动）。
  - 提供手动删除镜像制品记录的接口或 UI 入口。
  - 在「制品仓库」列表中虚构一个全局只读“本地仓库”实体（本地镜像归属项目执行环境，与全局跨项目制品仓库语义不同）。
  - CD 侧环境级拉取凭据绑定与部署期鉴权（仍归属独立意图 [20261215-cd-registry-pull-auth](./20261215-cd-registry-pull-auth.md)）。

## Acceptance criteria / 验收标准

- A01 数据模型与三库迁移：新增 `000068_local_image_artifacts.{up,down}.sql`（SQLite / MySQL / PostgreSQL），同步 `sql/schema/{sqlite,mysql}.sql`、SQLC 与 Proto 生成；已有仓库制品默认 `storage_type = 'registry'`，历史 `pipeline_run_output` 中 `collector = 'docker_image'` 行无损迁入 `registry_artifact`（`storage_type = 'local'`），`source_commit_sha` 保留且对应 `version_component.artifact_id` 在可匹配时回填；SQLite 内存迁移 `67 -> 68 -> 67` 往返与外键校验测试通过。
- A02 本地镜像执行落库与版本派生：未绑定远程制品仓库的 `docker_image` 在流水线执行完成后写入 `registry_artifact`（`storage_type = 'local'`），解析 `image_name`/`tag` 并保留 `image_ref`、`local_image_sha256`、`source_commit_sha`；应用版本派生对远程和本地镜像均写入非空 `version_component.artifact_id`；`pipeline_run_output` 仅承接 `command` 与 `file`；删除 `PipelineRun` 后本地与远程镜像制品记录及其提交 SHA、版本血缘均完整保留。
- A03 查询契约与接口对齐：`GET /api/ci/artifact`、`GET /api/ci/artifact/:artifact_id`、`GET /api/pipeline-run/:run_id/output` 及对应 MCP 工具（`orbit_list_artifacts`、`orbit_get_artifact`、`orbit_list_pipeline_run_artifacts`）完整返回 `storage_type` 并支持按 `storage_type`（`registry` / `local`）筛选，非法 `storage_type` 返回校验错误；`ArtifactRegistryDetail` 按 `artifact_registry_id` 查询时仍仅返回该仓库制品。
- A04 前端展示与交互正确：顶层「制品」页默认展示全部镜像制品（远程 + 本地），支持按存储类型与制品仓库联动筛选，列表/详情/运行详情页准确区分「本地镜像」「现存仓库」「已删除仓库」三种状态，绝不将本地镜像误标为「已删除」；流水线运行详情「镜像制品」卡片统一呈现本次构建的全部容器镜像制品并可跳详情页；前端轻量单测覆盖相关筛选与展示逻辑。
- A05 全量质量门禁：`task check`、`task test`、`go test -count=1 ./cmd/... ./internal/... ./sql`、前端 `corepack pnpm lint:fix`、`corepack pnpm typecheck`、`corepack pnpm test` 与 `git diff --check` 全部通过。

## Workload and decomposition / 工作量与拆分

- 涉及三库迁移、Proto/SQLC 契约、后端执行器/仓储/HTTP/MCP 以及前端列表/详情/运行详情视图，按写入边界拆分为 4 个子任务以并行提速并零写入重叠：
  - `T01`（后端迁移、Schema/SQLC/Proto 契约与仓储层）：先行落地三库迁移 `000068`、Schema、SQLC、Proto 生成（含 TS Proto）及仓储查询层。
  - `T02`（后端执行器、版本派生、HTTP 与 MCP）：依赖 `T01` 验收，与 `T03` 并行。
  - `T03`（前端镜像制品统一展示、筛选联动与轻量单测）：依赖 `T01` 验收（消费生成的 TS Proto），与 `T02` 并行。
  - `T04`（集成复核、全量质量验证与验证报告）：依赖 `T02`、`T03` 全部验收，由主责统筹完成。

## Questions and decisions / 未决问题与决定

- 本地镜像归位方案：采用方向 A，将本地 Docker 镜像纳入一等镜像制品模型（与远程制品仓库镜像共表并以 `storage_type = 'registry' | 'local'` 区分），`pipeline_run_output` 收口为纯 `command`/`file`（频道 `0SHXCV9H8036B` `seq: 5`）。
- 生命周期与删除策略：本地镜像制品与远程镜像制品生命周期一致，删除 `PipelineRun` 时保留记录与血缘，不提供手动删除入口（沿用既定产品边界，方向 A 默认采纳）。
- 本地镜像展示标识：顶层「制品」页默认展示全部镜像制品并支持按存储类型与制品仓库筛选；本地镜像统一标示为「本地镜像」+ 构建来源（流水线/运行/代码仓库/源码提交 SHA），不额外引入复杂环境字段，保持信息简洁聚焦。
- 原提及的“问题二（关联应用流水线未产生版本 / 展示 latest）”已由用户在频道 `seq: 3` 更正确认无问题，不纳入本轮变更。

## Risks and review / 风险与审查记录

- 确认与授权来源：Conflua 频道 `0SHXCV9H8036B` 用户消息 `seq: 1`（提出问题一）、`seq: 3`（确认问题二无问题）、`seq: 5`（授权按方向 A 使用 SpecFlow 记录拆解任务并按 Lead 拉起 `antigravity + gemini-4-neon` 成员推进实现与统筹验收）。
- 风险与关注点：
  - 本地镜像 `image_ref` 形态多样（如 `app:dev`、`localhost:5000/team/app:v1`、`localhost:5000/app`、`app`、`app@sha256:...`），三库迁移 SQL 与 Go 侧解析函数须采用一致规则（先剥离 `@digest`，仅在最后一个 `/` 之后存在 `:` 时拆出 `tag`），避免把端口 `:5000` 误拆成 tag。
  - 历史 `000066` 迁移测试 `TestRegistryBasedArtifactsMigrationRoundTrip` 测试的是 `65 -> 66 -> 65`，不可破坏；新增独立测试覆盖 `67 -> 68 -> 67` 往返迁移及本地镜像与版本血缘回填。
  - 前端三态展示（`storage_type === 'local'`、`storage_type === 'registry' && artifact_registry_id`、`storage_type === 'registry' && !artifact_registry_id`）须在 `ArtifactPage.vue`、`ArtifactDetail.vue`、`PipelineRunDetail.vue` 三处全部一致，避免任何一处继续仅凭 `!artifact_registry_id` 渲染「已删除」。
