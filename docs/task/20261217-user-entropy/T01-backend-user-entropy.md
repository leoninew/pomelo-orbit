# Task T01: 后端 `user` 领域 P0/P1 熵减与缺陷修复

- **Task ID**: `T01`
- **Conflua Task ID**: `0SJ7BX00C02ZM`
- **Assignment ID**: `T01-r1-20261217-1141`
- **Owner**: `@后端开发`
- **Status**: `Accepted`
- **Base**: `develop` @ `cbb8ca91`（不新开分支、不执行 `git commit`/`push`）

## 1. 目标与验收项（`A01`–`A03`）

### A01：安全防线（密码日志脱敏、特权防提权/防锁死、删用户防项目孤立）
1. `internal/api/http/middleware/logging.go`：
   - 新增密码类 JSON 字段正则（匹配 `password|old_password|new_password|current_password`），在 `maskPrivateKeyJSONLogBody`（或统一 JSON 脱敏函数）中将整个值彻底脱敏为 `"******"`（**严禁保留末尾 4 字符**）；保留既有 `privateKeyJSONField` 的密钥/token 脱敏行为。
   - 在 `internal/api/http/middleware/logging_test.go` 补充 `password`/`old_password`/`new_password` 全量脱敏断言（确认不包含原文任何子串）。
2. `internal/application/user/usecase/service.go`：
   - 将 `canResetPassword` 升级为统一特权层级守卫 `canManageUser(ctx, actor, target)`：无 `role:write` 的操作者禁止对持有 `role:write` 权限的目标用户执行 `UpdateByActor`（含修改邮箱/密码/状态/用户名）、`SetStatusByActor` 与 `DeleteByActor`（返回 `apperror.KindForbidden`）。
   - 防自降权与最后启用管理员锁死：
     - `SetRoles`：当 `actor.UserId == user.Id` 时，校验新角色集合权限仍包含 `user:write` 与 `role:write`（不可移除自身管理权限）；当目标用户当前为启用态且原本持有 `role:write` 或 `user:write`，而新角色集合将失去任一权限时，通过 `CountEnabledUsersWithPermission` 校验启用态持有者数量 > 1，否则返回 `apperror.KindConflict`。
     - `SetStatusByActor` / `UpdateByActor`（置 `disabled`）与 `DeleteByActor`：当目标用户当前为启用态且持有 `role:write` 或 `user:write` 时，通过 `CountEnabledUsersWithPermission` 校验启用态持有者数量 > 1，否则返回 `apperror.KindConflict`。
3. `internal/application/project/usecase/service.go` & `internal/application/user/usecase/service.go`：
   - `projectsvc.RemoveUserFromAllProjects(ctx, userId)`：先调用 `s.repo.ListProjectsByUser(ctx, userId)` 与 `s.repo.ProjectMembers(ctx, p.Id)` 检查，若目标用户是任一项目的唯一成员（`len(members) <= 1`），返回 `apperror.New(apperror.KindConflict, "Cannot remove user who is the last member of a project")`；校验通过后再执行 `s.repo.RemoveUserFromAllProjects(ctx, userId)`。
   - `usersvc.DeleteByActor`：先调用 `s.projects.RemoveUserFromAllProjects(ctx, user.Id)`，再执行 `DeleteUserRoles` 与 `DeleteUser`（保证项目唯一成员拒删时不破坏角色数据）。

### A02：SQLC、仓储事务原子性、`:execrows`、错误翻译与分页防溢出
1. `sql/query/user/user.sql` & `sqlc.yaml`：
   - 新增 `CountEnabledUsersWithPermission :one`（联表 `` `user` ``、`user_role`、`role_permission`、`permission`，统计 `u.status = 'enabled' AND p.code = sqlc.arg(permission_code)` 的 `COUNT(DISTINCT u.id)`，兼容 SQLite/MySQL/PostgreSQL）。
   - `UpdateUser`、`SetUserStatus`、`MarkUserLoggedIn`、`DeleteUser`、`TouchUserUpdatedAt` 改为 `:execrows`。
   - `sqlc.yaml` 仅在 `user` 配置段新增 `omit_unused_structs: true`，重跑 `task sqlc`（保留 `OauthProvider` 既有字段名不扩散跨包变更）。
2. `internal/repository/user.go` & `internal/repository/impl/sqlc/user/repository.go`：
   - `repository.UserStore` 新增 `CountEnabledUsersWithPermission(ctx context.Context, permissionCode string) (int64, error)`（保留全部既有方法签名向后兼容）。
   - `SetUserRoles` 包裹在 `tx.RunInTx(ctx, r.db, ...)` 中，且 `TouchUserUpdatedAt` 影响 0 行时返回 `repository.ErrNotFound` 触发回滚（杜绝给不存在用户写入孤儿 `user_role`）。
   - `UpdateUser`、`SetUserStatus`、`MarkUserLoggedIn`、`DeleteUser` 影响 0 行均返回 `repository.ErrNotFound`。
   - 写路径补齐错误翻译：唯一/主键冲突→`repository.ErrDuplicate`，外键冲突→`repository.ErrMissingReference`；读路径统一走 `sqlcommon.TranslateError`。
   - `ListUsers`：防超大 `page` 导致 `int32` offset 溢出（用 `int64` 计算并校验 `offset < 0 || offset > math.MaxInt32` 或 `total == 0 || offset >= total` 直接短路返回空切片），`CreateUser` 补零时间戳 UTC 保护。
3. `internal/application/user/usecase/service.go`：
   - 写路径映射 `repository.ErrDuplicate`→`apperror.KindConflict`、`repository.ErrMissingReference`→`apperror.KindNotFound`、`repository.ErrNotFound`→`apperror.KindNotFound`。
   - `username` 长度校验改 `utf8.RuneCountInString(username) > 50` 并拒绝控制字符（`\r`/`\n`/`\t`/`\x00` 等 `unicode.IsControl`）；密码保持未 trim 的 `6..36` 字节上限但拒绝纯空白密码（`strings.TrimSpace(password) == ""`）；`update()` 先校验 `Email` 与 `Status` 再执行 `bcrypt.GenerateFromPassword`。

### A03：去冗余查库、proto 指针返回、死代码清理与单测补齐
1. `internal/application/user/usecase/service.go`：`Detail` 移除多余的 `s.repo.UserPermissions` 查库，直接从 `permissionsByRoleId` 汇总去重排序生成 `permissions`。
2. `internal/api/http/handler/user/{handler.go,mapper.go}`：
   - `CreateUser` 直接返回 `userDetailResponse(userdto.Detail{User: user})`（省去 3 次无意义写后回查）。
   - `userDetailResponse`、`userListResponse`、`roleResponses` 改为返回指针（`*userv1.UserResp`、`*userv1.UserListResp`、`[]*userv1.UserRoleResp`），消除 `DoNotCopy` 值拷贝与 `transport.Ptrs`；清理 `mapper.go` 重复 `emptyStrings`。
   - 移除 `ListUsers` 中冗余的 `h.logger.Error` 与错误误包，直接调用 `transport.WriteError(c, err)`；移除未使用的 `Handler.logger` 字段（保留 `New(_ *slog.Logger, ...)` 签名不变）；安全夹紧 `users.Page` 转 `int32`。
3. `internal/model/user.go`：删除零引用的 `UserRole` 与 `RolePermission` 结构体（保留 `User`、`Role`、`Permission`、`LoginHistory`、`MCPAccessToken`）。
4. 补齐并完善测试：
   - `internal/repository/impl/sqlc/user/repository_test.go`：启用 `PRAGMA foreign_keys = ON`，覆盖 `ListUsers`（搜索/分页/大页溢出短路）、重复创建/更新 `ErrDuplicate`、`:execrows` `ErrNotFound`、`SetUserRoles` 事务原子性（缺失用户/非法角色回滚）、`CountEnabledUsersWithPermission`、`UserRolesByUserIds`/`UserRoleDetails`/`HasUsersWithRole`。
   - `internal/application/user/usecase/service_test.go` & `service_integration_test.go`：启用 `PRAGMA foreign_keys = ON`；更新集成测试中删除 `admin`-roled 用户的 actor 含 `role:write` 并新增用例验证 `user:write`-only 无法改管理员邮箱/密码/状态/删除管理员、不可自降权、不可锁死最后一名启用态管理员、不可删除项目唯一成员，及单测覆盖 `List`/`Detail`/`UpdateByActor`/`SetStatusByActor`/`SetRoles`/`DeleteByActor`/校验边界。
   - `internal/api/http/handler/user/handler_test.go`（新建）：覆盖全部 8 个 HTTP 端点（权限校验、请求解码、状态码、响应体与错误映射）。
   - `internal/application/project/usecase/service_test.go`：补充 `RemoveUserFromAllProjects` 拦截最后一名项目成员的用例。

## 2. 写范围与禁区

- **允许写**：`sqlc.yaml`（仅 `user` 段）、`sql/query/user/`、`internal/gen/sqlc/user/`、`internal/model/user.go`、`internal/repository/user.go`、`internal/repository/impl/sqlc/user/`、`internal/application/user/`、`internal/application/project/usecase/{service.go,service_test.go}`（仅 `RemoveUserFromAllProjects` 及对应单测）、`internal/api/http/handler/user/`、`internal/api/http/middleware/{logging.go,logging_test.go}`、本任务文档交付记录区。
- **严禁触碰**：`sql/migration/*`、`sql/schema/*`、`proto/*`、`web/*`、`D:/SourceCodes/mywork/pomelo-orbit-1216`，严禁新开分支或执行 `git commit`/`push`，严禁启停开发服务器。

## 3. 必跑检查清单

1. `task sqlc`
2. `go test -tags=unit -count=1 ./internal/application/user/... ./internal/application/project/...`
3. `go test -count=1 ./internal/application/user/... ./internal/repository/impl/sqlc/user/... ./internal/api/http/handler/user/... ./internal/api/http/middleware/... ./internal/application/project/... ./internal/application/auth/... ./internal/application/role/... ./internal/infrastructure/database/... ./internal/test/e2e/...`
4. `./bin/golangci-lint run ./internal/model/... ./internal/repository/... ./internal/application/user/... ./internal/application/project/... ./internal/api/http/handler/user/... ./internal/api/http/middleware/...`
5. `go build ./cmd/... ./internal/... ./sql`
6. `git diff --check`

## 4. 交付记录（由 `@后端开发` 完成后回填）

- 接收记录：`2026-12-17 11:42` 由 `后端开发`（`0SJ0T53Y8010Y`）核对并接收（分配编号 `T01-r1-20261217-1141` / 频道任务 `0SJ7BX00C02ZM`），基于主目录 `D:/SourceCodes/mywork/pomelo-orbit` 分支 `develop` @ `cbb8ca91` 开始实施。
- 交付内容（`2026-12-17 11:51`）：
  - **A01（安全防线：密码日志全脱敏、特权防提权/防锁死、删用户防项目孤立）**：
    - `internal/api/http/middleware/logging.go`：新增 `passwordJSONField` 正则（匹配 `password|old_password|new_password|current_password`），将值全量脱敏为 `"******"`（不保留末尾 4 字符），保留既有 `privateKeyJSONField` 行为；补齐 `logging_test.go` 断言。
    - `internal/application/user/usecase/service.go`：升级为统一特权守卫 `canManageUser`（无 `role:write` 操作者禁止对持有 `role:write` 目标执行 `UpdateByActor`/`SetStatusByActor`/`DeleteByActor`）；`SetRoles` 阻止操作者自降权移除自身 `user:write`/`role:write`；`SetRoles`/`SetStatusByActor`/`UpdateByActor`/`DeleteByActor` 通过 `CountEnabledUsersWithPermission` 拦截对最后一名启用态 `role:write`/`user:write` 用户的降权/禁用/删除（返 `apperror.KindConflict`）。
    - `internal/application/project/usecase/service.go` & `internal/application/user/usecase/service.go`：`RemoveUserFromAllProjects` 先检查 `ListProjectsByMember` + `ProjectMembers` 拦截任一项目唯一成员（返 `KindConflict`）；`DeleteByActor` 先执行 `RemoveUserFromAllProjects` 再删角色与用户。
  - **A02（SQLC、仓储事务原子性、`:execrows`、错误翻译与分页防溢出）**：
    - `sql/query/user/user.sql` & `sqlc.yaml`：新增跨方言 `CountEnabledUsersWithPermission :one`；5 条写语句（`UpdateUser`/`SetUserStatus`/`MarkUserLoggedIn`/`DeleteUser`/`TouchUserUpdatedAt`）改 `:execrows`；仅 `user` 段启用 `omit_unused_structs: true` 并跑 `task sqlc`（`models.go` 精简 663 行）。
    - `internal/repository/user.go` & `internal/repository/impl/sqlc/user/repository.go`：接口新增 `CountEnabledUsersWithPermission`；`SetUserRoles` 包裹 `tx.RunInTx` 且 `TouchUserUpdatedAt` 0 行返 `ErrNotFound` 触发回滚；5 条写方法 0 行均返 `ErrNotFound`；写路径补齐 `ErrDuplicate`/`ErrMissingReference` 翻译，读路径统一走 `sqlcommon.TranslateError`；`ListUsers` 防 `int32` offset 溢出并短路空页，`CreateUser` 补零时间戳 UTC 保护。
    - `internal/application/user/usecase/service.go`：映射仓储写错误至 `KindConflict`/`KindNotFound`；`username` 用 `utf8.RuneCountInString` 并拒控制字符；密码拒纯空白；`update()` 先校验 `Email`/`Status` 再执行 `bcrypt`。
  - **A03（去冗余查库、proto 指针返回、死代码清理与单测补齐）**：
    - `usersvc.Detail` 移除多余 `UserPermissions` 查库，直接由 `permissionsByRoleId` 汇总有序去重权限；`handler/user/handler.go` `CreateUser` 直返 `userDetailResponse(userdto.Detail{User: user})` 省去 3 次回查，移除 `ListUsers` 冗余 `h.logger.Error` 与误包（移除 `Handler.logger` 字段、保留 `New` 签名）并安全夹紧 `int32` 分页字段。
    - `handler/user/mapper.go` 改返 `*userv1.UserResp`/`*userv1.UserListResp`/`[]*userv1.UserRoleResp` 指针，消除 `transport.Ptrs` 与重复 `emptyStrings`；删除 `internal/model/user.go` 零引用的 `UserRole`/`RolePermission`。
    - 测试启用 `PRAGMA foreign_keys = ON`，新建 `internal/api/http/handler/user/handler_test.go`（覆盖全部 8 端点），扩展 `userrepo/repository_test.go`、`usersvc/service_test.go`、`usersvc/service_integration_test.go`、`project/usecase/service_test.go` 与 `middleware/logging_test.go`。
- 实跑验证结果（全部通过）：
  1. `task sqlc`：exit 0
  2. `go test -tags=unit -count=1 ./internal/application/user/... ./internal/application/project/...`：全部 PASS
  3. `go test -count=1 ./internal/application/user/... ./internal/repository/impl/sqlc/user/... ./internal/api/http/handler/user/... ./internal/api/http/middleware/... ./internal/application/project/... ./internal/application/auth/... ./internal/application/role/... ./internal/infrastructure/database/... ./internal/test/e2e/...`：全部 PASS
  4. `./bin/golangci-lint run ./internal/model/... ./internal/repository/... ./internal/application/user/... ./internal/application/project/... ./internal/api/http/handler/user/... ./internal/api/http/middleware/...`：`0 issues.`
  5. `go build ./cmd/... ./internal/... ./sql`：exit 0
  6. `git diff --check`：exit 0
