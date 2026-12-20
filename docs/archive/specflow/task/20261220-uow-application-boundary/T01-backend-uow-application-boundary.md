# Task T01: 回归应用层显式 UoW 并废除 HTTP/MCP 外层写事务切面

最后修改时间: 2026-12-20 12:41:40

- **状态**: Accepted
- **负责人**: `@后端开发` (`0SJ0T53Y8010Y`)
- **Conflua 任务 ID**: `0SK6KTKWG02CX`
- **分配编号**: `M2-T01-r1-20261220-1230`
- **计划参考**: [20261220-uow-application-boundary.md](../../plan/20261220-uow-application-boundary.md)

## 写文件范围（严格边界，禁止触碰 `web/`、`proto/`、`sql/`、`internal/gen/`）
- `internal/repository/impl/sqlc/{application,deployment,environment,gateway,pipeline,service}/**`
- `internal/application/{application,environment,gateway,pipeline,service,user}/{port,usecase}/**`
- `internal/bootstrap/{http.go,cli.go,worker.go,*_test.go}`
- `internal/api/http/middleware/{transaction.go,transaction_test.go}`（删除）
- `internal/api/http/routes/routes.go`（及受影响路由测试）
- `internal/api/mcp/orbit/**`
- 任何因新增 `.WithTransactionRunner(...)` 需同步注入测试替身的既有测试文件（如 `internal/test/e2e/` 或 `internal/application/project_initialization/`、`project_handover/`）
- 本任务文档交付回填：`docs/task/20261220-uow-application-boundary/T01-backend-uow-application-boundary.md`

## 明确禁止修改
- `web/`、`proto/`、`sql/`、`internal/gen/`、`docs/intent/`、`docs/plan/`、`docs/verification/`
- 不要新开 git 分支，不要 `git commit` 或 `git push`
- 不留任何“无 `TransactionRunner` 时降级直跑”的兜底逻辑（必须 fail-closed）
- 不得把外部 I/O（Docker、SSH、Cloudflare、Git、mkcert、`os.ReadFile`、文件删除）包进数据库事务

## 实施清单（A01–A04）
严格按 [20261220-uow-application-boundary.md](../../plan/20261220-uow-application-boundary.md) 执行：
1. **A01**：6 个 SQLC 仓储（`application` 7 处、`deployment` 1 处、`environment` 1 处、`gateway` 3 处、`pipeline` 4 处、`service` 4 处，共 19 个多 SQL 方法）全部包裹 `tx.RunInTx(ctx, r.db, ...)`。
2. **A02**：6 个应用域（`application`、`environment`、`gateway`、`pipeline`、`service`/`CopyService`、`user`）多写/加锁用例接入显式短 `TransactionRunner`（`.WithTransactionRunner` + nil fail-closed），并在 `bootstrap/{http,cli,worker}.go` 完整装配。
3. **A03**：删除 `middleware/transaction.go` + `transaction_test.go`、`routes.Dependencies.MutatingUnitOfWork`、`bootstrap/http.go` 20 条 `skipPaths` 与 `dialogue`/`dns` 路由特例提升；删除 MCP `Dependencies.TransactionRunner` 与 `addWriteTool`/`addExternalWriteTool` 事务分叉（统一注册，保留 `defer recover()` 与 `readOnly` 过滤）；更新 `bootstrap/http_transaction_test.go` 与 MCP 契约/集成测试。
4. **A04**：补齐自包含原子回滚单测（含移除 `copy_integration_test.go` 与 `credential_lifecycle_integration_test.go` 外部手包事务后直接验证回滚，以及 `application.CreateApplication`、`pipeline.DeletePipeline`、`gateway.RemoveGateway`、`user.DeleteByActor` 与 MCP `TestComponentEnvToolCommitsOrRollsBackEntireCollection`）。

## 必跑自验命令
1. `task check`
2. `go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`
3. `git diff --check`

## 交付记录（由执行者回填）
- **接收时间**: 2026-12-20 12:30（基线 `develop` @ `51ad4014`，未新开分支，未 `git commit`/`push`）
- **A01 — 6 个 SQLC 仓储多 SQL 方法内生事务（`tx.RunInTx(ctx, r.db, ...)`）**:
  - `application`（8 处）：`repository.go`（`DeleteApplication`、`DeleteVersion`、`CreateVersionWithVersionComponents`）、`version_component.go`（`ReplaceVersionComponents`、`CreateVersionComponent`、`UpdateVersionComponentBasic`、`updateVersionComponentConfig`、`DeleteVersionComponent`）。
  - `deployment`（1 处）：`ClearProjectDeploymentHistory`。
  - `environment`（1 处）：`SetEnvironmentNodeAccess`。
  - `gateway`（3 处）：`UpsertGatewayConfig`、`ReplaceGatewayVersionBindings`、`DeleteGatewayConfig`。
  - `pipeline`（4 处）：`CreateApplicationPipelineWithStages`、`UpdateApplicationPipelineWithStages`、`UpdateApplicationPipelineWithStagesIfVersion`、`UpdateTemplatePipelineWithReferences`。
  - `service`（4 处）：`CreateServiceWithComponents`、`UpdateServiceConfiguration`、`ReplaceServiceEnv`、`UpdateServiceComponentOverlay`。
- **A02 — 6 个应用域显式短 `TransactionRunner`（`.WithTransactionRunner` + nil fail-closed）与 Bootstrap 装配**:
  - 新增消费方 port：`internal/application/application/port/transaction.go`、`internal/application/environment/port/transaction.go`、`internal/application/pipeline/port/port.go`、`internal/application/service/port/port.go`、`internal/application/user/port/port.go`（`gateway` 复用既有 `gatewayport.TransactionRunner` 与 `s.transaction`）。
  - 改造用例：`application`（`CreateApplication` 移除非原子补偿、`CopyApplication`、`CreateApplicationFromDefinition`）、`environment`（`CreateAccessForUser`、`DeleteAccessForUser`、`activateAccess`、`upsertInitialization`、`PrepareSSHAccessForUser`、`PrepareSSHInitialization`、`SaveTargetDefinitionForHandover`；`ProbeForUser` 保持事务外）、`gateway`（`UpdateGateway` DB 写段、`RemoveGateway`、`CreateGatewayFromDefinition`）、`pipeline`（`DeletePipeline` 锁+检查+删、`InstantiatePipeline`、`ApplyPipelineTemplateUpdate`）、`service`（`Service.createValidatedService`、`CopyService.Copy`）、`user`（`DeleteByActor`）。
  - 装配：`internal/bootstrap/{http,cli,worker}.go` 注入 `TransactionRunner`，无 nil 降级路径，外部 I/O 均保持在事务外。
- **A03 — 拆除 HTTP/MCP 外层写事务切面**:
  - 删除 `internal/api/http/middleware/transaction.go` 与 `internal/api/http/middleware/transaction_test.go`。
  - `internal/api/http/routes/routes.go` 移除 `Dependencies.MutatingUnitOfWork` 与 `engine.Use(...)`，恢复 `registerDialogue`/`registerDNS` 常规顺序。
  - `internal/bootstrap/http.go` 移除 `MutatingUnitOfWork`、20 条 `skipPaths` 及冗余暴露给 MCP 的 `TransactionRunner`。
  - `internal/api/mcp/orbit/{types,registry}.go` 移除 `Dependencies.TransactionRunner` 与 `addExternalWriteTool` 事务分叉（统一走 `addWriteTool`，保留 `defer recover()` 与 `readOnly` 过滤）。
  - 更新 `internal/bootstrap/http_transaction_test.go` 与 MCP 测试集（`TestComponentEnvToolCommitsOrRollsBackEntireCollection` 在无外层事务下通过）。
- **A04 — 自包含原子回滚单测**:
  - 更新 `service/usecase/copy_integration_test.go`、`environment/usecase/credential_lifecycle_integration_test.go` 移除外层手包事务直接验证自包含回滚。
  - 新增应用层回滚单测：`application/usecase/uow_rollback_test.go`、`pipeline/usecase/delete_uow_test.go`、`gateway/usecase/uow_rollback_test.go`、`user/usecase/uow_rollback_test.go`。
  - 补齐 6 个 SQLC 仓储自包含回滚断言：`{application,deployment,environment,gateway,pipeline,service}/repository_test.go`（SQLite trigger/FK 故障注入验证回滚）。
  - 补齐因新增 `.WithTransactionRunner` 需同步注入测试替身的既有测试（含 `internal/api/http/handler/user/handler_test.go` 与 `internal/application/pipeline_run/usecase/shared_resource_integration_test.go` 等）。
- **边界核对**: 未触碰 `web/`、`proto/`、`sql/`、`internal/gen/`、`docs/{intent,plan,verification}/`。
- **实跑验证结果**:
  - `task check`: **exit 0**（`vue-tsc --noEmit`、`eslint`、`prettier --check`、`golangci-lint config verify`、`golangci-lint fmt --diff`、`golangci-lint run` 均为 `0 issues.`）。
  - `go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`: **exit 0**（全量包通过，含 `internal/api/mcp/orbit`、`internal/bootstrap`、`internal/test/e2e` 与全部 6 个应用域及仓储）。
  - `git diff --check`: **exit 0**（无输出）。
