# Task / 子任务 T03：前端镜像制品统一展示、筛选联动与轻量单测

最后修改时间: 2026-12-16 13:01:00

## Review status / 审查状态

Accepted（已获频道 `0SHXCV9H8036B` `seq: 5` 授权，`T01` 已验收并正式派发）

## Parent and scope / 父任务与范围

- 总意图与权威总计划：
  - 总意图：[docs/intent/20261216-local-image-artifacts.md](../../intent/20261216-local-image-artifacts.md)
  - 权威总计划：[docs/plan/20261216-local-image-artifacts.md](../../plan/20261216-local-image-artifacts.md)（任务 ID：`T03`，方案修订：`r1`）
- 交付与验收：交付前端镜像制品统一列表与存储类型/仓库联动筛选、三态展示（本地镜像 / 现存仓库 / 已删除仓库）、制品详情与流水线运行详情适配、文案/i18n 更新及轻量单元测试；覆盖意图验收项 `A03`（前端调用侧）、`A04`。
- 工作范围与直接依赖：
  - **直接前置**：`T01`（`accepted`，消费 `T01` 生成的 `web/src/gen/proto/orbit/v1/pipeline_run/artifact.ts` 中 `ArtifactResp.storage_type`）。
  - **可写文件**：
    - `web/src/api/artifact/artifact.ts`
    - `web/src/api/artifact/artifact.test.ts`
    - `web/src/components/artifact_registry/ArtifactRegistrySelect.vue`
    - `web/src/views/artifact/ArtifactPage.vue`
    - `web/src/views/artifact/ArtifactDetail.vue`
    - `web/src/views/artifact/` 下可抽离的纯前端展示/筛选辅助模块及其轻量单测（如 `artifactFilter.ts` / `artifactFilter.test.ts`）
    - `web/src/views/pipeline_run/PipelineRunDetail.vue`
    - `web/src/views/pipeline_run/artifactOutput.ts`
    - `web/src/views/pipeline_run/artifactOutput.test.ts`
    - `web/src/i18n/locales/zh-CN.ts`
    - `web/src/i18n/locales/en-US.ts`
    - 本文档的「接收记录」与「Progress and submission / 进展与交付」章节
  - **严禁修改**：`web/src/gen/`（由 `T01` 生成）、所有 Go/SQL/Proto/后端文档文件（与 `T02` 严格零写入重叠）；不执行 `git commit` / `git push`。
- 技术方案与检查：
  1. **遵循项目前端约定（`AGENTS.md`）**：
     - 复用共享组件与现有样式，不散落底层 Reka primitives。
     - 表格 ID 列完整展示，不使用截断组件。
     - 代码/命令/日志/终端使用 12px，其他文字不使用 12px。
     - 时间展示继续使用 `web/src/utils/time.ts` / `AppTableTime`。
     - 仅编写轻量单测，不做集成、端到端、并发或整页串联测试；清理已移除的 `docker_image` 作为 `pipeline_run_output` 的旧断言。
  2. **API 契约（`web/src/api/artifact/artifact.ts`）**：
     - `ArtifactListParams` 新增 `storage_type?: 'registry' | 'local'`；更新 `artifact.test.ts` 覆盖 `storage_type` 透传。
  3. **仓库选择器禁用支持（`web/src/components/artifact_registry/ArtifactRegistrySelect.vue`）**：
     - 新增可选 `disabled?: boolean` prop（默认 `false`）并透传给内部 `ComboboxSelect`。
  4. **三态展示规则（`ArtifactPage.vue`、`ArtifactDetail.vue`、`PipelineRunDetail.vue` 三处严格一致）**：
     - 当 `artifact.storage_type === 'local'`：显示 `<AppBadge>本地镜像</AppBadge>`（**绝不可显示「已删除」**）。
     - 当 `artifact.storage_type === 'registry' && artifact.artifact_registry_id`：显示指向 `/artifact-registry/${artifact.artifact_registry_id}` 的链接（`artifact.artifact_registry_name`）。
     - 当 `artifact.storage_type === 'registry' && !artifact.artifact_registry_id`：显示 `artifact.artifact_registry_name` 快照 + `<AppBadge>已删除</AppBadge>`。
  5. **顶层制品页（`ArtifactPage.vue`）**：
     - 默认展示全部镜像制品（远程 + 本地，不传 `storage_type`）。
     - 工具栏新增 `SelectControl` 存储类型筛选（选项：`远程仓库 (registry)`、`本地镜像 (local)`，placeholder 如「筛选存储类型」或包含明确可清空的全部态，符合项目其他页 `SelectControl` 习惯）。
     - 筛选联动：
       - 选择 `local` 时自动清空 `query.artifact_registry_id = ''` 并禁用 `ArtifactRegistrySelect`。
       - 选择具体制品仓库时若当前 `storage_type === 'local'` 则重置为 `''`（清空本地筛选）。
       - 切换项目时同步重置 `storage_type = ''`。
     - 空态文案更新为「暂无镜像制品记录」；表头列语义清晰（如「存储位置」或保留「制品仓库」并清晰区分本地镜像徽标与仓库名，请保持与 `ArtifactDetail.vue`、`PipelineRunDetail.vue` 一致）。
  6. **制品详情页（`ArtifactDetail.vue`）**：
     - 应用三态展示规则；
     - `Tag` 为空字符串时显示 `—`（`artifact.tag || '—'`）；
     - 远端 Digest 已有 `v-if="artifact.remote_digest"` 保护，本地镜像不渲染空行。
  7. **流水线运行详情页（`PipelineRunDetail.vue`、`artifactOutput.ts`、i18n）**：
     - i18n：`zh-CN.ts` 与 `en-US.ts` 中 `pipelineRun.registryArtifacts`（或统一卡片文案）更新为「镜像制品」/ `Image Artifacts`（核对无其他处误用）。
     - `PipelineRunDetail.vue`：运行制品表格应用三态展示规则；运行输出表格 `app-code-content` 不再判断 `output.collector !== 'docker_image'`。
     - `artifactOutput.ts`：收敛 `artifactOutput()` 仅处理 `file` 与 `command`；`filterRunArtifacts` 兼容搜索本地镜像（含支持命中「本地镜像」或原有镜像名/Tag/地址/阶段/名称）；更新 `artifactOutput.test.ts`（补齐 `storage_type` 字段、新增本地镜像用例、移除已淘汰的 `docker_image` 作为运行输出的测试断言）。
     - 抽离纯函数（如筛选联动状态迁移或存储展示态判断）并补轻量单测覆盖三种状态与联动规则。
  - **检查入口**：
    - `cd web && corepack pnpm lint:fix`
    - `cd web && corepack pnpm typecheck`
    - `cd web && corepack pnpm test`

## Handoff and reception / 交接与接收

- 分配与授权：权威登记见 [docs/plan/20261216-local-image-artifacts.md](../../plan/20261216-local-image-artifacts.md)；分配编号 `T03-r1-20261216-1301`；执行者 `前端开发（0SHXMMQ1G02YJ）`；授权依据为频道 `0SHXCV9H8036B` 用户消息 `seq: 5`。
- 工作区、基线和前置版本：工作区 `d:/sourcecodes/mywork/pomelo-orbit-1216`，分支 `conflua/1216`（基线 `a6497946` + 已验收的 `T01-r1-20261216-1255` 产物，含已生成的 `web/src/gen/proto/orbit/v1/pipeline_run/artifact.ts`）。
- 回报位置与渠道：执行者仅回填本文档「接收记录」与「Progress and submission / 进展与交付」章节；开始前更新频道任务 `0SHXK132R01RJ` 状态为 `in_progress`，完成后在频道 `0SHXCV9H8036B` 通过 `message_publish` `@产品（0SHXCXVQM00W5）` 汇报结果。
- 接收记录：2026-12-16 13:02 由 `前端开发（0SHXMMQ1G02YJ）` 接收分配编号 `T03-r1-20261216-1301`，已核对工作区 `d:/sourcecodes/mywork/pomelo-orbit-1216`（分支 `conflua/1216`）、总计划 `r1` 及写入边界，并将频道任务 `0SHXK132R01RJ` 更新为 `in_progress`。

## Progress and submission / 进展与交付

- 进展与阻塞：已完成 `T03` 全部前端改造、轻量单测更新与验证，无阻塞，等待主责验收。
- 交付：
  - API 契约与单测：
    - `web/src/api/artifact/artifact.ts`：新增 `ArtifactStorageType = 'registry' | 'local'` 并在 `ArtifactListParams` 新增 `storage_type?: ArtifactStorageType`。
    - `web/src/api/artifact/artifact.test.ts`：覆盖 `storage_type: 'registry'` 与 `'local'` 参数透传。
  - 组件与纯逻辑模块：
    - `web/src/components/artifact_registry/ArtifactRegistrySelect.vue`：新增可选 `disabled?: boolean`（默认 `false`）并透传至 `ComboboxSelect`。
    - `web/src/views/artifact/artifactFilter.ts`（新增）：抽离三态展示解析 `resolveArtifactStorageDisplay` 及筛选联动纯函数（`ARTIFACT_STORAGE_TYPE_OPTIONS`、`createDefaultArtifactFilter`、`isRegistryFilterDisabled`、`applyStorageTypeFilter`、`applyRegistryFilter`、`toArtifactListFilterParams`）。
    - `web/src/views/artifact/artifactFilter.test.ts`（新增）：轻量单测覆盖三态展示规则（本地镜像 / 现存仓库 / 已删除仓库）与存储类型/制品仓库筛选联动。
  - 三处视图三态展示与交互改造（列标题/字段统一为「存储位置」）：
    - `web/src/views/artifact/ArtifactPage.vue`：默认查询全部镜像制品；新增 `SelectControl` 存储类型筛选并与 `ArtifactRegistrySelect` 联动（选 `local` 清空并禁用仓库选择，选具体仓库重置 `local`，切项目重置）；应用三态展示；空态文案改为「暂无镜像制品记录」；表格 ID 列完整展示不截断。
    - `web/src/views/artifact/ArtifactDetail.vue`：应用三态展示（本地镜像显示 `<AppBadge>本地镜像</AppBadge>` 不误标「已删除」）；空 `tag` 显示 `—`；保留 `v-if="artifact.remote_digest"` 不渲染空行。
    - `web/src/views/pipeline_run/PipelineRunDetail.vue`：运行制品表应用三态展示；运行输出表移除 `output.collector !== 'docker_image'` 判断。
  - 运行输出辅助与 i18n：
    - `web/src/views/pipeline_run/artifactOutput.ts`：`artifactOutput()` 收敛为仅处理 `file` 与 `command`；`filterRunArtifacts()` 支持按本地镜像（「本地镜像」/`local`）及镜像/Tag/仓库/阶段/名称筛选。
    - `web/src/views/pipeline_run/artifactOutput.test.ts`：补齐 `storage_type`、新增本地镜像用例、移除已淘汰的 `docker_image` 作为运行输出的断言。
    - `web/src/i18n/locales/zh-CN.ts`、`web/src/i18n/locales/en-US.ts`：`pipelineRun.registryArtifacts` 更新为「镜像制品」/ `Image Artifacts`。
- 版本和证据：
  - 工作区：`d:/sourcecodes/mywork/pomelo-orbit-1216`，分支 `conflua/1216`（基于 `a6497946` + 已验收 `T01` 工作区产物，未执行 `git commit`/`git push`，未触碰 `web/src/gen/` 或任何 Go/SQL/Proto/后端文件）。
  - 变更范围：修改 10 个既有前端文件 + 新增 2 个文件（`artifactFilter.ts`、`artifactFilter.test.ts`）+ 回填本任务文档。
- 检查和验收：
  - `cd web && corepack pnpm format`：通过（`All matched files use Prettier code style!`）。
  - `cd web && corepack pnpm lint:fix`：通过（`eslint src --fix --fix-type=problem --cache`，exit 0）。
  - `cd web && corepack pnpm typecheck`：通过（`vue-tsc --noEmit`，exit 0）。
  - `cd web && corepack pnpm test --reporter=default --silent=false --no-color`：通过（`66 passed (66)` test files，`279 passed (279)` tests，零警告）。
  - `git diff --check -- web/src/api web/src/components web/src/i18n web/src/views`：通过（exit 0）。
- 风险与未完成项：无未完成项；待主责 `产品` 验收后进入 `T04` 跨端联调复核与全量门禁。
