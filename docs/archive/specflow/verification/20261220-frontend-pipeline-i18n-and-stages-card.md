# Verification: 20261220-frontend-pipeline-i18n-and-stages-card

最后修改时间: 2026-12-20 14:41:10

## 验收结论
- **状态**: `Accepted`
- **关联文档**:
  - Intent: [20261220-frontend-pipeline-i18n-and-stages-card.md](../intent/20261220-frontend-pipeline-i18n-and-stages-card.md)
  - Plan: [20261220-frontend-pipeline-i18n-and-stages-card.md](../plan/20261220-frontend-pipeline-i18n-and-stages-card.md)
  - T01: [T01-frontend-pipeline-i18n-and-stages-card.md](../task/20261220-frontend-pipeline-i18n-and-stages-card/T01-frontend-pipeline-i18n-and-stages-card.md)
  - T02: [T02-lead-review-and-gates.md](../task/20261220-frontend-pipeline-i18n-and-stages-card/T02-lead-review-and-gates.md)

## 逐项审查核验（A01–A03）
1. **A01（`PipelineStagesCard.vue` 抽离）**：
   - 新增 `web/src/views/pipeline/components/PipelineStagesCard.vue`（175 行），完整承接构建阶段卡片 UI（批量更新过期阶段按钮、`<StageViewTabs>`、`<StageDAGView>`、阶段表格、空态、过期徽标与编辑/删除操作，全部按钮具 `type="button"`，无 12px 非代码文字或表格 ID 截断）；`PipelineDetail.vue` 保留数据加载、弹窗编排与 `updateOutdatedStages` 守卫（808 → 738 行）。
2. **A02（`views/pipeline` 全部 15 生产文件 i18n + 死 locale 清理）**：
   - `web/src/i18n/locales/{zh-CN,en-US}.ts` 彻底删除零引用的 `pipelineTemplate` 与 `buildStageDetail` 命名空间，新增完全对称的 `pipeline.*` 键（206 vs 206，0 缺失）。
   - `views/pipeline/` 下全部 15 个生产文件（含 `pipelineVariables.ts`、`archiveBindings.ts`）与 8 份受影响单测均已收口至双语 i18n。
3. **A03（全前端零残留核验）**：
   - `rg -n "pipelineTemplate|buildStageDetail" web/src/`：**0 条**；
   - 全仓 `web/src/` 非测试文件中文扫描（排除 `i18n/locales/`、注释、`utils/request.ts` 3 条锁定报错与 `AppTopBar.vue:224` `'中'`）：**0 条硬编码中文 UI 文案**。
   - 严格限定在 `web/` 与本模块 SpecFlow 文档，未触碰后端文件与 `package.json`。

## 独立门禁实跑结果
- `task check`（`vue-tsc` + `eslint` + `prettier --check` + `golangci-lint`）：**exit 0 (`0 issues.`)**
- `go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`：**exit 0（全仓通过，40s）**
- `Set-Location web; corepack pnpm test --reporter=default --silent=false --no-color`：**exit 0（177 files / 576 tests passed，0 warnings，8.32s）**
- `git diff --check`：**exit 0**
