# Verification: 20261220-schema-constraints-and-hotpath-indexes

最后修改时间: 2026-12-20 13:47:00

## 验收结论
- **状态**: `Accepted`
- **关联文档**:
  - Intent: [20261220-schema-constraints-and-hotpath-indexes.md](../intent/20261220-schema-constraints-and-hotpath-indexes.md)
  - Plan: [20261220-schema-constraints-and-hotpath-indexes.md](../plan/20261220-schema-constraints-and-hotpath-indexes.md)
  - T01: [T01-backend-schema-constraints-and-indexes.md](../task/20261220-schema-constraints-and-hotpath-indexes/T01-backend-schema-constraints-and-indexes.md)
  - T02: [T02-lead-review-and-gates.md](../task/20261220-schema-constraints-and-hotpath-indexes/T02-lead-review-and-gates.md)

## 逐项审查核验（A01–A04）
1. **A01（三方言 `000072` 迁移 + Schema 同步）**：
   - 未触碰任何历史迁移 `000001`–`000071` 与 `web/`，完整保留活跃列 `deployment.log_text`。
   - **SQLite**：`service_component` 表重建置于 `PRAGMA foreign_keys = OFF; BEGIN TRANSACTION; ... COMMIT; PRAGMA foreign_keys = ON;`，完整保留全部 13 列（含 `container_user`、`group_add_json`）及 `000045` 非级联 `source_version_component_id` FK；`version_component_mount` 同事务对称重建移除 `content_masked`（保留含 `shared` 全部 11 列）；`route.revision` 无内联 CHECK 保障回滚 `DROP COLUMN` 畅通；`idx_service_component_service` 省略于重建并在 `.down.sql` 恢复。
   - **MySQL 8**：`chk_service_component_restart_policy` 放宽对称；`service_component_mount.target` 先缩 `VARCHAR(512) NOT NULL` 再建 `uq_service_component_mount_target`（2564B <= 3072B），`.down.sql` 逆序恢复；`route.revision` 使用命名 `chk_route_revision`，`version_component_mount.content_masked` 先 `DROP CHECK chk_version_component_mount_content_masked` 再 `DROP COLUMN`（规避 Error 3959）；14 条冗余索引删除与 8 条新复合索引回滚全部使用 `DROP INDEX <idx> ON <table>`。
   - **PostgreSQL**：`service_component_restart_policy_check`、唯一索引、8 条复合索引、14 条冗余索引（`.down.sql` 正确引用 `"user"`）与 2 死列均完全对称。
   - 已同步更新 `sql/schema/mysql.sql` 并删除零引用的 `sql/schema/sqlite.sql`。
2. **A02（`route.revision` 乐观锁 + `task sqlc`）**：
   - `sql/query/route/route.sql` 与 `internal/gen/sqlc/route/` 已切换 `revision = revision + 1` 与 `expected_revision`（`UpdateRouteSyncBaseline` 校验但不递增 `revision`）。
   - `internal/model/route.go`、`internal/repository/route.go`、`internal/repository/impl/sqlc/route/`、`internal/application/route/usecase/{service,sync,rule_fixture_test}.go` 全面对齐；Lead 审查并补齐 `cloneRouteDefinition` 重置 `copy.Revision = 0` 与 `rule_fixture_test.go` `CreateRoute`/`UpdateRoute` 的 `Revision` 语义一致修复。
   - 全仓扫描 `expectedUpdatedAt|expected_updated_at|schema/sqlite.sql`：`0` 残留。
3. **A03（MySQL 运行池与迁移连接分离）**：
   - `internal/infrastructure/database/database.go` 拆分 `openMySQL`/`mysqlDsn(parsed, multiStatements)`，运行期 `Open` 强制 `ParseTime=true`、`MultiStatements=false`、`ClientFoundRows=true`；新增 `OpenForMigrations`（`MultiStatements=true`、2/1/5m 池）。
   - `internal/bootstrap/{database,app}.go` 与 `internal/test/e2e/mysql_e2e_test.go` 全面通过独立迁移连接执行迁移并即刻关闭，再打开运行期连接池。
4. **A04（自动化测试与独立全量门禁复跑）**：
   - `internal/infrastructure/database/schema_constraints_migration_test.go` 完整覆盖 `MigrateTo(71) -> MigrateUp -> MigrateTo(71) -> MigrateUp` 闭环、`PRAGMA foreign_keys == 1`、`PRAGMA foreign_key_check` 0 行及全部约束/索引/列断言；`route/repository_test.go` 与 `database/database_test.go` 断言完整。

## 独立门禁实跑结果
- `task check`（`vue-tsc` + `eslint` + `prettier --check` + `golangci-lint`）：**exit 0 (`0 issues.`)**
- `go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`：**exit 0（全仓通过，45s）**
- `Set-Location web; corepack pnpm test --reporter=default --silent=false --no-color`：**exit 0（172 files / 566 tests passed，0 warnings）**
- `git diff --check`：**exit 0**
