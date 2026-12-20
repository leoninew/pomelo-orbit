# Verification: 回归应用层显式 UoW 并废除 HTTP/MCP 外层写事务切面（20261220-uow-application-boundary）

最后修改时间: 2026-12-20 12:45:00

- **审查状态**: Accepted
- **验收人**: `@产品`（Lead，`0SJ0T41HW03P3`）
- **基线**: `develop` @ `51ad4014`
- **关联文档**:
  - Intent: [20261220-uow-application-boundary.md](../intent/20261220-uow-application-boundary.md)
  - Plan: [20261220-uow-application-boundary.md](../plan/20261220-uow-application-boundary.md)
  - Tasks: [T01-backend-uow-application-boundary.md](../task/20261220-uow-application-boundary/T01-backend-uow-application-boundary.md) (`0SK6KTKWG02CX`), [T02-lead-review-and-gates.md](../task/20261220-uow-application-boundary/T02-lead-review-and-gates.md) (`0SK6KZZ4G01WK`)

## 一、逐文件 Diff 审查结论
1. **6 个 SQLC 仓储 19+ 多 SQL 方法内生 `tx.RunInTx`**：
   - `application`（`DeleteApplication`/`DeleteVersion`/`CreateVersionWithVersionComponents`/`CreateVersionComponent`/`UpdateVersionComponentBasic`/`updateVersionComponentConfig`/`DeleteVersionComponent`）、`deployment`（`ClearProjectDeploymentHistory`）、`environment`（`SetEnvironmentNodeAccess`）、`gateway`（`UpsertGatewayConfig`/`ReplaceGatewayVersionBindings`/`DeleteGatewayConfig`）、`pipeline`（4 个带 stages/references 的写方法）、`service`（4 个带 components/env/overlay 的写方法）均已包裹 `tx.RunInTx(ctx, r.db, ...)` 且严格透传 `txCtx`，外层已有事务时自动复用不嵌套 `BEGIN`。
2. **6 个应用域显式短 `TransactionRunner` 与 Bootstrap 装配**：
   - `application`（`CreateApplication` 删非原子手工补偿、`CopyApplication`、`CreateApplicationFromDefinition`）、`environment`（含 `project_initialization` 与 CLI `ActivateAccess` 共用路径，外部 `ProbeForUser` 保持在事务外）、`gateway`（补齐 `UpdateGateway` DB 写段、`RemoveGateway`、`CreateGatewayFromDefinition`）、`pipeline`（`DeletePipeline` 完整保住 `LockApplicationPipeline`+`PipelineHasActiveRun`+`DeletePipeline` 互斥锁事务、`InstantiatePipeline`、`ApplyPipelineTemplateUpdate`）、`service`（`CopyService.Copy`、`Service.createValidatedService`）、`user`（`DeleteByActor`）均采用消费方 `port.TransactionRunner` + `.WithTransactionRunner` 且 `nil` 时 fail-closed 返回 `KindInternal`。
   - `internal/bootstrap/{http,cli,worker}.go` 全部完成注入。
3. **传输层切面彻底拆除与零残留**：
   - `internal/api/http/middleware/{transaction.go,transaction_test.go}` 已删除；`routes.Dependencies.MutatingUnitOfWork`、`bootstrap/http.go` 20 条 `skipPaths` 与 `routes.go` 对 `dialogue`/`dns` 的特例提升全部移除。
   - MCP `Dependencies.TransactionRunner` 与 `addExternalWriteTool` 事务分叉已删除，统一走 `addWriteTool` 并完整保留 `registerTool` 的 `defer recover()` 与 `readOnly` 过滤；全仓 `rg` 扫描 `MutatingUnitOfWork|addExternalWriteTool|middleware.Transaction|markedTransaction` 零残留。
4. **自包含回滚与集成验证**：
   - `copy_integration_test.go`、`credential_lifecycle_integration_test.go` 与 MCP `TestComponentEnvToolCommitsOrRollsBackEntireCollection` 均在移除外层手包/切面事务后直接验证提交与回滚通过；新增 4 组用例回滚单测及 6 个仓储自包含回滚测试。

## 二、Lead 独立复跑全量门禁结果

| 门禁 | 命令 | 结果 |
| --- | --- | --- |
| 静态检查与格式 | `task check`（`vue-tsc` + `eslint` + `prettier --check` + `golangci-lint`） | **PASS**（`0 issues.`，52s） |
| 全量 Go 单测 | `go test -p 4 -count=1 ./cmd/... ./internal/... ./sql` | **PASS**（全绿，39s） |
| 全量前端零警告单测 | `Set-Location web; corepack pnpm test --reporter=default --silent=false --no-color` | **PASS**（**171 files / 551 tests**，**0 warnings**，8.72s） |
| 空白/补丁规范 | `git diff --check` | **PASS**（exit 0） |

## 三、验收结论
- **Accepted**：所有多写原子边界、锁互斥不变量、外部 I/O 隔离与 4 项全量门禁 100% 通过，准予单模块提交至 `develop`。
