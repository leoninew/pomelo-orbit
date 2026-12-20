# Plan: 20261220-frontend-decoupling-and-dead-code-cleanup

最后修改时间: 2026-12-20 15:56:00

## 总体设计

### 1. 纯 `api-error.ts` 提取与 `handle-unauthorized.ts` 路由解耦
- **新增 `web/src/utils/api-error.ts`**（零 router/store/config 依赖，仅纯 TS + `axios.isCancel`）：
  - 迁出 `HttpErrorResponse`、`ApiErrorKind`、`ApiError`、`isAbortError`、`isHttpErrorResponse`、`toApiError`。
  - `web/src/utils/request.ts` 从 `@/utils/api-error` 导入使用，**不保留兼容 re-export**。
  - 全仓所有调用方（含 `utils/sse-client.ts`、`composables/useAbortableRequest.ts`、各视图/表单/store/测试）全部切换至 `import { ... } from '@/utils/api-error'`。
  - 清理全部 13 份单测中的 `MockApiError` / 内联 `class ApiError` 伪造类，直接复用真实 `ApiError`（同时精简因解耦不再需要的冗余 `vue-router` / `request` mock，保持全量单测零警告通过）。
- **`web/src/utils/handle-unauthorized.ts` & `web/src/main.ts`**：
  - 移除 `handle-unauthorized.ts` 顶层 `import router from '@/router'`；新增 `registerUnauthorizedRouter(router: Router | null): void`（使用 `import type { Router } from 'vue-router'`）。
  - 在 `web/src/main.ts` 中于 `app.use(router)` 时调用 `registerUnauthorizedRouter(router)`。
  - `handleUnauthorized` 若尚未注册 router（如纯单测环境），安全清理 token/store 后直接返回 `true`（已注册则保持原有 `resolveLoginRedirect` + `router.replace` 行为）。
  - 同步更新 `web/src/utils/handle-unauthorized.test.ts` 与 `web/src/utils/request.test.ts`（并新增 `api-error.test.ts` 或在既有 `request.test.ts` 明确覆盖）。

### 2. 安全 `localStorage` 守卫（`stores/auth.ts` & `i18n/index.ts`）
- 在 `web/src/stores/storage.ts` 导出无 JSON 编码的原始安全读写辅助：`getRawItem(key: string): string | null`、`setRawItem(key: string, value: string): void`、`removeRawItem(key: string): void` 及 `getStorage(): Storage | null`（全部包裹 `try/catch`）。
- `web/src/stores/auth.ts` 切用 `getRawItem`/`setRawItem`/`removeRawItem`/`getStorage`（严格保留 `pomelo_orbit_token` 纯字符串格式及跨标签页 `storage` 事件同步语义，存储不可用时不崩溃）。
- `web/src/i18n/index.ts` 切用 `getRawItem`/`setRawItem`（严格保留 `pomelo_orbit_locale` 纯字符串格式）。
- 补齐单测验证 `localStorage` 抛 `SecurityError` 时 `auth` store 与 `i18n` 安全降级。

### 3. 剩余 7 个 API 模块与热读方法补齐可选 `signal?: AbortSignal`
- 为以下 7 个 API 模块的方法补充可选尾参 `signal?: AbortSignal`（未传时**严格省略** Axios config 中 `signal` 键，确保既有调用方与单测 100% 兼容；同时顺带核验路径段 `encodeURIComponent`）：
  1. `web/src/api/artifact/artifact.ts`
  2. `web/src/api/gateway/gateway.ts`
  3. `web/src/api/pipeline/pipeline.ts`
  4. `web/src/api/pipeline/pipeline_stage.ts`
  5. `web/src/api/project/initialization.ts`
  6. `web/src/api/route/route.ts`
  7. `web/src/api/route/traefik.ts`
- 同步为 `web/src/api/application/application.ts` 与 `web/src/api/service/service.ts` 尚未支持的只读查询方法补齐可选 `signal?: AbortSignal`（未传时省略 `signal` 键）。
- 补齐/更新对应 API 轻量单测。

### 4. 清理死导出与无引用 locale 键
- 删除零引用死文件/死导出：
  - 删除 `web/src/stores/index.ts`
  - 删除 `web/src/constants/permissions.ts:isValidPermission`
  - 删除 `web/src/utils/status.ts:containerStateTone`（同步检查 `status.test.ts`）
  - 检索并删除 `web/src/api/` 中确认全仓零调用（生产与测试均无引用）的废弃包装方法（如有）
- 彻底清理 `web/src/i18n/locales/{zh-CN,en-US}.ts` 中静态与动态均无引用的死 locale 键（含整段 `breadcrumb` 命名空间及约 256 条历史无引用叶子键）：
  - **强制安全守卫**：删除前核查全仓所有 `t(...)`、动态模板前缀（如 `application.componentDetail.sections.`、`application.componentDetail.validation.`、`dns.`、`gateway.validation.`、`language.`、`project.environment.`、`project.initialization.probeCheckStates.`、`route.statusCheck.results.`、`route.syncActions.`、`route.syncErrorCodes.`、`route.syncStatuses.`、`route.validation.`、`service.statusCheck.results.`、`settings.`、`theme.`、`ticket.` 等）与对象映射表，绝不误删任何仍在使用的键；
  - 清理后脚本校验 `zh-CN.ts` 与 `en-US.ts` **100% 键集合完全一致（0 差异）**。

## 任务拆分
- `T01`（`@前端开发`）：实施 `A01`–`A05`，完成全量验证并回填任务单。
- `T02`（`@产品`）：逐文件审查、独立复跑 4 项全量门禁、验收落盘并在 `develop` 原子提交，随后向 `@用户` 做第二轮总复盘汇报。
