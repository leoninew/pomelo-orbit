# Plan: 20261220-frontend-pipeline-i18n-and-stages-card

最后修改时间: 2026-12-20 14:31:30

## 关联文档
- Intent: [20261220-frontend-pipeline-i18n-and-stages-card.md](../intent/20261220-frontend-pipeline-i18n-and-stages-card.md)
- Tasks:
  - [T01-frontend-pipeline-i18n-and-stages-card.md](../task/20261220-frontend-pipeline-i18n-and-stages-card/T01-frontend-pipeline-i18n-and-stages-card.md)
  - [T02-lead-review-and-gates.md](../task/20261220-frontend-pipeline-i18n-and-stages-card/T02-lead-review-and-gates.md)

## 架构设计方案

### A01. 抽离 `PipelineStagesCard.vue` 瘦身 `PipelineDetail.vue`
- 新增 `web/src/views/pipeline/components/PipelineStagesCard.vue`：承接 `PipelineDetail.vue` 中的构建阶段卡片 UI（`<DetailInfoCard>` 标题/操作区、批量更新过期阶段按钮、`<StageViewTabs>`、`<StageDAGView>` 与阶段表格、空态、过期徽标、查看脚本/更新模板/编辑/删除操作按钮），全部文案使用 `useI18n()`。
- 父页 `PipelineDetail.vue` 保留数据加载、弹窗状态编排、`updateOutdatedStages`（及其路由/项目/序号/卸载安全守卫）与增改删回调，通过 props/emits 驱动 `PipelineStagesCard.vue`，父页由 808 行瘦身至 ~520–580 行。
- 确保表格 ID 列不截断、非代码区不使用 `12px`、所有操作按钮在 `operating` / `updatingOutdated` 时正确禁用。

### A02. 全量收口 `web/src/views/pipeline/` 15 个生产文件 i18n + 清理 2 组死 locale 命名空间
1. **清理死命名空间**：在 `web/src/i18n/locales/zh-CN.ts` 与 `web/src/i18n/locales/en-US.ts` 中彻底删除零引用的 `pipelineTemplate` 与 `buildStageDetail` 命名空间。
2. **新增对称双语 `pipeline` 命名空间**：覆盖流水线列表/详情、阶段模板列表/详情、快照详情、构建阶段卡、阶段节点弹窗、产物卡片、实例化弹窗、镜像推送卡、变量弹窗、编辑弹窗、触发运行弹窗、脚本抽屉及校验/格式化辅助的全部文案（复用 `common.*` 与 `variableDeclaration.*` 已有键避免重复）。
3. **迁移全部 15 个生产文件**：
   - `PipelineDetail.vue`（+ 新建 `components/PipelineStagesCard.vue`）
   - `PipelinePage.vue`
   - `PipelineStageDetail.vue`
   - `PipelineStagePage.vue`
   - `PipelineSnapshotDetail.vue`
   - `components/PipelineStageNodeDialog.vue`
   - `components/StageArtifactsCard.vue`
   - `components/PipelineInstantiateDialog.vue`
   - `components/PipelineImagePushCard.vue`
   - `components/PipelineVariableDialog.vue`
   - `components/PipelineEditDialog.vue`
   - `components/PipelineRunDialog.vue`
   - `components/StageScriptDrawer.vue`
   - `pipelineVariables.ts`（改为返回 i18n key 或接收 `t` 函数）
   - `archiveBindings.ts`（改为返回 i18n key 或接收 `t` 函数）
4. **同步更新对应单测**：将 7 份流水线单测中的硬编码中文断言迁移至 `i18n.global.t(...)`（含 `pipelineVariables.test.ts`、`archiveBindings.test.ts` 与相关 Vue 单测），补齐缺失的 `app.use(i18n)` 并确保全部零警告通过。

### A03. 必跑验证与全前端零中文 UI 扫描
- 确认 `pipelineTemplate|buildStageDetail` 在 `web/src/` 为 **0 条**；
- 全仓扫描 `web/src/` 非测试文件中文字符串（排除 `i18n/locales/`、注释、`utils/request.ts` 3 条锁定报错、`AppTopBar.vue` `'中'`）：必须 **0 条**；
- `Set-Location web; corepack pnpm lint:fix; corepack pnpm typecheck; corepack pnpm test --reporter=default --silent=false --no-color`（全绿、**0 warnings**）；
- 仓根：`task check`（0 issues）、`git diff --check`。

## 实施与验收安排
- **T01（`@前端开发`）**：独占 `web/` 写范围实施 A01–A03 并回填实跑证据。
- **T02（`@产品` Lead）**：逐文件审查 diff、locale 对称性与全前端零中文 UI 扫描，独立复跑全量 4 项门禁，落盘 Verification 并在 `develop` 上原子提交。
