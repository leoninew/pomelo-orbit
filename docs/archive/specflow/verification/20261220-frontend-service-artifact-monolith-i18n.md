# Verification: 20261220-frontend-service-artifact-monolith-i18n

最后修改时间: 2026-12-20 14:30:20

## 验收结论
- **状态**: `Accepted`
- **关联文档**:
  - Intent: [20261220-frontend-service-artifact-monolith-i18n.md](../intent/20261220-frontend-service-artifact-monolith-i18n.md)
  - Plan: [20261220-frontend-service-artifact-monolith-i18n.md](../plan/20261220-frontend-service-artifact-monolith-i18n.md)
  - T01: [T01-frontend-service-artifact-monolith-i18n.md](../task/20261220-frontend-service-artifact-monolith-i18n/T01-frontend-service-artifact-monolith-i18n.md)
  - T02: [T02-lead-review-and-gates.md](../task/20261220-frontend-service-artifact-monolith-i18n/T02-lead-review-and-gates.md)

## 逐项审查核验（A01–A04）
1. **A01（`RouteFormDialog.vue` P0 回归修复）**：
   - `web/src/components/route/RouteFormDialog.vue:144-151` 已切换为 `<AppSwitch>`；全仓非 `components/ui/` 未导入 `reka-ui` 模板标签扫描严格 **0 条**；新增 `RouteFormDialog.test.ts` 验证自定义目标开关与协议切换。
2. **A02（`ServiceComponentDetail.vue` 拆解 + 4 项缺陷修复 + Service 域 i18n）**：
   - 抽离 `ServiceComponentRuntimeCard.vue`（155 行）、`ServiceComponentEndpointsCard.vue`（128 行）、`ServiceComponentMountsCard.vue`（116 行）、`ServiceComponentResourcesCard.vue`（124 行），父页由 927 行缩减至 627 行（模板约 105 行），自然 DOM 顺序 `Runtime -> Endpoints -> Environment -> Mounts -> Resources` 消除 `order-0..4` hack。
   - 4 项缺陷全部修复并由新增 `ServiceComponentDetail.test.ts`（2 tests）覆盖：切行先提交上一行草稿、非法 `user`/`group_add` 校验失败保持编辑框开启并展示 `role="alert"`、Endpoint/Resource 操作按钮统一 `:disabled="operating"`、`load()`/`save()`/`persistComponentEnvironment()` 补齐卸载 `active` 守卫。
   - `service` 域全部硬编码文案（含 `serviceComponentOverlay.ts` 4 处英文资源标签）均切至 i18n 键。
3. **A03（`artifact` 域 + `components/pipeline/` i18n 收口）**：
   - `ArtifactPage.vue`、`ArtifactDetail.vue`、`artifactFilter.ts`、`ArtifactStorageDisplay.vue`、`ArtifactPipelineRunLink.vue`、`VariableDeclarationsTable.vue`、`StageViewTabs.vue` 全部双语化；`zh-CN.ts` 与 `en-US.ts` 对称新增 69 行；非测试 UI 中文扫描 **0 条**（仅保留 `StageDAGView.vue` 代码注释）。
4. **写范围与边界**：严格限定在 `web/` 与本模块 SpecFlow 文档，未触碰后端文件、`package.json` 或 `web/src/views/pipeline/*`。

## 独立门禁实跑结果
- `task check`（`vue-tsc` + `eslint` + `prettier --check` + `golangci-lint`）：**exit 0 (`0 issues.`)**
- `go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`：**exit 0（全仓通过，41s）**
- `Set-Location web; corepack pnpm test --reporter=default --silent=false --no-color`：**exit 0（177 files / 576 tests passed，0 warnings，8.35s）**
- `git diff --check`：**exit 0**
