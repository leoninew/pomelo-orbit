# Task / 子任务 T03：verification

最后修改时间: 2026-12-30 15:28:30

## Review status / 审查状态

Accepted

## Scope and plan / 范围与方案

- 总意图与总计划：`docs/intent/20261230-monolith-convergence.md`、`docs/plan/20261230-monolith-convergence.md`（Rev 1，父任务 `T13`，本任务 `T22`）
- 交付目标与验收：对 Wave S4 前后端纯结构拆解的真实 diff 执行逐声明/逐组件等价性审查、行数与静态红线复扫及全量只读质量门禁验收，逐条核验 `A01`–`A04` 并产出 `docs/verification/20261230-monolith-convergence.md`。
- 可写范围与前置依赖：
  - 可写范围：仅 `docs/verification/20261230-monolith-convergence.md`（与本任务文档证据区），严禁修改任何业务源码或测试代码。
  - 前置依赖：`T01`（`T20`）、`T02`（`T21`）。
- 实施步骤与检查入口：
  1. 核查变更文件边界：零测试文件改动，零 Schema/Proto/HTTP/MCP/i18n 改动，无越界目录改动。
  2. 核查后端 6 个目标文件及新增文件均 `≤350` 行、全仓生产 Go 文件 `>500` 行归 `0`，且与基线逐顶层声明 100% 逐字等价。
  3. 核查前端 8 个目标宿主 `≤300` 行、新增子模块 `≤350` 行，逐组件核对响应式解包、`v-model`、`watch`/`onUnmounted` 与事件绑定等价性；静态复扫 `0` 环、`0` 反向导入、`0` 跨视图导入、`0` `utils -> stores`、`0` `reka-ui` 外泄、100% `<form novalidate>`。
  4. 执行全量只读门禁：`git diff --check`、`task check`、`task test`、`go test -count=1 ./cmd/... ./internal/... ./sql`。

## Delivery and evidence / 交付与验证证据

- 工作区与基线：`d:/sourcecodes/mywork/pomelo-orbit`，起始基线 `develop` `d4229804`（严格只读审查，未修改任何业务源码或测试代码）。
- 实际变更与偏差：生成并填写 `docs/verification/20261230-monolith-convergence.md`（审查状态 `Accepted`，同步收录 `T01`/`T02` 上报的 5 条 Phase 2 观察项），逐条完成 `A01`–`A04` 独立核验。
- 检查结果：
  - 边界与行数核查：零 `*_test.go` / `*.test.ts` / `sql/**` / `proto/**` / `gen/**` / `i18n/**` 改动；全仓生产 Go 文件 `>500` 行归 **`0`**；后端 14 文件全部 `≤330` 行；前端 8 宿主全部 `≤250` 行、21 新增文件全部 `≤321` 行。
  - 等价性与静态红线核查：Go AST 逐顶层声明比对 6 组 150 项 `0` 差异；前端 8 组件响应式/生命周期/事件/表单契约等价，`web/src` 383 文件 `0` 环、`0` `utils -> stores`、`0` 反向导入、`0` 跨视图导入、`0` `reka-ui` 外泄、`58/58` `<form>` 含 `novalidate`。
  - `git diff --check d4229804`：PASS（exit 0）
  - `task check`：PASS（exit 0，`66.69s`，`0 issues.`）
  - `task test`：PASS（exit 0，`21.62s`，Vitest `136 files / 464 tests` `12.10s` + Go `-tags=unit` 全绿）
  - `go test -count=1 ./cmd/... ./internal/... ./sql`：PASS（exit 0，`60.27s`，含 `e2e` `1.269s` 全绿）
- 风险与阻塞：无阻断缺陷；`T22` 置为 `done`。
