# Task / 子任务 T03：frontend-registry-artifacts-ui

最后修改时间: 2026-12-15 11:56:00

## Review status / 审查状态

Accepted（已派发 `T03-r1-20261215-1148` 给 `前端开发（0SHJT8S2800B6）`，授权 `seq: 11`）

## Parent and scope / 父任务与范围

- 总意图与权威总计划：[意图](../../intent/20261215-registry-based-artifacts.md)、[总计划](../../plan/20261215-registry-based-artifacts.md)，任务 `T03`，方案修订 1。
- 交付与验收：交付前端 `A03`、`A04`——侧边栏导航移位、路由归位、制品仓库详情内按当前项目隔离的制品列表、顶层仓库制品列表/详情页、运行详情「仓库制品 + 运行输出」分区及轻量单测。
- 工作范围与直接依赖：直接前置 `T01` accepted（消费生成的 TS Proto 类型与定稿 HTTP API 契约），与 `T02` 文件写入零重叠。可写文件：
  - `web/src/navigation.ts`、`web/src/router/index.ts`、`web/src/router/index.test.ts`
  - `web/src/i18n/locales/{zh-CN,en-US}.ts`
  - `web/src/api/`（制品与运行输出 API 模块）
  - `web/src/components/artifact_registry/`（如抽取复用的 `ArtifactRegistrySelect.vue`）
  - `web/src/views/artifact_registry/ArtifactRegistryDetail.vue`
  - `web/src/views/artifact/`（或迁移替换原 `web/src/views/pipeline_run/Artifact{Page,Detail}.vue` 与 `artifactOutput.ts`）
  - `web/src/views/pipeline_run/PipelineRunDetail.vue`
  - 对应轻量单测（纯函数/路由/API 映射单测，不做耗时或整页 UI 测试）
  - 禁止改动 Go 后端文件、`sql/`、`proto/` 与 `web/src/gen/**`。
- 技术方案与检查：
  1. **导航与路由归位**：
     - `web/src/navigation.ts` 将 `artifacts` 从 `pipeline` 组移至 `code` 组，紧邻 `artifact-registries`（`仓库 / 制品仓库 / 制品 / 凭据`）。
     - `web/src/router/index.ts` 路由改为 `/artifact` 与 `/artifact/:id`（同步 `getNavigationScope` 与全仓跳转链接，直接切换不留旧 `/pipeline-run/artifact` 兼容别名）。
  2. **API 封装**：
     - 切换制品查询 API 至 `GET /api/ci/artifact`（支持 `artifact_registry_id`、`repository_id`、`pipeline_id`、`image_name`、`search`）与 `GET /api/ci/artifact/:id`。
     - 新增运行输出查询至 `GET /api/pipeline-run/:run_id/output`（返回 `outputs` 与 `artifacts`）。
  3. **制品仓库详情页（`ArtifactRegistryDetail.vue`）**：
     - 基本信息卡片下方新增「制品记录」卡片，按当前激活项目（`projectStore.activeProjectId`）与当前 `registry.id` 查询；支持搜索（镜像名/Tag/地址）与分页；表格 ID 列完整展示（不截断），展示镜像名/Tag（或完整地址）、名称/阶段、来源运行（`pipeline_run_exists` 为真时链接，否则文本标注已删除）、生成版本与创建时间；切换项目或仓库 ID 时重置筛选并防止竞态覆盖。
  4. **顶层制品页与详情页**：
     - 列表页工具栏提供「制品仓库」筛选 +「代码仓库」筛选 + 搜索框；列包含完整 ID、制品仓库（`artifact_registry_id` 存在时跳转，否则展示历史仓库名快照）、镜像地址、构建阶段/名称、生成版本、创建时间；不提供删除入口。
     - 详情页展示「基本信息」（ID、名称、制品仓库链接或快照、镜像名、Tag、完整镜像引用、远端 Digest（如有）、本地镜像 SHA256、创建时间）、「构建来源」（流水线运行——已删除时降级纯文本不给死链、流水线、构建阶段、代码仓库、源码提交 SHA）、「版本关联」（应用、来源版本、生成版本、版本组件）；不提供删除入口。
  5. **运行详情页（`PipelineRunDetail.vue`）**：
     - 展示本次运行的「仓库制品」卡片（存在已推送制品时链接至 `/artifact/:id` 与 `/artifact-registry/:id`）与「运行输出」卡片（承载 `command`、`file` 与未推送本地 `docker_image`，展示收集器、阶段、名称、输出值与创建时间）。
  6. **前端规范与检查**：复用共享控件（不散落底层 Reka primitives），时间用 `web/src/utils/time.ts`，非代码/日志/命令文本不使用 12px；运行 `corepack pnpm lint:fix`、`corepack pnpm typecheck` 与前端轻量单测。

## Handoff and reception / 交接与接收

- 分配与授权：分配编号 `T03-r1-20261215-1148`，频道任务 `T3`（`0SHJPEWVG019W`），执行者 `前端开发（0SHJT8S2800B6）`，授权依据 `seq: 11`。
- 工作区、基线和前置版本：`d:/sourcecodes/mywork/pomelo-orbit`，依赖 `T01` accepted 交付基线。
- 回报位置与渠道：写入本文「进展与交付」节并在频道 `0SGBMEFXR02HR` 回报主责。
- 接收记录：2026-12-15 11:48，`前端开发（0SHJT8S2800B6）` 接收分配 `T03-r1-20261215-1148`（频道任务 `T3` 已设为 `in_progress`），基于 `e4e13827` + `T01` accepted 共享工作区实施。

## Progress and submission / 进展与交付

- 进展与阻塞：已完成全部 `T03` 开发与本地验证，无阻塞，提请主责审查验收。
- 交付：
  - **导航与路由归位**：
    - `web/src/navigation.ts`：将 `artifacts` 移至 `code` 组并紧邻 `artifact-registries`（顺序：`仓库 / 制品仓库 / 制品 / 凭据`），路径更新为 `/artifact`，并在 `getNavigationScope` 中归入 `pipeline` 域。
    - `web/src/router/index.ts`：路由直接切换为 `/artifact`（`Artifacts`）与 `/artifact/:id`（`ArtifactDetail`），不保留旧 `/pipeline-run/artifact` 兼容别名。
  - **API 封装**：
    - 新增 `web/src/api/artifact/artifact.ts`（删除旧 `web/src/api/pipeline_run/artifact.ts`），对接 `GET /api/ci/artifact`（支持 `project_id`、`artifact_registry_id`、`repository_id`、`pipeline_id`、`image_name`、`search`、`page`、`per_page`）与 `GET /api/ci/artifact/:id`。
    - 更新 `web/src/api/pipeline_run/pipeline_run.ts`，将 `listArtifacts` 切换为 `listOutputs`，对接 `GET /api/pipeline-run/:run_id/output`（返回 `PipelineRunOutputsResp`）。
  - **制品仓库选择与详情页**：
    - 新增复用组件 `web/src/components/artifact_registry/ArtifactRegistrySelect.vue`（基于共享 `ComboboxSelect`）。
    - 更新 `web/src/views/artifact_registry/ArtifactRegistryDetail.vue`：基本信息卡片下方新增「制品记录」`DetailInfoCard`，按当前激活项目与 `registry.id` 隔离分页查询并支持镜像名/Tag/地址搜索；完整展示 ID 列、镜像地址、阶段/名称、来源运行（仅 `pipeline_run_exists` 为真时链接，否则纯文本 + `已删除` 标识）、生成版本与创建时间；切换项目或仓库 ID 时重置筛选并防止请求竞态覆盖；无删除入口。
  - **顶层制品列表与详情页**：
    - 新增 `web/src/views/artifact/ArtifactPage.vue` 与 `web/src/views/artifact/ArtifactDetail.vue`（移除旧 `web/src/views/pipeline_run/Artifact{Page,Detail}.vue`）。
    - 列表页工具栏主筛选为「制品仓库」+「代码仓库」+ 搜索框；表格 ID 列完整展示，展示制品仓库（在用时链接，已删时展示快照名 + `已删除` 标识）、镜像地址、阶段/名称、生成版本与创建时间；无删除入口、无散落底层 Reka primitives。
    - 详情页分区展示「基本信息」（ID、名称、制品仓库链接或快照、镜像名、Tag、镜像引用、远端 Digest（如有）、本地镜像 SHA256、创建时间）、「构建来源」（流水线运行——已删时纯文本 + `已删除` 标识不给死链、流水线、构建阶段、代码仓库、源码提交 SHA）、「版本关联」（应用、来源版本、生成版本、版本组件）；无删除入口。
  - **流水线运行详情与国际化**：
    - 更新 `web/src/views/pipeline_run/PipelineRunDetail.vue` 与 `web/src/views/pipeline_run/artifactOutput.ts`：调用 `GET /api/pipeline-run/:run_id/output`，分区展示「仓库制品」（带 `/artifact/:id` 与 `/artifact-registry/:id` 链接、完整 ID 列）与「运行输出」（`command`/`file`/仅本地 `docker_image`），保留搜索过滤。
    - 同步更新 `web/src/i18n/locales/zh-CN.ts` 与 `web/src/i18n/locales/en-US.ts`。
  - **轻量单测（纯函数/路由/导航/API）**：
    - 更新 `web/src/navigation.test.ts`、`web/src/router/index.test.ts`、`web/src/views/pipeline_run/artifactOutput.test.ts`；新增 `web/src/api/artifact/artifact.test.ts`、`web/src/api/pipeline_run/pipeline_run.test.ts`。
- 版本和证据：
  - 工作目录：`d:/sourcecodes/mywork/pomelo-orbit`（基于 `e4e13827` + `T01` accepted 共享工作区，未改动 Go 后端、`sql/`、`proto/`、`web/src/gen/**` 与 `docs/intent/20261215-cd-registry-pull-auth.md`）。
  - 变更范围全在 `web/src/` 非生成文件及本任务文档内，与 `T02` 文件零重叠。
- 检查和验收：
  - `web/` 下 `corepack pnpm format`：通过（All matched files use Prettier code style）。
  - `web/` 下 `corepack pnpm lint:fix`：通过（exit code 0）。
  - `web/` 下 `corepack pnpm typecheck`：通过（exit code 0）。
  - `web/` 下 `corepack pnpm test --reporter=default --silent=false --no-color`：59 个测试文件、255 个测试用例全部通过，零警告。
  - 根目录 `git diff --check`：通过（无空白或行尾错误）。
- 风险与未完成项：
  - 未启动开发服务器进行前后端联调；实际与后端 `GET /api/ci/artifact`、`GET /api/ci/artifact/:id`、`GET /api/pipeline-run/:run_id/output` 的联调及全量门禁留待 `T02` 交付后在 `T04` 统一复核。
