# Task T01: 20261220-frontend-decoupling-and-dead-code-cleanup — 前端运行时解耦、存储防护、API AbortSignal 与死代码/locale 清理

最后修改时间: 2026-12-20 16:00:00

## 元信息
- **状态**: `Accepted`
- **负责人**: `@前端开发`
- **关联 Plan**: [20261220-frontend-decoupling-and-dead-code-cleanup.md](../../plan/20261220-frontend-decoupling-and-dead-code-cleanup.md)
- **基线提交**: `dfe62c6b`（分支 `develop`，不新开分支、不提交）

## 写范围（严格限制在 `web/` 非生成文件内，严禁触碰后端、`proto/` 与 `web/src/gen/proto/**`）
- 新增：`web/src/utils/api-error.ts`（+ 单测）
- 修改：`web/src/utils/{request,handle-unauthorized}*.ts`、`web/src/main.ts` 及全仓 `ApiError`/`isAbortError`/`toApiError`/`isHttpErrorResponse` 引用与 13 份 `MockApiError` 单测清理
- 修改：`web/src/stores/{storage,auth}*.ts`、`web/src/i18n/index.ts`；删除：`web/src/stores/index.ts`
- 修改：`web/src/api/{artifact/artifact,gateway/gateway,pipeline/pipeline,pipeline/pipeline_stage,project/initialization,route/route,route/traefik,application/application,service/service}*.ts`
- 修改：`web/src/constants/permissions.ts`、`web/src/utils/status*.ts`、`web/src/i18n/locales/{zh-CN,en-US}.ts`

## 验收条款（A01–A05）

### A01. 纯 `api-error.ts` 提取 + `registerUnauthorizedRouter` 运行时解耦
1. 新增 `web/src/utils/api-error.ts` 承载 `HttpErrorResponse`/`ApiErrorKind`/`ApiError`/`isAbortError`/`isHttpErrorResponse`/`toApiError`（零 `@/router`、`@/stores`、`@/config` 导入）；`request.ts` 不保留兼容 re-export，全仓调用方全部切至 `@/utils/api-error`。
2. `handle-unauthorized.ts` 移除静态 `import router from '@/router'`，导出 `registerUnauthorizedRouter(router: Router | null)` 并在 `web/src/main.ts` 注册；同步更新 `handle-unauthorized.test.ts`。
3. 清理全仓单测中全部 `MockApiError` / 内联 `class ApiError` 伪造类（确认检索结果 0 条）。

### A02. 安全 `localStorage` 守卫
- `web/src/stores/storage.ts` 导出安全 `getStorage`/`getRawItem`/`setRawItem`/`removeRawItem`（`try/catch`）；`stores/auth.ts` 与 `i18n/index.ts` 全部切换使用（严格保持纯字符串存储契约），补单测覆盖 `localStorage` 抛错安全降级。

### A03. 剩余 7 个 API 模块与 `application`/`service` 热读补齐可选 `signal?: AbortSignal`
- `artifact`、`gateway`、`pipeline`、`pipeline_stage`、`project/initialization`、`route`、`traefik` 及 `application`/`service` 剩余只读查询支持可选 `signal?: AbortSignal`（未传时省略 `signal` 键，同步核验路径段 `encodeURIComponent`），补充轻量单测。

### A04. 死导出与死 locale 彻底清理
1. 删除 `web/src/stores/index.ts`、`isValidPermission`、`containerStateTone`（以及经确认零引用的废弃 API 包装方法如有）。
2. 清理 `web/src/i18n/locales/{zh-CN,en-US}.ts` 中确认静态与动态均无引用的死 locale 键（含 `breadcrumb` 命名空间与历史残留键），脚本核验 `zh-CN` 与 `en-US` 键集合 100% 一致（0 差异）且零误删动态键。

### A05. 必跑验证
- `Set-Location web; corepack pnpm lint:fix; corepack pnpm typecheck; corepack pnpm test --reporter=default --silent=false --no-color`（全绿且 **0 warnings**）
- 仓根：`task check`（`0 issues.`）、`git diff --check`

## 交付与自验记录

- **完成时间**: 2026-12-20 15:57
- **分配编号 / 频道任务**: `M15-T01-r1-20261220-1556` / `0SK829P6400QB`（保持 `in_progress` 待 `@产品` 验收）
- **变更规模**: 79 个已跟踪文件修改/删除（`+566 / -1100`）+ 2 个新增文件（`web/src/utils/api-error.ts`、`web/src/utils/api-error.test.ts`）；未触碰后端、`proto/` 与 `web/src/gen/proto/**`，未新建分支、未提交/推送。

### A01–A04 完成摘要
1. **A01（纯 `api-error.ts` 提取 + `registerUnauthorizedRouter` 解耦 + 清 `MockApiError`）**:
   - 新增 `web/src/utils/api-error.ts`（承载 `HttpErrorResponse`/`ApiErrorKind`/`ApiError`/`isAbortError`/`isHttpErrorResponse`/`toApiError`，零 `@/router`/`@/stores`/`@/config` 导入）与 `web/src/utils/api-error.test.ts`。
   - `web/src/utils/request.ts` 改为直接从 `@/utils/api-error` 导入，无兼容 re-export；全仓 **43** 个调用方切至 `@/utils/api-error`。
   - `web/src/utils/handle-unauthorized.ts` 移除静态 `import router from '@/router'`，导出 `registerUnauthorizedRouter(router: Router | null)` 并在 `web/src/main.ts` 注册；同步更新 `handle-unauthorized.test.ts` 覆盖未注册路由安全返回。
   - 彻底清理 13 处单测 `MockApiError` / 内联 `class ApiError` 伪造类（`UserPage.test.ts`、`UserDetail.test.ts`、`PipelineRunDetail.test.ts`、`ProjectInitializationPage.test.ts`、`Login.test.ts`、`GoogleCallback.test.ts`、`useLogStream.test.ts`、`useAssistantTurn.test.ts`、`useAssistantConversations.test.ts`、`DNSPage.test.ts`、`auth.test.ts`、`DeploymentDetail.test.ts`、`AssistantPage.test.ts`）。
2. **A02（安全 `localStorage` 守卫）**:
   - `web/src/stores/storage.ts` 导出无 JSON 编码、全 `try/catch` 的 `getStorage`/`getRawItem`/`setRawItem`/`removeRawItem`。
   - `web/src/stores/auth.ts`（`pomelo_orbit_token`）与 `web/src/i18n/index.ts`（`pomelo-orbit-locale`）切换使用，严格保留原键名与纯字符串契约。
   - 补充 `storage.test.ts` 与 `auth.test.ts` 的 `SecurityError` 安全降级单测；同步修复手动 mock `@/stores/storage` 的 3 份单测（`VersionsPage.test.ts`、`DNSPage.test.ts`、`ServicePage.test.ts`）改用 `importOriginal`。
3. **A03（剩余 7 个 API 模块与 `application`/`service` 热读补齐可选 `signal?: AbortSignal`）**:
   - 9 个模块补齐可选尾参 `signal?: AbortSignal`（未传时省略 `signal` 键）并核验路径段 `encodeURIComponent`：`artifact/artifact.ts`、`gateway/gateway.ts`、`pipeline/pipeline.ts`、`pipeline/pipeline_stage.ts`、`project/initialization.ts`、`route/route.ts`、`route/traefik.ts`、`application/application.ts`（`get`/`getStatus`/`listVersions`/`getVersion`/`getVersionComponent`）、`service/service.ts`（`get`/`getComponent`）。
   - 为 `artifact.test.ts`、`pipeline.test.ts`、`pipeline_stage.test.ts`、`route.test.ts` 补充 `signal` 与 `encodeURIComponent` 轻量单测。
4. **A04（死导出与死 locale 彻底清理）**:
   - 删除 `web/src/stores/index.ts`、`web/src/constants/permissions.ts:isValidPermission`、`web/src/utils/status.ts:containerStateTone`。
   - 核对全部 20 个动态模板前缀（保护 89 个动态键）后，从 `web/src/i18n/locales/{zh-CN,en-US}.ts` 清理 **261** 个零引用死键（含整个 `breadcrumb` 命名空间 + 256 个叶子键），键集合由 `1894` 缩至 `1633`（`zhOnly: 0, enOnly: 0`）。

### 实跑验证证据
- `rg -n "MockApiError|class ApiError" web/src/`：仅命中 `web/src/utils/api-error.ts:14`（PASS）
- `rg -n "isValidPermission|containerStateTone|stores/index" web/src/`：0 命中（PASS）
- `rg -n "@/router|@/stores|@/config" web/src/utils/api-error.ts web/src/utils/handle-unauthorized.ts`：`api-error.ts` 0 命中、`handle-unauthorized.ts` 0 `@/router` 命中（PASS）
- `rg -n "from '@/utils/request'" web/src/ | rg "ApiError|isAbortError|toApiError|isHttpErrorResponse"`：0 命中（PASS）
- `web/` `corepack pnpm lint:fix` + `corepack pnpm typecheck`：exit 0，0 errors / 0 warnings（PASS）
- `web/` `corepack pnpm test --reporter=default --silent=false --no-color`：179 passed (179) / 589 passed (589)，0 warnings，Duration 7.43s（PASS）
- 仓根 `task check`：`vue-tsc --noEmit`、`eslint src --cache`、`prettier src --check --ignore-unknown`、`golangci-lint config verify / fmt --diff / run` 全部通过，`0 issues.`（exit 0，PASS）
- 仓根 `git diff --check`：exit 0（PASS）
