# Verification: 20261220-mysql-foreign-key-parity

最后修改时间: 2026-12-20 15:32:00

## 结论
- **验收状态**: `Accepted`
- **基线提交**: `develop @ 19c2d42b`
- **范围**: M12 — MySQL 39 条物理外键三方言对齐（迁移 `000074`）、52/52 外键一致性永久回归测试、6 个仓储删除外键冲突翻译及 Usecase 409 Conflict 映射。

## 代码审查与关键不变量核验
1. **A01（三方言 `000074` + `sql/schema/mysql.sql` 同步）**：
   - `sql/migration/{sqlite,postgres}/000074_mysql_foreign_key_parity.{up,down}.sql` 为 `SELECT 1;`；历史迁移 `000001`–`000073` 与 `web/` 零修改。
   - `sql/migration/mysql/000074_mysql_foreign_key_parity.up.sql`（经审查修正两处多级孤儿清理顺序）：严格按 top-down 顺序清理 `CASCADE` 从属表孤儿（`service_component -> service_component_*`、`version -> version_component -> version_component_*`、`deployment_dialogue_conversation -> deployment_dialogue_message`、`pipeline_stage` 守卫 `pipeline_id IS NOT NULL` 保护独立模板），无损置空 `version.created_from_version_id` 与 `deployment.rollback_from_deployment_id`，保留全部 `NO ACTION` 跨领域孤儿以 fail-fast；新建 5 条支撑索引与 39 条显式命名物理外键（26 条 `ON DELETE CASCADE` + 13 条 `NO ACTION`）。
   - `sql/migration/mysql/000074_mysql_foreign_key_parity.down.sql` 先 `DROP FOREIGN KEY` 全部 39 条外键再 `DROP INDEX` 5 条索引（规避 MySQL error 1553）。
   - `sql/schema/mysql.sql` 同步 5 条支撑索引并修正 `user_role.role_id` 去除过时的 `ON DELETE CASCADE`；`task sqlc` 零漂移。
2. **A02（三方言 52 条 FK 永久回归测试）**：
   - `internal/infrastructure/database/mysql_foreign_key_parity_test.go` 基于实时内存 SQLite 52 条 `PRAGMA foreign_key_list` 精确核对 MySQL 迁移态（`000001`–`000074`）与 `sql/schema/mysql.sql` 零缺失/零偏差/零多余，并断言 `000074.up.sql` 多级清理顺序及 `000074.down.sql` 逆序对称撤销。
3. **A03（6 仓储删除冲突翻译 + Usecase 409 映射）**：
   - `project`/`environment`/`service`/`gateway`/`user`/`route` 6 个 SQLC 仓储删除路径全部切至 `sqlcommon.TranslateDeleteError(err)`（修复 `user.DeleteUser` 原误调 `TranslateWriteError`）；对应 6 个 Usecase 删除入口映射 `repository.ErrReferenced -> apperror.KindConflict` 并补齐单测。
   - 同步修复 `internal/repository/impl/sqlcommon/errors.go:IsForeignKeyViolation` 对 SQLite `ON DELETE RESTRICT` 返回 `SQLITE_CONSTRAINT_TRIGGER (1811)` + `"FOREIGN KEY constraint failed"` 的识别。

## 主责独立门禁实跑结果
- `task check`：**exit 0**（`vue-tsc` 0 errors、`eslint` 0 errors/warnings、`prettier --check` 全通过、`golangci-lint` `0 issues.`，55s）
- `go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`：**exit 0**（全包通过，43s）
- `Set-Location web; corepack pnpm test --reporter=default --silent=false --no-color`：**exit 0**（`177 passed (177)`，`580 passed (580)`，**0 warnings**，8.60s）
- `git diff --check`：**exit 0**（无输出）
