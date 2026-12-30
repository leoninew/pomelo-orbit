# Task / 子任务 T04：verification

最后修改时间: 2026-12-30 15:28:30

## Review status / 审查状态

Accepted

## Scope and plan / 范围与方案

- 总意图与总计划：`docs/intent/20261230-schema-cleanup-fk-indexes.md`、`docs/plan/20261230-schema-cleanup-fk-indexes.md`（Rev 1，父任务 `T6`，本任务 `T14`）
- 交付目标与验收：对 `T01`、`T02`、`T03` 合并后的真实 diff 进行独立审查与全量只读门禁验证，逐条核对 `A01`–`A06` 并产出 `docs/verification/20261230-schema-cleanup-fk-indexes.md`。
- 可写范围与前置依赖：
  - 可写范围：仅 `docs/verification/20261230-schema-cleanup-fk-indexes.md`（与本任务文档证据区），严禁修改任何业务源码或测试代码。
  - 前置依赖：`T02`（`T11`）、`T03`（`T9`）。
- 实施步骤与检查入口：
  1. 核查变更文件边界：历史迁移 `000001`–`000077` 零改动；历史审计表未误加限制/级联外键；5 死列与 17 处死过滤及 3 条死清理语句已清零。
  2. 核查 `000078` 三库迁移与 `sql/schema/mysql.sql` 对齐度、孤儿数据清理幂等性及 `down` 迁移可逆性。
  3. 核查 `internal/infrastructure/database/*_test.go` 测试用例总数未减少、无 `t.Skip`，独立实测 `go test -count=1 ./internal/infrastructure/database/...` 确认 `<50s`。
  4. 运行静态扫描确认前端 `0` 跨视图导入、`0` 环、`0` 反向导入、`0` `utils -> stores`。
  5. 运行全量只读门禁：`git diff --check`、`task check`、`task test`、`go test -count=1 ./cmd/... ./internal/... ./sql`。

## Delivery and evidence / 交付与验证证据

- 工作区与基线：`d:/sourcecodes/mywork/pomelo-orbit`，基线 `develop` `c43be05b`（只读审查，未修改任何业务源码、SQL 或测试代码）。
- 实际变更与偏差：生成并更新 `docs/verification/20261230-schema-cleanup-fk-indexes.md`（首轮发现 `D01` 置 `Draft`，二轮复验确认 `D01` 修复闭环后置 `Accepted`）。
- 检查结果：
  - 首轮全量门禁：`git diff --check c43be05b`（exit 0）、`go test -count=1 ./internal/infrastructure/database/...` 连续两次 PASS（`8.26s` / `6.69s`，顶层测试 `49 -> 50`，0 删除、0 `t.Skip`）、前端静态扫描（362 文件：`0` 跨视图、`0` 环、`0` 反向、`0` `utils -> stores`、`0` `reka-ui` 外泄）、`task check`（exit 0，`236.33s`，`0 issues.`）、`task test`（exit 0，`129.65s`，Vitest `136 files / 464 tests` + Go `-tags=unit` 全绿）、`go test -count=1 ./cmd/... ./internal/... ./sql`（exit 0，`74.06s`，较基线 `~179.90s` 提速 `58.8%`）。
  - 二轮快速复验：`sql/schema/mysql.sql` 仅保留第 25 行唯一 `idx_background_task_poll`（21 条顶层 `CREATE [UNIQUE] INDEX` 零重复，6 条新索引各出现 1 次，其余业务/测试文件零变动）；`git diff --check c43be05b`（exit 0）；`go test -count=1 ./sql ./internal/infrastructure/database/...`（exit 0，`5.32s`）；`./bin/golangci-lint run ./internal/infrastructure/database/...`（`0 issues.`）。
- 风险与阻塞：无阻断项（本机无 MySQL/PostgreSQL 实例，已记录为未运行项）；`T14` 置为 `done`。
