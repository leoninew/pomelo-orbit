# Task / 任务：T02-frontend-deployment-entropy

最后修改时间: 2026-12-17 08:33:00

## Review status / 审查状态

Accepted

## Task metadata / 任务元数据

- **任务 ID / 分配编号**：`T02` / `T02-r1-20261217-0824`
- **频道任务 ID**：`0SJ5YM8R002XJ`
- **执行者**：`前端开发`（`0SJ0T6H5401DJ`）
- **关联文档**：`docs/intent/20261217-deployment-entropy.md`、`docs/plan/20261217-deployment-entropy.md`
- **权威工作区与基线**：`D:/SourceCodes/mywork/pomelo-orbit`，分支 `develop`（基线 `254d418f`，**严禁新开分支，严禁 `git commit`/`push`**）

## Write scope / 允许写范围（严格隔离）

- `web/src/api/deployment/*`（新增 `deployment.test.ts`，保持 `deployment.ts` 既有导出契约兼容）
- `web/src/components/deployment/*`
- `web/src/views/deployment/*`
- `web/src/composables/useDeploymentDirectory.ts`、`web/src/composables/useDeploymentDirectory.test.ts`
- `web/src/i18n/locales/zh-CN.ts`、`web/src/i18n/locales/en-US.ts`（**仅限** `deployment.*` 区块补充 `DeploymentDetail.vue` 缺失的文案 key，不动其他域）
- 本任务文档 `docs/task/20261217-deployment-entropy/T02-frontend-deployment-entropy.md`

**严禁触碰**：`web/src/gen/*`（由 `T01` 跑 `task proto` 刷新，且你移除 `deployment.created_at` 引用后无论刷新先后均零类型冲突）、`web/src/components/ui/*`、`web/src/router/*`、`web/src/views/{service,gateway,home}/*`、后端文件及 `D:/SourceCodes/mywork/pomelo-orbit-1216`。

## Scope & requirements / 实施要求（对应 `A05`–`A06`）

1. **A05 — 异步竞态、冷加载保护、自动刷新与平台重置（P0-6）**
   - `DeploymentDetail.vue`：
     - `loadDeployment` 引入递增请求序号、`activeProjectId` 核对与 `onUnmounted` 守卫，丢弃过期响应与过期错误（不覆写当前页、不误跳 `/deployments`）；冷加载 `activeProjectId` 为空时直接等待而非抛错踢回 `/deployments`。
     - `handleCancel` / `handleDelete` 补切路由/切项目/卸载守卫，且 `handleCancel` 优先透出后端真实错误信息（`err instanceof Error ? err.message : t('deployment.toast.cancelFailed')`）；弹窗在操作中防止关闭残留，关闭时清空 submitError。
     - `resetState()` 清空 `cancelSubmitError` 与 `deleteSubmitError`。
     - `startAutoRefresh()` 绑定当次启动时的 `(projectId, deploymentId)` 与卸载态，且遇到 403/404 等终态错误时停止轮询（保留短暂网络异常重试）。
   - `DeploymentPage.vue`：
     - `fetchDeployments`、`loadApps`、`handleDelete` 引入递增请求序号、`activeProjectId` 核对与 `onUnmounted` 守卫。
     - 修复 `watch(() => projectStore.activeProjectId, (next, prev) => ...)`：首次从空水合（`!prev && next`）时保留 URL `?application_id=` 筛选，不误清；真正切换项目（`prev && prev !== next`）时才重置筛选、清空列表/应用选项并移除 URL `application_id`；补 `watch(() => route.query.application_id, ...)` 响应同页路由参数切换。
     - 冷加载 `activeProjectId` 为空时静默等待，不误弹 `selectProjectRequired` toast；删除弹窗通过 `@update:open`（含 Esc/遮罩关闭）完整重置 `pendingDelete`/`deleteSubmitError`；操作按钮补齐 `type="button"`。
   - `web/src/composables/useDeploymentDirectory.ts`：`reset()` 补清 `platform: ''`（同步补 `useDeploymentDirectory.test.ts` 断言跨平台切换重置）。

2. **A06 — 死契约清理、i18n、弹窗/纯逻辑抽离与轻量零警告单测（P0-7 / P1-3）**
   - `DeploymentDetail.vue`：
     - 删除始终为空的“创建时间”（`deployment.created_at`）行（与 `T01` 移除 proto 死字段对齐）。
     - 将全部 18 处硬编码中文文案（`部署详情`、`取消`、`部署概况`、`部署 ID`、`状态`、`开始时间`、`完成时间`、`耗时`、`错误信息`、`执行配置`、`操作类型`、`触发方式`、`执行命令`、`未记录`、`操作日志`、`返回应用`、`返回版本`、`返回`）切换为 i18n（复用既有 `deployment.fields.*`/`common.*` key，缺失的在 `zh-CN.ts`/`en-US.ts` 的 `deployment` 下补齐），全部 `<button>` 补齐 `type="button"`。
     - 抽离纯解析函数（如 `parseDeploymentPullPolicy`）与操作确认弹窗（`DeploymentActionDialogs.vue` 或等效精炼结构），保持页面清爽可读。
   - `DeploymentDirectoryField.vue`：对齐 `AppInput` `@update:model-value` 事件契约（保持外部 props/emits 与 `DeploymentDirectoryField.test.ts` 100% 兼容）。
   - 遵循 `best-practices:frontend-unit-testing` 补齐轻量、零警告单测：
     - `web/src/api/deployment/deployment.test.ts`
     - `web/src/components/deployment/DeploymentPullPolicyField.test.ts`（并保持 `DeploymentDirectoryField.test.ts` 全绿）
     - `web/src/views/deployment/DeploymentPage.test.ts`
     - `web/src/views/deployment/DeploymentDetail.test.ts`
     - 更新 `web/src/composables/useDeploymentDirectory.test.ts`

## Mandatory checks / 必跑验证

1. `corepack pnpm format`（`web/`）
2. `corepack pnpm lint:fix`（`web/`）
3. `corepack pnpm typecheck`（`web/`）
4. `corepack pnpm test --reporter=default --silent=false --no-color src/api/deployment src/components/deployment src/views/deployment src/composables/useDeploymentDirectory.test.ts`（`web/`，必须零警告）
5. `corepack pnpm test --reporter=default --silent=false --no-color`（`web/`，全量零警告）
6. `git diff --check`（仓库根目录）

## Delivery report / 交付记录（执行者完成后回填）

- **进展与阻塞**：已完成 `T02`（分配编号 `T02-r1-20261217-0824`）全部 `A05`–`A06` 实施与全量零警告前端质量门禁验证，无阻塞项。
- **核心交付**：
  - **A05（异步竞态、冷加载保护、自动刷新与平台重置）**：
    - `web/src/views/deployment/DeploymentDetail.vue`：`loadDeployment`、`handleCancel`、`handleDelete` 引入递增请求序号、`activeProjectId` 核对与 `onUnmounted` 守卫，丢弃过期响应与错误；冷加载 `activeProjectId` 为空时静默等待不再误踢回 `/deployments`；`handleCancel` 优先透出后端真实错误消息；`resetState()` 同步清空 `cancelSubmitError` 与 `deleteSubmitError`；`startAutoRefresh()` 绑定当次 `(projectId, deploymentId)` 与卸载态，且遇 401/403/404 终态错误停止轮询（保留瞬时网络/5xx 重试）。
    - `web/src/views/deployment/DeploymentPage.vue`：`fetchDeployments`、`loadApps`、`handleDelete` 补齐递增请求序号、`activeProjectId` 核对与 `onUnmounted` 守卫；修复 `watch(() => projectStore.activeProjectId)` 首次从空水合保留 URL `?application_id=` 筛选，仅真正切换项目时才重置筛选与清理 URL；补齐 `watch(() => route.query.application_id)` 响应同页参数变更；冷加载无项目静默等待不误弹 toast；删除弹窗通过 `@update:open`（含 Esc/遮罩关闭）完整重置状态；操作按钮补齐 `type="button"`。
    - `web/src/composables/useDeploymentDirectory.ts`：`reset()` 补清 `platform: ''`。
  - **A06（死契约清理、i18n、弹窗/纯逻辑抽离与轻量零警告单测）**：
    - `web/src/views/deployment/DeploymentDetail.vue`：移除无效的 `deployment.created_at`“创建时间”行，全量清理 18 处硬编码中文改用 i18n（仅在 `web/src/i18n/locales/{zh-CN,en-US}.ts` 的 `deployment.*` 区块补齐缺失 key），全部 `<button>` 补齐 `type="button"`。
    - 新增纯逻辑模块 `web/src/views/deployment/deploymentDetail.ts`（`parseDeploymentPullPolicy`、`deploymentServiceLabel`、`isTerminalDeploymentRefreshError`）与确认弹窗组件 `web/src/views/deployment/components/DeploymentActionDialogs.vue`。
    - `web/src/components/deployment/DeploymentDirectoryField.vue`：对齐 `AppInput` `@update:model-value` 事件契约（保持外部 props/emits 与 `service`/`gateway` 复用 100% 兼容）。
    - 补齐/更新 5 组轻量零警告单测：`web/src/api/deployment/deployment.test.ts`、`web/src/components/deployment/DeploymentPullPolicyField.test.ts`、`web/src/composables/useDeploymentDirectory.test.ts`、`web/src/views/deployment/DeploymentPage.test.ts`、`web/src/views/deployment/DeploymentDetail.test.ts`（原有 `DeploymentDirectoryField.test.ts` 保持全绿）。
- **工作区、范围与基线证据**：
  - 工作区：`D:/SourceCodes/mywork/pomelo-orbit`，分支 `develop` @ `254d418f`（未新开分支，未执行 `git commit`/`git push`）。
  - 变更严格限定在 `web/src/api/deployment/deployment.test.ts`、`web/src/components/deployment/*`、`web/src/views/deployment/*`、`web/src/composables/useDeploymentDirectory*`、`web/src/i18n/locales/{zh-CN,en-US}.ts`（仅 `deployment.*`）及本任务文档；未触碰 `web/src/gen/*`（已与 `T01` 刷新后的 `DeploymentResp` 零冲突通过类型检查）、`web/src/components/ui/*`、`web/src/router/*`、其他业务视图、后端文件及 `pomelo-orbit-1216`。
- **实跑验证结果**：
  - `web/` 下 `corepack pnpm format`：通过（All matched files use Prettier code style）。
  - `web/` 下 `corepack pnpm lint:fix`：通过（0 error、0 warning）。
  - `web/` 下 `corepack pnpm typecheck`：通过（`vue-tsc --noEmit` 0 error）。
  - `web/` 下 `corepack pnpm test --reporter=default --silent=false --no-color src/api/deployment src/components/deployment src/views/deployment src/composables/useDeploymentDirectory.test.ts`：6 passed / 14 passed，零警告、零 stderr。
  - `web/` 下 `corepack pnpm test --reporter=default --silent=false --no-color`：102 passed / 357 passed，零警告、零 stderr。
  - 仓库根目录 `git diff --check`：通过（退出码 0）。
- **风险与未完成项**：无。频道任务 `0SJ5YM8R002XJ` 保持 `in_progress`，待 `@产品` 验收后置 `done`。
