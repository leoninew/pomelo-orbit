# Plan: `role` 领域单点架构与代码熵减

- **ID**: `20261217-role-entropy`
- **Intent**: `docs/intent/20261217-role-entropy.md`
- **Status**: `Accepted`
- **Base**: `develop` @ `e835b505`

## 1. 任务与写范围切分（严格互斥）

| Task | Owner | Conflua Task | 验收项 | 允许写范围 |
|---|---|---|---|---|
| `T01` | `@后端开发` | `0SJ7XDK7401YB` | `A01`–`A02` | `sqlc.yaml`（仅 `role` 段）、`sql/query/role/`、`sql/query/user/user.sql`（仅新增 `UserRoleReader` 所需 3 条只读查询）、`internal/gen/sqlc/role/`、`internal/gen/sqlc/user/`（重跑 `task sqlc`）、`internal/repository/user.go`（仅扩展 `UserRoleReader`）、`internal/repository/impl/sqlc/user/{repository.go,repository_test.go}`（仅实现新增 `UserRoleReader` 方法及单测）、`internal/repository/impl/sqlc/role/`、`internal/application/role/`、`internal/api/http/handler/role/`、`docs/task/20261217-role-entropy/T01-backend-role-entropy.md` |
| `T02` | `@前端开发` | `0SJ7XDKTM02NN` | `A03`–`A04` | `web/src/api/role/`、`web/src/views/role/`、`web/src/i18n/locales/{zh-CN,en-US}.ts`（仅 `roleManagement.*` 段）、`docs/task/20261217-role-entropy/T02-frontend-role-entropy.md` |
| `T03` | `@产品` | `0SJ7XN2J001J9` | 跨端审查、全量门禁与提交 | `docs/plan/20261217-role-entropy.md`、`docs/task/20261217-role-entropy/T03-integration-review-verification.md`、`docs/verification/20261217-role-entropy.md` |

## 2. 验收项（Acceptance Criteria）

- **A01（后端 P0：管理员锁死/自降权防线、事务级联删、`:execrows`、错误翻译与分页防溢出）**：
  - `repository.UserRoleReader` + `sql/query/user/user.sql` + `userrepo`：新增 `HasEnabledUsersWithRole(ctx, roleId) (bool, error)`、`CountEnabledUsersWithPermissionExcludingRole(ctx, permissionCode, excludeRoleId) (int64, error)` 与 `UserHasRole(ctx, userId, roleId) (bool, error)` + `UserHasPermissionExcludingRole(ctx, userId, permissionCode, excludeRoleId) (bool, error)`（保持 `UserStore` 接口不变，零跨包破坏）。
  - `rolesvc.UpdateByActor`（或 `UpdateById` 接受 actor / `UpdateByActor(ctx, actor, roleId, input)`）：当编辑角色移除 `role:write` 或 `user:write` 时：(1) 若操作者持有该角色且脱离该角色后将失去自身该权限，返回 `apperror.KindValidation`（`Cannot remove your own admin permissions`）；(2) 若存在启用态用户持有该角色且脱离该角色后系统中剩余启用态持有该权限人数为 0，返回 `apperror.KindConflict`（`Cannot remove the last enabled admin permission`）。`handler.UpdateRole` 传入 `RequirePermission` 返回的 `current` 上下文。
  - `sql/query/role/role.sql` & `sqlc.yaml`：`UpdateRole`/`DeleteRole` 改为 `:execrows`；`sqlc.yaml` 仅 `role` 段加 `omit_unused_structs: true` 并跑 `task sqlc`。
  - `rolerepo`：`CreateRole`/`UpdateRole`/`DeleteRole` 均包裹 `tx.RunInTx`；`DeleteRole` 先删 `role`（0 行返 `ErrNotFound`、外键冲突返 `ErrReferenced`）再清理 `role_permission`（防 MySQL 孤儿且不在被引用时误清权限）；`UpdateRole` 0 行返 `ErrNotFound` 回滚；补齐 `ErrDuplicate`（含 SQLite `PRIMARYKEY`）/`ErrMissingReference` 与 `sqlcommon.TranslateError`；`ListRoles` 补 `int64` offset 防溢出与空/越界短路、UTC 零时间戳规范。
  - `rolesvc.Create` 返回规范化 `roledto.Detail`（`POST /api/role` 返回去重排序后的 `permission_codes`）。
- **A02（后端 P1：校验/去冗余、proto 指针返回、死代码清理与全量单测）**：
  - `rolesvc`：`name`/`description` 改 `utf8.RuneCountInString` 并拒控制字符（`name` 拒全部 `unicode.IsControl`，`description` 拒除 `\n`/`\r`/`\t` 外的控制字符）；消除 `UpdateById` 多余 `RoleById` 与未变更 `code`/`name` 查重、`CreateRole` 多余 `DELETE` 及 `setRolePermissions` 批量解析权限（免 N+1）；删除死字段 `roledto.SaveInput.Role`；映射 `ErrDuplicate`→`KindConflict`、`ErrNotFound`→`KindNotFound`、`ErrReferenced`→`KindValidation`、`ErrMissingReference`→`KindNotFound`。
  - `handler/role/{handler.go,mapper.go}`：Mapper/Handler 改返 `*rolev1.*Resp` 指针去 `DoNotCopy`/`transport.Ptrs`；夹紧 `clampInt32`、trim `role_id`；删除未用 `Handler.logger` 及 `ListRoles`/`ListPermissions` 重复日志与错误误包（保留 `New(_ *slog.Logger, ...)` 签名）。
  - 测试：`rolerepo/repository_test.go` 与 `service_integration_test.go` 补 `SetMaxOpenConns(1)` + `PRAGMA foreign_keys = ON`；新建 `internal/api/http/handler/role/handler_test.go`（覆盖全部 6 端点）；扩展 `rolerepo`/`rolesvc`/`userrepo` 单测覆盖管理员锁死、自降权、事务回滚、分页溢出与并发错误映射。
- **A03（前端 P0：路由响应、API 编码/取消、全量守卫、受控弹窗与权限懒加载）**：
  - `RoleDetail.vue` 监听 `() => props.id`（`immediate: true`）切角色关全弹窗、清错并重载；`roleApi` 补 `encodeURIComponent(id)` 与可选尾参 `signal?: AbortSignal`（未传不附带 `signal` 键，100% 兼容 `UserRolesDialog.vue` 与 `UserDetail.test.ts`）。
  - `RolePage.vue` / `RoleDetail.vue` 脱离 `useStatusAsync` 补递增序号/`AbortSignal`/卸载/`operating` 重入守卫，禁用操作中按钮；`RolePage` 拆 `appliedSearch`、错态补 `role="alert"`+重试去重复 toast、非成功/空态隐藏 `<ListPagination>`、补 `goPage` 边界与末页删唯一项页码回退；`RoleDetail` 与 `RolePermissionsCard` 补内联加载/错误/重试态不闪 `common.noData`。
  - 独立 `RolePermissionsDialog.vue` 在打开时懒加载权限列表（含加载/错态重试，加载中或出错时 `:confirm-disabled="true"` 禁止误提交清空权限）；全部弹窗改受控 `:open`+`@update:open` Busy 禁关与关窗清错、输入补 `:disabled="operating"`。
  - 将 `authStore.fetchUser()` 移入独立 `try/catch` 避免刷新失败掩盖已成功写操作或阻断删后跳转；直接消费 `roleApi.update` 返回体更新列表行（无搜索时）或详情状态免多余回查，删/新建跳转 `await router.push(...)`。
- **A04（前端 P1：共享抽离、a11y/i18n 收口与轻量零警告单测）**：
  - 抽离 `roleForm.ts`（`code` 正则 + 50、`name` 100、`description` 500）、`RoleFormDialog.vue`、`RolePermissionsDialog.vue`、`RoleDeleteDialog.vue`。
  - 补全 `type="button"`、`useId()`、`aria-describedby`/`aria-invalid`/`role="alert"`、`<colgroup>` 条件列数、具名路由跳转、`router` 命名规范、移除废弃 blur hack；清零硬编码中文（`角色工具栏`/`角色详情`）并在 `roleManagement.*` 补齐双语 key（保持 0 直接 `reka-ui` 引用）。
  - 新增 5 组轻量零警告单测：`api/role/role.test.ts`、`views/role/roleForm.test.ts`、`views/role/components/RolePermissionsCard.test.ts`、`views/role/RolePage.test.ts`、`views/role/RoleDetail.test.ts`。

## 3. 全量收口门禁（`T03` 独立复跑）

1. `task check`
2. `go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`
3. `cd web && corepack pnpm test --reporter=default --silent=false --no-color`（必须 0 warnings）
4. `git diff --check` 与硬编码中文/死符号零残留扫描
5. 更新 `docs/verification/20261217-role-entropy.md`、`docs/plan/20261217-role-entropy.md` 与任务文档状态为 `Accepted`，提交 `develop`（不推送）。
