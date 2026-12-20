# Task / 子任务 T02：frontend-application-entropy

最后修改时间: 2026-12-16 22:20:00

## Review status / 审查状态

Accepted

## Parent and scope / 父任务与范围

- **总意图与权威总计划**：`D:/SourceCodes/mywork/pomelo-orbit/docs/intent/20261216-application-entropy.md`、`D:/SourceCodes/mywork/pomelo-orbit/docs/plan/20261216-application-entropy.md`（任务 ID `T02` / 频道任务 `0SJ1GVJTM03VR`，方案修订 `r1`）
- **交付与验收**：完成 `application` 领域前端 P0-3、P0-4、P1-3 竞态与交互缺陷修复、不可达死分支清理、跨页共享弹窗抽取、三大巨石页拆解与轻量零警告单测补齐；对应验收标准 `A04`–`A06`。
- **工作范围与直接依赖**：
  - **可写文件**：
    - `web/src/views/application/...`（重构 `ApplicationPage.vue`、`ApplicationDetail.vue`、`VersionDetail.vue`、`VersionComponentDetail.vue`、`VersionsPage.vue`、`componentForm.ts`、`components/*`，新增共享弹窗/抽屉与 8 个配置分组 Section 及轻量单测）
    - `web/src/components/application/...`（仅如有需要微调或补测，不破坏 `ControlledFileWritePolicy.vue` 被 `service` 域复用的既有 props/emits 契约）
    - 本任务文档 `docs/task/20261216-application-entropy/T02-frontend-application-entropy.md` 的接收与交付章节
  - **禁止修改**：
    - `web/src/gen/*`、`web/src/api/application/application.ts`、`web/src/router/*`、`web/src/components/ui/*`
    - `web/src/views/service/*`、`web/src/views/deployment/*` 及其他业务域前端文件
    - 后端与数据库任何文件；保留 `/versions` 路由对应的 `VersionsPage.vue`（仅修复竞态与越界跳转，不删除）
    - 不新开分支，不执行 `git commit` / `git push`
    - 不触碰 `D:/SourceCodes/mywork/pomelo-orbit-1216` 工作区
- **技术方案与检查**：
  1. **P0-3（修复详情页非响应式路由参数与全页异步竞态）**：
     - `VersionDetail.vue`、`VersionComponentDetail.vue`、`ApplicationDetail.vue`：将 `route.params.*`（及 `ApplicationDetail` 的 `applicationId` prop）全部改为响应式 `computed`，监听 `[routeParam, () => projectStore.activeProjectId]`，切换时重新加载并同步关闭打开中的弹窗与抽屉；为所有异步请求引入递增请求序号（`loadRequestSeq` 等）与 `onUnmounted` 失效守卫，丢弃过期响应与过期错误（避免切走/切项目后弹过期 toast 或误跳路由）。
     - `ApplicationPage.vue`：补齐 `watch(() => projectStore.activeProjectId, ...)`、列表加载请求序号防护与切项目关闭弹窗。
     - `ApplicationDetail.vue`：修复 `loadVersions` 页码回退递归触发双次 `loadVersionDetails` 与 loading 状态错乱；修复 `loadVersionDetails` 切项目早退导致 `versionDetailLoadState[versionId]` 永久卡死在 `'loading'` 的缺陷。
     - `VersionsPage.vue`：为 `loadApplications()` 补齐递增请求序号、`activeProjectId` 核对与 `onUnmounted` 守卫，防止卸载或切走页面后仍执行 `router.replace({ path: '/versions', ... })` 把用户拉回 `/versions`。
     - Compose 预览抽屉（`VersionPreviewDrawer.vue`）：为 `previewVersion` 补齐递增请求序号与打开态守卫，防止快速切换 `join_traefik_network` 导致旧响应覆写新内容。
  2. **P0-4（修复真实交互/校验 Bug 与消除保存后多余重拉）**：
     - `VersionDetail.vue`：将错放在 Compose Preview 抽屉的 `basicSubmitError` 移回版本基础信息编辑弹窗（`VersionFormDialog`），修复 `saveBasic` 允许纯空白 `label` 及提交未 `trim` 的问题；移除 `VersionComponentsCard` 上错误绑定的 `@search="fetchVersion"`（保留本地过滤，同步精简 `VersionComponentsCard.vue` 无用 `search` emit / `loading` prop）；Fork 按钮补 `:disabled="operating"`；组件创建/编辑弹窗补齐缺失的 `entrypoint` 字段；`VersionDetail` 加载失败回退路径改为 `/applications`（而非遗留 `/versions`）。
     - `VersionComponentDetail.vue`：修复 `pull_policy` `SelectControl` 缺失 `:invalid` 与清错回调、Identity 弹窗不展示提交错误、Resources 弹窗 `resourcesFormError` 未赋值、`messageFor` 漏 `'devices'` 分支导致非法设备回落通用文案、Healthcheck 弹窗无法清除已配置 healthcheck、删除成功后关闭确认弹窗、以及字段校验与 `componentForm.ts` 之间 `trim` / `Number.isSafeInteger` 漂移；清理所有硬编码中文标题（`来源版本`、`编辑组件`、`编辑 Healthcheck`、`编辑 Resources`、`添加/编辑 Mount/Dependency/Port` 等）统一改用既有 i18n key。
     - 修正 `ApplicationPage.vue` kind `AppBadge` 缺少 `:tone="applicationKindTone(app.kind)"` 及 `handleCreateOk`/`handleEditOk` 未 `trim` `name`；修正 `ApplicationFormFields.vue:37` 硬编码 `model-value="standard"` 为 `:model-value="form.kind"`。
     - 消除 4 处保存后多余重拉：`ApplicationDetail.vue` 的 `handleEditOk`、`saveVersion`、`handlePublish`/`handleUnpublish` 及 `VersionDetail.vue` 的 `createComponent` 直接消费接口返回体更新本地状态。
  3. **P1-3（清理死分支、抽离跨页弹窗、拆解三大巨石页与补齐轻量单测）**：
     - 删除 `VersionComponentDetail.vue` 全仓 0 入口的不可达 `isNew`（`componentId === 'new'`）死分支（约 150 行）；删除 `componentForm.ts` 零生产调用的 `componentEnvRequestFromForm` 与死错误字面量 `'command'`；将 policy/source_type/condition/ulimit 选项常量与字段校验统一收拢至 `web/src/views/application/componentForm.ts`（删除 `VersionComponentDetail.vue` ~185 行重复校验，单源维护无漂移）。
     - 在 `web/src/views/application/components/` 提取 6 套跨页共享弹窗/抽屉，彻底消除重复模板与逻辑：
       - `ApplicationEditDialog.vue`（供 `ApplicationPage` 与 `ApplicationDetail` 复用）
       - `VersionFormDialog.vue`（供 `ApplicationDetail` 与 `VersionDetail` 复用）
       - `VersionForkDialog.vue`（供 `ApplicationDetail` 与 `VersionDetail` 复用）
       - `VersionPreviewDrawer.vue`（供 `ApplicationDetail` 与 `VersionDetail` 复用，内置预览请求序号防护）
       - `ComponentBasicDialog.vue`（供 `ApplicationDetail`、`VersionDetail`、`VersionComponentDetail` 复用，支持创建含身份字段与编辑模式，统一含 `entrypoint`）
       - `ComponentIdentityDialog.vue`（供 `ApplicationDetail` 与 `VersionComponentDetail` 复用，内联展示提交错误）
     - 将 2,763 行 `VersionComponentDetail.vue` 拆为页面编排（~350 行）+ 8 个按配置分组的 Section 组件（`ComponentHealthcheckSection.vue`、`ComponentDependenciesSection.vue`、`ComponentEndpointsSection.vue`、`ComponentMountsSection.vue`、`ComponentTmpfsSection.vue`、`ComponentResourcesSection.vue`、`ComponentDevicesSection.vue`、`ComponentUlimitsSection.vue`，彻底消除多态 `recordDialogGroup` 巨型弹窗）；`ApplicationDetail.vue`（1,321→~400 行）与 `VersionDetail.vue`（934→~260 行）同步瘦身。
     - 按 `best-practices:frontend-unit-testing` 补齐轻量零警告单测：
       - 扩展 `web/src/views/application/componentForm.test.ts`（覆盖 `componentFormFromResponse`、`componentDevicesRequestFromForm` 及统一字段校验）
       - 新增 `web/src/views/application/versionTree.test.ts`、`ApplicationPage.test.ts`、`ApplicationDetail.test.ts`、`VersionDetail.test.ts`、`VersionComponentDetail.test.ts`（按需补充关键子组件单测如 `ComponentBasicDialog.test.ts`）
     - 严格遵守 `AGENTS.md` 排版与共享组件约束（非代码/命令/日志文字不使用 12px，不散落底层 Reka primitives，表格 ID 列完整展示）。
  - **必跑检查**（在 `D:/SourceCodes/mywork/pomelo-orbit/web` 执行）：
    - `corepack pnpm format`
    - `corepack pnpm lint:fix`
    - `corepack pnpm typecheck`
    - `corepack pnpm test --reporter=default --silent=false --no-color src/components/application src/views/application`
    - `corepack pnpm test --reporter=default --silent=false --no-color`
    - `git diff --check`（在项目根目录）

## Handoff and reception / 交接与接收

- **分配与授权**：总计划 `r1` / 分配编号 `T02-r1-20261216-2204` / 执行者 `前端开发`（`0SJ0T6H5401DJ`） / 频道任务 `0SJ1GVJTM03VR` / 授权依据 Conflua 频道 `0SJ0T1CXC0381` `seq: 21`
- **工作区、基线和前置版本**：主目录 `D:/SourceCodes/mywork/pomelo-orbit`，当前分支 `develop`，基线 `a8fb4a89`，无前置任务依赖
- **回报位置与渠道**：写回本文件「接收记录」与「Progress and submission / 进展与交付」，并将频道任务 `0SJ1GVJTM03VR` 更新为 `in_progress`，完成后通过 Conflua `message_publish` 在频道 `0SJ0T1CXC0381` 定向汇报 `@产品`（`0SJ0T41HW03P3`）并引用派发消息
- **接收记录**：已于 2026-12-16 22:06 核对总意图、总计划（`r1`）、任务文档及频道任务 `0SJ1GVJTM03VR`（已更新为 `in_progress`），确认工作区 `D:/SourceCodes/mywork/pomelo-orbit` 位于 `develop` @ `a8fb4a89`（无前置依赖，写范围严格限定于 `web/src/views/application/`、必要时 `web/src/components/application/` 及本任务文档），开始实施。

## Progress and submission / 进展与交付

- 进展与阻塞：已完成 `T02`（分配编号 `T02-r1-20261216-2204`）全部 P0-3、P0-4、P1-3 实施与全量零警告前端质量验证，无阻塞项。
- 交付：
  - **P0-3（响应式路由参数与异步竞态防护）**：
    - `VersionDetail.vue`、`VersionComponentDetail.vue`、`ApplicationDetail.vue` 的路由参数与 prop 改为响应式 `computed`，监听 `[param, () => projectStore.activeProjectId]` 并在切换时同步关闭所有打开中的弹窗与抽屉。
    - 5 个页面（`ApplicationPage.vue`、`ApplicationDetail.vue`、`VersionDetail.vue`、`VersionComponentDetail.vue`、`VersionsPage.vue`）及 `VersionPreviewDrawer.vue` 全部补齐递增请求序号、`activeProjectId` 核对与 `onUnmounted` 失效守卫，丢弃过期响应与过期错误。
    - `ApplicationDetail.vue` 修复 `loadVersions` 页码回退递归触发双次加载与 `loadVersionDetails` 切项目早退卡死 `'loading'` 的缺陷。
    - `VersionsPage.vue` 保留路由组件，修复卸载或切走页面后过期响应触发 `router.replace('/versions')` 拉回的问题。
  - **P0-4（交互/校验缺陷修复与多余重拉消除）**：
    - `VersionDetail.vue` 将 `basicSubmitError` 移回版本编辑弹窗（`VersionFormDialog.vue`），修复 `saveBasic` 空白校验与 `trim`；移除 `VersionComponentsCard` 上错误绑定的 `@search="fetchVersion"` 并精简 `VersionComponentsCard.vue` 无用 `search` emit / `loading` prop；Fork 按钮补 `:disabled="operating"`；组件弹窗统一含 `entrypoint`；加载失败回退改为 `/applications`。
    - `VersionComponentDetail.vue` 与新拆分的 8 个 Section 及共享弹窗修复 `pull_policy` `:invalid` 与清错回调、Identity 弹窗内联错误展示、Resources 弹窗 `submitError` 赋值与展示、`componentFormErrorMessage` `'devices'` 分支、Healthcheck 清空开关、删除后关闭确认弹窗、`trim`/`Number.isSafeInteger` 校验对齐，并清除全部硬编码中文标题统一改用既有 i18n key。
    - `ApplicationPage.vue` 为 kind `AppBadge` 补 `:tone="applicationKindTone(app.kind)"` 并 `trim` 创建/编辑 `name`；`ApplicationFormFields.vue` 修正硬编码 `model-value="standard"` 为 `:model-value="form.kind"`。
    - 消除 4 处保存后多余重拉：`ApplicationDetail.vue` 的应用编辑、版本编辑、发布/取消发布与 `VersionDetail.vue` 的创建组件均直接消费接口响应更新本地状态。
  - **P1-3（清理死分支、跨页弹窗抽取、三大巨石页拆解与单测补齐）**：
    - 删除 `VersionComponentDetail.vue` 不可达 `isNew` 分支与多态 `recordDialogGroup` 巨型弹窗；删除 `componentForm.ts` 零调用的 `componentEnvRequestFromForm` 与死错误字面量 `'command'`，集中收拢选项常量、字段校验与错误文案映射。
    - 在 `web/src/views/application/components/` 提取 6 套跨页共享弹窗/抽屉：`ApplicationEditDialog.vue`、`VersionFormDialog.vue`、`VersionForkDialog.vue`、`VersionPreviewDrawer.vue`、`ComponentBasicDialog.vue`、`ComponentIdentityDialog.vue`。
    - 将 `VersionComponentDetail.vue` 拆为页面编排 + 8 个配置分组 Section：`ComponentHealthcheckSection.vue`、`ComponentDependenciesSection.vue`、`ComponentEndpointsSection.vue`、`ComponentMountsSection.vue`、`ComponentTmpfsSection.vue`、`ComponentResourcesSection.vue`、`ComponentDevicesSection.vue`、`ComponentUlimitsSection.vue`。
    - 页面行数变化：`VersionComponentDetail.vue`（2,763→489 行，-82%）、`VersionDetail.vue`（934→504 行，-46%）、`ApplicationDetail.vue`（1,321→959 行，-27%）、`ApplicationPage.vue`（451→392 行）、`VersionsPage.vue`（166 行）。
    - 扩展 `web/src/views/application/componentForm.test.ts`（21 个用例），新增 `versionTree.test.ts`、`ApplicationPage.test.ts`、`ApplicationDetail.test.ts`、`VersionDetail.test.ts`、`VersionComponentDetail.test.ts`、`VersionsPage.test.ts`、`components/ComponentBasicDialog.test.ts` 共 7 个轻量零警告单测文件。
- 版本和证据：
  - 工作区与基线：`D:/SourceCodes/mywork/pomelo-orbit`，分支 `develop` @ `a8fb4a89`（未新开分支，未执行 `git commit`/`git push`）。
  - 变更范围仅限 `web/src/views/application/`（9 个修改文件、21 个新增组件与单测文件）及本任务文档；未触碰 `web/src/gen/*`、`web/src/api/*`、`web/src/router/*`、`web/src/components/ui/*`、`web/src/components/application/*`、其他前端域、后端文件及 `pomelo-orbit-1216`。
- 检查和验收：
  - `web/` 下 `corepack pnpm format`：通过（All matched files use Prettier code style）。
  - `web/` 下 `corepack pnpm lint:fix`：通过（0 error、0 warning）。
  - `web/` 下 `corepack pnpm typecheck`：通过（`vue-tsc --noEmit` 0 error）。
  - `web/` 下 `corepack pnpm test --reporter=default --silent=false --no-color src/components/application src/views/application`：通过（9 个测试文件、35 个用例全过，零警告、零 stderr）。
  - `web/` 下 `corepack pnpm test --reporter=default --silent=false --no-color`：通过（87 个测试文件、328 个用例全过，零警告、零 stderr）。
  - 根目录 `git diff --check`：通过（退出码 0）。
  - 对应验收标准 `A04`–`A06` 均已满足。
- 风险与未完成项：无。保持频道任务 `0SJ1GVJTM03VR` 为 `in_progress`，待 `@产品` 审查验收后由主责统一收口。
