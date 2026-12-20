# Task T02: 20261220-mysql-foreign-key-parity — Lead 审查、全量门禁与提交收口

最后修改时间: 2026-12-20 15:32:00

## 元信息
- **状态**: `Accepted`
- **负责人**: `@产品`
- **关联 Plan**: [20261220-mysql-foreign-key-parity.md](../../plan/20261220-mysql-foreign-key-parity.md)

## 验收清单
1. 核对历史迁移 `000001`–`000073` 零改动；核对 `000074` 39 条外键、5 条支撑索引、孤儿清理 `LEFT JOIN` 安全语法（保护 `pipeline_stage.pipeline_id IS NULL` 且不删 `NO ACTION` 业务行）及 `.down.sql` 先删 FK 后删索引顺序。
2. 核对 `sql/schema/mysql.sql` 同步与 `mysql_foreign_key_parity_test.go` 真正执行三方言 52 条 FK 断言。
3. 核对 6 仓储 `TranslateDeleteError` 与 Usecase `ErrReferenced -> KindConflict` 映射及单测覆盖。
4. 独立复跑 4 项全量门禁：`task check`、`go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`、`web` Vitest（0 warnings）、`git diff --check`。
5. 落盘 `docs/verification/20261220-mysql-foreign-key-parity.md`（`Accepted`），原子提交至 `develop` 并向 `@用户` 汇报。
