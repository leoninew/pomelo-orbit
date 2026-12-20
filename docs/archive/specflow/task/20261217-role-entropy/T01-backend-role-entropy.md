# Task T01: 后端 `role` 领域 P0/P1 熵减与安全加固

- **Task ID**: `T01`
- **Conflua Task ID**: `0SJ7XDK7401YB`
- **Assignment ID**: `T01-r1-20261217-1257`
- **Owner**: `@后端开发`
- **Status**: `Accepted`
- **Base**: `develop` @ `e835b505`（不新开分支、不执行 `git commit`/`push`）

## 1. 目标与验收项（`A01`–`A02`）

### A01：P0 管理员锁死/自降权防线、事务级联删、`:execrows`、错误翻译与分页溢出
1. `internal/repository/user.go`（**仅扩展 `UserRoleReader`，不改 `UserStore`**）、`sql/query/user/user.sql`、`internal/repository/impl/sqlc/user/repository.go`：
   - 新增 4 个轻量只读查询/方法至 `repository.UserRoleReader` 与 `userrepo.Repository`（保留既有 `HasUsersWithRole`）：
     - `HasEnabledUsersWithRole(ctx context.Context, roleId string) (bool, error)`
     - `CountEnabledUsersWithPermissionExcludingRole(ctx context.Context, permissionCode, excludeRoleId string) (int64, error)`
     - `UserHasRole(ctx context.Context, userId, roleId string) (bool, error)`
     - `UserHasPermissionExcludingRole(ctx context.Context, userId, permissionCode, excludeRoleId string) (bool, error)`
   - SQL 严格兼容 SQLite/MySQL/PostgreSQL（表名用 `` `user` ``）。
2. `internal/application/role/usecase/service.go` & `internal/application/role/dto/role.go` & `internal/api/http/handler/role/handler.go`：
   - 在 `roledto` 新增 `Actor{UserId string; Permissions []string}`（删除死字段 `SaveInput.Role`）。
   - `Service.UpdateByActor(ctx, actor, roleId, input)`（并由 `Handler.UpdateRole` 传入 `RequirePermission(c, "role:write")` 返回的 `current` 上下文）：
     - 对比旧权限与新规范化权限，检查是否移除了关键管理权限 `criticalAdminPermissions = []string{"role:write", "user:write"}`。
     - 若移除了某项关键权限 `perm`：
       1. 若 `actor.UserId != ""` 且 `UserHasRole(ctx, actor.UserId, role.Id)` 为真，且 `!UserHasPermissionExcludingRole(ctx, actor.UserId, perm, role.Id)`，返回 `apperror.KindValidation`（`"Cannot remove your own admin permissions"`）。
       2. 若 `HasEnabledUsersWithRole(ctx, role.Id)` 为真，且 `CountEnabledUsersWithPermissionExcludingRole(ctx, perm, role.Id) == 0`，返回 `apperror.KindConflict`（`"Cannot remove the last enabled admin permission"`）。
   - `Service.Create` 返回规范化的 `roledto.Detail`（确保 `POST /api/role` 返回 trim 并排序后的 `permission_codes`，无需额外查库）。
3. `sql/query/role/role.sql` & `sqlc.yaml`：
   - `UpdateRole` 与 `DeleteRole` 改为 `:execrows`；新增按 `codes` 批量查权限 ID（`PermissionsByCodes :many`，消除 `setRolePermissions` N+1）；`sqlc.yaml` 仅 `role` 段新增 `omit_unused_structs: true`，重跑 `task sqlc`。
4. `internal/repository/impl/sqlc/role/repository.go`（保持 `repository.RoleStore` 全部既有签名兼容）：
   - `CreateRole`、`UpdateRole`、`DeleteRole` 均包裹 `tx.RunInTx(ctx, r.db, ...)`。
   - `CreateRole` 补零时间戳 UTC 默认值且跳过无意义的 `DeleteRolePermissions`；`UpdateRole` 先执行 `UpdateRole`（0 行返 `repository.ErrNotFound` 触发回滚）再写入权限；`DeleteRole` 先删 `role`（0 行返 `repository.ErrNotFound`，外键冲突返带上下文的 `repository.ErrReferenced`）再执行 `DeleteRolePermissions`（兼容 MySQL 无级联且被引用时不破坏权限）。
   - 写路径补齐 `ErrDuplicate`（含 SQLite `PRIMARYKEY`）、`ErrMissingReference`、`ErrReferenced` 与 `sqlcommon.TranslateError`；`ListRoles` 用 `int64` 计算 offset 防溢出并短路 `total <= 0 || offset < 0 || offset > math.MaxInt32 || offset >= int64(total)`。

### A02：P1 校验/去冗余、proto 指针返回、死代码清理与全量单测
1. `internal/application/role/usecase/service.go`：
   - 映射 `ErrDuplicate`→`KindConflict`、`ErrNotFound`→`KindNotFound`、`ErrReferenced`→`KindValidation`（保持已分配角色拒删 400 契约）、`ErrMissingReference`→`KindNotFound`。
   - `name`（1..100）与 `description`（0..500）改用 `utf8.RuneCountInString`；`name` 拒绝任何 `unicode.IsControl`，`description` 拒绝除 `\n`/`\r`/`\t` 外的控制字符。
   - 消除 `Update` 冗余查库：仅查一次 `RoleById` 与旧权限，未修改 `code`/`name` 时跳过查重，写后直接返回内存构造的 `roledto.Detail`（省去 2 次 `RoleById` + 1 次权限回查）。
2. `internal/api/http/handler/role/{handler.go,mapper.go}`：
   - Mapper/Handler 全部改返 `*rolev1.*Resp` 指针，消除 `DoNotCopy` 值拷贝与 `transport.Ptrs`。
   - `ListRoles` 使用 `clampInt32` 安全转换分页字段；`roleId` 执行 `strings.TrimSpace`；移除未用 `Handler.logger` 及 `ListRoles`/`ListPermissions` 重复日志与错误误包（保留 `New(_ *slog.Logger, ...)` 签名）。
3. 单测补齐：
   - `rolerepo/repository_test.go` 与 `role/usecase/service_integration_test.go` 补 `SetMaxOpenConns(1)` 与显式 `PRAGMA foreign_keys = ON`。
   - 新建 `internal/api/http/handler/role/handler_test.go`（覆盖全部 6 个 HTTP 端点、权限校验、400 JSON、`clampInt32`、规范化响应与错误映射）。
   - 扩展 `rolerepo/repository_test.go`、`role/usecase/service_test.go`、`role/usecase/service_integration_test.go`、`userrepo/repository_test.go` 覆盖管理员锁死、自降权、孤立权限清理、事务回滚、分页溢出与并发错误映射。

## 2. 写范围与禁区

- **允许写**：`sqlc.yaml`（仅 `role` 段）、`sql/query/role/`、`sql/query/user/user.sql`（仅新增 `UserRoleReader` 所需只读查询）、`internal/gen/sqlc/role/`、`internal/gen/sqlc/user/`、`internal/repository/user.go`（仅扩展 `UserRoleReader`）、`internal/repository/impl/sqlc/user/{repository.go,repository_test.go}`（仅新增 `UserRoleReader` 实现及单测）、`internal/repository/impl/sqlc/role/`、`internal/application/role/`、`internal/api/http/handler/role/`、本任务文档交付记录区。
- **严禁触碰**：`sql/migration/*`、`sql/schema/*`、`proto/*`、`web/*`、其他域文件及 `D:/SourceCodes/mywork/pomelo-orbit-1216`，严禁新开分支或执行 `git commit`/`push`，严禁启停开发服务器。

## 3. 必跑检查清单

1. `task sqlc`
2. `go test -tags=unit -count=1 ./internal/application/role/...`
3. `go test -count=1 ./internal/application/role/... ./internal/repository/impl/sqlc/role/... ./internal/api/http/handler/role/... ./internal/repository/impl/sqlc/user/... ./internal/application/user/... ./internal/api/http/handler/user/... ./internal/infrastructure/database/... ./internal/test/e2e/...`
4. `./bin/golangci-lint run ./internal/repository/... ./internal/application/role/... ./internal/api/http/handler/role/...`
5. `go build ./cmd/... ./internal/... ./sql`
6. `git diff --check`

## 4. 交付记录（由 `@后端开发` 完成后回填）

### 接收记录
- **接收角色**：`@后端开发`
- **分配编号**：`T01-r1-20261217-1257`（频道任务 `0SJ7XDK7401YB`）
- **核对基线**：`develop` @ `e835b505`（主目录 `D:/SourceCodes/mywork/pomelo-orbit`，未新开分支，状态已置为 `in_progress`）

### 交付与实跑证据
- **A01（P0 管理员锁死/自降权防线、事务级联删、`:execrows`、错误翻译与分页溢出）**：
  - [user.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/repository/user.go)（仅扩展 `UserRoleReader`，未改动 `UserStore`）、[user.sql](file:///d:/sourcecodes/mywork/pomelo-orbit/sql/query/user/user.sql) 与 [user/repository.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/repository/impl/sqlc/user/repository.go)：新增 4 个跨方言只读查询与实现（`HasEnabledUsersWithRole`、`CountEnabledUsersWithPermissionExcludingRole`、`UserHasRole`、`UserHasPermissionExcludingRole`）。
  - [role.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/application/role/dto/role.go) & [service.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/application/role/usecase/service.go)：新增 `roledto.Actor` 并删除死字段 `SaveInput.Role`；实现 `UpdateByActor(ctx, actor, roleId, input)` 在移除 `role:write`/`user:write` 时先拦自降权（`KindValidation` 400）、再拦最后一名启用态管理员锁死（`KindConflict` 409）；`Create` 返回规范化排序的 `roledto.Detail`。
  - [sqlc.yaml](file:///d:/sourcecodes/mywork/pomelo-orbit/sqlc.yaml)（仅 `role` 段新增 `omit_unused_structs: true`）& [role.sql](file:///d:/sourcecodes/mywork/pomelo-orbit/sql/query/role/role.sql)：`UpdateRole`/`DeleteRole` 改 `:execrows`，新增批量 `PermissionsByCodes`（替换逐条 `PermissionIdByCode`），已重跑 `task sqlc` 更新 `internal/gen/sqlc/{role,user}/`。
  - [role/repository.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/repository/impl/sqlc/role/repository.go)：`CreateRole`/`UpdateRole`/`DeleteRole` 全包裹 `tx.RunInTx`；`CreateRole` 规范零值 UTC 时间戳并跳过无意义 `DeleteRolePermissions`；`UpdateRole` 0 行返 `ErrNotFound` 回滚；`DeleteRole` 先删 `role`（0 行返 `ErrNotFound`，外键冲突返带上下文 `ErrReferenced` 且不破坏 `role_permission`）再清 `role_permission`；补齐 `ErrDuplicate`（含 SQLite `PRIMARYKEY`）/`ErrMissingReference`/`ErrReferenced` 与 `ListRoles` `int64` `boundedPageOffset` 防溢出短路。
- **A02（P1 校验/去冗余、proto 指针返回、死代码清理与全量单测）**：
  - [service.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/application/role/usecase/service.go)：映射 `ErrDuplicate`→`KindConflict`、`ErrNotFound`→`KindNotFound`、`ErrReferenced`→`KindValidation`、`ErrMissingReference`→`KindNotFound`；`name`（1..100）与 `description`（0..500）改 `utf8.RuneCountInString` 并拒控制字符（`description` 允许 `\n`/`\r`/`\t`）；消除 `UpdateByActor` 未改 `code`/`name` 查重与写后回查。
  - [handler.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/api/http/handler/role/handler.go) & [mapper.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/api/http/handler/role/mapper.go)：全量改返 `*rolev1.*Resp` 指针消除 `DoNotCopy`/`transport.Ptrs`；`ListRoles` 用 `clampInt32`、`UpdateRole` 透传 `RequirePermission` 的 `actor(current)`；移除未用 `Handler.logger` 及 `ListRoles`/`ListPermissions` 重复日志与错误误包（保留 `New(_ *slog.Logger, ...)` 签名）。
  - 测试补齐：新建 [handler_test.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/api/http/handler/role/handler_test.go)（覆盖 6 个端点与安全防线）；为 [role/repository_test.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/repository/impl/sqlc/role/repository_test.go) 与 [service_integration_test.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/application/role/usecase/service_integration_test.go) 补齐 `SetMaxOpenConns(1)` 与显式 `PRAGMA foreign_keys = ON` 并扩展覆盖，同步扩展 [service_test.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/application/role/usecase/service_test.go) 与 [user/repository_test.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/repository/impl/sqlc/user/repository_test.go)。
- **实跑验证结果（全部通过）**：
  1. `task sqlc`：exit 0
  2. `go test -tags=unit -count=1 ./internal/application/role/...`：PASS（`usecase` 0.563s）
  3. `go test -count=1 ./internal/application/role/... ./internal/repository/impl/sqlc/role/... ./internal/api/http/handler/role/... ./internal/repository/impl/sqlc/user/... ./internal/application/user/... ./internal/api/http/handler/user/... ./internal/infrastructure/database/... ./internal/test/e2e/...`：全部 PASS
  4. `./bin/golangci-lint run ./internal/repository/... ./internal/application/role/... ./internal/api/http/handler/role/...`：0 issues
  5. `go build ./cmd/... ./internal/... ./sql`：exit 0
  6. `git diff --check` & `gofmt -l`：均无问题（基线 `develop` @ `e835b505`，未新开分支，未提交/推送，严守写范围）
