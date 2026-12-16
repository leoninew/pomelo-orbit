# Task / 子任务 T04：integration-review-verification

最后修改时间: 2026-12-15 12:05:00

## Review status / 审查状态

Accepted（全量合流审查与质量门禁已通过，详见验证报告）

## Parent and scope / 父任务与范围

- 总意图与权威总计划：[意图](../../intent/20261215-registry-based-artifacts.md)、[总计划](../../plan/20261215-registry-based-artifacts.md)，任务 `T04`，方案修订 1。
- 交付与验收：交付 `A05` 与整体 `A01`–`A05` 验收闭环，输出 `docs/verification/20261215-registry-based-artifacts.md`。
- 工作范围与直接依赖：直接前置 `T02`、`T03` accepted。可写文件：
  - `docs/verification/20261215-registry-based-artifacts.md`（经 SpecFlow 脚本生成）
  - 审查发现的跨端衔接缺陷按需协调修复或退回对应子任务
- 技术方案与检查：
  1. 逐项核对完整工作区 diff 与 `A01`–`A05` 验收标准（特别核对：无旧 `/pipeline-run/artifact` 残留死链、无手动删除制品入口、删 Run 后 `source_commit_sha` 与版本血缘完整、删仓库后历史制品仍可见、MySQL/PostgreSQL/SQLite 迁移对称性、ID 列未截断与字号合规）。
  2. 执行完整非缓存质量门禁：
     - `task check`
     - `task test`
     - `go test -count=1 ./cmd/... ./internal/... ./sql`
     - `web/` 下 `corepack pnpm lint:fix`、`corepack pnpm typecheck`
     - `git diff --check`
  3. 生成并填写 `docs/verification/20261215-registry-based-artifacts.md`，如实记录每项命令结果与未运行项（如真实外部 OCI Registry / MySQL / PG 实例联调）及建议提交信息。

## Handoff and reception / 交接与接收

- 分配与授权：分配编号 `T04-r1-20261215-1202`，频道任务 `T4`（`0SHJPFQV401Q9`），执行者 `产品（0SHJHJK1M03YQ）`，授权依据 `seq: 11`。
- 工作区、基线和前置版本：`d:/sourcecodes/mywork/pomelo-orbit`，基线 `e4e13827` + `T01`/`T02`/`T03` accepted 合流工作区。
- 回报位置与渠道：已写入 `docs/verification/20261215-registry-based-artifacts.md` 并在频道 `0SGBMEFXR02HR` 向用户汇报。
- 接收记录：2026-12-15 12:02 主责接收并完成全量门禁复测。

## Progress and submission / 进展与交付

- 进展与阻塞：无阻塞，已完成全量审查与验证闭环。
- 交付：输出 [验证报告](../../verification/20261215-registry-based-artifacts.md)，全仓扫描确认无旧 `/pipeline-run/artifact` 路由残留与无手动删除仓库制品入口。
- 版本和证据：基线 `e4e13827` 上的共享工作区全量 diff。
- 检查和验收：`task check`（exit 0，golangci-lint 0 issues）、`task test`（exit 0，Vitest 59 文件 / 255 用例 + Go unit 全过）、`go test -count=1 ./cmd/... ./internal/... ./sql`（exit 0，1m6s 全过）、`git diff --check`（exit 0）。
- 风险与未完成项：真实外部 OCI Registry 推送、真实 MySQL/PostgreSQL 实例迁移及浏览器手工联调未运行，已在验证报告如实记录。
