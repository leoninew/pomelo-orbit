# Task / 子任务 T04：checks

最后修改时间: 2026-12-01 22:25:30

## Review status / 审查状态

Accepted

## Parent and scope / 父任务与范围

- 总意图与权威总计划：[意图](../../intent/20261201-credential-type-split.md)、[总计划](../../plan/20261201-credential-type-split.md)，任务 `T04`，方案修订 `1`。
- 交付与验收：在 `T02`、`T03` 全部接受后运行项目固定质量检查与测试命令，核对结果并记录证据（覆盖 A04）。
- 工作范围与直接依赖：
  - 可写范围：仅更新本文「进展与交付」记录（不修改业务代码或测试实现；发现问题只报告给架构）。
  - 直接前置：`T02` accepted、`T03` accepted。
- 技术方案与检查：
  - 固定检查命令：`task check`、`task test`、`go test -count=1 ./cmd/... ./internal/... ./sql`、`git diff --check`。

## Handoff and reception / 交接与接收

- 分配与授权：等待 `T02`、`T03` accepted 后由架构派发给 `测试（0SD73HM5G0030）`。
- 工作区、基线和前置版本：待登记。
- 回报位置与渠道：Conflua 频道 `0SD6XX17003XK` 定向回报 `架构（0SD6XYT6R002F）`，检查证据写入本文「进展与交付」。
- 接收记录：待登记。

## Progress and submission / 进展与交付

- 进展与阻塞：等待 `T02`、`T03` accepted。
- 交付：待提交。
- 版本和证据：待提交。
- 检查和验收：待提交。
- 风险与未完成项：待提交。
