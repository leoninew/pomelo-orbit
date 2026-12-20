# Task T01: 20261220-schema-constraints-and-hotpath-indexes — 后端 Schema 约束、热路径索引、route.revision 与 MySQL 连接池加固

最后修改时间: 2026-12-20 13:47:10

## 元信息
- **状态**: `Accepted`
- **负责人**: `@后端开发`
- **关联 Plan**: [20261220-schema-constraints-and-hotpath-indexes.md](../../plan/20261220-schema-constraints-and-hotpath-indexes.md)
- **基线提交**: `cbfa914b`（分支 `develop`，不新开分支、不提交）

## 写范围（严格限制在后端与 SQL 层，严禁触碰 `web/` 与历史迁移 `000001`–`000071`）
- 新增：`sql/migration/{sqlite,mysql,postgres}/000072_schema_constraints_and_indexes.{up,down}.sql`
- 修改：`sql/schema/mysql.sql`；删除：`sql/schema/sqlite.sql`
- 修改：`sql/query/route/route.sql` 及 `task sqlc` 刷新的 `internal/gen/sqlc/**`
- 修改：`internal/model/route.go`、`internal/repository/route.go`、`internal/repository/impl/sqlc/route/{repository,repository_test}.go`、`internal/application/route/usecase/{service,sync,rule_fixture_test}.go`
- 修改/新增：`internal/infrastructure/database/{database,database_test,schema_constraints_migration_test}.go`、`internal/bootstrap/{database,app}.go`、`internal/test/e2e/mysql_e2e_test.go`

## 验收条款（A01–A04）

### A01. 三方言迁移 `000072_schema_constraints_and_indexes` 与 Schema 同步
1. **修复 `service_component.restart_policy` CHECK 约束**（放宽为 `'no' | 'on-failure' | 'always' | 'unless-stopped'`）：
   - **MySQL**：`DROP CHECK chk_service_component_restart_policy` + 重建 `chk_service_component_restart_policy`（`.down.sql` 恢复为 `('no', 'unless-stopped')`）。
   - **PostgreSQL**：`DROP CONSTRAINT IF EXISTS service_component_restart_policy_check` + 重建（`.down.sql` 恢复为 `('no', 'unless-stopped')`）。
   - **SQLite**：使用 `PRAGMA foreign_keys = OFF; BEGIN TRANSACTION; ... COMMIT; PRAGMA foreign_keys = ON;` 重建 `service_component`：
     - 完整保留全部 13 列（含 `000052` 新增的 `container_user`, `group_add_json`）；
     - 严格保留 `000045` 外键语义：`FOREIGN KEY (service_id) REFERENCES service(id) ON DELETE CASCADE`、`FOREIGN KEY (source_version_component_id) REFERENCES version_component(id)`（**不可**带 `ON DELETE CASCADE`）；
     - `.up.sql` 不重建冗余索引 `idx_service_component_service`；`.down.sql` 重建回旧 CHECK 并恢复 `idx_service_component_service`。
2. **`service_component_mount` 新增唯一索引 `uq_service_component_mount_target (service_component_id, target)`**：
   - **MySQL 8**：先 `ALTER TABLE service_component_mount MODIFY COLUMN target VARCHAR(512) NOT NULL;`，再 `CREATE UNIQUE INDEX uq_service_component_mount_target ON service_component_mount (service_component_id, target);`（避免 4612B 超 3072B Error 1071）；`.down.sql` 先 `DROP INDEX` 再恢复 `VARCHAR(1024) NOT NULL`。
   - **SQLite & PostgreSQL**：直接 `CREATE UNIQUE INDEX uq_service_component_mount_target ON service_component_mount (service_component_id, target);`（`.down.sql` `DROP INDEX IF EXISTS`）。
3. **新增 `route.revision BIGINT NOT NULL DEFAULT 1`**：
   - **MySQL 8**：使用命名约束 `ADD CONSTRAINT chk_route_revision CHECK (revision >= 1)`；`.down.sql` 必须先 `DROP CHECK chk_route_revision` 再 `DROP COLUMN revision`。
   - **PostgreSQL**：`ADD COLUMN revision BIGINT NOT NULL DEFAULT 1 CHECK (revision >= 1)`；`.down.sql` `DROP COLUMN revision`。
   - **SQLite**：确认 `DROP COLUMN revision` 在 `modernc.org/sqlite` 下无 CHECK 阻断（若列级 CHECK 阻断 `DROP COLUMN`，则按 `000070` 惯例去掉内联 CHECK：`ADD COLUMN revision BIGINT NOT NULL DEFAULT 1;`），确保 `MigrateUp -> MigrateTo(71)` 全通。
4. **新增 8 条热路径复合索引**（`.down.sql` 对称删除；MySQL 使用 `DROP INDEX <idx> ON <table>` 无 `IF EXISTS`）：
   - `idx_deployment_project_id` on `deployment(project_id, id)`
   - `idx_deployment_project_status_id` on `deployment(project_id, status, id)`
   - `idx_deployment_env_access_status` on `deployment(environment_access_id, status)`
   - `idx_pipeline_run_project_id` on `pipeline_run(project_id, id)`
   - `idx_pipeline_run_env_access_status` on `pipeline_run(environment_access_id, status)`
   - `idx_route_project_id` on `route(project_id, id)`
   - `idx_route_project_enabled_name_id` on `route(project_id, enabled, name, id)`
   - `idx_environment_access_ssh_target` on `environment_access(target_type, host, port)`
5. **删除 14 条安全冗余索引**（`.down.sql` 对称重建；PostgreSQL 重建 `idx_user_email` 时必须写 `ON "user"(email)`）：
   - `idx_role_code`、`idx_role_name`、`idx_permission_code`、`idx_project_code`、`idx_user_email`、`idx_role_permission_role_id`、`idx_user_role_user_id`、`idx_pipeline_snapshot_pipeline`、`idx_pipeline_stage_run_run`、`idx_service_component_service`、`idx_service_component_mount_component`、`idx_deployment_project`、`idx_pipeline_run_project`、`idx_route_project`。
6. **删除 2 个零引用死列并清理死 Schema 文件**（**严禁**动 `deployment.log_text`）：
   - 三方言删除 `deployment.env_file`（`.down.sql` 恢复 `TEXT` / MySQL `LONGTEXT`）。
   - 三方言删除 `version_component_mount.content_masked`（MySQL 8 必须先 `DROP CHECK chk_version_component_mount_content_masked` 再 `DROP COLUMN content_masked`；SQLite 若列级 CHECK 阻断 `DROP COLUMN`，则在同一事务内用对称表重建移除该列并保留含 `shared` 的全部 12 列与约束；`.down.sql` 对称恢复）。
   - 同步更新 `sql/schema/mysql.sql` 并删除 `sql/schema/sqlite.sql`。

### A02. `route` 乐观锁切换至 `revision` + `task sqlc`
- 更新 `sql/query/route/route.sql`：
  - `CreateRoute` 不写 `revision`（DB 默认 1）；
  - `UpdateRoute` 与 `UpdateRouteIfUnchanged` 在 `SET` 中增加 `revision = revision + 1`；
  - `UpdateRouteIfUnchanged` 与 `UpdateRouteSyncBaseline` 的并发判据改用 `AND revision = sqlc.arg(expected_revision)`（`UpdateRouteSyncBaseline` **不递增** `revision`）。
- 运行 `task sqlc` 刷新生成物（核查无异常改动）。
- 更新 `internal/model/route.go`（增加 `Revision int64 \`db:"revision"\``，不参与 `RouteConfigHash`）、`internal/repository/route.go`、`internal/repository/impl/sqlc/route/repository.go`、`internal/application/route/usecase/{service,sync,rule_fixture_test}.go`，彻底移除 `expected_updated_at` / `expectedUpdatedAt` 残留。

### A03. MySQL 连接池与迁移连接隔离加固
- `internal/infrastructure/database/database.go`：
  - 拆分 `openMySQL(parsed *url.URL, multiStatements bool)` 与 `mysqlDsn(parsed *url.URL, multiStatements bool)`；
  - `mysqlDsn` 强制设定 `cfg.ParseTime = true`、`cfg.MultiStatements = multiStatements`、`cfg.ClientFoundRows = true`；
  - `Open(cfg)` 传 `multiStatements = false`；新增 `OpenForMigrations(cfg)` 对 MySQL 传 `multiStatements = true` 并设 `MaxOpenConns(2)` / `MaxIdleConns(1)` / `ConnMaxLifetime(5*time.Minute)`。
- `internal/bootstrap/database.go` & `internal/bootstrap/app.go`：
  - 新增 `OpenMigrationDatabase(cfg config.Config) (*sql.DB, error)`；
  - `App.Migrate()`、`App.RunWorker(ctx)`、`App.Serve(ctx)` 均通过独立迁移连接执行 `RunMigrations` 并立即关闭，再打开运行期连接池 `OpenDatabase(a.cfg)`。
- `internal/test/e2e/mysql_e2e_test.go`：`runMigrationE2E` 使用 `db.OpenForMigrations` 跑两次 `MigrateUp` + `ReadMigrationVersion` 后关闭，再用 `db.Open` 做运行期查询断言。

### A04. 自动化单测与必跑验证
- 新增 `internal/infrastructure/database/schema_constraints_migration_test.go`：覆盖 `MigrateTo(71) -> MigrateUp -> MigrateTo(71) -> MigrateUp` 全链路断言（含 `restart_policy` 放宽与拒绝非法值、`000045` 非级联 FK、`uq_service_component_mount_target`、`route.revision`、2 死列移除、新旧索引核对、`PRAGMA foreign_keys == 1`、`PRAGMA foreign_key_check` 0 行）。
- 更新 `internal/repository/impl/sqlc/route/repository_test.go` 与 `internal/infrastructure/database/database_test.go`。
- 必跑命令：
  - `task sqlc`
  - `task check`
  - `go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`
  - `git diff --check`

## 交付与自验记录
- **接收时间**: 2026-12-20 13:40（基线 `develop` @ `cbfa914b`，未新开分支，未 `git commit`/`push`）
- **A01 — 三方言 `000072_schema_constraints_and_indexes.{up,down}.sql` 与 Schema 同步**:
  - 新增 `sql/migration/{sqlite,mysql,postgres}/000072_schema_constraints_and_indexes.{up,down}.sql`：
    - `service_component.restart_policy` CHECK 放宽为 `('no', 'on-failure', 'always', 'unless-stopped')`（MySQL 命名 `chk_service_component_restart_policy`；PG `service_component_restart_policy_check`；SQLite `PRAGMA foreign_keys = OFF; BEGIN TRANSACTION; ... COMMIT; PRAGMA foreign_keys = ON;` 保留全部 13 列与 `000045` `source_version_component_id` 非级联 FK，`.up.sql` 省略 `idx_service_component_service`、`.down.sql` 恢复）。
    - `service_component_mount` 新增 `uq_service_component_mount_target (service_component_id, target)`（MySQL `.up.sql` 先 `MODIFY COLUMN target VARCHAR(512) NOT NULL`，`.down.sql` 先删索引再恢复 `VARCHAR(1024) NOT NULL`）。
    - 新增 `route.revision BIGINT NOT NULL DEFAULT 1`（MySQL 命名 `chk_route_revision` 且 `.down.sql` 先 `DROP CHECK` 再 `DROP COLUMN`；PG 内联 `CHECK (revision >= 1)`；SQLite 按 `000070` 惯例无内联 CHECK 确保 `DROP COLUMN revision` 畅通）。
    - 新增 8 条热路径复合索引（`deployment` 3 条、`pipeline_run` 2 条、`route` 2 条、`environment_access` 1 条）。
    - 删除 14 条安全冗余索引（MySQL 用 `DROP INDEX <idx> ON <table>` 无 `IF EXISTS`；PG `.down.sql` 对 `"user"` 加双引号）。
    - 删除 2 个死列 `deployment.env_file` 与 `version_component_mount.content_masked`（保留活跃的 `deployment.log_text`；MySQL 先 `DROP CHECK chk_version_component_mount_content_masked`；SQLite 同事务对称表重建保留含 `shared` 全部 12 列与约束）。
  - 同步更新 `sql/schema/mysql.sql`，删除 `sql/schema/sqlite.sql`。
- **A02 — `route.revision` 乐观锁与 `task sqlc`**:
  - 更新 `sql/query/route/route.sql`（`CreateRoute` 用默认 1，`UpdateRoute`/`UpdateRouteIfUnchanged` 递增 `revision = revision + 1`，`UpdateRouteIfUnchanged`/`UpdateRouteSyncBaseline` 改用 `revision = sqlc.arg(expected_revision)`，sync baseline 不递增 `revision`）并运行 `task sqlc`。
  - 更新 `internal/model/route.go`（新增 `Revision int64` 不入 `RouteConfigHash`）、`internal/repository/route.go`、`internal/repository/impl/sqlc/route/repository.go`、`internal/application/route/usecase/{service,sync,rule_fixture_test}.go`。
- **A03 — MySQL 连接池与迁移连接隔离**:
  - `internal/infrastructure/database/database.go`：拆分 `openMySQL(parsed, multiStatements)` 与 `mysqlDsn(parsed, multiStatements)`，强制 `ParseTime=true`、`ClientFoundRows=true`、`MultiStatements=multiStatements`；`Open` 传 `false`，新增 `OpenForMigrations` 传 `true`（`MaxOpenConns(2)`/`MaxIdleConns(1)`/`ConnMaxLifetime(5m)`）。
  - `internal/bootstrap/{database,app}.go`：新增 `OpenMigrationDatabase` 与 `runStartupMigrations`，让 `App.{Migrate,RunWorker,Serve}` 独立迁移并立即关闭后再开运行期连接池。
  - `internal/test/e2e/mysql_e2e_test.go`：`runMigrationE2E` 改为 `OpenForMigrations` 跑两次迁移与读版本后关闭，再用 `Open` 做运行期查询断言。
- **A04 — 自动化单测与验证**:
  - 新增 `internal/infrastructure/database/schema_constraints_migration_test.go`（`MigrateTo(71) -> MigrateUp -> MigrateTo(71) -> MigrateUp` 闭环全断言）。
  - 更新 `internal/repository/impl/sqlc/route/repository_test.go` 与 `internal/infrastructure/database/database_test.go`。
- **边界核对**: 未触碰 `web/`、历史迁移 `000001`–`000071`、`deployment.log_text`、`docs/{intent,plan,verification}/`。
- **实跑验证结果**:
  - `task sqlc`: **exit 0**
  - `task check`: **exit 0**（`vue-tsc --noEmit`、`eslint`、`prettier --check`、`golangci-lint config verify/fmt --diff/run` 均为 `0 issues.`）
  - `go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`: **exit 0**（全量包通过）
  - `rg -n "expectedUpdatedAt|expected_updated_at" internal/ sql/`: **0 条**
  - `git diff --check`: **exit 0**（无输出）
