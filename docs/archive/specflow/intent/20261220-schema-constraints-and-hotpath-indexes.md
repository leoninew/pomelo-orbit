# Intent: 20261220-schema-constraints-and-hotpath-indexes

最后修改时间: 2026-12-20 13:39:00

## 背景与问题
在完成 M1（任务队列租约心跳）、M2（应用层短事务边界）、M3（前端 URL 级项目作用域）与 M4（纯 ComposePlan 下沉与热路径 N+1 消除）后，数据库层仍存在多处高风险一致性缺陷、热路径全表扫描/冗余索引与驱动连接池配置隐患：
1. **生产级约束漂移（真实写入崩溃）**：应用层 `service/usecase/overlay.go` 与 `deployment/usecase/runtime_fields.go` 允许 `service_component.restart_policy` 为 `'no' | 'on-failure' | 'always' | 'unless-stopped'`，但三方言数据库 CHECK 约束仍只允许 `'no' | 'unless-stopped'`，用户配置 `'on-failure'` 或 `'always'` 时直接触发数据库 CHECK 失败；同时 `service_component_mount` 缺少 `(service_component_id, target)` 唯一约束，无法在数据库层拦截同组件重复挂载目标。
2. **脆弱的时间戳乐观锁**：`route` 的 `UpdateRouteIfUnchanged` 与 `UpdateRouteSyncBaseline` 依赖 `updated_at = ?` 判重，跨数据库时间精度（SQLite 文本 / MySQL `DATETIME(3)` / PostgreSQL `TIMESTAMP`）与同毫秒/同秒并发更新存在误判与静默覆盖风险，需升级为显式单调递增整数 `route.revision BIGINT NOT NULL DEFAULT 1`。
3. **热路径缺复合索引 + 冗余单列索引膨胀**：
   - `deployment(environment_access_id, status)`、`pipeline_run(environment_access_id, status)` 当前无任何索引，`CountActiveDeploymentsByEnvironmentAccess` / `CountActivePipelineRunsByEnvironmentAccess` 走全表扫描；
   - `deployment(project_id, id)`、`(project_id, status, id)`、`pipeline_run(project_id, id)`、`route(project_id, id)`、`(project_id, enabled, name, id)`、`environment_access(target_type, host, port)` 缺少精确覆盖索引；
   - 10 个与现有 `PRIMARY KEY` / `UNIQUE` 严格重复的旧索引 + 4 个将被新复合/唯一索引左前缀完全覆盖的单列索引持续放大写放大与索引体积。
4. **死列与死 Schema 文件残留**：`sql/schema/sqlite.sql` 零引用，`deployment.env_file` 与 `version_component_mount.content_masked` 零业务/协议引用却持续污染 sqlc 生成模型（`deployment.log_text` 仍在 Proto/HTTP/MCP 契约中活跃，本模块保留不动）。
5. **MySQL 驱动连接池隐患**：`internal/infrastructure/database/database.go` 的 `mysqlDsn` 未强制设置 `ParseTime = true`，且对运行期应用连接池全局开启了 `MultiStatements = true`（而运行期全部 SQL 均无多语句需求，仅迁移连接需要）。

## 目标与价值
- 通过单一可逆三方言迁移 `000072_schema_constraints_and_indexes.{up,down}.sql`（严格兼容 SQLite、MySQL 8、PostgreSQL），一次性修复 `service_component.restart_policy` CHECK 崩溃缺陷、落地 `uq_service_component_mount_target`、新增 `route.revision`、补齐 8 条热路径复合索引、清理 14 条安全冗余索引并移除 2 个零引用死列及 `sql/schema/sqlite.sql`。
- 将 `route` 仓储与用例乐观锁从 `updated_at` 切换为显式 `revision`（`UpdateRoute` / `UpdateRouteIfUnchanged` 递增 `revision`，`UpdateRouteSyncBaseline` 校验 `revision` 但不递增）。
- 将 MySQL 连接初始化拆分为运行期安全池（`ParseTime=true`、`MultiStatements=false`、`ClientFoundRows=true`）与迁移专用短连接（`OpenForMigrations`，`MultiStatements=true`），并让 `bootstrap.App.{Migrate,RunWorker,Serve}` 与 E2E 测试在启动时通过独立迁移连接执行迁移后即刻关闭。

## 范围与控制边界
- **包含**：
  - 三方言迁移 `sql/migration/{sqlite,mysql,postgres}/000072_schema_constraints_and_indexes.{up,down}.sql`；
  - 同步 `sql/schema/mysql.sql` 并删除零引用的 `sql/schema/sqlite.sql`；
  - `sql/query/route/route.sql` 切换 `expected_revision` 与 `revision = revision + 1`，运行 `task sqlc` 刷新受影响生成代码；
  - `internal/model/route.go`、`internal/repository/route.go`、`internal/repository/impl/sqlc/route/`、`internal/application/route/usecase/` 切换为 `Revision`；
  - `internal/infrastructure/database/{database,database_test,schema_constraints_migration_test}.go`、`internal/bootstrap/{database,app}.go`、`internal/test/e2e/mysql_e2e_test.go`。
- **不包含**：
  - 不修改任何历史迁移 `000001`–`000071`；
  - 不删除仍在 Proto/HTTP/MCP 契约中的 `deployment.log_text`；
  - 不改变对外 HTTP/MCP/Proto 契约，不添加新旧并存兼容层；
  - 不改动前端代码（`web/`）；
  - 不改变 MySQL 方言定位或补写历史外键（留待后续决策模块）。

## 成功标准
1. 三方言 `000072.{up,down}.sql` 语义完全对称；SQLite `MigrateTo(71) -> MigrateUp -> MigrateTo(71) -> MigrateUp` 全通且保持 `PRAGMA foreign_keys = 1`、`PRAGMA foreign_key_check` 0 行与 `000045` 非级联 FK 语义。
2. `service_component.restart_policy` 可写入 `'on-failure'`/`'always'` 且拒绝非法值；`service_component_mount` 数据库层拒绝重复 `(service_component_id, target)`；MySQL 索引键长 <= 3072B 且所有 MySQL `DROP COLUMN` 均先显式 `DROP CHECK`。
3. `route` 全部 OCC 路径（`UpdateRouteIfUnchanged`、`UpdateRouteSyncBaseline`）使用 `revision`，零 `expected_updated_at` 残留。
4. 运行期 `db.Open` 对 MySQL 强制 `ParseTime=true`、`MultiStatements=false`、`ClientFoundRows=true`；迁移经 `db.OpenForMigrations`（`MultiStatements=true`）独立执行并关闭。
5. 四项全量门禁零错误零警告通过：`task check`、`go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`、前端 `corepack pnpm test`、`git diff --check`。
