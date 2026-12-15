# Intent / 意图：制品记录过渡到基于制品仓库的实现

最后修改时间: 2026-12-15 11:29:00

## Review status / 审查状态

Accepted（频道 `0SGBMEFXR02HR` 用户消息 `seq: 9` 确认意图并要求拆分任务进入 Plan 阶段）

## Background and goals / 背景与目标

- 现状（基线 `e4e13827`，数据库迁移至 `000065`）：系统已落地全局制品仓库（`000059_artifact_registry`）、流水线输出归档绑定与运行冻结（`000060_pipeline_archive_binding`）、本机与 SSH（Linux/Windows）托管镜像推送及来源仓库溯源列（`000062_artifact_registry_lineage`），以及对应 MCP 工具。但「制品记录」本身仍寄生在 `pipeline_run` 子域与单张 `artifact` 表上，存在四个结构性问题：
  1. **生命周期耦合**：删除 `PipelineRun` 会通过 `DeletePipelineRunArtifacts` 级联删除该次运行产生的所有 `artifact` 行，导致已推送到制品仓库的记录被误删、`version_component.artifact_id` 成为悬空引用。
  2. **过程元数据与可交付制品混装**：`command`（含 `git_object_id` 源码提交）、`file`（随运行目录销毁的本地文件）与未推送的本地 `docker_image` 混入顶层制品列表，冲淡了制品记录的交付语义。
  3. **血缘易随运行删除断链**：现网 `source_commit_sha` 通过 `LEFT JOIN` `command` 制品实时得出，版本血缘通过 `LEFT JOIN pipeline_run_version_binding` 得出；一旦删除 `PipelineRun`，即便保留仓库制品行，提交 SHA 与应用版本血缘仍会丢失。
  4. **仓库与制品视图割裂**：`ArtifactRegistryDetail` 看不到仓库内的制品；顶层「制品记录」页归属「流水线」导航组且只能按代码仓库筛选，后端不支持按 `artifact_registry_id` 筛选，搜索也未覆盖镜像地址与制品仓库名。
- 目标：将「制品记录」正式过渡为基于制品仓库的一等模型与交互——把非仓库收集器收口为「流水线运行输出」（仅运行详情可见），让已推送到制品仓库的容器镜像沉淀为生命周期独立于 `PipelineRun` 的仓库制品记录，补齐结构化仓库坐标、远端 digest 采集、制品仓库详情内按当前项目隔离的制品视图，并将顶层「制品记录」移至「制品仓库」相邻位置。
- 原则：直接实现当前目标设计，不保留新旧双轨兼容层；不修改已执行的数据库迁移（`000001`–`000065`）；制品仓库现阶段保持聚焦容器镜像（OCI），暂不直连外部 OCI Registry V2 API 实时列举/同步。

## Scope / 范围

- **纳入本轮**：
  - **数据模型拆分与三库迁移（SQLite / MySQL / PostgreSQL）**：
    - 拆分「流水线运行输出」（承接 `command`、`file` 及未绑定制品仓库的本地 `docker_image`，强附属于 `PipelineRun` 并随运行删除清理）与「仓库制品记录」（仅承接已成功推送到制品仓库的容器镜像制品，生命周期独立于 `PipelineRun`）。
    - 仓库制品记录结构化存储 `project_id`、`artifact_registry_id`（`ON DELETE SET NULL`）、仓库快照（`artifact_registry_name`、`registry_host`、`registry_namespace`）、镜像坐标（`image_name`、`tag`、`image_ref`）、远端 `remote_digest`（可选）与 `local_image_sha256`，并直接持久化 `source_commit_sha` 及来源代码仓库/流水线/运行/阶段快照。
    - 历史数据无损迁移：将现有 `artifact` 中已推送到制品仓库的记录迁入仓库制品模型，其余 `command`/`file`/仅本地镜像归入流水线运行输出模型。
  - **后端执行、生命周期与查询契约（Go / SQLC / Proto / HTTP / MCP）**：
    - 本机与 SSH（Linux/Windows）托管推送在推送成功后补充采集远端 manifest digest（如 `RepoDigests` / push 输出；不可得时不阻断推送与制品落库），写入仓库制品记录；未绑定制品仓库的 `docker_image` 与 `command`/`file` 写入流水线运行输出。
    - 应用版本派生保持允许未绑定制品仓库的本地镜像：`version_component` 继续写入镜像、名称、本地 SHA256 与源码提交快照；其中 `artifact_id` 仅指向仓库制品记录（本地镜像派生时 `artifact_id` 为 `NULL`）。
    - 仓库制品的版本血缘通过 `version_component.artifact_id → version → application` 关联，确保删除 `PipelineRun`（及 `pipeline_run_version_binding`）后提交 SHA 与生成版本血缘均不丢失。
    - 删除 `PipelineRun` 仅清理运行记录、阶段运行、版本绑定与流水线运行输出，**保留**仓库制品记录（同时能区分来源运行是否仍存在，避免前端出现 404 死链）。
    - 删除 `ArtifactRegistry` 仅处理 Orbit 业务数据（继续保留活跃流水线推送绑定的外键保护），不操作外部镜像、不阻断也不删除已有历史仓库制品记录，仅通过 `ON DELETE SET NULL` 解除关联并保留仓库名称与地址快照；历史制品仍在顶层列表可见。
    - 不提供手动删除仓库制品记录的 API、MCP 或 UI 入口。
    - 制品查询接口（HTTP 与 MCP）仅返回仓库制品，按当前项目（`project_id`）隔离，支持按 `artifact_registry_id`、`repository_id`、`pipeline_id` 与关键字（覆盖 `image_name`、`tag`、`image_ref`、制品名、阶段名、仓库名）筛选；支持按制品仓库查询当前项目归档到此仓库的制品列表。
  - **前端导航归位与视图升级（`web/src`）**：
    - 侧边栏「制品」从「流水线」分组移至「仓库」分组并紧邻「制品仓库」（顺序：`仓库 / 制品仓库 / 制品 / 凭据`）。
    - `ArtifactRegistryDetail.vue` 下方新增「制品记录」区域，按当前激活项目隔离展示归属该仓库的制品（支持按镜像名/Tag/关键字搜索，可跳转制品详情、来源运行（存在时）与生成版本）。
    - 顶层制品列表与详情页升级为基于制品仓库的视图：主筛选维度改为「制品仓库」（辅以代码仓库/关键字），展示制品仓库、镜像坐标、远端 digest（如有）、源码提交 SHA 与版本血缘；来源运行或来源仓库已删除时降级显示快照文本不给死链；不提供手动删除入口。
    - `PipelineRunDetail.vue` 将原单一制品表收敛为展示本次运行的「运行输出」（`command`/`file`/仅本地镜像）与本次推送生成的「仓库制品」（带制品详情与制品仓库链接）。
- **非目标**：
  - 直连外部 OCI Registry V2 API 实时列举、同步外部已有镜像或删除远端镜像/Tag。
  - 通用文件/二进制制品仓库抽象（现阶段聚焦容器镜像）。
  - 手动删除仓库制品记录入口。
  - CD 侧环境级拉取凭据绑定与部署期隔离登录拉取（另见独立意图 [20261215-cd-registry-pull-auth](../../../intent/20261215-cd-registry-pull-auth.md)）。
  - 应用版本组件强切 `@sha256:...` digest 引用（继续沿用可读远端 tag 地址 `run-<runId>`）。

## Acceptance criteria / 验收标准

- A01 模型拆分与历史迁移：三库迁移（up/down）及 SQLC/Proto 生成通过；仓库制品与流水线运行输出边界清晰，结构化保存仓库坐标、仓库快照、`remote_digest`（可空）与 `source_commit_sha` 快照；已有推送制品与运行输出在迁移中无损归位，SQLite 内存迁移往返测试通过。
- A02 推送落库与版本派生：绑定归档目标的 `docker_image` 在本机及 SSH（Linux/Windows）推送成功后写入仓库制品记录并尽可能采集远端 `remote_digest`；未绑定仓库的本地 `docker_image` 与 `command`/`file` 仅写入流水线运行输出，且本地 `docker_image` 仍可按现行规则派生应用版本（版本组件保留完整快照，`artifact_id` 为 `NULL`）。
- A03 生命周期与删除保护：删除已结束的 `PipelineRun` 后，运行输出被清理，但该次运行推送产生的仓库制品记录完整保留，其 `source_commit_sha` 与关联生成版本血缘仍可读、详情不出现 404 死链；删除无活跃流水线绑定的 `ArtifactRegistry` 仅删除仓库业务配置，不操作外部镜像且保留历史制品记录及仓库名快照（仍在顶层列表可见）；全系统不存在手动删除仓库制品记录的入口。
- A04 查询、导航与项目隔离视图：侧边栏「制品」已移至「仓库」组并紧邻「制品仓库」；`ArtifactRegistryDetail` 按当前激活项目隔离展示该仓库的制品记录；顶层制品列表仅展示仓库制品并支持按制品仓库及镜像地址/名称/仓库名检索；`PipelineRunDetail` 清晰呈现本次运行的「运行输出」与「仓库制品」；MCP 制品查询工具对齐新筛选与字段。
- A05 质量验证：`task check`、`task test`、`go test -count=1 ./cmd/... ./internal/... ./sql` 与前端 `corepack pnpm lint:fix`、`corepack pnpm typecheck` 全部通过。

## Workload and decomposition / 工作量与拆分

- 将模型解耦与前端仓库中心化视图合并为同一期完整 SpecFlow 交付，避免分拆造成前后端半新半旧过渡态。
- 涉及三库迁移、Proto/SQLC 契约、后端执行器/仓储/HTTP/MCP 以及前端导航与 4 个核心页面，建议在 Plan 阶段按写入边界拆为 4 个子任务：
  - `T01`（后端迁移、Schema/SQLC/Proto 契约与仓储层）：先行落地共享契约与数据层。
  - `T02`（后端执行器、远端 digest 采集、删除生命周期、HTTP 与 MCP）：依赖 `T01`，与 `T03` 并行。
  - `T03`（前端导航移位、仓库详情制品区、顶层制品页与运行详情输出区）：依赖 `T01` 生成 TS Proto，与 `T02` 并行。
  - `T04`（集成审查与全量质量验证）：依赖 `T02`、`T03`。

## Questions and decisions / 未决问题与决定

- 非仓库收集器定位：将 `command`、`file` 与未推送的本地 `docker_image` 收口为「流水线运行输出」（仅在运行详情可见），顶层制品记录仅承载归属制品仓库的制品；应用版本派生继续允许未绑定制品仓库的本地镜像（频道 `0SGBMEFXR02HR` `seq: 5`）。
- 真相源边界：以 Orbit 推送台账为主（并补采远端 digest），暂不引入直连外部 OCI Registry V2 API 实时列举/同步已有镜像（`seq: 5`）。
- 生命周期与删除策略：删除 `PipelineRun` 后保留仓库制品记录；已有制品记录的制品仓库删除时仅处理业务数据、不操作制品；不提供手动删除制品记录入口（`seq: 5`）。
- 作用域与制品类型：制品仓库详情下的制品列表按「当前项目隔离」展示；现阶段保持聚焦容器镜像，不提前抽象通用文件仓库（`seq: 5`、`seq: 7`）。
- 导航位置与意图拆分：顶层「制品」移至侧边栏「仓库」组、紧邻「制品仓库」；本需求与下期 CD 拉取鉴权分为两组独立意图文档（`seq: 7`）。

## Risks and review / 风险与审查记录

- 确认与授权来源：Conflua 频道 `0SGBMEFXR02HR` 用户消息 `seq: 3`（评估设计与路线）、`seq: 5`（确认 4 项产品边界）、`seq: 7`（采纳 2 组意图文档与制品记录导航移位意见）。
- 风险与关注点：
  - 历史数据迁移需正确处理 `artifact` 中已有 `artifact_registry_id IS NOT NULL` 但历史上因仓库已删而仅留 `artifact_registry_name` 的记录，以及已有 `version_component.artifact_id` 指向旧本地镜像行的兼容清理（Plan 阶段需逐项明确 SQL 迁移逻辑）。
  - 远端 manifest digest 获取在不同 Docker 版本与本机/SSH（Linux/Windows）环境下存在输出差异，Plan 阶段需明确提取方式与获取失败时的非阻断降级。
  - 本机如无真实外部 OCI Registry 与远端 SSH 主机，推送与 digest 采集在验证阶段需如实标注已覆盖单测与未覆盖外部联调项。
