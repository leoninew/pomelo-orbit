# Task T01: 20261220-mysql-foreign-key-parity — MySQL 39 条物理外键对齐与 6 仓储删除冲突翻译

最后修改时间: 2026-12-20 15:32:00

## 元信息
- **状态**: `Accepted`
- **负责人**: `@后端开发`
- **关联 Plan**: [20261220-mysql-foreign-key-parity.md](../../plan/20261220-mysql-foreign-key-parity.md)
- **基线提交**: `19c2d42b`（分支 `develop`，不新开分支、不提交）

## 写范围（严格限制在后端与 SQL 迁移/Schema，严禁修改 `000001`–`000073` 历史迁移与 `web/`）
- 新增：`sql/migration/{sqlite,mysql,postgres}/000074_mysql_foreign_key_parity.{up,down}.sql`
- 修改：`sql/schema/mysql.sql`
- 新增：`internal/infrastructure/database/mysql_foreign_key_parity_test.go`
- 修改：`internal/repository/impl/sqlc/{project,environment,service,gateway,user,route}/repository.go`（+ 对应单测）
- 修改：`internal/application/{project,environment,service,gateway,user,route}/usecase/` 删除入口 `ErrReferenced` 映射（+ 对应单测）

## 验收条款（A01–A03）

### A01. 三方言迁移 `000074` 与 `sql/schema/mysql.sql` 同步
1. 新增 `sql/migration/{sqlite,postgres}/000074_mysql_foreign_key_parity.{up,down}.sql`（均为 `SELECT 1;`）。
2. 新增 `sql/migration/mysql/000074_mysql_foreign_key_parity.up.sql`：
   - 按 Plan 第 1 节执行安全自底向上 `CASCADE` 孤儿清理（使用 `LEFT JOIN` 多表 `DELETE`/`UPDATE`，规避 MySQL error 1093，严禁删 `pipeline_stage.pipeline_id IS NULL` 模板行，严禁清理 `NO ACTION` 跨领域业务孤儿行）及 `version.created_from_version_id` / `deployment.rollback_from_deployment_id` 无损置 `NULL`；
   - 新增 5 条支撑索引（`idx_deployment_rollback_from_deployment_id`、`idx_gateway_acme_profile_version_version_id`、`idx_repository_project_id`、`idx_service_component_source_version_component_id`、`idx_version_created_from_version_id`）；
   - 新增全部 39 条显式命名物理外键（26 条 `ON DELETE CASCADE` + 13 条 `NO ACTION`，使 MySQL 迁移态总计 52 条物理外键与 SQLite/Postgres 100% 一致）。
3. 新增 `sql/migration/mysql/000074_mysql_foreign_key_parity.down.sql`：**先**按命名 `DROP FOREIGN KEY` 全部 39 条外键，**再** `DROP INDEX` 上述 5 条支撑索引。
4. 同步 `sql/schema/mysql.sql`：补齐全部缺失外键与 5 条支撑索引，修正 `user_role.role_id` 去除 `ON DELETE CASCADE`；运行 `task sqlc` 确认零漂移。

### A02. 三方言外键一致性永久回归测试
- 新增 `internal/infrastructure/database/mysql_foreign_key_parity_test.go`：
  - 基于实时内存 SQLite 迁移后的 52 条 `PRAGMA foreign_key_list` 结果，核对解析后的 MySQL 迁移态（`000001`–`000074`）全部 52 条 `(table, column, ref_table, ref_column, on_delete)` 零缺失、零偏差、零多余；
  - 核对 `000074_mysql_foreign_key_parity.down.sql` 对称撤销全部 39 条外键与 5 条索引，且 `DROP FOREIGN KEY` 全部位于对应 `DROP INDEX` 之前；
  - 核对 `sql/schema/mysql.sql` 中外键集合与动作（含 `user_role.role_id` 为 `NO ACTION`）和迁移态完全一致。

### A03. 6 仓储 `TranslateDeleteError` 与 Usecase 409 映射 + 必跑门禁
1. `project/repository.go:DeleteProject`、`environment/repository.go:DeleteEnvironmentAccess`、`service/repository.go:DeleteService`、`gateway/repository.go:DeleteGatewayConfig`、`user/repository.go:DeleteUser`、`route/repository.go:DeleteRoute` 全部切换至 `sqlcommon.TranslateDeleteError(err)`。
2. 对应 Usecase 删除路径将 `errors.Is(err, repository.ErrReferenced)` 映射为 `apperror.KindConflict`，并补充单元测试覆盖（含仓储层 FK 拒绝返回 `ErrReferenced` 与 Usecase 层映射 `KindConflict`）。
3. 必跑检查：
   - `task sqlc`
   - `task check`（`0 issues.`）
   - `go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`（全绿）
   - `git diff --check`

## 交付与自验记录

- **分配编号 / 频道任务**: `M12-T01-r1-20261220-1525` / `0SK7TZ0GG01JB`（保持 `in_progress` 待 `@产品` 验收）
- **基线与工作区**: `D:/SourceCodes/mywork/pomelo-orbit`，分支 `develop` @ `19c2d42b`（未新开分支、未提交/推送）
- **变更统计**: `18 files changed, 111 insertions(+), 10 deletions(-)`（另新增三方言 `000074` 迁移 6 个文件、`mysql_foreign_key_parity_test.go` 及 6 个 usecase `delete_referenced_test.go` 共 13 个文件）
- **禁区核验**: `git diff --stat -- web/ sql/migration/` 输出为空（`web/` 与历史迁移 `000001`–`000073` 零修改）。

### 交付摘要（A01–A03）
1. **A01（三方言 `000074` + `sql/schema/mysql.sql` 同步）**：
   - 新增 `sql/migration/{sqlite,postgres}/000074_mysql_foreign_key_parity.{up,down}.sql`（均为 `SELECT 1;`）。
   - 新增 `sql/migration/mysql/000074_mysql_foreign_key_parity.up.sql`：
     - 安全自顶向下（top-down）`CASCADE` 孤儿清理（全量使用 `DELETE child FROM child LEFT JOIN parent ...` 与多表 `UPDATE`，规避 MySQL error 1093；`service_component` 早于 `service_component_{endpoint,env,mount,resource}`、`deployment_dialogue_conversation` 早于 `deployment_dialogue_message`、`version` 早于 `version_component` 早于 `version_component_*`；`pipeline_stage` 严守 `pipeline_id IS NOT NULL`；`version.created_from_version_id` 与 `deployment.rollback_from_deployment_id` 缺失/待清理父行无损置 `NULL`；保留全部 `NO ACTION` 跨领域孤儿行以便 FK 创建 fail-fast）；
     - 新增 5 条支撑索引（`idx_deployment_rollback_from_deployment_id`、`idx_gateway_acme_profile_version_version_id`、`idx_repository_project_id`、`idx_service_component_source_version_component_id`、`idx_version_created_from_version_id`）；
     - 新增全部 39 条显式命名物理外键（26 条 `ON DELETE CASCADE` + 13 条 `NO ACTION`）。
   - 新增 `sql/migration/mysql/000074_mysql_foreign_key_parity.down.sql`：**先**按命名 `DROP FOREIGN KEY` 全部 39 条外键，**再** `DROP INDEX` 5 条支撑索引。
   - 同步 `sql/schema/mysql.sql`：补齐 5 条支撑索引，修正 `user_role.role_id` 去除 `ON DELETE CASCADE`（保留 `role_permission.role_id` 的 `ON DELETE CASCADE`）。
2. **A02（三方言 52 条 FK 永久回归测试）**：
   - 新增 `internal/infrastructure/database/mysql_foreign_key_parity_test.go`（`TestMySQLForeignKeyParityWithSQLiteAndSchema`）：实时迁移内存 SQLite 采集 52 条 `PRAGMA foreign_key_list`，断言 MySQL 迁移态（`000001`–`000074`）零缺失/零偏差/零多余；断言 `000074.up.sql` 顶部级联清理顺序（父先于子）与 `pipeline_stage` `pipeline_id IS NOT NULL` 守卫；断言 `000074.down.sql` 对称撤销 39 条外键与 5 条索引且 `DROP FOREIGN KEY` 全在 `DROP INDEX` 之前；断言 `sql/schema/mysql.sql` 与迁移态外键动作 100% 一致（含 `user_role.role_id` = `NO ACTION`）。
3. **A03（6 仓储 `TranslateDeleteError` + `sqlcommon` SQLite `RESTRICT` 1811 修复 + Usecase 409 映射）**：
   - `project`/`environment`/`service`/`gateway`/`user`/`route` 6 个 SQLC 仓储删除方法均切换至 `sqlcommon.TranslateDeleteError(err)`（修复 `user.DeleteUser` 误调 `TranslateWriteError`）。
   - **实测捕获并修复**：`internal/repository/impl/sqlcommon/errors.go:IsForeignKeyViolation` 补充识别 SQLite 对 `ON DELETE RESTRICT` 返回的扩展码 `1811`（`SQLITE_CONSTRAINT_TRIGGER` 且消息含 `"FOREIGN KEY constraint failed"`），确保 `environment_credential -> environment_access` 等 `RESTRICT` 外键冲突在 SQLite 下也正确映射为 `repository.ErrReferenced`。
   - 对应 6 个 Usecase 删除入口（`project.Delete`、`environment.DeleteAccessForUser` + `configuration.go`、`service.DeleteService` + `RemoveService`、`gateway.RemoveGateway`、`user.mapWriteError`、`route.removeRoute`）全部将 `repository.ErrReferenced` 映射为 `apperror.KindConflict`。
   - 补齐 2 个真实 SQLite 仓储 `ErrReferenced` 测试（`project`/`environment`）及 6 个 Usecase `KindConflict` 单测（`delete_referenced_test.go`）。

### 实跑验证证据
- `task sqlc`：**exit 0**（零漂移）
- `TestMySQLForeignKeyParityWithSQLiteAndSchema`：**PASS**（0.10s，52/52 精确匹配）
- `task check`：前端 `vue-tsc`/`eslint`/`prettier` 全过；补齐 `project/usecase/delete_referenced_test.go` 后复跑 `./bin/golangci-lint config verify && fmt --diff && run ./cmd/... ./internal/... ./sql` **exit 0**（`0 issues.`）
- `go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`：其余全包通过（47s）；修复 `project/usecase/delete_referenced_test.go` 参数后复跑 `go test -count=1 ./internal/application/project/usecase/...` **exit 0**（0.583s）
- `git diff --check`：**exit 0**（无输出）
- **审查修复复验**：调整 `000074.up.sql` 两条多级孤儿清理顺序为父先于子并补充 `assertMigration000074UpCleanupOrder` 后，复跑 `go test -count=1 ./internal/infrastructure/database/...` **exit 0**（`database` 4.326s、`database/tx` 1.249s）与 `./bin/golangci-lint fmt --diff` + `run ./internal/infrastructure/database/...` **exit 0**（`0 issues.`）
