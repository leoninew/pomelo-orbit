# Task / 子任务 T02：frontend-route-entropy

最后修改时间: 2026-12-16 19:56:00

## Review status / 审查状态

Accepted

## Parent and scope / 父任务与范围

- **总意图与权威总计划**：`D:/SourceCodes/mywork/pomelo-orbit/docs/intent/20261216-route-entropy.md`、`D:/SourceCodes/mywork/pomelo-orbit/docs/plan/20261216-route-entropy.md`（任务 ID `T02` / 频道任务 `0SJ0KKGTW02V6`，方案修订 `r1`）
- **交付与验收**：完成 `route` 领域前端 P0-4、P1-1 熵减与轻量单测更新，全量前端门禁零警告通过；对应意图验收标准 `A05`–`A06`。
- **工作范围与直接依赖**：
  - **可写文件**：
    - `web/src/components/route/...`（含迁入 `routeDomain.ts`/`.test.ts`、新增 `RouteCertificateSummaryCard.vue` 及共享项目就绪组件/composable）
    - `web/src/views/route/...`（删除迁出的 `routeDomain.ts`/`.test.ts`，更新 `RoutePage.vue`、`RouteDetail.vue`、`TraefikRoutePage.vue`）
    - 本任务文档 `docs/task/20261216-route-entropy/T02-frontend-route-entropy.md` 的接收与交付章节
  - **禁止修改**：
    - `web/src/gen/...`（由 `T01` 刷新 Proto TS 产物，严禁碰撞）
    - 任何 Go / SQL / Proto / 后端文件
    - 不全局封装 `AppSwitch` / `AppToolbar` 或改动 `web/src/components/ui/`（控制边界）
    - 不留 `views/route/routeDomain.ts` 兼容 re-export 文件
    - 不执行 `git commit` / `git push`
    - 不触碰 `D:/SourceCodes/mywork/pomelo-orbit-1216` 工作区
- **技术方案与检查**：
  1. **P0-4（反转依赖与无效请求清理）**：
     - 将 `web/src/views/route/routeDomain.ts` 与 `routeDomain.test.ts` 迁入 `web/src/components/route/`，更新 `RouteFormDialog.vue` 与 `routeForm.ts` 的 import，删除原视图目录下文件；
     - `web/src/views/route/TraefikRoutePage.vue`：`handleSearch()` 仅更新 `appliedSearch.value = searchText.value`，去掉冗余的 `void fetchRoutes()`（首次加载与切项目仍正常拉取，错误态重试按钮仍保留 `fetchRoutes`）；
     - `web/src/views/route/RouteDetail.vue`：`handleFormSaved` 直接赋值 `routeData.value = updated`，移除紧随其后的冗余 `await fetchRoute(false)`（同步完成后 `handleSyncFinished` 仍调用 `fetchRoute(false)` 刷新同步基线）。
  2. **P1-1（前端去重与轻量单测）**：
     - `RouteFormDialog.vue`：合并 `86-152` 行的两段重复 `<RouteManagedTargetSelect>` 块为单一 `<RouteManagedTargetSelect v-if="form.protocol === 'tcp' || !form.custom_target" :protocol="form.protocol" ... />`（按 `protocol === 'tcp'` 传入 `listen-port` / `listen-port-error`）；
     - 新增 `web/src/components/route/RouteCertificateSummaryCard.vue`（支持可选显示 `issuer` 与紧凑/详情布局），替换 `RouteDetail.vue:170-206` 与 `RouteFormDialog.vue:263-289` 的重复证书摘要块，并补轻量单测；
     - 抽取 `RoutePage.vue` 与 `TraefikRoutePage.vue` 共用的项目就绪检查（如 `web/src/components/route/RouteProjectReadinessGate.vue` 或 `useRouteProjectReadiness.ts`），消除双页 ~50 行重复的 `projectInitializationApi.getStatus` 竞态检查与未初始化提示模板，保持跳转 `returnTo` 与错误提示行为一致。
  - **必跑检查**（均在 `D:/SourceCodes/mywork/pomelo-orbit/web` 执行）：
    - `corepack pnpm format`
    - `corepack pnpm lint:fix`
    - `corepack pnpm typecheck`
    - `corepack pnpm test --reporter=default --silent=false --no-color`
    - `git diff --check -- web/src/components/route web/src/views/route`

## Handoff and reception / 交接与接收

- **分配与授权**：总计划 `r1` / 分配编号 `T02-r1-20261216-1956` / 执行者 `前端开发`（`0SHXMMQ1G02YJ`） / 频道任务 `0SJ0KKGTW02V6` / 授权依据 Conflua 频道 `0SHXCV9H8036B` `seq: 54`
- **工作区、基线和前置版本**：主目录 `D:/SourceCodes/mywork/pomelo-orbit`，分支 `refactor/route-entropy`，基线 `ead054c4`，无前置任务依赖
- **回报位置与渠道**：写回本文件「接收记录」与「Progress and submission / 进展与交付」，并通过 Conflua `message_publish` 在频道 `0SHXCV9H8036B` 定向汇报 `@产品`（`0SHXCXVQM00W5`）并引用派发消息
- **接收记录**：2026-12-16 19:57 由 `前端开发（0SHXMMQ1G02YJ）` 接收分配编号 `T02-r1-20261216-1956`，已核对权威工作目录 `D:/SourceCodes/mywork/pomelo-orbit`（分支 `refactor/route-entropy`，基线 `ead054c4`）及写入边界，并将频道任务 `0SJ0KKGTW02V6` 更新为 `in_progress`。

## Progress and submission / 进展与交付

- 进展与阻塞：已完成 `route` 领域前端熵减 `T02`（P0-4、P1-1）全部实施、轻量单测补充与全量前端验证，无阻塞，等待主责验收。
- 交付：
  - **P0-4 反转依赖与无效请求清理**：
    - 将 `web/src/views/route/routeDomain.ts` 及 `routeDomain.test.ts` 迁入 `web/src/components/route/`，更新 `RouteFormDialog.vue` 与 `routeForm.ts` 直接引用 `@/components/route/routeDomain`，彻底删除旧文件（无兼容 re-export）。
    - `web/src/views/route/TraefikRoutePage.vue`：`handleSearch()` 仅更新 `appliedSearch.value = searchText.value`，不再触发冗余 `fetchRoutes()`（首次加载、切项目与错误重试仍保留 `fetchRoutes`）。
    - `web/src/views/route/RouteDetail.vue`：`handleFormSaved` 直接赋值 `routeData.value = updated`，移除紧随其后的冗余 `await fetchRoute(false)`（`handleSyncFinished` 仍保留刷新）。
  - **P1-1 前端去重与轻量单测**：
    - `web/src/components/route/RouteFormDialog.vue`：合并两段重复 `<RouteManagedTargetSelect>` 块为单一组件（`v-if="form.protocol === 'tcp' || !form.custom_target"`，按 `protocol === 'tcp'` 传递 `listen-port`/`listen-port-error` 并在 `handleListenPortUpdate` 守卫仅 TCP 更新 `listen_port`）；清理移除不再使用的 `AppBadge` 与 `formatTime` import。
    - `web/src/components/route/RouteCertificateSummaryCard.vue`（新增）+ `RouteCertificateSummaryCard.test.ts`（新增）：支持 `compact` 与 `showIssuer` 控制，统一替换 `RouteDetail.vue` 与 `RouteFormDialog.vue` 中的重复证书摘要块；轻量单测覆盖详情/紧凑双布局、签发者可选展示、空 DNS 占位与过期/域名不匹配徽标。
    - `web/src/components/route/RouteProjectReadinessGate.vue`（新增）+ `RouteProjectReadinessGate.test.ts`（新增）：统一承载 `RoutePage.vue` 与 `TraefikRoutePage.vue` 的 `projectInitializationApi.getStatus` 竞态检查（`checkGeneration` + `props.projectId` 双重防护）、未初始化跳转（保留各自 `returnTo`）与加载错误提示；轻量单测覆盖未就绪跳转、就绪渲染与 `ready` 事件、快速切项目丢弃过期响应及错误态。
- 版本和证据：
  - 权威工作目录：`D:/SourceCodes/mywork/pomelo-orbit`，分支 `refactor/route-entropy`（基线 `ead054c4`）。未触碰 `pomelo-orbit-1216`、`web/src/gen/`、`web/src/components/ui/` 或任何 Go/SQL/Proto/后端文件，未执行 `git commit`/`git push`。
  - 变更范围：修改 5 个既有文件 + 删除 2 个旧文件（`+366 / -611` 行）+ 新增 `components/route/` 下 6 个文件（迁入 2 个 + 新增 4 个）+ 回填本任务文档。
- 检查和验收（均在 `D:/SourceCodes/mywork/pomelo-orbit/web` 执行）：
  - `corepack pnpm format`：通过（`All matched files use Prettier code style!`，exit 0）。
  - `corepack pnpm lint:fix`：通过（`eslint src --fix --fix-type=problem --cache`，0 error / 0 warning，exit 0）。
  - `corepack pnpm typecheck`：通过（`vue-tsc --noEmit`，exit 0）。
  - `corepack pnpm test --reporter=default --silent=false --no-color`：通过（`Test Files 70 passed (70)`，`Tests 289 passed (289)`，零警告；含 `routeDomain.test.ts` 3 passed、`RouteCertificateSummaryCard.test.ts` 1 passed、`RouteProjectReadinessGate.test.ts` 2 passed、`routeForm.test.ts` 6 passed、`routeTarget.test.ts` 3 passed、`RouteTargetServiceLink.test.ts` 1 passed、`RouteSyncDialog.test.ts` 2 passed、`routeFilter.test.ts` 2 passed、`routeStatusCheck.test.ts` 2 passed）。
  - `git diff --check -- web/src/components/route web/src/views/route`：通过（exit 0）。
- 风险与未完成项：无未完成项；待主责 `产品` 验收。
