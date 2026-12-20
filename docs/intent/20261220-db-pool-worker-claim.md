# Intent / 意图：db-pool-worker-claim

最后修改时间: 2026-12-20 22:57:30

## Review status / 审查状态

Accepted

## Background and goals / 背景与目标

- **触发问题**：在通过跨网（EasyTier + 本机 FlClash TUN Fake-IP）访问 PostgreSQL 时，后台 worker 日志在 `22:40`、`22:43` 等时段连续出现 `select task to claim: driver: bad connection`、`commit transaction: driver: bad connection`、`begin transaction: EOF` 及 `fail expired tasks: EOF`。
- **排查结论**：
  1. **环境/网络主因（已通过 FlClash Fake-IP 过滤处理）**：PostgreSQL 服务端本身健康未重启；本机将内网域名路由进 FlClash Fake-IP TUN，链路短暂抖动时已建连接在事务内报 `driver: bad connection`，新建连接因 TUN 先完成本地 TCP 握手、5 秒上游超时后关断而向 `lib/pq` 暴露 `EOF`。在 FlClash `fake-ip-filter` 加入 `+.preflite.cn` 后已实测直连 EasyTier 网卡。
  2. **代码侧真实缺陷与放大因素（本轮修复目标）**：
     - `internal/infrastructure/database/postgres.go` 中的 `postgresPlaceholderConn` 包装了 `*pq.conn`，但未转发 `driver.SessionResetter`（`ResetSession`）和 `driver.Validator`（`IsValid`），导致 `database/sql` 无法识别并淘汰处于坏状态的 PostgreSQL 连接，损坏连接会被误放回空闲池并在后续调用抛出 `driver: bad connection`。
     - `internal/infrastructure/database/database.go` 对 PostgreSQL 与 MySQL 连接池仅配置了 `SetConnMaxLifetime`，未配置 `SetConnMaxIdleTime`，跨 VPN/NAT/代理环境下长空闲连接更容易形成半开死连接。
     - `internal/repository/impl/sqlc/task/repository.go` 中的 `ClaimNext` 在队列为空时仍每轮打开 `BEGIN -> SELECT -> COMMIT` 事务（2 个 worker slot 每秒各 3 次 RTT），既浪费跨网往返，又扩大了网络闪断落在事务内（无法由 `database/sql` 自动重试坏连接）的窗口。
- **目标**：消除代码侧坏连接无法被连接池剔除的缺陷，为网络型数据库连接池补齐空闲回收，并减少后台任务空轮询时的无意义事务开销，提升跨网数据库访问的容错与自愈能力。

## Scope / 范围

- **纳入本轮**：
  - `internal/infrastructure/database/postgres.go` 及 `postgres_test.go`：为 `postgresPlaceholderConn` 补齐 `driver.SessionResetter` 与 `driver.Validator` 转发，补充轻量单测验证 `database/sql` 连接池坏连接淘汰与透明重试行为。
  - `internal/infrastructure/database/database.go`：为 PostgreSQL 与 MySQL 连接池补充 `SetConnMaxIdleTime`（运行时连接池 `5 * time.Minute`，MySQL 迁移连接池 `2 * time.Minute`）。
  - `internal/repository/impl/sqlc/task/repository.go` 及 `repository_test.go`：`ClaimNext` 先无事务执行 `TaskToClaim` 查找候选任务，仅在存在候选任务时进入短事务执行 `ClaimTask` + `FindTaskById`；补充单测验证空队列不开启事务及 CAS 竞争重试路径。
- **不在本轮**：
  - 不修改数据库 Schema、迁移文件或 SQLC 查询语句。
  - 不新增外部配置项或兼容开关。
  - 不修改 `.env*`、FlClash 配置或重启开发服务器。

## Acceptance criteria / 验收标准

- A01：`*postgresPlaceholderConn` 满足 `driver.SessionResetter` 与 `driver.Validator` 契约；当底层连接返回 `IsValid() == false` 或 `ResetSession` 返回 `driver.ErrBadConn` 时，`*sql.DB` 能丢弃并关闭损坏连接，且在查询重试时自动建立新连接完成操作。
- A02：PostgreSQL 与 MySQL 连接池均显式配置合理的 `SetConnMaxIdleTime`（不高于 `ConnMaxLifetime`），SQLite 行为保持不变。
- A03：`taskrepo.Repository.ClaimNext` 在队列无待领任务时不调用 `BeginTx`/`Commit`；有待领任务时仍在单一短事务内原子完成 `ClaimTask` 与 `FindTaskById`，CAS 竞争未命中（`rows == 0`）时保持最多 `maxClaimRetries` 次重试，原有任务抢占、租约、节点过滤与 FIFO 行为完全保持。
- A04：项目质量门禁 `task check` 与 Go 测试 `go test ./cmd/... ./internal/...` 全部通过，无新增告警或耗时集成/竞态测试。

## Workload and decomposition / 工作量与拆分

- 涉及 3 个 Go 源文件及 2 个配套测试文件，改动范围集中、无跨端或并发协作冲突，不拆分子任务，使用单一 Intent / Plan / Verification 推进。

## Questions and decisions / 未决问题与决定

- **问题 1**：是否应把 `ClaimTask` 也完全脱离事务？
  - **决定**：保留 `ClaimTask` + `FindTaskById` 在短事务内。原因是 `ClaimTask` 成功后若 `FindTaskById` 因网络错误失败，无事务会导致任务行停留在 `running` 状态直至租约超时；保留短事务仅在确实发现待领任务时开启，兼顾零空轮询事务开销与回滚原子性。
- **问题 2**：是否保留原 `postgresPlaceholderConn` 对不实现可选接口的测试替身（如 `postgresTestConnection`）的兼容性？
  - **决定**：`ResetSession` 在底层连接未实现 `driver.SessionResetter` 时返回 `nil`，`IsValid` 在未实现 `driver.Validator` 时返回 `true`，与 Go 标准库 `database/sql` 的默认行为完全一致。

## Risks and review / 风险与审查记录

- **剩余风险**：本轮修复可提升连接池自愈能力并消除空轮询事务暴露面，但无法替代底层网络链路稳定性；若 EasyTier 隧道自身发生持续断流，仍会按实际网络错误失败并在链路恢复后自愈。
- **授权来源**：Conflua 频道 `0SKB09S8G00PM` 消息 `#9`（用户授权“着手修复，`$conflua:specflow` 记录问题”，按连续推进方式完成 Intent -> Plan -> Implementation -> Verification）。
