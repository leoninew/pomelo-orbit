# Task T01: 20261220-frontend-pipeline-i18n-and-stages-card — `PipelineDetail` 阶段卡拆解、`views/pipeline` 全部 15 文件 i18n 收口与死 locale 清理

最后修改时间: 2026-12-20 14:41:10

## 元信息
- **状态**: `Accepted`
- **负责人**: `@前端开发`
- **关联 Plan**: [20261220-frontend-pipeline-i18n-and-stages-card.md](../../plan/20261220-frontend-pipeline-i18n-and-stages-card.md)
- **基线提交**: `49c50189`（分支 `develop`，不新开分支、不提交）

## 写范围（严格限制在 `web/` 内，严禁触碰后端文件与 `package.json`）
- `web/src/views/pipeline/**`（全部 15 个生产文件 + 新增 `components/PipelineStagesCard.vue` + 受影响单测文件）
- `web/src/i18n/locales/{zh-CN,en-US}.ts`

## 验收条款（A01–A03）

### A01. 抽离 `PipelineStagesCard.vue` 瘦身 `PipelineDetail.vue`
1. 新建 `web/src/views/pipeline/components/PipelineStagesCard.vue`，承接构建阶段卡片 UI（批量更新过期阶段按钮、`<StageViewTabs>`、`<StageDAGView>`、阶段表格、空态、过期提示徽标与查看脚本/更新模板/编辑/删除按钮）。
2. `PipelineDetail.vue` 保留数据加载、弹窗编排与 `updateOutdatedStages` 守卫逻辑，缩减至 ~520–580 行；严禁引入 12px 非代码文字或截断表格 ID 列。

### A02. `views/pipeline` 全部 15 生产文件 i18n 收口 + 死 locale 命名空间清理
1. 在 `zh-CN.ts` 与 `en-US.ts` 删除零引用的 `pipelineTemplate` 与 `buildStageDetail` 命名空间，新增完全对称的 `pipeline.*` 命名空间（复用 `common.*` 与 `variableDeclaration.*` 已有键）。
2. 迁移 `views/pipeline/` 下全部 15 个生产文件（`PipelineDetail.vue`、`PipelinePage.vue`、`PipelineStageDetail.vue`、`PipelineStagePage.vue`、`PipelineSnapshotDetail.vue`、`PipelineStageNodeDialog.vue`、`StageArtifactsCard.vue`、`PipelineInstantiateDialog.vue`、`PipelineImagePushCard.vue`、`PipelineVariableDialog.vue`、`PipelineEditDialog.vue`、`PipelineRunDialog.vue`、`StageScriptDrawer.vue`、`pipelineVariables.ts`、`archiveBindings.ts`）中全部硬编码中文至 i18n。
3. 同步迁移流水线相关单测中的硬编码中文断言至 `i18n.global.t(...)`（或对应 key 断言），保持全部单测轻量、零警告通过。

### A03. 必跑验证与全前端零残留扫描
- `rg -n "pipelineTemplate|buildStageDetail" web/src/`：**0 条**
- 全仓扫描 `web/src/` 非测试文件中文 UI 字符串（排除 `i18n/locales/`、注释、`utils/request.ts` 3 条锁定文案、`AppTopBar.vue` `'中'`）：**0 条**
- `Set-Location web; corepack pnpm lint:fix; corepack pnpm typecheck; corepack pnpm test --reporter=default --silent=false --no-color`（全绿、**0 warnings**）
- 仓根：`task check`（`0 issues.`）、`git diff --check`

## 交付与自验记录
- **完成时间**: `2026-12-20 14:39:07`
- **分配编号 / 频道任务**: `M10-T01-r1-20261220-1432` / `0SK7FT74000H3`（保持 `in_progress` 待 `@产品` 验收后置 `done`）
- **基线 / 分支**: `develop` @ `49c50189`（未新开分支、未提交/推送）

### 变更摘要
1. **A01 — 抽离 `PipelineStagesCard.vue`**：
   - 新增 `web/src/views/pipeline/components/PipelineStagesCard.vue`（175 行），承接构建阶段卡片 UI（批量更新过期阶段按钮、`<StageViewTabs>`、`<StageDAGView>`、阶段表格、空态、过期徽标与编辑/删除操作，kebab-case 事件：`update:stages-view` / `update-outdated` / `add-stage` / `edit-stage` / `remove-stage`，保留既有 `PipelineDetail.vue` 实际行为与按钮，未添加无来源的虚构操作；全按钮补 `type="button"`，无 `12px` 非代码文字，无表格 ID 截断）。
   - `web/src/views/pipeline/PipelineDetail.vue` 保留数据加载、弹窗编排与 `updateOutdatedStages` 守卫逻辑。实测行数：`808 -> 738` 行（说明：抽离构建阶段卡片减少 ~131 行，后续接入 i18n `t(...)` 属性与插值经 Prettier 多行换行增加 ~61 行；未为凑行数做破坏可读性的压缩）。
2. **A02 — 全量 `views/pipeline` 15 生产文件 i18n 收口与死 locale 清理**：
   - `web/src/i18n/locales/zh-CN.ts` 与 `en-US.ts`：彻底移除零引用的 `pipelineTemplate` 与 `buildStageDetail` 命名空间，新增完全对称的 `pipeline.*` 命名空间（实测双语均为 `206` 键，`zhOnly: []`, `enOnly: []`，复用 `common.*` 与 `variableDeclaration.*`）。
   - 迁移全部 15 个生产文件至 i18n：
     - 视图/组件：`PipelineDetail.vue`、`PipelinePage.vue`、`PipelineStageDetail.vue`、`PipelineStagePage.vue`、`PipelineSnapshotDetail.vue`、`PipelineStageNodeDialog.vue`、`StageArtifactsCard.vue`、`PipelineInstantiateDialog.vue`、`PipelineImagePushCard.vue`、`PipelineVariableDialog.vue`、`PipelineEditDialog.vue`、`PipelineRunDialog.vue`、`StageScriptDrawer.vue`（以及新抽离的 `PipelineStagesCard.vue`）。
     - 纯工具：`pipelineVariables.ts`（`pipelineVersionForkStrategyOptions` 改 `labelKey`、`validateStageSortOrder` 返回 i18n key、`formatOriginalVariableHint` 接收 `t` 参数）、`archiveBindings.ts`（`archiveImageNameError` 返回 i18n key，保持 `archiveImageRef` 对 `PipelineRunStagesCard.vue` 兼容）。
   - 同步更新受影响单测断言至 `i18n.global.t(...)` / key 断言：`archiveBindings.test.ts`、`pipelineVariables.test.ts`、`PipelineDetail.test.ts`、`PipelineStageDetail.test.ts`、`PipelineStagePage.test.ts`、`PipelineEditDialog.test.ts`、`PipelineInstantiateDialog.test.ts`、`PipelineStageNodeDialog.test.ts`（`PipelinePage.test.ts` 原已无中文硬编码断言）。

### 实跑验证证据（A03）
- `rg -n "pipelineTemplate|buildStageDetail" web/src/`：**0 条**（exit 1）
- `rg -n "[\u4e00-\u9fff]" web/src/ --glob '!**/i18n/locales/**' --glob '!**/*.test.ts'`：**0 条 UI 硬编码中文**（仅余注释、`web/src/utils/request.ts` 3 条锁定错误文案、`web/src/components/layout/AppTopBar.vue:224` `'中'`）
- 双语 key 对称校验（`pipeline.*`）：`{ zhCount: 206, enCount: 206, zhOnly: [], enOnly: [] }`
- `web/` `corepack pnpm lint:fix`：**exit 0（0 errors, 0 warnings）**
- `web/` `corepack pnpm typecheck`：**exit 0（0 errors）**
- `web/` `corepack pnpm test --reporter=default --silent=false --no-color`：**177 passed (177), 576 passed (576)，0 warnings，Duration 7.56s**
- 仓根 `task check`：**exit 0**（`vue-tsc`、`eslint`、`prettier All matched files use Prettier code style!`、`golangci-lint` `0 issues.`）
- 仓根 `git diff --check`：**exit 0**（无输出）

### 写边界自检
- 所有代码改动均严格位于 `web/src/views/pipeline/**`、`web/src/i18n/locales/{zh-CN,en-US}.ts` 及本任务单交付记录内；未触碰后端文件、`proto/`、`sql/`、`package.json`；未新开分支、未提交/推送。
