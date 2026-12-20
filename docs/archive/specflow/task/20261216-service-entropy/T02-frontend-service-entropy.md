# Task / 子任务 T02：frontend-service-entropy

最后修改时间: 2026-12-16 21:20:00

## Review status / 审查状态

Accepted

## Parent and scope / 父任务与范围

- **总意图与权威总计划**：`D:/SourceCodes/mywork/pomelo-orbit/docs/intent/20261216-service-entropy.md`、`D:/SourceCodes/mywork/pomelo-orbit/docs/plan/20261216-service-entropy.md`（任务 ID `T02` / 频道任务 `0SJ14G4G002AJ`，方案修订 `r1`）
- **交付与验收**：完成 `service` 领域前端 P0-4、P0-5、P1-3 竞态修复、共享 Deploy/Stop 弹窗抽取、三大巨石页拆解与轻量单测补齐，并通过前端检查与零警告单测；对应验收标准 `A05`–`A06`。
- **工作范围与直接依赖**：
  - **可写文件**：
    - `web/src/components/service/...`（新增共享 `ServiceDeployDialog.vue`、`ServiceStopDialog.vue` 及轻量单测）
    - `web/src/views/service/...`（重构 `ServicePage.vue`、`ServiceDetail.vue`、`ServiceComponentDetail.vue`，拆离 `components/ServiceCreateDialog.vue`、`components/ServiceCopyDialog.vue`、`components/ServiceBasicEditDialog.vue`、`components/ServiceComposePreviewDrawer.vue`、`components/ServiceComponentEndpointDialog.vue`、`serviceComponentOverlay.ts` 及轻量单测）
    - 本任务文档 `docs/task/20261216-service-entropy/T02-frontend-service-entropy.md` 的接收与交付章节
  - **禁止修改**：
    - `web/src/gen/*`（`web/src/gen/proto/orbit/v1/service/service.ts` 由 `T01` 经 `task proto` 独占刷新）
    - `web/src/components/ui/*` 及其他业务域前端文件
    - 后端与数据库任何文件；不做全站 `reka-ui` 封装或全站 i18n 大改造
    - 不新开分支，不执行 `git commit` / `git push`
    - 不触碰 `D:/SourceCodes/mywork/pomelo-orbit-1216` 工作区
- **技术方案与检查**：
  1. **P0-4（修复异步加载竞态与路由/项目切换响应）**：
     - `ServicePage.vue`：`fetchServices` 引入递增请求序号 `loadRequestSeq`（及 `onUnmounted` 失效保护），确保翻页/筛选/搜索/切项目时过期响应与过期异常均被丢弃；切项目同步关闭打开中的创建/部署/停止/状态检查弹窗。
     - `ServiceDetail.vue`：`load()` 引入递增请求序号并监听 `[serviceId, () => projectStore.activeProjectId]`；切项目/切换服务时关闭弹窗与抽屉；`ServiceCopyDialog` 的目标项目目录加载同样加入请求序号防护。
     - `ServiceComponentDetail.vue`：`serviceId` 与 `componentId` 改为响应式 `computed`，监听 `[serviceId, componentId, () => projectStore.activeProjectId]` 并引入请求序号防护；`save()` 直接消费 `updateComponent` 返回的 `ServiceComponentResp` 更新 `detail` 并重建草稿状态（不再重拉 `serviceApi.get` + `getComponent`）。
  2. **P0-5（提取共享 Deploy / Stop 弹窗）**：
     - 在 `web/src/components/service/` 新建 `ServiceDeployDialog.vue` 与 `ServiceStopDialog.vue`，供 `ServicePage.vue` 与 `ServiceDetail.vue` 复用，彻底消除约 260 行重复模板与状态逻辑，保留版本选择、目录校验、`DeploymentPullPolicyField`、`force_recreate`、`join_traefik_network`、`ensureProjectExecutionReady`、告警 toast、停止后跳转 `/deployment/:id` 或回调刷新行为。
  3. **P1-3（拆解三大巨石页与补齐轻量单测）**：
     - `ServicePage.vue` 拆出 `components/ServiceCreateDialog.vue`（含应用选择加载版本竞态防护、code 自动建议与后端 code 冲突内联回显）。
     - `ServiceDetail.vue` 拆出 `components/ServiceCopyDialog.vue`、`components/ServiceBasicEditDialog.vue`、`components/ServiceComposePreviewDrawer.vue`。
     - `ServiceComponentDetail.vue` 将草稿初始化、overlay payload 组装、endpoint 校验与 diff 判定抽入 `serviceComponentOverlay.ts`（附纯单测），将 Endpoint 编辑弹窗抽为 `components/ServiceComponentEndpointDialog.vue`。
     - 按 `best-practices:frontend-unit-testing` 补齐 `ServiceDeployDialog.test.ts`、`ServiceStopDialog.test.ts`、`serviceComponentOverlay.test.ts`、`ServicePage.test.ts`、`ServiceDetail.test.ts`（全量零警告）。
     - 严格遵守 `AGENTS.md` 排版与共享组件约束（非代码文字不使用 12px，不散落底层 Reka primitives）。
  - **必跑检查**（在 `D:/SourceCodes/mywork/pomelo-orbit/web` 执行）：
    - `corepack pnpm format`
    - `corepack pnpm lint:fix`
    - `corepack pnpm typecheck`
    - `corepack pnpm test --reporter=default --silent=false --no-color src/components/service src/views/service`
    - `corepack pnpm test --reporter=default --silent=false --no-color`
    - `git diff --check`（在项目根目录）

## Handoff and reception / 交接与接收

- **分配与授权**：总计划 `r1` / 分配编号 `T02-r1-20261216-2110` / 执行者 `前端开发`（`0SJ0T6H5401DJ`） / 频道任务 `0SJ14G4G002AJ` / 授权依据 Conflua 频道 `0SJ0T1CXC0381` `seq: 12`
- **工作区、基线和前置版本**：主目录 `D:/SourceCodes/mywork/pomelo-orbit`，当前分支 `develop`，基线 `2c3165ad`，无前置任务依赖
- **回报位置与渠道**：写回本文件「接收记录」与「Progress and submission / 进展与交付」，并将频道任务 `0SJ14G4G002AJ` 更新为 `in_progress`，完成后通过 Conflua `message_publish` 在频道 `0SJ0T1CXC0381` 定向汇报 `@产品`（`0SJ0T41HW03P3`）并引用派发消息
- **接收记录**：已于 2026-12-16 21:11 核对总意图、总计划（`r1`）、任务文档及频道任务 `0SJ14G4G002AJ`（已更新为 `in_progress`），确认工作区 `D:/SourceCodes/mywork/pomelo-orbit` 位于 `develop` @ `2c3165ad`（无前置依赖，写范围严格限定于 `web/src/components/service/`、`web/src/views/service/` 及本任务文档），开始实施。

## Progress and submission / 进展与交付

- **进展与阻塞**：无阻塞；已完成 P0-4、P0-5、P1-3 全部实施、轻量化单测补齐及全量零警告门禁检查，等待主责审查验收（频道任务 `0SJ14G4G002AJ` 维持 `in_progress`，由主责验收后置 `done`）。
- **交付**：
  - **P0-4（修复三大页异步加载竞态与路由/项目切换漏响应）**：
    - `web/src/views/service/ServicePage.vue`：`fetchServices` 引入递增请求序号 `loadRequestSeq` 及 `onUnmounted` 失效保护，丢弃翻页/筛选/搜索/切项目过程中的过期响应与过期错误；切项目同步关闭打开中的状态检查/创建/部署/停止弹窗；`ServiceCreateDialog.vue` 同步为应用列表与版本列表加载加入请求序号防护。
    - `web/src/views/service/ServiceDetail.vue`：`load()` 引入递增请求序号 `loadRequestSeq` 及 `onUnmounted` 失效保护，同时监听 `[serviceId, () => projectStore.activeProjectId]` 并在切换时关闭弹窗与抽屉；`ServiceCopyDialog.vue` 目标项目目录加载同步加入 `directoryRequestSeq` 防护。
    - `web/src/views/service/ServiceComponentDetail.vue`：`serviceId` 与 `componentId` 改为响应式 `computed`，监听 `[serviceId, componentId, () => projectStore.activeProjectId]` 并引入 `loadRequestSeq` 竞态防护；`save()` 直接消费 `serviceApi.updateComponent` 返回的 `ServiceComponentResp` 刷新 `detail` 与草稿状态（含 `savedEnvironmentRows`），不再重拉 `serviceApi.get` + `getComponent` 双接口。
  - **P0-5（提取共享 Deploy / Stop 弹窗）**：
    - 新建 `web/src/components/service/ServiceDeployDialog.vue` 与 `web/src/components/service/ServiceStopDialog.vue`，在 `ServicePage.vue` 与 `ServiceDetail.vue` 两页复用，彻底消除约 260 行重复模板与状态逻辑，完整保留版本选择、目录校验、`DeploymentPullPolicyField`、`force_recreate`、`join_traefik_network`、`ensureProjectExecutionReady`、告警 toast、切项目关闭、停止后跳转 `/deployment/:id` 或回调刷新。
  - **P1-3（拆解三大巨石页与补齐轻量单测）**：
    - `ServicePage.vue`（841 行 → 434 行）：抽离 `web/src/views/service/components/ServiceCreateDialog.vue` 并复用共享 Deploy/Stop 弹窗。
    - `ServiceDetail.vue`（913 行 → 465 行）：抽离 `web/src/views/service/components/ServiceCopyDialog.vue`、`ServiceBasicEditDialog.vue`、`ServiceComposePreviewDrawer.vue` 并复用共享 Deploy/Stop 弹窗。
    - `ServiceComponentDetail.vue`（1168 行 → 918 行）：抽离纯逻辑 `web/src/views/service/serviceComponentOverlay.ts`（草稿初始化、overlay/env payload 组装、endpoint 归一化与校验、diff 判定）与 `web/src/views/service/components/ServiceComponentEndpointDialog.vue`。
    - 按 `best-practices:frontend-unit-testing` 新增 5 个轻量单测文件：`web/src/components/service/ServiceDeployDialog.test.ts`（2 用例）、`web/src/components/service/ServiceStopDialog.test.ts`（2 用例）、`web/src/views/service/serviceComponentOverlay.test.ts`（3 用例）、`web/src/views/service/ServicePage.test.ts`（2 用例）、`web/src/views/service/ServiceDetail.test.ts`（2 用例），与既有 4 个 service 单测合计 9 files / 24 tests 全部零警告通过。
- **版本和证据**：
  - 工作区：`D:/SourceCodes/mywork/pomelo-orbit`（当前分支 `develop` @ `2c3165ad`，未新建分支、未 commit/push）。
  - 修改/新增文件（严格限定于 T02 可写范围）：
    - 新增：`web/src/components/service/ServiceDeployDialog.vue`、`web/src/components/service/ServiceDeployDialog.test.ts`、`web/src/components/service/ServiceStopDialog.vue`、`web/src/components/service/ServiceStopDialog.test.ts`、`web/src/views/service/components/ServiceCreateDialog.vue`、`web/src/views/service/components/ServiceCopyDialog.vue`、`web/src/views/service/components/ServiceBasicEditDialog.vue`、`web/src/views/service/components/ServiceComposePreviewDrawer.vue`、`web/src/views/service/components/ServiceComponentEndpointDialog.vue`、`web/src/views/service/serviceComponentOverlay.ts`、`web/src/views/service/serviceComponentOverlay.test.ts`、`web/src/views/service/ServicePage.test.ts`、`web/src/views/service/ServiceDetail.test.ts`
    - 修改：`web/src/views/service/ServicePage.vue`、`web/src/views/service/ServiceDetail.vue`、`web/src/views/service/ServiceComponentDetail.vue`、`docs/task/20261216-service-entropy/T02-frontend-service-entropy.md`
- **检查和验收**：
  - `corepack pnpm format`（`web/`）：通过（`All matched files use Prettier code style!`）
  - `corepack pnpm lint:fix`（`web/`）：通过（0 errors, 0 warnings）
  - `corepack pnpm typecheck`（`web/`）：通过（`vue-tsc --noEmit` 0 errors）
  - `corepack pnpm test --reporter=default --silent=false --no-color src/components/service src/views/service`（`web/`）：通过（9 files / 24 tests passed，0 warnings）
  - `corepack pnpm test --reporter=default --silent=false --no-color`（`web/`）：通过（80 files / 313 tests passed，0 warnings）
  - `git diff --check`（仓库根目录）：通过（exit code 0）
- **风险与未完成项**：
  - 严格未触碰 `web/src/gen/*`、`web/src/components/ui/*`、后端文件及 `pomelo-orbit-1216`，未新开分支、未 commit/push、未启动开发服务器；待 `T01` 经 `task proto` 刷新 `web/src/gen/proto/orbit/v1/service/service.ts` 后，由主责于 `T03` 审查真实 diff 并执行跨端全量门禁复验。
