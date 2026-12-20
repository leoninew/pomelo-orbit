# Task / 子任务 T06：前端架构与熵减收口（P1-3）

最后修改时间: 2026-12-16 15:31:00

## Review status / 审查状态

Accepted（已获频道 `0SHXCV9H8036B` `seq: 29`、`seq: 31` 授权在主目录 `D:/SourceCodes/mywork/pomelo-orbit` 分支 `feat/local-image-artifacts` 实施）

## Parent and scope / 父任务与范围

- 总意图与权威总计划：
  - 总意图：[docs/intent/20261216-local-image-artifacts.md](../../intent/20261216-local-image-artifacts.md)
  - 权威总计划：[docs/plan/20261216-local-image-artifacts.md](../../plan/20261216-local-image-artifacts.md)（任务 ID：`T06`，方案修订：`r2`）
- 交付与验收：在主目录 `D:/SourceCodes/mywork/pomelo-orbit` 完成 P1-3 前端熵减——抽离共享制品展示组件消除 6 处重复模板与跨视图逆向耦合，清理纯转发 helper，统一 `imageArtifacts` i18n key 并保持轻量单测零警告全通过。
- 工作范围与直接依赖：
  - **工作目录（务必核对）**：`D:/SourceCodes/mywork/pomelo-orbit`（分支 `feat/local-image-artifacts`，基线 `ef141e88`）。**严禁修改 `D:/SourceCodes/mywork/pomelo-orbit-1216`！**
  - **可写文件（均相对 `D:/SourceCodes/mywork/pomelo-orbit`）**：
    - `web/src/components/artifact/artifactStorage.ts`（新增，承载纯展示态解析 `resolveArtifactStorageDisplay` 及类型）
    - `web/src/components/artifact/artifactStorage.test.ts`（新增，迁移三态展示轻量单测）
    - `web/src/components/artifact/ArtifactStorageDisplay.vue`（新增，统一三态存储位置展示组件）
    - `web/src/components/artifact/ArtifactPipelineRunLink.vue`（新增，统一来源流水线记录链接/已删除徽标展示组件）
    - `web/src/views/artifact/artifactFilter.ts`
    - `web/src/views/artifact/artifactFilter.test.ts`
    - `web/src/views/artifact/ArtifactPage.vue`
    - `web/src/views/artifact/ArtifactDetail.vue`
    - `web/src/views/artifact_registry/ArtifactRegistryDetail.vue`
    - `web/src/views/pipeline_run/PipelineRunDetail.vue`
    - `web/src/i18n/locales/zh-CN.ts`
    - `web/src/i18n/locales/en-US.ts`
    - 本文档的「接收记录」与「Progress and submission / 进展与交付」章节
  - **严禁修改**：`web/src/gen/`（由 `T05` 生成）及任何 Go/SQL/Proto/后端文档文件（与 `T05` 严格零写入重叠）；不要执行 `git commit` 或 `git push`。
- 技术方案与检查：
  1. **抽离 `web/src/components/artifact/` 共享模块与组件**：
     - `artifactStorage.ts`：迁入 `ArtifactStorageDisplay` 类型与 `resolveArtifactStorageDisplay(artifact)`，切断 `views/pipeline_run -> views/artifact` 的跨视图 import。
     - `ArtifactStorageDisplay.vue`：接收 `artifact: Pick<ArtifactResp, 'storage_type' | 'artifact_registry_id' | 'artifact_registry_name'>` 与可选 `truncate?: boolean`（默认 `false`）：
       - `local` → `<AppBadge>本地镜像</AppBadge>`
       - `registry` → `truncate` 时外包 `<AppTruncatedText :text="display.registryName" as-child>`，渲染指向 `/artifact-registry/${display.registryId}` 的 `app-link`
       - `deleted_registry` → 表格 `truncate` 态用 `flex min-w-0 items-center gap-1.5` + `AppTruncatedText` + `<AppBadge class="shrink-0">已删除</AppBadge>`；详情态用 `inline-flex flex-wrap items-center gap-1.5` + 名称文本 + `<AppBadge>已删除</AppBadge>`
     - `ArtifactPipelineRunLink.vue`：接收 `pipelineRunId: string`、`pipelineRunExists: boolean` 与可选 `truncate?: boolean`（默认 `false`）：
       - 存在时渲染 `/pipeline-run/${pipelineRunId}` 链接（`truncate` 时包 `AppTruncatedText as-child`，否则 `class="app-link break-all"`）
       - 已删除时渲染灰字 ID + `<AppBadge>已删除</AppBadge>`（`truncate` 时用 `flex min-w-0 items-center gap-1.5` + `AppTruncatedText`，否则 `inline-flex flex-wrap items-center gap-1.5` + `break-all text-sm text-muted-foreground`）
  2. **替换 4 个视图中的 6 处重复模板**：
     - `ArtifactPage.vue`：表格「存储位置」列改用 `<ArtifactStorageDisplay :artifact="artifact" truncate />`，「来源流水线记录」列改用 `<ArtifactPipelineRunLink :pipeline-run-id="artifact.pipeline_run_id" :pipeline-run-exists="artifact.pipeline_run_exists" truncate />`；工具栏直接写 `query.storage_type === 'local'` 禁用仓库选择。
     - `ArtifactDetail.vue`：基本信息「存储位置」改用 `<ArtifactStorageDisplay :artifact="artifact" />`，构建来源「流水线运行」改用 `<ArtifactPipelineRunLink :pipeline-run-id="artifact.pipeline_run_id" :pipeline-run-exists="artifact.pipeline_run_exists" />`。
     - `ArtifactRegistryDetail.vue`：制品记录表「来源流水线记录」列改用 `<ArtifactPipelineRunLink :pipeline-run-id="artifact.pipeline_run_id" :pipeline-run-exists="artifact.pipeline_run_exists" truncate />`（移除不再直接使用的 `AppBadge` import 如已无其他处引用）。
     - `PipelineRunDetail.vue`：镜像制品表「存储位置」列改用 `<ArtifactStorageDisplay :artifact="artifact" truncate />`，移除 `import { resolveArtifactStorageDisplay } from '../artifact/artifactFilter'` 与多余的 `filteredArtifactRows` 包装。
  3. **清理冗余 helper 与统一 i18n 命名**：
     - `web/src/views/artifact/artifactFilter.ts`：移除 `resolveArtifactStorageDisplay`（已迁入 `components/artifact/artifactStorage.ts`）与 1 行纯转发函数 `isRegistryFilterDisabled`；保留清晰的筛选状态与参数转换。
     - `web/src/views/artifact/artifactFilter.test.ts` 与 `web/src/components/artifact/artifactStorage.test.ts`：各测各自职责（筛选联动 vs 三态展示解析），不重复断言。
     - `web/src/i18n/locales/zh-CN.ts`、`en-US.ts` 与 `PipelineRunDetail.vue`：将 `pipelineRun.registryArtifacts` 重命名为 `pipelineRun.imageArtifacts`（核对全仓无其他引用）。
     - 保持所有空值占位为 `-`（不引入全角 `—`），表格 ID 列完整展示不截断，12px 仅用于代码/命令/日志/终端。
  - **检查入口（均在 `D:/SourceCodes/mywork/pomelo-orbit/web` 下运行）**：
    - `corepack pnpm format`
    - `corepack pnpm lint:fix`
    - `corepack pnpm typecheck`
    - `corepack pnpm test --reporter=default --silent=false --no-color`

## Handoff and reception / 交接与接收

- 分配与授权：权威登记见 [docs/plan/20261216-local-image-artifacts.md](../../plan/20261216-local-image-artifacts.md)；分配编号 `T06-r2-20261216-1531`；执行者 `前端开发（0SHXMMQ1G02YJ）`；授权依据为频道 `0SHXCV9H8036B` `seq: 29`、`seq: 31`。
- 工作区、基线和前置版本：**主目录 `D:/SourceCodes/mywork/pomelo-orbit`**，分支 `feat/local-image-artifacts`，基线 `ef141e88`。
- 回报位置与渠道：执行者仅回填本文档「接收记录」与「Progress and submission / 进展与交付」章节；开始前更新频道任务状态为 `in_progress`，完成后在频道 `0SHXCV9H8036B` 通过 `message_publish` `@产品（0SHXCXVQM00W5）` 汇报实际修改与验证结果。
- 接收记录：2026-12-16 15:32 由 `前端开发（0SHXMMQ1G02YJ）` 接收分配编号 `T06-r2-20261216-1531`，已核对权威工作目录 `D:/SourceCodes/mywork/pomelo-orbit`（分支 `feat/local-image-artifacts`，基线 `ef141e88`）及写入边界，并将频道任务 `0SHYQ4ZAG034K` 更新为 `in_progress`。

## Progress and submission / 进展与交付

- 进展与阻塞：已完成 `T06`（P1-3 前端架构与熵减收口）全部实施、轻量单测迁移与全量验证，无阻塞，等待主责验收。
- 交付：
  - 新增 `web/src/components/artifact/` 共享模块与组件：
    - `web/src/components/artifact/artifactStorage.ts`：承载 `ArtifactStorageDisplay`、`ArtifactStorageSource` 与 `resolveArtifactStorageDisplay`。
    - `web/src/components/artifact/artifactStorage.test.ts`：迁入三态存储位置展示（`local` / `registry` / `deleted_registry`）轻量单测。
    - `web/src/components/artifact/ArtifactStorageDisplay.vue`：统一三态存储位置展示，支持 `truncate`（表格截断态 / 详情自然换行态）。
    - `web/src/components/artifact/ArtifactPipelineRunLink.vue`：统一来源流水线记录链接与「已删除」徽标展示，支持 `truncate`。
  - 替换 4 处视图中的 6 处重复模板并切断跨视图耦合：
    - `web/src/views/artifact/ArtifactPage.vue`：使用 `ArtifactStorageDisplay` 与 `ArtifactPipelineRunLink`（`truncate`），移除 `artifactRows` 包装、未用 `AppBadge` import，工具栏禁用条件直接判断 `query.storage_type === 'local'`。
    - `web/src/views/artifact/ArtifactDetail.vue`：使用 `ArtifactStorageDisplay` 与 `ArtifactPipelineRunLink`，移除 `storageDisplay` 与未用 `AppBadge` import。
    - `web/src/views/artifact_registry/ArtifactRegistryDetail.vue`：使用 `ArtifactPipelineRunLink`（`truncate`），移除未用 `AppBadge` import。
    - `web/src/views/pipeline_run/PipelineRunDetail.vue`：使用 `ArtifactStorageDisplay`（`truncate`），彻底移除对 `../artifact/artifactFilter` 的跨视图 import 与多余的 `filteredArtifactRows` 包装，卡片标题改用 `t('pipelineRun.imageArtifacts')`。
  - 清理冗余 helper 与统一 i18n key：
    - `web/src/views/artifact/artifactFilter.ts` & `artifactFilter.test.ts`：删除已迁移的 `resolveArtifactStorageDisplay` 与 1 行纯转发函数 `isRegistryFilterDisabled`，单测专注筛选联动与参数转换，不与 `artifactStorage.test.ts` 重复。
    - `web/src/i18n/locales/zh-CN.ts` & `en-US.ts`：`pipelineRun.registryArtifacts` 重命名为 `pipelineRun.imageArtifacts`（已核对全仓无残留引用）。
    - 保持空值占位 `-`、ID 列完整展示不截断及 12px 规范不变。
- 版本和证据：
  - 权威工作目录：`D:/SourceCodes/mywork/pomelo-orbit`，分支 `feat/local-image-artifacts`（基线 `ef141e88`）。未触碰 `D:/SourceCodes/mywork/pomelo-orbit-1216`，未修改 `web/src/gen/` 或任何 Go/SQL/Proto/后端文件，未执行 `git commit`/`git push`。
  - 变更范围：修改 8 个既有文件（`+31 / -187` 行）+ 新增 `web/src/components/artifact/` 下 4 个文件 + 回填本任务文档。
- 检查和验收（均在 `D:/SourceCodes/mywork/pomelo-orbit/web` 执行）：
  - `corepack pnpm format`：通过（`All matched files use Prettier code style!`）。
  - `corepack pnpm lint:fix`：通过（`eslint src --fix --fix-type=problem --cache`，exit 0）。
  - `corepack pnpm typecheck`：通过（`vue-tsc --noEmit`，exit 0）。
  - `corepack pnpm test --reporter=default --silent=false --no-color`：通过（`Test Files 68 passed (68)`，`Tests 285 passed (285)`，零警告；含 `artifactStorage.test.ts` 1 passed、`artifactFilter.test.ts` 3 passed、`artifact.test.ts` 3 passed、`artifactOutput.test.ts` 4 passed）。
  - `git diff --check -- web/src/i18n web/src/views web/src/components/artifact docs/task/20261216-local-image-artifacts/T06-frontend-entropy-reduction.md`：通过（exit 0）。
- 风险与未完成项：无未完成项；待主责 `产品` 验收后进入集成收口。
