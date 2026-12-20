# Plan: 20261220-frontend-service-artifact-monolith-i18n

最后修改时间: 2026-12-20 14:23:30

## 关联文档
- Intent: [20261220-frontend-service-artifact-monolith-i18n.md](../intent/20261220-frontend-service-artifact-monolith-i18n.md)
- Tasks:
  - [T01-frontend-service-artifact-monolith-i18n.md](../task/20261220-frontend-service-artifact-monolith-i18n/T01-frontend-service-artifact-monolith-i18n.md)
  - [T02-lead-review-and-gates.md](../task/20261220-frontend-service-artifact-monolith-i18n/T02-lead-review-and-gates.md)

## 架构设计方案

### A01. 修复 `RouteFormDialog.vue` P0 `<SwitchRoot>` 回归 + 补单测
- 将 `web/src/components/route/RouteFormDialog.vue:144-151` 的 `<SwitchRoot>`/`<SwitchThumb>` 替换为已导入的 `<AppSwitch :model-value="form.custom_target" :disabled="saving" :aria-label="t('route.advancedCustomTarget')" @update:model-value="setCustomTarget" />`。
- 全仓核查非 `components/ui/` 目录零残留未导入 `reka-ui` 模板标签。
- 新增轻量单测 `web/src/components/route/RouteFormDialog.test.ts`，覆盖自定义目标 `<AppSwitch>` 切换显示/隐藏 `target_url` 输入框、协议切换与禁用态。

### A02. `ServiceComponentDetail.vue`（927 行）拆解 + 4 项真实缺陷修复 + Service 域 i18n
1. **抽离 4 张内聚卡片至 `web/src/views/service/components/`**（保持视觉顺序 `Runtime -> Endpoints -> Environment -> Mounts -> Resources`，改用自然 DOM 顺序彻底消除 `order-0..4` CSS hack）：
   - `ServiceComponentRuntimeCard.vue`（运行时/身份字段行内编辑与校验错显）
   - `ServiceComponentEndpointsCard.vue`（端口暴露覆写列表，触发 `ServiceComponentEndpointDialog`）
   - `ServiceComponentMountsCard.vue`（挂载覆写列表，触发 `ServiceComponentMountDialog`）
   - `ServiceComponentResourcesCard.vue`（资源配额行内编辑）
   - 父页面 `ServiceComponentDetail.vue` 缩减至 ~280–350 行，负责页头、数据加载/保存编排、`EnvironmentVariableListEditor` 与弹窗协调。
2. **修复 4 项真实缺陷**：
   - **行内切换不丢编辑**：在 Runtime 与 Resources 卡片中，从行 A 切换点击行 B 的“编辑”前先自动提交（commit）当前正在编辑的行草稿，杜绝静默丢编辑；
   - **校验失败保持编辑框开启**：`save()` 先校验 `user`/`group_add`（以及当前正在编辑中的草稿值），若存在校验错误，保持对应行处于编辑态并在字段下方展示 `role="alert"` 报错，不收起输入框；
   - **操作态统一禁用**：为 Resources 与 Endpoints 行内全部操作按钮补齐 `:disabled="operating"`，与 Runtime/Mounts 保持一致；
   - **卸载与异步守卫**：为 `load()`、`save()`、`persistComponentEnvironment()` 补齐 `active` + `onUnmounted` 守卫（结合现有 `loadRequestSeq` 与路由/项目核对），杜绝卸载或切走后误写状态与误弹 toast。
3. **Service 域 i18n 收口**：
   - 在 `zh-CN.ts` 与 `en-US.ts` 补齐 `service.componentDetail.*` 缺失键并复用既有 `application.componentDetail.fields.{limitCpus,limitMemory,reservationCpus,reservationMemory}`；
   - 清理 `ServiceComponentDetail.vue`（14 处）、`serviceComponentOverlay.ts`（4 处中文 + 4 处硬编码英文资源标签，支持传入 `t` 或返回结构化键/标签，同步更新 `serviceComponentOverlay.test.ts`）与 `ServiceComponentEndpointDialog.vue`（1 处）。
4. **新增轻量单测 `web/src/views/service/ServiceComponentDetail.test.ts`**：覆盖加载渲染、行内切行保留编辑、非法身份校验保持编辑框开启、保存请求体、重置与卸载/切路由抑制。

### A03. `artifact` 域（5 文件）与 `components/pipeline/`（2 共享组件）i18n 收口
1. **`artifact` 域**（44 处硬编码中文，在 `zh-CN.ts` 与 `en-US.ts` 新增对称 `artifact.*` 命名空间）：
   - `web/src/views/artifact/ArtifactPage.vue`（14 处）
   - `web/src/views/artifact/ArtifactDetail.vue`（23 处）
   - `web/src/views/artifact/artifactFilter.ts`（2 处：`远程仓库`/`本地镜像`，改为返回 i18n key 或接收 `t`，同步更新 `artifactFilter.test.ts`）
   - `web/src/components/artifact/ArtifactStorageDisplay.vue`（3 处）
   - `web/src/components/artifact/ArtifactPipelineRunLink.vue`（2 处）
2. **`components/pipeline/` 共享组件**（5 处硬编码中文）：
   - `web/src/components/pipeline/VariableDeclarationsTable.vue`（3 处：补齐 `variableDeclaration.*` 的 3 个缺失键）
   - `web/src/components/pipeline/StageViewTabs.vue`（2 处：新增 `stageView.*` 键并确认 `StageViewTabs.test.ts` 同步全绿）

### A04. 必跑验证与零残留扫描
- 非 `components/ui/` 未导入 `reka-ui` 模板标签扫描：**0 条**；
- `web/src/views/service/`、`web/src/views/artifact/`、`web/src/components/artifact/`、`web/src/components/pipeline/` 非测试文件中文扫描（排除注释）：**0 条**；
- `Set-Location web; corepack pnpm lint:fix; corepack pnpm typecheck; corepack pnpm test --reporter=default --silent=false --no-color`（全绿、**0 warnings**）；
- 仓根：`task check`（0 issues）、`git diff --check`。

## 实施与验收安排
- **T01（`@前端开发`）**：独占 `web/` 写范围实施 A01–A04 并回填实跑证据。
- **T02（`@产品` Lead）**：逐文件审查 diff 与零残留，独立复跑全量 4 项门禁，落盘 Verification 并在 `develop` 上原子提交。
