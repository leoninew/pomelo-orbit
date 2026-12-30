# Plan / 计划：db-pool-worker-claim

最后修改时间: 2026-12-20 22:57:30

## Review status / 审查状态

Accepted

## Intent basis / 意图依据

- 意图文档：`docs/intent/20261220-db-pool-worker-claim.md`（状态：`Accepted`）
- 覆盖验收标准：`A01`、`A02`、`A03`、`A04`
- 授权来源：Conflua 频道 `0SKB09S8G00PM` 消息 `#9`（用户明确授权连续推进实施与记录）

## Technical decisions / 技术设计与决策

1. **`postgresPlaceholderConn` 透传连接池生命周期接口（对应 A01）**
   - 文件：`internal/infrastructure/database/postgres.go`
   - 新增编译期断言确保 `*postgresPlaceholderConn` 实现 `driver.Conn`、`driver.ConnPrepareContext`、`driver.ExecerContext`、`driver.QueryerContext`、`driver.ConnBeginTx`、`driver.Pinger`、`driver.SessionResetter`、`driver.Validator`。
   - 新增方法：
     - `ResetSession(ctx context.Context) error`：底层连接实现 `driver.SessionResetter` 时直接委派，否则返回 `nil`（对齐 `database/sql` `driverConn.resetSession` 契约）。
     - `IsValid() bool`：底层连接实现 `driver.Validator` 时直接委派，否则返回 `true`（对齐 `database/sql` `driverConn.validateConnection` 契约）。
   - 验证策略：在 `internal/infrastructure/database/postgres_test.go` 中使用 `sql.OpenDB(postgresPlaceholderConnector{...})` + 内存假连接，通过真实 `*sql.DB` 连接池验证：
     - 非 `ErrBadConn` 错误后连接变为 `IsValid() == false` 时，归还连接池立即触发 `Close()`，不会污染空闲池；
     - 复用空闲连接时 `ResetSession` 返回 `driver.ErrBadConn`，`*sql.DB` 丢弃旧连接并透明重建新连接完成查询。
2. **网络数据库连接池补充 `SetConnMaxIdleTime`（对应 A02）**
   - 文件：`internal/infrastructure/database/database.go`
   - 在 `openMySQL`：迁移连接池（`multiStatements == true`）增加 `database.SetConnMaxIdleTime(2 * time.Minute)`；运行时连接池增加 `database.SetConnMaxIdleTime(5 * time.Minute)`。
   - 在 `openPostgres`：增加 `database.SetConnMaxIdleTime(5 * time.Minute)`。
   - 不改动 SQLite 单连接配置与既有 `MaxOpenConns`/`MaxIdleConns`/`ConnMaxLifetime`。
3. **`ClaimNext` 空轮询免事务改造（对应 A03）**
   - 文件：`internal/repository/impl/sqlc/task/repository.go`
   - 在 `for range maxClaimRetries` 中先通过 `r.q(ctx).TaskToClaim(...)` 查询待领候选任务：
     - 若返回 `sql.ErrNoRows`，直接返回 `(nil, nil)`，不进入 `tx.RunInTx`；
     - 若返回其他错误，直接包装返回 `select task to claim: %w`（同时在无外层事务时允许 `database/sql` 对坏空闲连接自动重试）；
     - 若查到候选任务，仅包裹 `ClaimTask` + `FindTaskById` 在 `tx.RunInTx` 中原子执行；当 `ClaimTask` 返回 `rows == 0`（被并发 worker 抢走）时提交空事务并继续下一轮 `TaskToClaim` 重试；当 `FindTaskById` 失败时由 `tx.RunInTx` 回滚抢占更新。
   - 保持当调用方 `ctx` 已携带事务时（`tx.TxFrom(ctx)`）自动复用现有事务的契约。
   - 验证策略：在 `internal/repository/impl/sqlc/task/repository_test.go` 中补充基于 `go-sqlmock` 的轻量单测，明确断言：
     - 队列为空时只执行一次 `TaskToClaim` `SELECT`，绝不调用 `Begin`/`Commit`；
     - 首轮 `ClaimTask` 命中 0 行（CAS 未命中）时自动进入第二轮 `TaskToClaim` 并成功抢占提交。
4. **回滚与恢复**
   - 本次改动无 Schema 或持久化格式变更，可直接通过版本控制回退受影响的 5 个 Go 文件恢复原状。

## Implementation steps / 实施步骤

1. 修改 `internal/infrastructure/database/postgres.go`，补充 `ResetSession`、`IsValid` 及编译期接口断言；修改 `internal/infrastructure/database/database.go`，为 MySQL/PostgreSQL 连接池设置 `SetConnMaxIdleTime`。
2. 修改 `internal/repository/impl/sqlc/task/repository.go`，将 `ClaimNext` 调整为先无事务 `TaskToClaim`，仅在命中候选任务时进入 `tx.RunInTx` 执行 `ClaimTask` + `FindTaskById`。
3. 在 `internal/infrastructure/database/postgres_test.go` 与 `internal/repository/impl/sqlc/task/repository_test.go` 补充轻量单测覆盖 `A01` 与 `A03`。
4. 运行 `task check` 与 `go test -count=1 ./cmd/... ./internal/...` 验证质量门禁与全量 Go 测试（对应 `A04`）。
5. 填写 `docs/verification/20261220-db-pool-worker-claim.md` 记录真实命令、输出、差异与结论，并在 Conflua 频道汇报。

## Tasks and coordination / 子任务与协调

小变更不拆分子任务，由当前会话（`开发`，`0SKB0BGEW00TS`）在 `d:/sourcecodes/mywork/pomelo-orbit` 直接完成全部实施与验证。

- 方案修订、权威协调根与主责：`rev1` / `d:/sourcecodes/mywork/pomelo-orbit` / `开发（0SKB0BGEW00TS）`
- 阶段授权：Conflua 频道 `0SKB09S8G00PM` 消息 `#9`（用户连续授权修复并记录 SpecFlow；Git 提交暂不执行，待用户确认）

## Checks and review / 检查与审查记录

- 检查入口：`task check`、`go test -count=1 ./internal/infrastructure/database/... ./internal/repository/impl/sqlc/task/...`、`go test -count=1 ./cmd/... ./internal/...`。
- 实际结果将汇总记录于 `docs/verification/20261220-db-pool-worker-claim.md`。
