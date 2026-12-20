# Task T01: 20261220-frontend-service-artifact-monolith-i18n — `RouteFormDialog` P0 回归修复、`ServiceComponentDetail` 拆解与 `service`/`artifact` i18n 收口

最后修改时间: 2026-12-20 14:30:20

## 元信息
- **状态**: `Accepted`
- **负责人**: `@前端开发`
- **关联 Plan**: [20261220-frontend-service-artifact-monolith-i18n.md](../../plan/20261220-frontend-service-artifact-monolith-i18n.md)
- **基线提交**: `3e15d2f2`（分支 `develop`，不新开分支、不提交）

## 写范围（严格限制在 `web/` 内，严禁触碰后端文件、`package.json` 与 `web/src/views/pipeline/*`）
- **A01**：`web/src/components/route/RouteFormDialog.vue`、新增 `web/src/components/route/RouteFormDialog.test.ts`
- **A02**：`web/src/views/service/ServiceComponentDetail.vue`、新增 `web/src/views/service/components/ServiceComponent{Runtime,Endpoints,Mounts,Resources}Card.vue`、新增 `web/src/views/service/ServiceComponentDetail.test.ts`、`web/src/views/service/serviceComponentOverlay.{ts,test.ts}`、`web/src/views/service/components/ServiceComponentEndpointDialog.vue`
- **A03**：`web/src/views/artifact/{ArtifactPage,ArtifactDetail}.vue`、`web/src/views/artifact/artifactFilter.{ts,test.ts}`、`web/src/components/artifact/{ArtifactStorageDisplay,ArtifactPipelineRunLink}.vue`、`web/src/components/pipeline/{VariableDeclarationsTable,StageViewTabs}.vue`（及对应测试）、`web/src/i18n/locales/{zh-CN,en-US}.ts`

## 验收条款（A01–A04）

### A01. `RouteFormDialog.vue` P0 `<SwitchRoot>` 回归修复
1. 将 `RouteFormDialog.vue:144-151` 遗漏的 `<SwitchRoot>`/`<SwitchThumb>` 替换为 `<AppSwitch>`。
2. 确认全仓非 `components/ui/` 生产模板中无任何残留 `reka-ui` 标签。
3. 新增轻量单测 `web/src/components/route/RouteFormDialog.test.ts`，覆盖自定义目标开关切换与协议切换。

### A02. `ServiceComponentDetail.vue`（927 行）拆解、4 项缺陷修复与 Service i18n
1. 抽离 4 张配置卡片至 `web/src/views/service/components/`（`ServiceComponentRuntimeCard.vue`、`ServiceComponentEndpointsCard.vue`、`ServiceComponentMountsCard.vue`、`ServiceComponentResourcesCard.vue`），父页面缩减至 ~280–350 行并以自然 DOM 顺序渲染（`Runtime -> Endpoints -> Environment -> Mounts -> Resources`，去除 `order-0..4` hack）。
2. 修复 4 项缺陷：
   - 行内编辑切行自动提交当前行草稿不静默丢编辑（Runtime & Resources）；
   - `save()` 遇到 `user`/`group_add` 校验失败时保持编辑态开启并展示内联 `role="alert"`；
   - Resources & Endpoints 行操作按钮统一补齐 `:disabled="operating"`；
   - `load()`、`save()`、`persistComponentEnvironment()` 补齐卸载 `active` 守卫（切项目/路由或卸载后不回写状态、不误弹 toast）。
3. 清零 `ServiceComponentDetail.vue`、`serviceComponentOverlay.ts`、`ServiceComponentEndpointDialog.vue` 全部 19 处硬编码中文及 4 处硬编码英文资源标签，复用既有 `application.componentDetail.fields.*` 并补齐 `service.componentDetail.*` 键；同步 `serviceComponentOverlay.test.ts` 并新增轻量零警告 `ServiceComponentDetail.test.ts`。

### A03. `artifact` 域与 `components/pipeline/` 共享组件 i18n 收口
1. 迁移 `ArtifactPage.vue`、`ArtifactDetail.vue`、`artifactFilter.ts`（同步测试）、`ArtifactStorageDisplay.vue`、`ArtifactPipelineRunLink.vue` 全部 44 处硬编码中文至对称 `artifact.*` 命名空间。
2. 迁移 `VariableDeclarationsTable.vue`（3 处，补齐 `variableDeclaration.*`）与 `StageViewTabs.vue`（2 处，新增 `stageView.*` 并确认 `StageViewTabs.test.ts` 通过）。
3. `zh-CN.ts` 与 `en-US.ts` 新增键完全对称；严守非代码区禁用 `12px` 与表格 ID 列不截断规范。

### A04. 必跑验证与零残留扫描
- 非 `components/ui/` 未导入 `reka-ui` 模板标签扫描：**0 条**
- `web/src/views/service/`、`web/src/views/artifact/`、`web/src/components/artifact/`、`web/src/components/pipeline/` 非测试文件中文 UI 文案扫描：**0 条**
- `Set-Location web; corepack pnpm lint:fix; corepack pnpm typecheck; corepack pnpm test --reporter=default --silent=false --no-color`（全绿、**0 warnings**）
- 仓根：`task check`（0 issues）、`git diff --check`

## 交付与自验记录
- **分配编号 / 基线**: `M9-T01-r1-20261220-1424` / `develop` @ `3e15d2f2`（未新开分支，未提交/推送）
- **A01（`RouteFormDialog.vue` P0 `<SwitchRoot>` 回归修复）**:
  - 将 `web/src/components/route/RouteFormDialog.vue:144-151` 遗漏的 `<SwitchRoot>`/`<SwitchThumb>` 替换为已导入的 `<AppSwitch :model-value="form.custom_target" :disabled="saving" :aria-label="t('route.advancedCustomTarget')" @update:model-value="setCustomTarget" />`。
  - 新增 `web/src/components/route/RouteFormDialog.test.ts`（1 test），覆盖自定义目标开关显隐 `target_url` 与切换 `tcp` 协议隐藏开关/输入框。
- **A02（`ServiceComponentDetail.vue` 拆解 + 4 项真实缺陷修复 + Service 域 i18n）**:
  - 抽离 4 张内聚卡片至 `web/src/views/service/components/`：`ServiceComponentRuntimeCard.vue`、`ServiceComponentEndpointsCard.vue`、`ServiceComponentMountsCard.vue`、`ServiceComponentResourcesCard.vue`；父页由 **927 行缩减至 627 行**（模板约 105 行，剩余为加载/保存/弹窗编排脚本），改用自然 DOM 顺序（`Runtime -> Endpoints -> Environment -> Mounts -> Resources`，去除 `order-0..4` hack）。
  - 4 项缺陷修复：① Runtime 与 Resources 行内切行先调用 `commitRuntimeEdit()`/`commitResourceEdit()` 不静默丢编辑；② `save()` 遇 `user`/`group_add` 校验失败时保持对应行处于编辑态并展示 `role="alert"` 内联错误；③ Endpoints、Resources、Runtime 行内操作按钮与编辑控件统一补齐 `:disabled="operating"`；④ `load()`/`save()`/`persistComponentEnvironment()` 补齐卸载 `active` 守卫（结合 `loadRequestSeq`、`isCurrentTarget`），杜绝卸载或切路由/项目后误写状态与误弹 toast。
  - 清零 `ServiceComponentDetail.vue`、`serviceComponentOverlay.ts`（含 4 处硬编码英文资源标签，改 `labelKey` 复用 `application.componentDetail.fields.{limitCpus,limitMemory,reservationCpus,reservationMemory}`）、`ServiceComponentEndpointDialog.vue` 全部硬编码文案；同步更新 `serviceComponentOverlay.test.ts` 并新增 `web/src/views/service/ServiceComponentDetail.test.ts`（2 tests）。
- **A03（`artifact` 域与 `components/pipeline/` 共享组件 i18n 收口）**:
  - 在 `zh-CN.ts` 与 `en-US.ts` 新增完全对称的 `artifact.*`、`stageView.*` 及补齐 `service.componentDetail.*`、`variableDeclaration.*` 键。
  - 迁移 `ArtifactPage.vue`、`ArtifactDetail.vue`、`artifactFilter.ts`（同步更新 `artifactFilter.test.ts`）、`ArtifactStorageDisplay.vue`、`ArtifactPipelineRunLink.vue`、`VariableDeclarationsTable.vue` 与 `StageViewTabs.vue`（`StageViewTabs.test.ts` 补 `app.use(i18n)`）。
- **A04（实跑自验结果）**:
  - 非 `components/ui/` 未导入 `reka-ui` 模板标签扫描：**0 条**
  - `views/service/`、`views/artifact/`、`components/artifact/`、`components/pipeline/` 非测试文件中文 UI 文案扫描（排除注释）：**0 条**
  - `web/` 下 `corepack pnpm lint:fix`: **0 errors / 0 warnings**（已将新卡事件名统一为 kebab-case：`update:editing-value`、`reset-all`）
  - `web/` 下 `corepack pnpm typecheck`: **0 errors**
  - `web/` 下 `corepack pnpm test --reporter=default --silent=false --no-color`: **177 passed (177) / 576 passed (576)**，耗时 `7.69s`，**0 warnings / 0 stderr**
  - 仓根 `task check`: **exit 0**（含 `typecheck`、`lint`、`format`、`golangci-lint` `0 issues.`）
  - 仓根 `git diff --check`: **exit 0**
- **边界核对**: 仅改动 `web/` 与本任务文档；未触碰后端文件、`package.json` 或 `web/src/views/pipeline/*`。
- **状态**: Conflua 任务 `0SK7DXWG0006Z` 保持 `in_progress`，待 `@产品` 验收。
