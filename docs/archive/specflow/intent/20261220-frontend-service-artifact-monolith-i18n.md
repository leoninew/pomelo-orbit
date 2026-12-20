# Intent: 20261220-frontend-service-artifact-monolith-i18n

最后修改时间: 2026-12-20 14:23:30

## 背景与问题
1. **M6 遗漏的一处 P0 运行时回归**：`web/src/components/route/RouteFormDialog.vue:144-151` 在 M6 移除 `reka-ui` 导入并将 `form.enabled` 切至 `<AppSwitch>` 时，遗漏了同一文件内的“自定义目标”开关，导致模板仍残留未导入的 `<SwitchRoot>`/`<SwitchThumb>`，运行时无法解析与切换。
2. **`ServiceComponentDetail.vue` 927 行巨石组件 + 4 项真实缺陷 + 零组件单测**：
   - 单文件内联了 Runtime、Endpoints、Mounts、Resources 4 张配置卡片且使用 `order-0..4` CSS 顺序反转 DOM；
   - 行内切换编辑会静默丢弃上一行修改（`startRuntimeEdit` / `startResourceEdit`）；
   - `save()` 在校验 `runtimeIdentityError()` 之前就关闭编辑态，导致非法 `user`/`group_add` 输入框被收起；
   - Resource 与 Endpoint 行操作按钮遗漏 `:disabled="operating"`；
   - `load()`、`save()`、`persistComponentEnvironment()` 缺少组件卸载 `active` 守卫；
   - 存在 19 处硬编码中文（含 `serviceComponentOverlay.ts` 4 处与 `ServiceComponentEndpointDialog.vue` 1 处）及 4 处硬编码英文资源标签，且完全缺失组件单测。
3. **`artifact` 域与 `components/pipeline/` 共享组件残余硬编码中文**：`artifact` 域 5 个文件（44 处中文）与 `components/pipeline/` 2 个共享组件（5 处中文：`VariableDeclarationsTable.vue`、`StageViewTabs.vue`）尚未纳入中英双语 i18n。

## 目标与价值
- 立即修复 `RouteFormDialog.vue:144-151` 的 `<SwitchRoot>` P0 回归，补充轻量单测并确认全仓零残留未导入 `reka-ui` 标签。
- 将 `ServiceComponentDetail.vue`（927 行 → ~280 行）按既有 `VersionComponentDetail` 拆解模式拆分为 4 张内聚配置卡，修复全部 4 项真实交互/校验/禁用/卸载缺陷，清空 `service` 域全部硬编码文案并补齐轻量组件单测。
- 完成 `artifact` 域（5 文件）与 `components/pipeline/`（2 共享组件）的全部 i18n 双语化（`zh-CN.ts` / `en-US.ts`），为后续 M10 集中清零 `views/pipeline/`（并清理死 locale 命名空间）扫清外围依赖。

## 范围与控制边界
- **包含**：
  - `web/src/components/route/RouteFormDialog.vue` + 新增 `RouteFormDialog.test.ts`；
  - `web/src/views/service/ServiceComponentDetail.vue`、新增 4 张卡片组件 `views/service/components/ServiceComponent{Runtime,Endpoints,Mounts,Resources}Card.vue`、新增 `ServiceComponentDetail.test.ts`、`serviceComponentOverlay.ts`（+ `.test.ts`）、`ServiceComponentEndpointDialog.vue`；
  - `web/src/views/artifact/{ArtifactPage,ArtifactDetail}.vue`、`artifactFilter.ts`（+ `.test.ts`）、`web/src/components/artifact/{ArtifactStorageDisplay,ArtifactPipelineRunLink}.vue`；
  - `web/src/components/pipeline/{VariableDeclarationsTable,StageViewTabs}.vue`（+ 对应单测）；
  - `web/src/i18n/locales/{zh-CN,en-US}.ts`。
- **不包含**：
  - 不改动后端文件（`internal/`、`cmd/`、`sql/`、`proto/`）或 `package.json`；
  - 不在本模块改动 `web/src/views/pipeline/*`（15 文件 / 321 处中文，留待紧邻的 M10 独立收口）；
  - 不改动 `web/src/utils/request.ts` 的 3 条锁定中文兜底文案与 `AppTopBar.vue` 的 `'中'`；
  - 遵循 `AGENTS.md`：非代码区禁止 12px、表格 ID 不截断、仅轻量零警告单测。

## 成功标准
1. `RouteFormDialog.vue` 零 `<SwitchRoot>`/`<SwitchThumb>` 残留且全仓非 `components/ui/` 目录零残留 `reka-ui` 模板标签，`RouteFormDialog.test.ts` 验证自定义目标切换与协议切换。
2. `ServiceComponentDetail.vue` 缩减至 ~280–350 行（4 张卡片拆分干净、自然 DOM 顺序无 `order-*` hack），4 项缺陷全部修复且 `ServiceComponentDetail.test.ts` 覆盖全链路。
3. `service` 域、`artifact` 域及 `components/pipeline/` 非测试生产文件硬编码中文归 **0**，`zh-CN.ts` 与 `en-US.ts` 键位对称无缺失。
4. 全量四项门禁零错误零警告通过：`task check`、`go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`、`web` Vitest（0 warnings）、`git diff --check`。
