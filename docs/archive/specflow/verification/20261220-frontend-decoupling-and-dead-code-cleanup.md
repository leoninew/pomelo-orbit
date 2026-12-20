# Verification: 20261220-frontend-decoupling-and-dead-code-cleanup

最后修改时间: 2026-12-20 16:00:00

## 结论
- **验收状态**: `Accepted`
- **基线提交**: `develop @ dfe62c6b`
- **范围**: M15（深水区第二轮收官模块）— 前端 `api-error.ts` 提取与 `registerUnauthorizedRouter` 运行时解耦、安全 `localStorage` 守卫、23/23 API 模块全量请求取消支持，以及死导出与 261 条死 locale 键清理。

## 代码审查与关键不变量核验
1. **A01（纯 `api-error.ts` + `registerUnauthorizedRouter` 解耦 + 清 `MockApiError`）**：
   - `web/src/utils/api-error.ts`（+ `api-error.test.ts`）零 `@/router`/`@/stores`/`@/config` 导入；`request.ts` 零兼容 re-export；全仓 43 处调用方迁移完毕。
   - `web/src/utils/handle-unauthorized.ts` 移除静态 `@/router` 导入，新增 `registerUnauthorizedRouter(router: Router | null)` 并在 `web/src/main.ts` 注册；全仓 `MockApiError`/内联 `class ApiError` 检索 0 残留。
2. **A02（安全 `localStorage` 守卫）**：
   - `web/src/stores/storage.ts` 导出全 `try/catch` 的原始字符串读写辅助 `getStorage`/`getRawItem`/`setRawItem`/`removeRawItem`；`stores/auth.ts` 与 `i18n/index.ts` 零裸 `localStorage` 调用，保持原有纯字符串格式契约，补齐 `SecurityError` 降级单测。
3. **A03（剩余 API `AbortSignal` 补齐）**：
   - 7 个模块（`artifact`/`gateway`/`pipeline`/`pipeline_stage`/`project/initialization`/`route`/`traefik`）及 `application`/`service` 只读查询全部支持可选 `signal?: AbortSignal`（未传严格省略键）；核验全仓 **23/23** 前端 API 模块 100% 支持取消信号。
4. **A04（死导出与死 locale 清理）**：
   - 彻底删除 `web/src/stores/index.ts`、`isValidPermission`、`containerStateTone`（0 残留）；清理 261 条无引用死 locale 键（含 `breadcrumb` 命名空间），Node 脚本实测 `zh-CN.ts` 与 `en-US.ts` 均为 **1633 键（`zhOnly: [], enOnly: []`）**，所有动态前缀键完好。

## 主责独立门禁实跑结果
- `task check`：**exit 0**（`vue-tsc` 0 errors、`eslint` 0 errors/warnings、`prettier --check` 全通过、`golangci-lint` `0 issues.`，54s）
- `go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`：**exit 0**（全包通过，41s）
- `Set-Location web; corepack pnpm test --reporter=default --silent=false --no-color`：**exit 0**（`179 passed (179)`，`589 passed (589)`，**0 warnings**，8.37s）
- `git diff --check`：**exit 0**（无输出）
