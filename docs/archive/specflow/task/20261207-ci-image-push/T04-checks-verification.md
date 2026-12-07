# Task / 子任务 T04：checks-verification

最后修改时间: 2026-12-07 10:45:30

## Review status / 审查状态

Accepted（随总计划接受，等待 T02/T03 accepted 后派发）

## Parent and scope / 父任务与范围

- 总意图与权威总计划：[意图](../../intent/20261207-ci-image-push.md)、[总计划](../../plan/20261207-ci-image-push.md)，任务 `T04`，方案修订 1。
- 交付与验收：交付 `A04`——合流复核全部 diff、运行固定全量质量门禁并产出 `docs/verification/20261207-ci-image-push.md`。
- 工作范围与直接依赖：直接前置 `T02`、`T03` 均 accepted。仅编写验证文档（除非主责修复发现的收口问题）。
- 技术方案与检查：
  1. 根目录：`task check`
  2. 根目录：`task test`
  3. 根目录：`go test ./cmd/... ./internal/... ./sql`
  4. `web/`：`corepack pnpm typecheck`、`corepack pnpm lint`
  5. 根目录：`git diff --check` 并核对 `scripts/merge_orbit_databases.{md,py}` 未被误改。
  6. 记录每条命令实际退出码、结果与未覆盖的外部联调项，写入 `docs/verification/20261207-ci-image-push.md`。

## Handoff and reception / 交接与接收

- 分配与授权：分配编号 `T04-r1-20261207-1124`，执行者 `测试（0SEZZAP4W032X）`，授权依据 `seq: 13`。
- 工作区、基线和前置版本：`D:/SourceCodes/mywork/pomelo-orbit`，基线 `72b9e95c` + `T01`、`T02`、`T03` accepted 合流工作区 diff。
- 回报位置与渠道：写入 `docs/verification/20261207-ci-image-push.md` 并在频道 `0SEZCP96M03Q4` 汇总汇报用户。
- 接收记录：待登记。

## Progress and submission / 进展与交付

- 进展与阻塞：原分配的 `测试` Codex 会话在运行期间出现异常（`status=error`），且随后经 `审查`（`seq: 31`）触发 P1/P2 返工；返工全部闭环并通过 `审查` 最终复审（`seq: 37`）后，由主责独立完成全量质量门禁并写入验证报告。
- 交付：已产出 [20261207-ci-image-push.md](../../verification/20261207-ci-image-push.md)。
- 检查和验收：`task check`（0 issues）、`task test`（前端 50 文件 / 219 项单测全过，Go unit 全过）、`go test -count=1 ./cmd/... ./internal/... ./sql` 与 `git diff --check` 全部退出码 `0`。
- 风险与未完成项：真实外部 OCI Registry、真实 Linux/Windows SSH 主机、MySQL/PostgreSQL 实例迁移及浏览器手工联调未运行，已在验证报告如实记录。
