# Task T02: 20261220-frontend-decoupling-and-dead-code-cleanup — Lead 审查、全量门禁与提交收口

最后修改时间: 2026-12-20 16:00:00

## 元信息
- **状态**: `Accepted`
- **负责人**: `@产品`
- **关联 Plan**: [20261220-frontend-decoupling-and-dead-code-cleanup.md](../../plan/20261220-frontend-decoupling-and-dead-code-cleanup.md)

## 验收清单
1. 核对 `api-error.ts` 零重依赖、`request.ts` 零兼容 re-export、`handle-unauthorized.ts` 零静态 `@/router` 导入、`main.ts` 已调用 `registerUnauthorizedRouter(router)` 及全仓 0 条 `MockApiError`。
2. 核对 `stores/auth.ts` 与 `i18n/index.ts` 零裸 `localStorage` 调用且纯字符串契约不变。
3. 核对全部 7 个 API 模块已支持可选 `signal?: AbortSignal` 且未传省略键。
4. 核对死导出已删净，`zh-CN.ts` 与 `en-US.ts` 键集合 100% 对称且所有运行时/动态引用键完好。
5. 独立复跑 4 项全量门禁：`task check`、`go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`、`web` Vitest（0 warnings）、`git diff --check`，落盘 `docs/verification/20261220-frontend-decoupling-and-dead-code-cleanup.md` 并在 `develop` 原子提交，随后向 `@用户` 汇报 M15 与第二轮整体成果。
