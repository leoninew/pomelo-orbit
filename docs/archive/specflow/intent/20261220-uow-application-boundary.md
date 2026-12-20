# Intent: 回归应用层显式 UoW 并废除 HTTP/MCP 外层写事务切面（20261220-uow-application-boundary）

最后修改时间: 2026-12-20 12:30:00

- **审查状态**: Accepted
- **工作区 / 基线**: `D:/SourceCodes/mywork/pomelo-orbit`，分支 `develop` @ `51ad4014`（工作树干净）
- **背景与核心问题**:
  1. **传输层统包写事务与真实业务持续冲突**：HTTP `MutatingUnitOfWork` 中间件（`internal/api/http/middleware/transaction.go`）强行把非 `GET`/`HEAD`/`OPTIONS` 请求包裹在整段请求级 `*sql.Tx` 中并全量缓冲 HTTP 响应体，已被迫在 `internal/bootstrap/http.go` 维护 **20 条 `skipPaths`** 并在 `routes.go` 特殊提升 `dialogue`/`dns` 2 个整域。
  2. **隐蔽边界缺陷**：
     - 路径级跳过不分 HTTP 方法：`/api/route/:route_id`、`/api/repository/:repository_id` 为跳过 `PUT` 外部命令被迫同时取消了 `DELETE` 的外层事务；
     - HTTP 与 MCP 事务策略割裂：`orbit_deploy`/`orbit_trigger_pipeline` 等在 MCP 走 `addExternalWriteTool`（无外层事务），在 HTTP 却走外层事务；`POST /api/project-initialization/gateway` 的 `os.ReadFile` 仍被 HTTP 中间件裹进打开的 DB 事务；
     - CLI 调用 `environmentsvc.ActivateAccess` 等多写路径没有 HTTP 中间件兜底，本就处于非原子状态；
     - SQLite `SetMaxOpenConns(1)` 下，请求级长事务极易阻塞心跳续约、取消轮询与并发读。
  3. **多写原子性分散且不自包含**：经全仓 20 域 + 18 仓储逐行审计，仍有 **6 个 SQLC 仓储的 19 个多 SQL 方法**与 **6 个应用域的多仓储/加锁用例**隐式依赖外层切面事务，尤其是 `pipeline.DeletePipeline` 在无事务时 `LockApplicationPipeline` 会立即释放行锁，破坏与 `TriggerPipeline` 的互斥不变量。

## 目标与验收标准
1. **先补齐全部内生原子边界，再拆除传输层切面**（零原子性回退）：
   - 6 个 SQLC 仓储的 19 个复合持久化方法全部收口至 `tx.RunInTx(ctx, r.db, ...)`（复用 context 已有事务，不嵌套 `BEGIN`）；
   - 6 个应用域（`application`、`environment`、`gateway`、`pipeline`、`service`/`CopyService`、`user`）跨仓储/多步写/加锁检查写用例全部接入消费方拥有的 `TransactionRunner` 端口并在 `bootstrap/{http,cli,worker}.go` 完整装配，且 **fail-closed**（`transaction == nil` 返回 `KindInternal`，绝不静默降级为非事务执行）；
   - 任何外部 I/O（Docker、SSH、Cloudflare、Git、mkcert、文件删除、`os.ReadFile`）绝不进入数据库事务。
2. **彻底拆除传输层外层写事务切面**：
   - 删除 `internal/api/http/middleware/transaction.go` 及 `transaction_test.go`、`routes.Dependencies.MutatingUnitOfWork`、`bootstrap/http.go` 的 20 条 `skipPaths` 与 `routes.go` 对 `dialogue`/`dns` 的特例提升；
   - 删除 MCP `Dependencies.TransactionRunner` 与 `addWriteTool`/`addExternalWriteTool` 事务分叉，统一为只读/普通工具注册，完整保留 `registerTool` 的 `defer recover()` panic 保护。
3. **自包含原子性与装配验证**：
   - 验证在无任何 HTTP/MCP 外层事务的情况下，关键跨仓储写入与多子表更新（含 `application.CreateApplication`、`pipeline.DeletePipeline`、`gateway.RemoveGateway`、`service.CopyService.Copy`、`environment.DeleteAccessForUser`/`PrepareSSHAccessForUser`、`user.DeleteByActor`、MCP `orbit_update_version_component_env`）失败回滚、成功提交；验证 HTTP/CLI/Worker bootstrap 装配完整。

## 控制边界与保护不变量
- 严格遵循 `AGENTS.md` 与 `check-transaction-management`：单表/单语句写不强加显式 UoW；单一仓储复合持久化留在仓储内 `tx.RunInTx`；跨仓储编排由消费方应用端口拥有 `TransactionRunner`。
- 不修改任何 DB Schema、迁移、Proto、前端 `web/` 或对外 HTTP/MCP 响应契约。
- 不留兼容层或降级开关。
