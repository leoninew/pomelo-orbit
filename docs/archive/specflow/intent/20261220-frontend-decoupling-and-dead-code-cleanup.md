# Intent: 20261220-frontend-decoupling-and-dead-code-cleanup

最后修改时间: 2026-12-20 15:56:00

## 目标
实现深水区第二轮收官模块 **M15（前端运行时模块解耦、`localStorage` 防护、剩余 API `AbortSignal` 补齐与全仓死代码/死 locale 清理）**，彻底切断 `utils/request.ts -> handle-unauthorized.ts -> router/index.ts` 的运行时重耦合链，补齐安全存储与请求取消边界，并清除历史遗留的死 locale 与死导出。

## 问题与动机
1. **运行时重耦合导致单测大量 hack**：`ApiError`/`isAbortError`/`toApiError` 寄生在 `utils/request.ts` 中，而 `request.ts -> handle-unauthorized.ts -> @/router` 会传递拉起全部 46 个路由视图，迫使 13 份单测手写 `MockApiError`/内联 `class ApiError` 并模拟 `vue-router`。
2. **未受保护的原始 `localStorage` 调用**：`stores/auth.ts` 与 `i18n/index.ts` 直接调用 `localStorage.{getItem,setItem,removeItem}`，在隐私模式/禁用存储环境下会直接抛 `SecurityError` 导致应用启动或登录态同步崩溃。
3. **剩余 API 模块缺少 `AbortSignal` 透传**：`artifact`、`gateway`、`pipeline`、`pipeline_stage`、`project/initialization`、`route`、`traefik` 7 个 API 模块（以及 `application`/`service` 部分热读方法）尚不支持可选 `signal?: AbortSignal`。
4. **死代码与死 locale 堆积**：`web/src/stores/index.ts`、`isValidPermission`、`containerStateTone` 及约 260 条历史遗留无引用 locale 键（含整段 `breadcrumb` 命名空间与旧版应用/网关/服务文案，约占词典 13.8%）长期滞留。

## 非目标与边界
- 严禁修改后端代码、`proto/` 与 `web/src/gen/proto/**`。
- 遵循 `AGENTS.md`：直接迁移导入至 `@/utils/api-error`，**不在 `request.ts` 保留兼容 re-export**。
- `stores/auth.ts` 与 `i18n/index.ts` 必须保持原有纯字符串存储契约（不改用 JSON 序列化），仅增加异常防护。
- 清理 locale 键前必须核对所有动态拼接前缀，绝不误删任何动态引用键，且 `zh-CN.ts` 与 `en-US.ts` 保持 100% 键对称。
