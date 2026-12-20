# Plan: 20261220-schema-constraints-and-hotpath-indexes

最后修改时间: 2026-12-20 13:39:00

## 关联文档
- Intent: [20261220-schema-constraints-and-hotpath-indexes.md](../intent/20261220-schema-constraints-and-hotpath-indexes.md)
- Tasks:
  - [T01-backend-schema-constraints-and-indexes.md](../task/20261220-schema-constraints-and-hotpath-indexes/T01-backend-schema-constraints-and-indexes.md)
  - [T02-lead-review-and-gates.md](../task/20261220-schema-constraints-and-hotpath-indexes/T02-lead-review-and-gates.md)

## 架构设计方案

### A01. 三方言迁移 `000072_schema_constraints_and_indexes` + `sql/schema` 同步
严格不修改 `000001`–`000071`，新增 6 个迁移文件：`sql/migration/{sqlite,mysql,postgres}/000072_schema_constraints_and_indexes.{up,down}.sql`，并同步更新 `sql/schema/mysql.sql`、删除零引用的 `sql/schema/sqlite.sql`。

1. **修复 `service_component.restart_policy` CHECK 约束**（放宽为 `('no', 'on-failure', 'always', 'unless-stopped')`）：
   - **MySQL**：`ALTER TABLE service_component DROP CHECK chk_service_component_restart_policy, ADD CONSTRAINT chk_service_component_restart_policy CHECK (restart_policy IS NULL OR restart_policy IN ('no', 'on-failure', 'always', 'unless-stopped'));`（`.down.sql` 恢复为 `('no', 'unless-stopped')`）。
   - **PostgreSQL**：`ALTER TABLE service_component DROP CONSTRAINT IF EXISTS service_component_restart_policy_check, ADD CONSTRAINT service_component_restart_policy_check CHECK (restart_policy IS NULL OR restart_policy IN ('no', 'on-failure', 'always', 'unless-stopped'));`（`.down.sql` 恢复为 `('no', 'unless-stopped')`）。
   - **SQLite**：遵循 `000045`/`000067` 的表重建模式（`PRAGMA foreign_keys = OFF; BEGIN TRANSACTION; ... COMMIT; PRAGMA foreign_keys = ON;`）：
     - 完整保留 v71 全部 13 列：`id, service_id, source_version_component_id, component_name, entrypoint_json, command_json, container_user, group_add_json, pull_policy, restart_policy, status, created_at, updated_at`；
     - **严守 `000045` 外键语义**：`FOREIGN KEY (service_id) REFERENCES service(id) ON DELETE CASCADE`，`FOREIGN KEY (source_version_component_id) REFERENCES version_component(id)`（**严禁**加 `ON DELETE CASCADE`）；
     - `.up.sql` 重建后不恢复 `idx_service_component_service`（由两个 `UNIQUE(service_id, ...)` 覆盖）；`.down.sql` 重建回旧 CHECK 并恢复 `idx_service_component_service`。
2. **新增 `service_component_mount` 唯一索引 `uq_service_component_mount_target`**：
   - **MySQL 8 3072B 键长约束**：原 `service_component_id VARCHAR(128)` + `target VARCHAR(1024)` = 4612B > 3072B，会触发 Error 1071。`.up.sql` 先执行 `ALTER TABLE service_component_mount MODIFY COLUMN target VARCHAR(512) NOT NULL;`（2564B <= 3072B，对齐 `version_component_tmpfs.target`），再执行 `CREATE UNIQUE INDEX uq_service_component_mount_target ON service_component_mount (service_component_id, target);`；`.down.sql` 先 `DROP INDEX uq_service_component_mount_target ON service_component_mount;` 再恢复 `VARCHAR(1024) NOT NULL`。
   - **SQLite & PostgreSQL**：直接 `CREATE UNIQUE INDEX uq_service_component_mount_target ON service_component_mount (service_component_id, target);`（`.down.sql` `DROP INDEX IF EXISTS uq_service_component_mount_target;`）。
3. **新增 `route.revision BIGINT NOT NULL DEFAULT 1`**：
   - **MySQL 8**：使用命名约束 `ADD COLUMN revision BIGINT NOT NULL DEFAULT 1, ADD CONSTRAINT chk_route_revision CHECK (revision >= 1)`；`.down.sql` 先 `DROP CHECK chk_route_revision` 再 `DROP COLUMN revision`（避免 Error 3959）。
   - **PostgreSQL**：`ALTER TABLE route ADD COLUMN revision BIGINT NOT NULL DEFAULT 1 CHECK (revision >= 1);`；`.down.sql` `ALTER TABLE route DROP COLUMN revision;`。
   - **SQLite**：验证 `ALTER TABLE route ADD COLUMN revision BIGINT NOT NULL DEFAULT 1 CHECK (revision >= 1);` 与 `.down.sql` 的 `ALTER TABLE route DROP COLUMN revision;` 在 `modernc.org/sqlite` 下的实际表现；若 SQLite 因列级 `CHECK` 拒绝 `DROP COLUMN`，则 SQLite 侧使用无内联 CHECK 写法（对齐 `000070_route_strip_prefix`：`ALTER TABLE route ADD COLUMN revision BIGINT NOT NULL DEFAULT 1;`），确保 `MigrateTo(71)` 100% 通过。
4. **补齐 8 条热路径复合索引**：
   - `deployment`: `idx_deployment_project_id(project_id, id)`、`idx_deployment_project_status_id(project_id, status, id)`、`idx_deployment_env_access_status(environment_access_id, status)`
   - `pipeline_run`: `idx_pipeline_run_project_id(project_id, id)`、`idx_pipeline_run_env_access_status(environment_access_id, status)`
   - `route`: `idx_route_project_id(project_id, id)`、`idx_route_project_enabled_name_id(project_id, enabled, name, id)`
   - `environment_access`: `idx_environment_access_ssh_target(target_type, host, port)`
5. **删除 14 条经验证安全无 FK 破损的冗余索引**（MySQL 用 `DROP INDEX <name> ON <table>`，SQLite/PG 用 `DROP INDEX IF EXISTS <name>`；PostgreSQL `.down.sql` 必须对 `"user"` 加双引号）：
   - 10 条 PK/UNIQUE 重复索引：`idx_role_code`、`idx_role_name`、`idx_permission_code`、`idx_project_code`、`idx_user_email`、`idx_role_permission_role_id`、`idx_user_role_user_id`、`idx_pipeline_snapshot_pipeline`、`idx_pipeline_stage_run_run`、`idx_service_component_service`。
   - 4 条被新复合/唯一索引左前缀覆盖的单列索引：`idx_service_component_mount_component`、`idx_deployment_project`、`idx_pipeline_run_project`、`idx_route_project`。
6. **删除 2 个零引用死列**（保留活跃的 `deployment.log_text`）：
   - `deployment.env_file`：三方言 `ALTER TABLE deployment DROP COLUMN env_file;`（`.down.sql` 恢复 `TEXT` / MySQL `LONGTEXT`）。
   - `version_component_mount.content_masked`：
     - **MySQL 8**：`ALTER TABLE version_component_mount DROP CHECK chk_version_component_mount_content_masked, DROP COLUMN content_masked;`（`.down.sql` 恢复 `TINYINT(1) NOT NULL DEFAULT 0` + `ADD CONSTRAINT chk_version_component_mount_content_masked CHECK (content_masked IN (0, 1))`）。
     - **PostgreSQL**：`ALTER TABLE version_component_mount DROP COLUMN content_masked;`（`.down.sql` 恢复 `INTEGER NOT NULL DEFAULT 0 CHECK (content_masked IN (0, 1))`）。
     - **SQLite**：优先验证 `ALTER TABLE version_component_mount DROP COLUMN content_masked;`；若 SQLite 因历史列级 `CHECK (content_masked IN (0, 1))` 拒绝 `DROP COLUMN`，则在同一事务中对叶子表 `version_component_mount` 做对称表重建（保留含 `000052` `shared` 列在内的全部 12 列、PK、UNIQUE 与 `ON DELETE CASCADE` FK，`.down.sql` 对称重建恢复）。
7. **同步 `sql/schema/mysql.sql` 与清理 `sql/schema/sqlite.sql`**：
   - 更新 `sql/schema/mysql.sql`：`service_component` CHECK、`service_component_mount.target VARCHAR(512)` + 唯一约束、`route.revision`、删除 `deployment.env_file` 与 `version_component_mount.content_masked`。
   - 删除 `sql/schema/sqlite.sql`。

### A02. `route` 乐观锁切换至 `revision` + `task sqlc`
- `sql/query/route/route.sql`：
  - `CreateRoute` 不显式传 `revision`（沿用 `DEFAULT 1`）；
  - `UpdateRoute` 增加 `revision = revision + 1`；
  - `UpdateRouteIfUnchanged` 增加 `revision = revision + 1`，条件由 `updated_at = sqlc.arg(expected_updated_at)` 改为 `revision = sqlc.arg(expected_revision)`；
  - `UpdateRouteSyncBaseline` 不递增 `revision`，条件由 `updated_at = sqlc.arg(expected_updated_at)` 改为 `revision = sqlc.arg(expected_revision)`；
- 运行 `task sqlc` 刷新 `internal/gen/sqlc/`（`route`、`deployment`、`application` 等随 `sql/schema/mysql.sql` 自动对齐）。
- 同步更新 Go 代码与 fake/tests：
  - `internal/model/route.go`（新增 `Revision int64 \`db:"revision"\``，不参与 `RouteConfigHash`）；
  - `internal/repository/route.go`（`UpdateRouteIfUnchanged`、`UpdateRouteSyncBaseline` 签名改为 `expectedRevision int64`）；
  - `internal/repository/impl/sqlc/route/{repository,repository_test}.go`；
  - `internal/application/route/usecase/{service,sync,rule_fixture_test}.go`。

### A03. MySQL 连接池与迁移连接分离加固
- `internal/infrastructure/database/database.go`：
  - 拆分 `openMySQL(parsed *url.URL, multiStatements bool)` 与 `mysqlDsn(parsed *url.URL, multiStatements bool)`；
  - `mysqlDsn` 在 `gomysql.ParseDSN` 后强制设定 `cfg.ParseTime = true`、`cfg.MultiStatements = multiStatements`、`cfg.ClientFoundRows = true`；
  - 运行期 `Open(cfg)` 传 `multiStatements = false`；新增 `OpenForMigrations(cfg)` 对 MySQL 传 `multiStatements = true` 且使用小连接池（`MaxOpenConns(2)` / `MaxIdleConns(1)` / `ConnMaxLifetime(5*time.Minute)`），SQLite 与 PostgreSQL 复用既有打开函数。
- `internal/bootstrap/database.go` & `internal/bootstrap/app.go`：
  - 新增 `OpenMigrationDatabase(cfg config.Config) (*sql.DB, error)`（或内部辅助先用独立迁移连接跑完迁移并立即 `Close()`）；
  - `App.Migrate()`、`App.RunWorker(ctx)`、`App.Serve(ctx)` 均使用独立迁移连接执行 `RunMigrations` 后立即关闭，再由 `OpenDatabase(a.cfg)` 打开运行期连接池（`App.MigrationVersion()` 只读单行继续用 `OpenDatabase`）。
- `internal/test/e2e/mysql_e2e_test.go`：
  - `runMigrationE2E` 先经 `db.OpenForMigrations` 执行两次 `db.MigrateUp` 与 `db.ReadMigrationVersion` 并关闭，再经 `db.Open` 打开运行期连接执行查询断言。

### A04. 测试与验证闭环
- 新增 `internal/infrastructure/database/schema_constraints_migration_test.go`：完整验证 `MigrateTo(71)` 预置全表数据 → `MigrateUp`（检查 `restart_policy` 放宽与非法值拒绝、`container_user`/`group_add_json` 数据与 `000045` 非级联 FK 保留、`service_component_mount` 重复 target 拒绝、`route.revision` 默认 1、死列移除、8 条新索引 + `uq_service_component_mount_target` 存在、14 条冗余索引移除、`PRAGMA foreign_keys == 1` 与 `PRAGMA foreign_key_check` 0 行）→ `MigrateTo(71)` 对称回滚 → 再次 `MigrateUp` 幂等。
- 更新 `internal/repository/impl/sqlc/route/repository_test.go`（验证初始 `Revision == 1`、sync baseline 保持 `Revision == 1` 并校验过期 revision、`UpdateRouteIfUnchanged` 校验 domain/revision 并递增至 2、`UpdateRoute` 递增至 3）。
- 更新 `internal/infrastructure/database/database_test.go`（验证 `mysqlDsn(parsed, false)` 强制 `ParseTime=true`、`MultiStatements=false`、`ClientFoundRows=true` 且覆盖 URL 中的 `?multiStatements=true`；验证 `mysqlDsn(parsed, true)` 启用 `MultiStatements=true` 且保留用户参数）。

## 实施与验收安排
- **T01（`@后端开发`）**：串行独占 `sql/` 与 `internal/` 写范围，完成 A01–A04 并运行全量 Go 检查与单测。
- **T02（`@产品` Lead）**：逐文件审查 SQL 三方言对称性与 Go diff，独立复跑 4 项全量门禁，写入 Verification 文档、完成验收并按模块原子提交。
