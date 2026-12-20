# Task T02: 队列心跳短租约引擎验收、门禁与提交收口

最后修改时间: 2026-12-20 12:10:00

- **状态**: Accepted（已完成逐文件审查、独立 4 项全量门禁复跑与验证归档）
- **负责人**: `@产品` (`0SJ0T41HW03P3`)
- **Conflua 任务 ID**: `0SK6FG19M00MT`
- **依赖任务**: `T01` (`0SK6FAC0G03EP`)

## 验收与收口清单
1. 逐文件审查 `T01` 真实 `git diff`，重点核对：
   - 三方言 `000071_task_queue_heartbeat.{up,down}.sql` 与 `sql/schema/mysql.sql` 字段类型、索引、存量回填与可逆性完全一致；
   - 心跳协程无 goroutine 泄漏、无数据竞争，失锁（`ErrStateConflict`）与超时均能立即取消 `taskCtx`，且严格先于 `Complete`/`Fail` 退出；
   - `deployment` 崩溃重领（`attempt > 1`）准确标 `faulted` 并同步收敛 `service.status`，不误伤正常取消/取代/已终态部署；
   - `TaskToClaim`/`ClaimTask`/`FailExpiredTasks` 与 `available_at` 退避及 `target_node_id` 语义完全一致。
2. 独立复跑全部门禁：
   - `task check`
   - `go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`
   - `Set-Location web; corepack pnpm test --reporter=default --silent=false --no-color`（零警告）
   - `git diff --check`
3. 落盘 `docs/verification/20261220-task-queue-heartbeat.md`（`Accepted`），回写本组文档状态为 `Accepted`，将 Conflua `T01`/`T02` 置为 `done`。
4. 仅暂存模块 1 相关路径，本地单域提交至 `develop`（严禁 `git push`），向 `@用户` 汇报后立即启动模块 2。
