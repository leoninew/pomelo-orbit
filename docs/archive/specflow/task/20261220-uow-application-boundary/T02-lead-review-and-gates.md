# Task T02: 应用层显式 UoW 改造验收、门禁与提交收口

最后修改时间: 2026-12-20 12:30:00

- **状态**: Accepted（已完成逐文件审查、独立 4 项全量门禁复跑与验证归档）
- **负责人**: `@产品` (`0SJ0T41HW03P3`)
- **Conflua 任务 ID**: `0SK6KZZ4G01WK`
- **依赖任务**: `T01` (`0SK6KTKWG02CX`)

## 验收与收口清单
1. 逐文件审查 `T01` 真实 `git diff`，逐项核对：
   - 6 个 SQLC 仓储 19 处多 SQL 方法均已用 `tx.RunInTx` 包裹且无嵌套 `BEGIN`；
   - 6 个应用域全部关键多写/加锁方法（尤其 `pipeline.DeletePipeline`、`gateway.RemoveGateway`/`UpdateGateway`、`service.CopyService.Copy`、`environment` 6 处、`application.CreateApplication`、`user.DeleteByActor`）均在最小 DB 区段走 `TransactionRunner` 且 fail-closed，零外部 I/O 入事务；
   - `bootstrap/{http,cli,worker}.go` 装配无遗漏；
   - `middleware/transaction.go`、`MutatingUnitOfWork`、`skipPaths`、`addExternalWriteTool` 事务分叉全仓零残留，MCP `registerTool` panic recovery 与 `readOnly` 过滤完好保留。
2. 独立复跑全部 4 项门禁：
   - `task check`
   - `go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`
   - `Set-Location web; corepack pnpm test --reporter=default --silent=false --no-color`（零警告）
   - `git diff --check`
3. 落盘 `docs/verification/20261220-uow-application-boundary.md`（`Accepted`），回写本组文档状态为 `Accepted`，将 Conflua `T01`/`T02` 置为 `done`。
4. 仅暂存模块 2 相关路径，本地单域提交至 `develop`（严禁 `git push`），向 `@用户` 汇报后进入模块 3。
