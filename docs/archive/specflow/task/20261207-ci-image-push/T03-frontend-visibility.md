# Task / 子任务 T03：frontend-visibility

最后修改时间: 2026-12-07 11:40:23

## Review status / 审查状态

Accepted（随总计划接受，等待 T01 accepted 后派发）

## Parent and scope / 父任务与范围

- 总意图与权威总计划：[意图](../../intent/20261207-ci-image-push.md)、[总计划](../../plan/20261207-ci-image-push.md)，任务 `T03`，方案修订 1。
- 交付与验收：交付 `A03`——将「镜像输出归档」移出「编辑阶段」弹窗、改为应用流水线页独立的「镜像推送」卡片，并补齐运行记录页与制品页的全链路可视化。
- 工作范围与直接依赖：直接前置 `T01` accepted（消费 `web/src/gen/proto/orbit/v1/{pipeline/pipeline_stage,pipeline_run/pipeline_run,pipeline_run/artifact}.ts`）。可写文件仅限 `web/src/` 非生成文件：
  - `web/src/views/pipeline/{PipelineDetail.vue,archiveBindings.ts,archiveBindings.test.ts}`
  - `web/src/views/pipeline_run/{PipelineRunDetail.vue,ArtifactPage.vue,ArtifactDetail.vue}`
  - 如需抽取纯辅助函数与轻量单测，放在对应视图同目录（遵循前端测试边界，不做 UI 组件/集成测试）
  - 禁止修改 `web/src/gen/**`、后端代码及 `scripts/merge_orbit_databases.{md,py}`。
- 技术方案与检查：
  1. `PipelineDetail.vue`：
     - 从「编辑阶段」弹窗彻底移除 `archiveDraft` / 「镜像输出归档」fieldset，保持所有阶段编辑弹窗完全一致（仅排序、名称、说明、依赖阶段）。
     - 在应用流水线详情页（`!isTemplate` 且存在 `docker_image` 输出时）新增独立的「镜像推送」`DetailInfoCard`：表格列包含 `构建阶段 | 制品名 | 制品仓库 | 目标镜像名 | 推送地址 | 操作（配置/清除）`，直观呈现多阶段各自绑定不同仓库（如 Stage A → 仓库 X、Stage B → 仓库 Y）。
     - 「配置」打开简洁弹窗：选择制品仓库、填写目标镜像名，实时展示目标推送地址预览（`<lowercase(host)>/[<namespace>/]<image_name>:run-<runId>`）；保存或清除时构造该所属阶段完整的 `archive_bindings.items` 调用现有 `pipelineApi.updateStageNode`。
  2. `PipelineRunDetail.vue`：
     - 阶段列表新增「制品推送」列，按 `stage.id` 匹配 `run.archive_targets` 展示冻结的仓库名与完整推送地址（含实际 `run-<runId>`）。
     - 底部「制品」表新增「输出」列：`docker_image` 展示 `image_ref`，`file` 展示 `location`，`command` 展示 `value`。
  3. `ArtifactPage.vue` 与 `ArtifactDetail.vue`：
     - `ArtifactPage.vue` 列表增加输出/镜像地址摘要展示（ID 列保持完整展示不截断，遵循项目表格规范）。
     - `ArtifactDetail.vue` 的「镜像与源码」卡片增加「制品仓库」字段：存在 `artifact_registry_id` 时渲染指向 `/artifact-registry/:id` 的链接并显示 `artifact_registry_name`，仅有名称快照时纯文本显示，未推送时显示「仅本地」。
  4. 遵循 `AGENTS.md` 文字与组件规范（非代码/日志文本不使用 12px，使用共享组件），在 `web/` 运行 `corepack pnpm lint:fix`、`corepack pnpm typecheck` 及轻量单测。

## Handoff and reception / 交接与接收

- 分配与授权：分配编号 `T03-r1-20261207-1107`，执行者 `前端开发（0SEZZAN0W02NZ）`，授权依据 `seq: 13`。
- 工作区、基线和前置版本：`D:/SourceCodes/mywork/pomelo-orbit`，基线 `72b9e95c` + `T01` accepted 共享工作区 diff（含生成 TS 类型）。
- 回报位置与渠道：写入本文进展与交付节并在频道 `0SEZCP96M03Q4` 回报主责。
- 接收记录：已核对频道任务 `T4`、分配编号、基线及 T01 生成契约，频道任务已更新为 `in_progress`。

## Progress and submission / 进展与交付

- T03 实施完成，待主责验收。交付位于 `72b9e95c` + T01 契约的共享工作区 diff。
- 阶段弹窗恢复通用表单。流水线详情的「镜像推送」卡片支持逐制品配置、清除和实时预览。保存复用现有 TS 方法 `pipelineApi.updateStage`，提交该阶段的完整绑定集合。
- 运行详情按阶段显示冻结仓库与实际 tag，并在制品表展示收集器输出。制品列表保留完整 ID，制品详情展示仓库链接、历史名称或「仅本地」。
- `archiveBindings.test.ts` 和 `artifactOutput.test.ts` 覆盖首次绑定、替换、清除、镜像名校验、地址格式和三类输出，共 11 项轻量单测。
- `web/` 下 `corepack pnpm lint:fix`、`corepack pnpm typecheck`、`corepack pnpm test --reporter=default --silent=false --no-color` 均通过。全量 50 个测试文件、215 项单测通过，执行日志无警告。改动文件 Prettier 检查及根目录 `git diff --check -- web/src` 通过。
- 本次验收证据覆盖静态检查和轻量单测，浏览器交互尚未联调。

## Rework / 返工记录

- 依据频道消息 `seq: 31` 的审查和 `seq: 33` 的分配，T03 返工已完成，待主责复核。交付位于同一共享工作区 diff。
- `archiveImageRef` 统一将主机名转为小写、将 `index.docker.io` 映射为 `docker.io`，并为 Docker Hub 的单段镜像路径补齐 `library/`。新增 4 项轻量单测覆盖别名、单段路径和显式命名空间。
- 镜像配置弹窗在打开和关闭时推进请求序号，旧仓库列表响应无法覆盖重开后的状态。保存失败在弹窗内提示，列表行清除失败仍使用 Toast。
- 旧运行缺少冻结仓库名称时显示仓库 ID。两张制品表的空输出使用普通字号。
- `web/` 下 `corepack pnpm lint:fix`、`corepack pnpm typecheck`、`corepack pnpm test --reporter=default --silent=false --no-color` 均通过。50 个测试文件、219 项单测通过，日志无警告。Prettier 检查及根目录 `git diff --check -- web/src` 通过。
