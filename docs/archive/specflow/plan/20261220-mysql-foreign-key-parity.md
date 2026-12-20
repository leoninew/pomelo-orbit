# Plan: 20261220-mysql-foreign-key-parity

最后修改时间: 2026-12-20 15:25:00

## 总体设计

### 1. 三方言迁移 `000074_mysql_foreign_key_parity.{up,down}.sql`
- **SQLite / Postgres**：`.up.sql` 与 `.down.sql` 均为 `SELECT 1;`（两者已完整拥有全部 52 条一致外键）。
- **MySQL `.up.sql`（严格按顺序执行）**：
  1. **安全自底向上孤儿清理（仅限 `CASCADE` 从属表与可空自引用无损置空）**：
     - 全量采用 MySQL `DELETE child FROM child LEFT JOIN parent ON parent.<pk> = child.<fk> WHERE child.<fk> IS NOT NULL AND parent.<pk> IS NULL;` 与多表 `UPDATE` 语法（规避 MySQL error 1093 自表子查询更新限制与 `NULL` 陷阱）：
       - `version_component_{dependency,device,endpoint,env,healthcheck,mount,resource,tmpfs,ulimit}`（`component_id` 不在 `version_component.id`）
       - `service_component_{endpoint,env,mount,resource}`（`service_component_id` 不在 `service_component.id`）
       - `service_env`（`service_id` 不在 `service.id`）
       - `service_component`（`service_id` 不在 `service.id`；不删 `source_version_component_id` 损坏行）
       - `gateway_acme_profile_version`（`application_id` 不在 `gateway_config.application_id`；不删 `version_id` 损坏行）
       - `version_component`（`version_id` 不在 `version.id` 且未被 `service_component.source_version_component_id` 引用）
       - `version` 自引用无损置空：先将指向缺失或即将清理（`application_id` 孤儿）版本的 `version.created_from_version_id` 置 `NULL`，再清理 `application_id` 不在 `application.id`（且未被 `service.version_id` / `gateway_acme_profile_version.version_id` 引用）的孤儿 `version`
       - `deployment` 自引用无损置空：将指向缺失 `deployment.id` 的 `deployment.rollback_from_deployment_id` 置 `NULL`
       - `deployment_dialogue_message`（`conversation_id` 孤儿）→ `deployment_dialogue_conversation`（`project_id` 孤儿）
       - `pipeline_stage`（**必须带 `pipeline_id IS NOT NULL`**，保护独立阶段模板！）→ `pipeline_stage_reference`（`pipeline_id` 孤儿）
       - `project_member`（`project_id` 孤儿）、`mcp_access_token`（`user_id` 孤儿）、`role_permission`（`role_id` 或 `permission_id` 孤儿）
     - **严禁清理**任何 `NO ACTION` 跨领域孤儿行（让后续 `ADD CONSTRAINT FOREIGN KEY` 明确 fail-fast）。
  2. **新增 5 条外键前置支撑索引**（其余 34 条外键已有以对应列为前导列的索引）：
     - `idx_deployment_rollback_from_deployment_id ON deployment (rollback_from_deployment_id)`
     - `idx_gateway_acme_profile_version_version_id ON gateway_acme_profile_version (version_id)`
     - `idx_repository_project_id ON repository (project_id)`
     - `idx_service_component_source_version_component_id ON service_component (source_version_component_id)`
     - `idx_version_created_from_version_id ON version (created_from_version_id)`
  3. **新增全部 39 条显式命名物理外键（`CONSTRAINT fk_...`）**：
     - **25 条 `ON DELETE CASCADE`**：
       1. `deployment_dialogue_conversation.project_id -> project(id)`
       2. `deployment_dialogue_message.conversation_id -> deployment_dialogue_conversation(id)`
       3. `gateway_acme_profile_version.application_id -> gateway_config(application_id)`
       4. `mcp_access_token.user_id -> user(id)`
       5. `pipeline_stage.pipeline_id -> pipeline(id)`
       6. `pipeline_stage_reference.pipeline_id -> pipeline(id)`
       7. `project_member.project_id -> project(id)`
       8. `role_permission.permission_id -> permission(id)`
       9. `role_permission.role_id -> role(id)`
       10. `service_component.service_id -> service(id)`
       11. `service_component_endpoint.service_component_id -> service_component(id)`
       12. `service_component_env.service_component_id -> service_component(id)`
       13. `service_component_mount.service_component_id -> service_component(id)`
       14. `service_component_resource.service_component_id -> service_component(id)`
       15. `service_env.service_id -> service(id)`
       16. `version.application_id -> application(id)`
       17. `version_component.version_id -> version(id)`
       18. `version_component_dependency.component_id -> version_component(id)`
       19. `version_component_device.component_id -> version_component(id)`
       20. `version_component_endpoint.component_id -> version_component(id)`
       21. `version_component_env.component_id -> version_component(id)`
       22. `version_component_healthcheck.component_id -> version_component(id)`
       23. `version_component_mount.component_id -> version_component(id)`
       24. `version_component_resource.component_id -> version_component(id)`
       25. `version_component_tmpfs.component_id -> version_component(id)`
       26. `version_component_ulimit.component_id -> version_component(id)`
       *(注：实际共计 26 条 `ON DELETE CASCADE` + 13 条 `NO ACTION` = 39 条，精确对应 SQLite 52 − MySQL 存量 13 = 39 条！)*
     - **13 条 `NO ACTION`（不写 `ON DELETE CASCADE`，保持与 `000059`/`000066` 一致的默认 `NO ACTION`）**：
       1. `application.project_id -> project(id)`
       2. `deployment.project_id -> project(id)`
       3. `deployment.rollback_from_deployment_id -> deployment(id)`
       4. `gateway_acme_profile_version.version_id -> version(id)`
       5. `gateway_config.application_id -> application(id)`
       6. `repository.project_id -> project(id)`
       7. `repository_credential.project_id -> project(id)`
       8. `route.project_id -> project(id)`
       9. `service.application_id -> application(id)`
       10. `service.version_id -> version(id)`
       11. `service_component.source_version_component_id -> version_component(id)`
       12. `user_role.role_id -> role(id)`
       13. `version.created_from_version_id -> version(id)`
- **MySQL `.down.sql`**：**先** `DROP FOREIGN KEY` 全部 39 条命名外键，**再** `DROP INDEX` 上述 5 条支撑索引（避免 MySQL error 1553）。
- **`sql/schema/mysql.sql` 同步**：补齐缺失的物理 `FOREIGN KEY` 声明与 5 条支撑索引，并将 `user_role.role_id` 修正为 `FOREIGN KEY (role_id) REFERENCES role(id)`（移除过时的 `ON DELETE CASCADE`）。

### 2. 三方言外键一致性永久回归测试
- 新增 `internal/infrastructure/database/mysql_foreign_key_parity_test.go`：
  1. 在内存 SQLite 上执行全量迁移至最新版本，通过 `PRAGMA foreign_key_list` 采集全部 52 条权威外键；
  2. 解析 `sql/migration/mysql/*.up.sql`（追踪 `CREATE`/`DROP`/`RENAME`/`ALTER`）断言迁移后 MySQL 精确具备相同的 52 条 `(table, column, ref_table, ref_column, on_delete)` 且 0 缺失、0 动作偏差、0 多余；
  3. 断言 `000074_mysql_foreign_key_parity.down.sql` 对称撤销 `000074.up.sql` 新增的全部 39 条外键与 5 条索引，且所有 `DROP FOREIGN KEY` 均出现在对应 `DROP INDEX` 之前；
  4. 断言 `sql/schema/mysql.sql` 与 MySQL 迁移态外键动作完全一致（含 `user_role.role_id` 为 `NO ACTION`）。

### 3. 6 个仓储删除外键冲突翻译与 Usecase 409 映射
- 6 个 SQLC 仓储删除路径切换至 `sqlcommon.TranslateDeleteError(err)`：
  - `project/repository.go:DeleteProject`
  - `environment/repository.go:DeleteEnvironmentAccess`
  - `service/repository.go:DeleteService`
  - `gateway/repository.go:DeleteGatewayConfig`
  - `user/repository.go:DeleteUser`（修复原误调 `TranslateWriteError` 映射为 `ErrMissingReference` 的缺陷）
  - `route/repository.go:DeleteRoute`
- 对应 Usecase 删除入口映射 `errors.Is(err, repository.ErrReferenced)` → `apperror.KindConflict`（避免并发外键引用阻塞删除时泄露 500），并补齐单测。

## 任务拆分
- `T01`（`@后端开发`）：实现 `000074` 三方言迁移、`sql/schema/mysql.sql` 同步、`mysql_foreign_key_parity_test.go`、6 仓储 `TranslateDeleteError` 与 Usecase `ErrReferenced` 映射及测试。
- `T02`（`@产品`）：逐文件审查、独立复跑 4 项全量门禁、验收落盘与 `develop` 原子提交。
