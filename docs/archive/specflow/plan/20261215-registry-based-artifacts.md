# Plan / 计划：制品记录过渡到基于制品仓库的实现

最后修改时间: 2026-12-15 12:05:00

## Review status / 审查状态

Accepted（频道 `0SGBMEFXR02HR` 用户消息 `seq: 11` 授权主责统筹、按需拉起 `antigravity + gemini-4-neon` 成员开发并完成验收）

## Intent basis / 意图依据

- 意图文档：[20261215-registry-based-artifacts](../intent/20261215-registry-based-artifacts.md)（`Accepted`，频道 `0SGBMEFXR02HR` 用户消息 `seq: 9`）。
- 验收归属：`A01`–`A05`。
- 明确边界：聚焦容器镜像（OCI）、以 Orbit 推送台账为主（不直连外部 OCI Registry V2 API 实时同步）、不提供手动删除制品记录入口、本地未推送镜像仍允许派生应用版本、制品仓库详情下制品按当前激活项目隔离、顶层「制品」导航移至「集成资源」组紧邻「制品仓库」。CD 侧拉取凭据归属独立意图 [20261215-cd-registry-pull-auth](../../../intent/20261215-cd-registry-pull-auth.md)。

## Technical decisions / 技术设计与决策

### 1. 数据模型与三库迁移 `000066_registry_based_artifacts`（SQLite / MySQL / PostgreSQL）

不修改已执行迁移（`000001`–`000065`），新增 `000066_registry_based_artifacts.{up,down}.sql` 并同步 `sql/schema/{sqlite,mysql}.sql` 与 `sqlc.yaml`：

- **新建 `registry_artifact` 表（仓库制品记录，一等资产，独立于 `pipeline_run` 生命周期）**：
  - `id`（PK）、`project_id`（`NOT NULL REFERENCES project(id)`）
  - `artifact_registry_id`（`NULL REFERENCES artifact_registry(id) ON DELETE SET NULL`）
  - 仓库快照：`artifact_registry_name`（`NOT NULL`）、`registry_host`（`NOT NULL`）、`registry_namespace`（`NOT NULL DEFAULT ''`）
  - 镜像坐标与摘要：`image_name`（`NOT NULL`）、`tag`（`NOT NULL`）、`image_ref`（`NOT NULL`）、`remote_digest`（`NULL`）、`local_image_sha256`（`NOT NULL`）
  - 来源快照：`name`（`NOT NULL`，阶段制品声明名）、`pipeline_run_id`（`NOT NULL`，保留历史运行 ID 快照，不建级联删除外键）、`repository_id`（`NOT NULL DEFAULT ''`）、`repository_name`（`NOT NULL DEFAULT ''`）、`pipeline_id`（`NOT NULL DEFAULT ''`）、`pipeline_name`（`NOT NULL DEFAULT ''`）、`pipeline_stage_id`（`NOT NULL`）、`stage_name`（`NOT NULL`）、`source_commit_sha`（`NULL`，直接持久化，避免删 Run 后丢失）
  - `created_at`（`DATETIME NOT NULL`）
  - 索引：`idx_registry_artifact_project (project_id, id)`、`idx_registry_artifact_registry_project (artifact_registry_id, project_id, id)`、`idx_registry_artifact_run (pipeline_run_id)`、`idx_registry_artifact_repository (repository_id)`、`idx_registry_artifact_pipeline (pipeline_id)`。
- **新建 `pipeline_run_output` 表（流水线运行输出，强附属于 `pipeline_run`）**：
  - 承接 `command`（含 `git_object_id`）、`file` 及未绑定制品仓库的本地 `docker_image`。
  - 字段：`id`（PK）、`project_id`（`REFERENCES project(id)`）、`pipeline_run_id`（`NOT NULL`）、`repository_id`、`repository_name`、`pipeline_id`、`pipeline_name`、`pipeline_stage_id`、`stage_name`、`collector`（`file` / `command` / `docker_image`）、`name`、`location`、`value`、`value_format`、`image_ref`、`local_image_sha256`、`source_output_id`（`NULL REFERENCES pipeline_run_output(id) ON DELETE SET NULL`）、`created_at`。
  - 索引：`idx_pipeline_run_output_run (pipeline_run_id)`、`idx_pipeline_run_output_run_stage (pipeline_run_id, pipeline_stage_id)`、`idx_pipeline_run_output_project (project_id)`。
- **历史数据无损迁移与清理**：
  - 将旧 `artifact` 表中已推送至制品仓库的行（`collector = 'docker_image' AND (artifact_registry_id IS NOT NULL OR artifact_registry_name IS NOT NULL)`）迁入 `registry_artifact`：关联 `artifact_registry` 回填 `registry_host` / `registry_namespace`（仓库已删时从 `image_ref` 解析兜底）、解析 `image_name` 与 `tag`、通过自关联旧 `source_artifact_id` 回填 `source_commit_sha`。
  - 将旧 `artifact` 表其余行（`command`、`file`、未推送本地 `docker_image`）迁入 `pipeline_run_output`（保留原 `id` 与 `source_artifact_id → source_output_id` 关联）。
  - 清理 `version_component.artifact_id` 中指向非仓库制品的旧本地 ID（置为 `NULL`，组件镜像与提交快照字段保持不变），随后删除旧 `artifact` 表。
  - `down` 迁移重建旧 `artifact` 表并从两张新表无损回迁后删除新表。

### 2. 血缘查询、生命周期与执行侧推送

- **不断链的血缘查询**：
  - `registry_artifact` 列表与详情查询：
    - `LEFT JOIN pipeline_run ON pipeline_run.id = registry_artifact.pipeline_run_id` 计算 `pipeline_run_exists`（布尔值，区分来源运行是否仍在，避免前端出现 404 死链）。
    - 版本血缘改为 `LEFT JOIN version_component ON version_component.artifact_id = registry_artifact.id` → `LEFT JOIN version AS generated_version ON generated_version.id = version_component.version_id` → `LEFT JOIN application ON application.id = generated_version.application_id` → `LEFT JOIN version AS source_version ON source_version.id = generated_version.created_from_version_id`。
    - 彻底摆脱对 `pipeline_run_version_binding` 与 `source_artifact` 的运行时 JOIN 依赖。
- **删除语义**：
  - `DeletePipelineRun` 仅删除 `pipeline_run_output`、`pipeline_stage_run`、`pipeline_run_version_binding`、`pipeline_run`，**不删除** `registry_artifact`。
  - `DeleteArtifactRegistry` 保持现有 `pipeline_stage_registry` 外键保护（有活跃流水线绑定时拒绝）；已有 `registry_artifact` 由外键 `ON DELETE SET NULL` 仅置空 `artifact_registry_id` 并保留名称与地址快照，不阻断删除也不操作外部镜像。
  - 全链路不提供手动删除 `registry_artifact` 的接口、MCP 工具或前端按钮。
- **远端 `remote_digest` 采集（本机 & SSH Linux/Windows）**：
  - `pipelinerunport.ImagePublisher.PublishImage(ctx, input) (PublishImageResult, error)` 返回 `RemoteDigest string`。
  - 在共享 `PublishWithDocker` 中，向 `input.LogWriter` 实时写日志的同时捕获 `docker push` 输出，优先正则提取 `digest: (sha256:[0-9a-fA-F]{64})`；若未提取到，可在不阻断主流程前提下回退 `docker image inspect --format '{{json .RepoDigests}}'` 匹配 `<address>@sha256:...`；若仍不可得，允许 `RemoteDigest` 为空且推送仍判成功。
- **执行器分流与版本派生**：
  - `Executor.saveArtifacts`：
    - `file`、`command`、以及 `target == nil`（未绑定制品仓库）的 `docker_image` → 写入 `pipeline_run_output`。
    - `target != nil` 的 `docker_image` → 校验本地 `imageId`、按需从 `pipeline_run_output` 读取 `git_object_id` 解析 `source_commit_sha`、执行 `PublishImage`，成功后写入 `registry_artifact`。
  - `Executor.forkBuildVersion`：
    - 同时读取本次运行的 `registry_artifact` 与 `pipeline_run_output`（`collector='docker_image'`）匹配组件映射。
    - `applicationport.BuildVersionComponentUpdate.ArtifactId` 调整为 `*string`：命中 `registry_artifact` 时传 `&artifact.Id`；命中本地 `docker_image` 输出时传 `nil`（仍写入 `Image`、`ArtifactName`、`LocalImageSha256`、`SourceCommitSha` 快照）。

### 3. HTTP API、Proto 与 MCP 契约

- **HTTP 路由（严格遵循单数路径约定，直接切换，不留旧路由兼容层）**：
  - `GET /api/ci/artifact`：按当前项目（`project_id`）分页查询仓库制品，支持 `artifact_registry_id`、`repository_id`、`pipeline_id`、`image_name`、`search`（匹配 `image_name`、`tag`、`image_ref`、`name`、`stage_name`、`artifact_registry_name`）。
  - `GET /api/ci/artifact/:artifact_id`：按 `project_id` 读取单条仓库制品详情。
  - `GET /api/pipeline-run/:run_id/output`：读取指定运行的 `outputs`（`pipeline_run_output`）与 `artifacts`（该次运行产生的 `registry_artifact`）。
  - 移除旧 `GET /api/pipeline-run/artifact`、`GET /api/pipeline-run/artifact/:artifact_id` 与 `GET /api/pipeline-run/:run_id/artifact`。
- **Proto 定义**：
  - 更新 `proto/orbit/v1/pipeline_run/artifact.proto`（或拆分为清晰的 `ArtifactResp` / `PipelineRunOutputResp` / `PipelineRunOutputsResp`），运行 `task proto`、`task sqlc` 重新生成 Go 与 TypeScript 代码。
- **MCP 工具（`internal/api/mcp/orbit/`）**：
  - `orbit_list_artifacts`：仅返回仓库制品，新增 `artifact_registry_id`、`image_name` 筛选参数，输出完整仓库制品字段（含 `registry_host`、`registry_namespace`、`image_name`、`tag`、`remote_digest`、`pipeline_run_exists`）。
  - `orbit_get_artifact`：读取仓库制品详情。
  - `orbit_list_pipeline_run_artifacts`（或对齐更新输出结构）：返回本次运行的 `artifacts`（仓库制品）与 `outputs`（流水线运行输出），保证 AI 助手能同时查看运行期 `command`/`file`/本地镜像与推送后的仓库制品。

### 4. 前端导航、路由与视图（`web/src`）

- **导航与路由**：
  - `web/src/navigation.ts`：将 `artifacts` 从 `pipeline` 组移至 `code` 组并紧邻 `artifact-registries`（`仓库 / 制品仓库 / 制品 / 凭据`）。
  - `web/src/router/index.ts`：路由切换为 `/artifact` 与 `/artifact/:id`（同步 `getNavigationScope` 与所有 `<router-link>` / `router.push` / i18n 引用，不留 `/pipeline-run/artifact` 兼容别名）。
- **制品仓库详情页（`web/src/views/artifact_registry/ArtifactRegistryDetail.vue`）**：
  - 基本信息卡片下方新增「制品记录」`DetailInfoCard`，调用 `GET /api/ci/artifact`（传 `project_id` + `artifact_registry_id`），按当前激活项目隔离展示该仓库的制品记录，支持搜索（镜像名/Tag/地址）、分页、跳转制品详情/来源运行（`pipeline_run_exists` 为真时）/生成版本。
- **顶层制品页与详情页（`web/src/views/artifact/`，替换原 `web/src/views/pipeline_run/Artifact{Page,Detail}.vue`）**：
  - 列表页工具栏主筛选切换为「制品仓库」（新增或复用 `ArtifactRegistrySelect`）+「代码仓库」+ 搜索框（占位提示：镜像名/Tag/地址/仓库）；ID 列完整展示（不使用截断组件），展示制品仓库、镜像地址、阶段/名称、生成版本、创建时间；无删除入口。
  - 详情页分区展示「基本信息」（ID、名称、制品仓库链接或历史快照、镜像名、Tag、镜像引用、远端 Digest、本地镜像 SHA256、创建时间）、「构建来源」（流水线运行——`pipeline_run_exists` 为假时展示纯文本与「已删除」标识、流水线、构建阶段、代码仓库、源码提交 SHA）、「版本关联」（应用、来源版本、生成版本、版本组件）；无删除入口。
- **运行详情页（`web/src/views/pipeline_run/PipelineRunDetail.vue`）**：
  - 调用 `GET /api/pipeline-run/:run_id/output`，分区展示「仓库制品」（本次推送产生的仓库制品，可跳转 `/artifact/:id` 与 `/artifact-registry/:id`）与「运行输出」（`command`/`file`/仅本地 `docker_image`），保留搜索过滤。
- **界面规范约束**：使用共享组件与现有样式、时间统一经 `web/src/utils/time.ts`、表格 ID 列完整展示、仅代码/命令/日志/终端内容使用 12px。

## Implementation steps / 实施步骤

1. **`T01`（后端迁移、契约与仓储层）**：完成三库迁移 `000066`、Schema、SQLC、Proto 生成、领域 Model 与 SQLC 仓储实现，并验证 SQLite 迁移往返与仓储单测。
2. **`T02`（后端执行、生命周期、HTTP 与 MCP）**与 **`T03`（前端导航与视图改造）**：依赖 `T01` 完成后并行实施（若由单一 `开发` 成员执行，则按 `T02 → T03` 串行推进）。
3. **`T04`（集成复核与全量验证）**：依赖 `T02`、`T03` 全部接受后执行独立审查与全量质量门禁，输出 `docs/verification/20261215-registry-based-artifacts.md`。

## Tasks and coordination / 子任务与协调

- 方案修订、权威协调根与主责：修订 1；权威协调根 `d:/sourcecodes/mywork/pomelo-orbit`；主责 `产品（0SHJHJK1M03YQ）`（频道 `0SGBMEFXR02HR`）。
- 阶段授权：用户消息 `seq: 9` 确认意图与任务拆分，`seq: 11` 授权主责（`产品`，`0SHJHJK1M03YQ`）全程统筹、按需拉起 `antigravity + gemini-4-neon`（`high`）成员推进开发并完成验收。
- 频道任务映射：频道 `0SGBMEFXR02HR` 任务 `T1`–`T4` 已全部验收完成（`done`）。

| ID | 任务文档 | 直接前置任务与版本要求 | 预期交付与验收归属 |
| --- | --- | --- | --- |
| T01 | [后端迁移与共享契约](../task/20261215-registry-based-artifacts/T01-backend-migration-contract.md) | 无（基线 `e4e13827`） | `000066` 三库迁移、Schema/SQLC/Proto 生成、Model 与仓储层（`A01`） |
| T02 | [后端执行、生命周期与接口](../task/20261215-registry-based-artifacts/T02-backend-execution-lifecycle-api.md) | `T01` accepted（迁移、SQLC/Proto 与仓储可用） | 远端 digest 采集、执行分流、本地镜像版本派生、删 Run 保制品、HTTP 与 MCP（`A02`、`A03`、后端 `A04`） |
| T03 | [前端导航与制品视图改造](../task/20261215-registry-based-artifacts/T03-frontend-registry-artifacts-ui.md) | `T01` accepted（消费生成的 TS Proto 与 API 契约） | 导航移位、仓库详情制品区、顶层制品页/详情、运行详情输出区与轻量单测（前端 `A03`、`A04`） |
| T04 | [集成复核与质量验证](../task/20261215-registry-based-artifacts/T04-integration-review-verification.md) | `T02`、`T03` accepted | 完整 diff 审查、全量质量门禁与验证报告（`A05`） |

| ID | 执行状态 | 执行者 | 分配编号 | 工作基线或交付位置 | 审查结论或阻塞 |
| --- | --- | --- | --- | --- | --- |
| T01 | accepted | `开发（0SHJKGNS403QV）` | `T01-r1-20261215-1133` | 基线 `e4e13827` + 共享工作区 diff | 主责核对三库 `000066` 迁移、SQLC/Proto/仓储与连带 `project`/`application` 修复并复跑定向 `go test -count=1` 全过，接受 `A01` |
| T02 | accepted | `开发（0SHJKGNS403QV）` | `T02-r1-20261215-1148` | `e4e13827` + `T01`/`T02` 共享工作区 diff | 主责审查远端 digest 采集、执行分流、本地派生、HTTP 路由与 MCP 真实 diff 并复跑全量 Go 测试通过，接受 `A02`/`A03`/后端 `A04` |
| T03 | accepted | `前端开发（0SHJT8S2800B6）` | `T03-r1-20261215-1148` | `e4e13827` + `T01`/`T03` 共享工作区 diff | 主责审查 `web/src` 真实 diff 并独立复跑 `vue-tsc` 与 Vitest（59 文件 / 255 用例）全过，接受前端 `A03`/`A04` |
| T04 | accepted | `产品（0SHJHJK1M03YQ）` | `T04-r1-20261215-1202` | `e4e13827` + 全量合流共享工作区 | `task check`、`task test`、`go test -count=1 ./cmd/... ./internal/... ./sql` 与 `git diff --check` 全过；详见 [验证报告](../verification/20261215-registry-based-artifacts.md) |

- 集成顺序与责任：`T01` 独占迁移、Schema、Proto 与生成文件；`T02` 仅改 Go 后端非生成业务代码与后端测试；`T03` 仅改 `web/src` 非生成文件与前端轻量单测，与 `T02` 写入零重叠。主责负责每阶段审查 diff 并放行下一批；`T01` 验收后派发 `T02` 并已拉起 `前端开发`（`antigravity + gemini-4-neon + high`）并行推进 `T03`。
- 分配历史：
  - 2026-12-15 11:33，派发 `T01`（频道 `T1`，`T01-r1-20261215-1133`）至 `开发（0SHJKGNS403QV）`，授权依据 `seq: 11`。
  - 2026-12-15 11:48，接受 `T01`，并行派发 `T02`（频道 `T2`，`T02-r1-20261215-1148`）至 `开发（0SHJKGNS403QV）` 与 `T03`（频道 `T3`，`T03-r1-20261215-1148`）至 `前端开发（0SHJT8S2800B6）`，授权依据 `seq: 11`。
  - 2026-12-15 12:02，接受 `T03` 与 `T02`，由主责 `产品（0SHJHJK1M03YQ）` 执行 `T04`（频道 `T4`，`T04-r1-20261215-1202`）集成复核、全量质量门禁与验证报告收口。

## Checks and review / 检查与审查记录

- 质量门禁：
  - 后端：`task check`、`go test -count=1 ./cmd/... ./internal/... ./sql`
  - 前端（`web/`）：`corepack pnpm lint:fix`、`corepack pnpm typecheck`
  - 全量单测：`task test`、`git diff --check`
- 约束复核：不新增耗时集成测试或专门并发/竞态测试，前端仅保留轻量单测；未经用户要求不启动/停止/重启开发服务器。
