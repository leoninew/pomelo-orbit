# Task / 子任务 T02：frontend-gateway-entropy

最后修改时间: 2026-12-16 20:59:30

## Review status / 审查状态

Accepted

## Parent and scope / 父任务与范围

- **总意图与权威总计划**：`D:/SourceCodes/mywork/pomelo-orbit/docs/intent/20261216-gateway-entropy.md`、`D:/SourceCodes/mywork/pomelo-orbit/docs/plan/20261216-gateway-entropy.md`（任务 ID `T02` / 频道任务 `0SJ0ZSBV402KF`，方案修订 `r1`）
- **交付与验收**：完成 `gateway` 领域前端 P0-5、P0-6、P1-3 跨视图依赖治理、加载竞态修复、千行页面拆解与轻量单测补齐，并通过前端检查与零警告单测；对应验收标准 `A05`–`A06`。
- **工作范围与直接依赖**：
  - **可写文件**：
    - `web/src/components/gateway/...`（新建共享表单/选项模块、配置编辑弹窗组件、运维弹窗组件及对应单测）
    - `web/src/views/gateway/...`（`GatewayDetail.vue`、新增 `GatewayDetail.test.ts`，并删除迁出的旧 `gatewayConfigForm.ts` 与 `gatewayConfigForm.test.ts`）
    - `web/src/views/project/ProjectInitializationPage.vue`（仅更新 `@/components/gateway/gatewayConfigForm` import 并复用共享选项常量，不改初始化向导流程与其余模板）
    - 本任务文档 `docs/task/20261216-gateway-entropy/T02-frontend-gateway-entropy.md` 的接收与交付章节
  - **禁止修改**：
    - `web/src/gen/*`（`web/src/gen/proto/orbit/v1/gateway/gateway.ts` 由 `T01` 经 `task proto` 独占刷新）
    - `web/src/components/ui/*` 及其他业务域前端文件
    - 后端与数据库任何文件
    - 不新开分支，不执行 `git commit` / `git push`
    - 不触碰 `D:/SourceCodes/mywork/pomelo-orbit-1216` 工作区
- **技术方案与检查**：
  1. **P0-5（消除跨视图导入、死函数与重复常量）**：
     - 将 `web/src/views/gateway/gatewayConfigForm.ts` 与 `gatewayConfigForm.test.ts` 迁入 `web/src/components/gateway/`，直接更新 `GatewayDetail.vue` 与 `ProjectInitializationPage.vue` 的 import，彻底删除旧路径文件（不留兼容 re-export）。
     - 删除零调用死函数 `gatewayUpdateRequestFromForm`；统一导出并复用 `NO_ACME_PROFILE_VALUE`、`GATEWAY_ENTRYPOINT_OPTIONS`、`GATEWAY_TLS_MODE_OPTIONS`、`buildGatewayAcmeProfileOptions`、`normalizeGatewayAcmeProfile`、`usesDNSProfile`（消除 `GatewayDetail.vue` 与 `ProjectInitializationPage.vue` 两份重复选项定义、`GatewayDetail.vue` 手写重复的 `usesDNSProfile` 及 `as GatewayAcmeProfile` 强转）。
  2. **P0-6（修复 `GatewayDetail.vue` 项目切换异步加载竞态）**：
     - 为 `loadGateway` 引入递增请求序号（如 `loadRequestSeq`），仅当响应对应最新请求且项目未切换时写入 `gateway.value` 或触发错误提示，丢弃过期旧响应。
  3. **P1-3（拆解千行巨石页 `GatewayDetail.vue` 并补齐单测）**：
     - 将 4 套高度重复的配置编辑弹窗（BasicInfo / TraefikApi / IngressDefaults / RouteCertificates）提取为 `web/src/components/gateway/GatewayConfigEditDialogs.vue`（抽离统一的 section 打开/校验/提交辅助逻辑，保留全部既有 `id` / `aria-invalid` / `aria-describedby` / `role="alert"` / 敏感值显隐交互），将部署与停止运维弹窗提取为 `web/src/components/gateway/GatewayOperationDialogs.vue`（保留 `DeploymentDirectoryField`、`DeploymentPullPolicyField`、`ensureProjectExecutionReady` 与日志抽屉联动），使 `GatewayDetail.vue` 回归干净的详情展示与容器编排。
     - 按 `best-practices:frontend-unit-testing` 补齐 `gatewayConfigForm.test.ts`、`GatewayConfigEditDialogs.test.ts`（或覆盖新组件的轻量单测）与 `GatewayDetail.test.ts`（覆盖项目切换竞态防护、分段编辑保存与校验错误回显、部署/停止/日志触发，零警告）。
     - 注意：`GatewayDetail.vue` 字体排版与共享组件约定遵循 `AGENTS.md`（不引入 12px 非代码文字、不散落底层 Reka primitives）。
  - **必跑检查**（在 `D:/SourceCodes/mywork/pomelo-orbit/web` 执行）：
    - `corepack pnpm format`
    - `corepack pnpm lint:fix`
    - `corepack pnpm typecheck`
    - `corepack pnpm test --reporter=default --silent=false --no-color src/components/gateway src/views/gateway`
    - `corepack pnpm test --reporter=default --silent=false --no-color`
    - `git diff --check`（在项目根目录）

## Handoff and reception / 交接与接收

- **分配与授权**：总计划 `r1` / 分配编号 `T02-r1-20261216-2049` / 执行者 `前端开发`（`0SJ0T6H5401DJ`） / 频道任务 `0SJ0ZSBV402KF` / 授权依据 Conflua 频道 `0SJ0T1CXC0381` `seq: 3`
- **工作区、基线和前置版本**：主目录 `D:/SourceCodes/mywork/pomelo-orbit`，当前分支 `develop`，基线 `262fe13a`，无前置任务依赖
- **回报位置与渠道**：写回本文件「接收记录」与「Progress and submission / 进展与交付」，并将频道任务 `0SJ0ZSBV402KF` 更新为 `in_progress`，完成后通过 Conflua `message_publish` 在频道 `0SJ0T1CXC0381` 定向汇报 `@产品`（`0SJ0T41HW03P3`）并引用派发消息
- **接收记录**：已于 2026-12-16 20:51 核对总意图、总计划（`r1`）、任务文档及频道任务 `0SJ0ZSBV402KF`（已更新为 `in_progress`），确认工作区 `D:/SourceCodes/mywork/pomelo-orbit` 位于 `develop` @ `262fe13a`（无前置依赖，写范围严格限定于 `web/src/components/gateway/`、`web/src/views/gateway/`、`web/src/views/project/ProjectInitializationPage.vue` 及本任务文档），开始实施。

## Progress and submission / 进展与交付

- **进展与阻塞**：无阻塞；已完成 P0-5、P0-6、P1-3 全部实施及必跑检查，等待主责审查验收（频道任务 `0SJ0ZSBV402KF` 维持 `in_progress`，由主责验收后置 `done`）。
- **交付**：
  - **P0-5（下沉共享模块、清理死代码与重复常量）**：
    - 新建 `web/src/components/gateway/gatewayConfigForm.ts` 与 `web/src/components/gateway/gatewayConfigForm.test.ts`，彻底删除旧路径 `web/src/views/gateway/gatewayConfigForm.ts` 与 `web/src/views/gateway/gatewayConfigForm.test.ts`（无兼容 re-export）。
    - 删除零调用死函数 `gatewayUpdateRequestFromForm` 及重复私有 `profileUsesDNS`；统一导出 `NO_ACME_PROFILE_VALUE`、`GATEWAY_ENTRYPOINT_OPTIONS`、`GATEWAY_TLS_MODE_OPTIONS`、`GATEWAY_CONFIG_SECTION_FIELDS`、`normalizeGatewayAcmeProfile`、`acmeProfileSelectValue`、`acmeProfileLabelKey`、`buildGatewayAcmeProfileOptions`、`usesDNSProfile`、`validateGatewayConfigSection`、`gatewaySectionUpdateRequest`。
    - 更新 `web/src/views/project/ProjectInitializationPage.vue` 切换至 `@/components/gateway/gatewayConfigForm` 并复用共享选项常量与 `normalizeGatewayAcmeProfile`（仅 35 行局部去重改动，未动其余初始化向导流程与模板）。
    - 移除 `GatewayDetail.vue` 手写重复的 `usesDNSProfile`、`acmeProfileLabel` 与 `as GatewayAcmeProfile` 强转；`web/src` 检索 `views/gateway/gatewayConfigForm`、`gatewayUpdateRequestFromForm`、`as GatewayAcmeProfile`、`noAcmeProfileValue` 均零命中。
  - **P0-6（修复 `GatewayDetail.vue` 切项目异步加载竞态）**：
    - `loadGateway` 引入递增请求序号 `loadRequestSeq`（及 `onUnmounted` 递增失效保护），仅在响应与最新请求序号及当前 `projectStore.activeProjectId` 一致时更新 `gateway` / `loadStatus` 或触发错误提示，丢弃过期响应与过期异常；切项目时同步关闭打开中的配置弹窗与日志抽屉。
  - **P1-3（拆解 `GatewayDetail.vue` 与补齐轻量单测）**：
    - 新建 `web/src/components/gateway/GatewayConfigEditDialogs.vue`：将 4 套配置编辑弹窗（`basicInfo` / `traefikApi` / `ingressDefaults` / `routeCertificates`）收敛为单一 `section` 驱动的编辑对话框，复用统一的表单回填、校验、清理与提交逻辑，保留全部既有字段 `id`、`aria-invalid`、`aria-describedby`、`role="alert"`、必填 `*` 标记及 DNS Token 显隐切换，并在条件字段切换时清理失效错误。
    - 新建 `web/src/components/gateway/GatewayOperationDialogs.vue`：抽离 Deploy 与 Stop 弹窗，完整保留 `DeploymentDirectoryField`、`DeploymentPullPolicyField`、`ensureProjectExecutionReady`、告警 toast、日志抽屉联动（`@deployed`）及停止后跳转/刷新（`@stopped`）。
    - `web/src/views/gateway/GatewayDetail.vue` 由 1090 行收口至 337 行，回归干净的详情展示与容器编排。
    - 按 `best-practices:frontend-unit-testing` 新增/更新 4 个轻量单测文件：`web/src/components/gateway/gatewayConfigForm.test.ts`（7 用例）、`web/src/components/gateway/GatewayConfigEditDialogs.test.ts`（2 用例）、`web/src/components/gateway/GatewayOperationDialogs.test.ts`（2 用例）、`web/src/views/gateway/GatewayDetail.test.ts`（2 用例，含切项目过期响应/错误丢弃、分段编辑保存、部署/停止/日志触发）。
- **版本和证据**：
  - 工作区：`D:/SourceCodes/mywork/pomelo-orbit`（当前分支 `develop` @ `262fe13a`，未新建分支、未 commit/push）。
  - 修改/新增/删除文件（严格限定于 T02 可写范围）：
    - 新增：`web/src/components/gateway/gatewayConfigForm.ts`、`web/src/components/gateway/gatewayConfigForm.test.ts`、`web/src/components/gateway/GatewayConfigEditDialogs.vue`、`web/src/components/gateway/GatewayConfigEditDialogs.test.ts`、`web/src/components/gateway/GatewayOperationDialogs.vue`、`web/src/components/gateway/GatewayOperationDialogs.test.ts`、`web/src/views/gateway/GatewayDetail.test.ts`
    - 修改：`web/src/views/gateway/GatewayDetail.vue`、`web/src/views/project/ProjectInitializationPage.vue`、`docs/task/20261216-gateway-entropy/T02-frontend-gateway-entropy.md`
    - 删除：`web/src/views/gateway/gatewayConfigForm.ts`、`web/src/views/gateway/gatewayConfigForm.test.ts`
- **检查和验收**：
  - `corepack pnpm format`（`web/`）：通过（`All matched files use Prettier code style!`）
  - `corepack pnpm lint:fix`（`web/`）：通过（0 errors, 0 warnings）
  - `corepack pnpm typecheck`（`web/`）：通过（`vue-tsc --noEmit` 0 errors）
  - `corepack pnpm test --reporter=default --silent=false --no-color src/components/gateway src/views/gateway`（`web/`）：通过（4 files / 13 tests passed，0 warnings）
  - `corepack pnpm test --reporter=default --silent=false --no-color`（`web/`）：通过（75 files / 302 tests passed，0 warnings）
  - `git diff --check`（仓库根目录）：通过（exit code 0，无空白/换行问题）
- **风险与未完成项**：
  - 未触碰 `web/src/gen/*`、`web/src/components/ui/*`、后端文件及 `pomelo-orbit-1216`；按约束未启动开发服务器，浏览器端运行态交互由静态检查与轻量组件/页面单测覆盖；待 `T01` 刷新 `web/src/gen/proto/orbit/v1/gateway/gateway.ts` 后由 `T03` 统一执行跨端全量复验。
