# Plan: 回归应用层显式 UoW 并废除 HTTP/MCP 外层写事务切面（20261220-uow-application-boundary）

最后修改时间: 2026-12-20 12:30:00

- **审查状态**: Accepted
- **关联意图**: [20261220-uow-application-boundary.md](../intent/20261220-uow-application-boundary.md)
- **协作分工**:
  - **T01（`@后端开发` / `0SJ0T53Y8010Y`，Conflua 任务 `0SK6KTKWG02CX`，模型 `antigravity + gemini-helium (high)`）**: 按 A01→A02→A03→A04 顺序补齐仓储/应用层显式事务、装配并移除 HTTP/MCP 外层事务切面及更新/补齐单测。
  - **T02（`@产品` / `0SJ0T41HW03P3`，依赖 T01）**: 逐文件审查真实 diff、独立复跑全量门禁、落盘验证文档并单域提交至 `develop`。

## 实施清单（严格按 A01 → A02 → A03 → A04 顺序）

### A01 — 6 个 SQLC 仓储 19 个复合持久化方法补齐 `tx.RunInTx`
全部复用于 `internal/infrastructure/database/tx.RunInTx(ctx, r.db, ...)`（外层已有事务时自动复用，无嵌套 `BEGIN`）：
1. **`internal/repository/impl/sqlc/application/{repository.go,version_component.go}`**（7 处）：
   - `DeleteApplication`、`DeleteVersion`、`CreateVersionWithVersionComponents`
   - `CreateVersionComponent`、`UpdateVersionComponentBasic`、`updateVersionComponentConfig`（覆盖 Runtime/Endpoints/Env/Mounts/Dependencies/Advanced/Devices 全部 7 个更新方法）、`DeleteVersionComponent`
2. **`internal/repository/impl/sqlc/deployment/repository.go`**（1 处）：
   - `ClearProjectDeploymentHistory`
3. **`internal/repository/impl/sqlc/environment/repository.go`**（1 处）：
   - `SetEnvironmentNodeAccess`
4. **`internal/repository/impl/sqlc/gateway/repository.go`**（3 处）：
   - `UpsertGatewayConfig`、`ReplaceGatewayVersionBindings`、`DeleteGatewayConfig`
5. **`internal/repository/impl/sqlc/pipeline/repository.go`**（4 处）：
   - `CreateApplicationPipelineWithStages`、`UpdateApplicationPipelineWithStages`、`UpdateApplicationPipelineWithStagesIfVersion`、`UpdateTemplatePipelineWithReferences`
6. **`internal/repository/impl/sqlc/service/repository.go`**（4 处）：
   - `CreateServiceWithComponents`、`UpdateServiceConfiguration`、`ReplaceServiceEnv`、`UpdateServiceComponentOverlay`

### A02 — 6 个应用域显式短 `TransactionRunner` 边界与 Bootstrap 装配
所有新增 `TransactionRunner` 端口由消费方应用 `port` 包定义（`RunInTransaction(ctx context.Context, fn func(context.Context) error) error`），采用 `.WithTransactionRunner(runner)`（与 `project_handover` 一致）且在事务路径中 **fail-closed**（`s.transaction == nil` 返回 `apperror.New(apperror.KindInternal, "... transaction runner is not configured")`，绝不静默非事务执行）。严格确保仅最小 DB 写入/锁检查区段在事务内，零外部 I/O 入事务：
1. **`application`**（`internal/application/application/{port,usecase}/`）：
   - `CreateApplication`：包裹 `CreateApplication` + `CreateVersion`（删除不再需要的非原子 `_ = s.application.DeleteApplication` 补偿）。
   - `CopyApplication`：包裹 `CreateApplication` + 递归 `CreateVersionWithVersionComponents`。
   - `CreateApplicationFromDefinition`：规划校验在事务外完成，事务内包裹 `CreateApplication` + `persistDefinitionVersions`。
2. **`environment`**（`internal/application/environment/{port,usecase}/`，同步覆盖 `project_initialization.{SaveEnvironment,PrepareSSHEnvironment}` 与 CLI `AccessService.ActivateAccess`）：
   - `CreateAccessForUser`：参数校验在事务外，事务内包裹 `CreateEnvironmentAccess` + 条件 `SetEnvironmentNodeAccess`。
   - `DeleteAccessForUser`：事务内包裹 `HasActiveWorkForAccess` + `DeleteEnvironmentNodeAccessByAccess` + 条件 `DeleteEnvironmentCredential` + `DeleteEnvironmentAccess`。
   - `activateAccess`（供 `ActivateAccessForUser` 与 CLI `AccessService.ActivateAccess` 共用）：事务内包裹条件 `UpdateEnvironmentAccess` + `SetEnvironmentNodeAccess`。
   - `upsertInitialization`（供 `SaveInitialization` 与 `PrepareSSHInitialization` 共用）与 `prepareSSHCommandView` / `PrepareSSHAccessForUser` / `PrepareSSHInitialization`：事务内包裹环境/访问/节点绑定/SSH 凭据创建与更新（更新过期注释去掉“Runs inside the HTTP write UoW”）；`ProbeForUser` 保持完全在事务外。
   - `SaveTargetDefinitionForHandover`：事务内包裹目标环境与凭据替换。
3. **`gateway`**（已有 `s.transaction`，补齐漏网 3 处）：
   - `UpdateGateway`：前置名称/配置全量校验留在事务外，事务内仅包裹 `UpdateApplication`（若改名）+ `UpsertGatewayConfig`。
   - `RemoveGateway`：前置权限/存在性校验后，事务内包裹 `RemoveService` + `UnbindGatewayApplication` + `DeleteGatewayConfig` + `RemoveApplication`。
   - `CreateGatewayFromDefinition`：事务内包裹 `CreateApplicationFromDefinition` + `UpsertGatewayConfig` + `ReplaceGatewayVersionBindings` + `BindGatewayApplication` + `CreateServiceFromDefinition`。
4. **`pipeline`**（`internal/application/pipeline/{port,usecase}/`）：
   - `DeletePipeline`：对应用流水线，事务内包裹 `LockApplicationPipeline` + `PipelineHasActiveRun` + `DeletePipeline`（关键：保住行锁互斥语义！）。
   - `InstantiatePipeline`：前置校验/加载后，事务内包裹 `GetOrCreatePipelineSnapshot` + `CreateApplicationPipelineWithStages`。
   - `ApplyPipelineTemplateUpdate`：前置加载与计算后，事务内包裹 `GetOrCreatePipelineSnapshot` + `UpdateApplicationPipelineWithStagesIfVersion`。
5. **`service`**（`internal/application/service/{port,usecase}/`）：
   - `CopyService.Copy`：前置校验与源数据读取后，事务内包裹 `CopyApplication` + 组件一致性检查 + `CreateServiceWithComponents` + 条件 `ReplaceServiceEnv` + `UpdateServiceDeploymentDirectory`。
   - `Service.createValidatedService`（供 `CreateService` 与 `CreateServiceFromDefinition` 共用）：事务内包裹 `CreateServiceWithComponents` + 条件 `ReplaceServiceEnv`。
6. **`user`**（`internal/application/user/{port,usecase}/`）：
   - `DeleteByActor`：前置权限与最后管理员检查后，事务内包裹 `RemoveUserFromAllProjects` + `DeleteUserRoles` + `DeleteUser`。
7. **Bootstrap 装配**：
   - `internal/bootstrap/http.go`：为 `applicationService`、`environmentService`、`pipelineService`、`serviceService`、`ServiceCopyService`、`UserService` 全部注入 `transactionRunner`。
   - `internal/bootstrap/cli.go`：为 `environments` 注入 `databasetx.NewTransactionRunner(database)`。
   - `internal/bootstrap/worker.go`：为 `applicationService` 注入 `transactionRunner`。

### A03 — 删除 HTTP `MutatingUnitOfWork` 中间件与统一 MCP 工具注册
1. **HTTP 传输层清理**：
   - 删除 `internal/api/http/middleware/transaction.go` 与 `internal/api/http/middleware/transaction_test.go`。
   - `internal/api/http/routes/routes.go`：移除 `Dependencies.MutatingUnitOfWork` 字段与 `engine.Use(r.deps.MutatingUnitOfWork)`；将 `r.registerDialogue(engine)` 与 `r.registerDNS(engine)` 归回常规路由注册顺序（不再特例提升）。
   - `internal/bootstrap/http.go`：删除 `middleware.Transaction(...)` 装配及全部 20 条 `skipPaths`，移除 `applicationServices` 不再需要暴露给 MCP 的冗余 `TransactionRunner`（若仅在 `newApplicationServices` 内部使用则保持局部变量）。
   - 更新 `internal/bootstrap/http_transaction_test.go`：移除对 `MutatingUnitOfWork` / `skipPaths` 的旧断言，改为验证 HTTP 路由不再开启外层请求事务（如 `PUT`/`POST`/`DELETE` 到达服务层前 context 中无 `*sql.Tx`）且关键多写服务均已正确装配 `TransactionRunner`。
2. **MCP 传输层统一**：
   - `internal/api/mcp/orbit/types.go`：删除 `Dependencies.TransactionRunner`。
   - `internal/api/mcp/orbit/registry.go`：删除 `addWriteTool` / `addExternalWriteTool` 事务分叉，统一为 `addReadTool` 与 `addWriteTool`（非只读工具注册，仅做 `readOnly` 过滤与 `registerTool` 的 `defer recover()` panic 保护，不再包外层 `RunInTransaction`）。同步清理 `cd_*_tools.go`、`ci_*_tools.go`、`core_tools.go` 中不再需要的 `addExternalWriteTool` 调用（统一走 `addWriteTool`）。
   - `internal/api/mcp/orbit/transaction_test.go`：保留 `registerTool` panic recovery 测试，移除已删除的 MCP 外层提交拦截测试。
   - `internal/api/mcp/orbit/transaction_integration_test.go`：移除 `Dependencies.TransactionRunner`，保留并验证 `TestComponentEnvToolCommitsOrRollsBackEntireCollection` 在无 MCP 外层事务下仍完整提交与回滚！
   - `internal/api/mcp/orbit/{scope_support_test.go,dns_tools_test.go,cd_contract_test.go,cd_ingress_contract_test.go,cd_service_tools_test.go,ci_config_tools_test.go,ci_run_tools_test.go,server_test.go}`：清理已淘汰的 `markedTransaction`、`wantTransaction`、`lastInTx` 断言，完整保留其余全部契约/权限/只读过滤断言。

### A04 — 自包含原子性回滚单测补齐
- 更新 `internal/application/service/usecase/copy_integration_test.go` 与 `internal/application/environment/usecase/credential_lifecycle_integration_test.go`：移除测试里手包的外层 `tx.RunInTx`，直接调用真实用例验证自包含提交与回滚。
- 补充针对性单测/集成测试验证：
  - `application.CreateApplication`（`CreateVersion` 失败回滚已插入的 `application`）；
  - `pipeline.DeletePipeline`（`LockApplicationPipeline` + `PipelineHasActiveRun` + `DeletePipeline` 在同一事务中执行且无 runner 时 fail-closed）；
  - `gateway.RemoveGateway` & `UpdateGateway`（跨仓储原子回滚）；
  - `user.DeleteByActor`（`DeleteUser` 失败回滚 `project_member` 与 `user_role` 删除）；
  - 6 个更新后的 SQLC 仓储关键多 SQL 方法自包含回滚（不依赖外层事务）。
