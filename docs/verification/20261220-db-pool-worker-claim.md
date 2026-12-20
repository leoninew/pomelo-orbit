# Verification / 验证：db-pool-worker-claim

最后修改时间: 2026-12-20 23:02:00

## Review status / 审查状态

Draft

## Scope and integration / 范围与集成

- **基线与差异范围**：基于 `develop`（`0f38ec5c`）实施，实际改动与 `docs/intent/20261220-db-pool-worker-claim.md` 及 `docs/plan/20261220-db-pool-worker-claim.md` 完全对齐，无范围漂移：
  - `internal/infrastructure/database/postgres.go`：为 `*postgresPlaceholderConn` 补充编译期接口断言及 `ResetSession(ctx)`、`IsValid()` 转发实现（`+25/-0`）。
  - `internal/infrastructure/database/database.go`：为 MySQL 迁移连接池补充 `SetConnMaxIdleTime(2 * time.Minute)`，为 MySQL/PostgreSQL 运行时连接池补充 `SetConnMaxIdleTime(5 * time.Minute)`（`+3/-0`）。
  - `internal/repository/impl/sqlc/task/repository.go`：`ClaimNext` 改为先无事务执行 `TaskToClaim`，仅在查到候选任务时进入 `tx.RunInTx` 原子执行 `ClaimTask` + `FindTaskById` 并保持 `maxClaimRetries` 次 CAS 重试（`+32/-28`）。
  - `internal/infrastructure/database/postgres_test.go`：补充 `*sql.DB` 真实连接池下的 `Validator` 淘汰坏连接与 `SessionResetter` 丢弃失效空闲连接并透明重试单测（`+131/-0`）。
  - `internal/repository/impl/sqlc/task/repository_test.go`：补充 `go-sqlmock` 单测验证空队列不开启事务及 CAS 未命中后的重试提交路径（`+76/-0`）。
- **关联网络侧变更（用户已同步完成并实测）**：本机 FlClash `fake-ip-filter` 加入 `+.preflite.cn` 后，`Test-NetConnection tencent.et.preflite.cn -Port 5432` 已实测直连 `10.126.126.1:5432`（`et_10_vgi4`）。

## Acceptance results / 验收结果

| 验收 ID | 结果 | 证据或未满足原因 |
| --- | --- | --- |
| A01 | 通过 | `postgres.go` 编译期断言覆盖 `driver.SessionResetter` 与 `driver.Validator`；`TestPostgresPlaceholderConnectionForwardsValidationAndSessionReset` 两个子用例（`0.00s`）及 `TestPostgresPlaceholderConnectionRebindsExecutionAndPrepare` 均通过，验证坏连接归还时立即 `Close()` 且 `ResetSession` 返回 `ErrBadConn` 时自动重连重试。 |
| A02 | 通过 | `database.go` 已为 `openMySQL`（迁移 `2m` / 运行时 `5m`）与 `openPostgres`（`5m`）设置 `SetConnMaxIdleTime`，未触动 SQLite 单连接配置。 |
| A03 | 通过 | `TestRepositoryClaimNextEmptyQueueDoesNotBeginTransaction`（`0.00s`）与 `TestRepositoryClaimNextRetriesAfterCASMiss`（`0.00s`）及原有 SQLite 持久化用例全部通过，确认空队列不触发 `Begin`/`Commit`，有任务时仍原子完成抢占与回读。 |
| A04 | 通过 | `task check`（含 `vue-tsc`、`eslint`、`prettier`、`golangci-lint config verify/fmt/run`）0 issues；`go test -count=1 ./cmd/... ./internal/...` 全包通过，无新增失败或异常告警。 |

## Check results / 检查结果

| 命令或检查 | 实际结果或未运行原因 |
| --- | --- |
| `go test -v -count=1 ./internal/infrastructure/database/... ./internal/repository/impl/sqlc/task/...` | 通过（`exit 0`，总耗时 11s；新增 4 个测试/子用例均为 `0.00s`） |
| `go test -count=1 ./cmd/... ./internal/...` | 通过（`exit 0`，总耗时 31s；全量 Go 包均 `ok`） |
| `task check` | 通过（`exit 0`，总耗时 2m46s；`vue-tsc`、`eslint`、`prettier --check`、`golangci-lint fmt --diff`、`golangci-lint run` 均为 `0 issues.`） |
| 真实外部 PostgreSQL/MySQL E2E（`BACKEND_GO_POSTGRES_E2E_*`） | 未运行（默认检查不启用外部联调环境；本次改动未涉及 SQL 方言或迁移，连接池接口转发已由真实 `*sql.DB` 驱动契约单测验证） |

## Risks and conclusion / 风险与结论

- **结论**：代码侧修复与 SpecFlow 记录已完成并通过全部质量门禁与 Go 测试，可交付审阅。
- **提醒与待确认事项**：
  - 按开发约定未自动重启开发服务器；如需让当前运行中的开发服务立即生效新代码与直连新池，请按需手动重启。
  - 按 SpecFlow 约定未执行 `git add` / `git commit`；确认验收后如需提交，建议提交信息：`fix(db): forward postgres pool validator/resetter, set idle timeout, and skip empty claim tx`（SpecFlow 文档可随本轮或归档策略另行处理）。
