# Intent: 20261220-frontend-pipeline-i18n-and-stages-card

最后修改时间: 2026-12-20 14:31:30

## 背景与问题
在完成 M9 后，整个前端 `web/src/` 中**仅剩** `web/src/views/pipeline/` 一处历史中文硬编码孤岛（15 个生产文件、321 处硬编码中文文案），同时：
1. `web/src/views/pipeline/PipelineDetail.vue` 仍达 808 行，内联了 ~105 行的构建阶段卡片（表格/DAG 视图切换、阶段节点增改删、模板过期提示与一键批量升级）及 55 处硬编码中文；
2. `web/src/i18n/locales/{zh-CN,en-US}.ts` 中存在 2 个完全零引用的历史死命名空间：`pipelineTemplate`（~85 行）与 `buildStageDetail`（~45 行），双语合计约 260 行冗余死键。

## 目标与价值
- 从 `PipelineDetail.vue`（808 行 → ~520–560 行）抽离内聚的 `web/src/views/pipeline/components/PipelineStagesCard.vue`，完整保留阶段列表/DAG 切换、过期模板徽标、批量升级与全部交互行为。
- 完成 `web/src/views/pipeline/` 全部 15 个生产文件（含 `pipelineVariables.ts`、`archiveBindings.ts` 与全部页面/弹窗/卡片/抽屉）的中英双语 i18n 收口，同步迁移 7 份流水线单测中的硬编码中文断言。
- 彻底删除 `zh-CN.ts` 与 `en-US.ts` 中零引用的 `pipelineTemplate` 与 `buildStageDetail` 死命名空间，实现全前端 `web/src/` 生产 UI 硬编码中文严格归 **0**（除 `utils/request.ts` 3 条锁定兜底报错与 `AppTopBar.vue` 语言切换字标 `'中'` 外）。

## 范围与控制边界
- **包含**：
  - `web/src/views/pipeline/` 下全部 15 个生产文件及新增 `components/PipelineStagesCard.vue`；
  - `web/src/views/pipeline/` 对应单测文件（同步迁移硬编码中文断言，并确保 `PipelineDetail.test.ts` 与 `PipelineStagesCard` 行为覆盖完整）；
  - `web/src/i18n/locales/{zh-CN,en-US}.ts`（新增对称 `pipeline.*` 命名空间，删除零引用的 `pipelineTemplate` 与 `buildStageDetail`）。
- **不包含**：
  - 不改动后端文件（`internal/`、`cmd/`、`sql/`、`proto/`）或 `package.json`；
  - 不改动 `web/src/utils/request.ts` 3 条锁定中文兜底文案与 `AppTopBar.vue` 的 `'中'`；
  - 不改动流水线业务逻辑、API 契约、DAG 渲染算法或非代码区字体/表格 ID 规则。

## 成功标准
1. `PipelineDetail.vue` 成功抽离 `PipelineStagesCard.vue` 且父页显著瘦身（<= ~580 行），原有全部流水线操作与单测零回归。
2. 全仓扫描 `web/src/` 非测试生产代码（排除 `i18n/locales/`、`utils/request.ts` 3 条锁定文案、`AppTopBar.vue` `'中'` 及代码注释）硬编码中文 UI 字符串严格 **0 条**。
3. `zh-CN.ts` 与 `en-US.ts` 中 `pipelineTemplate` 与 `buildStageDetail` 已删除，新增 `pipeline.*` 键双语完全对称。
4. 全量四项门禁零错误零警告通过：`task check`、`go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`、`web` Vitest（0 warnings）、`git diff --check`。
