# Plan: `user` 领域单点架构与代码熵减

- **ID**: `20261217-user-entropy`
- **Intent**: `docs/intent/20261217-user-entropy.md`
- **Status**: `Accepted`
- **Base**: `develop` @ `cbb8ca91`

## 1. 任务与写范围切分（严格互斥）

| Task | Owner | Conflua Task | 验收项 | 允许写范围 |
|---|---|---|---|---|
| `T01` | `@后端开发` | `0SJ7BX00C02ZM` | `A01`–`A03` | `sqlc.yaml`（仅 `user` 段）、`sql/query/user/`、`internal/gen/sqlc/user/`、`internal/model/user.go`、`internal/repository/user.go`、`internal/repository/impl/sqlc/user/`、`internal/application/user/`、`internal/application/project/usecase/service.go`（仅 `RemoveUserFromAllProjects` 防孤立守卫及对应单测）、`internal/api/http/handler/user/`、`internal/api/http/middleware/{logging.go,logging_test.go}`、`docs/task/20261217-user-entropy/T01-backend-user-entropy.md` |
| `T02` | `@前端开发` | `0SJ7BX0KC01NS` | `A04`–`A05` | `web/src/api/user/`、`web/src/views/user/`、`web/src/i18n/locales/{zh-CN,en-US}.ts`（仅 `userManagement.*` 段）、`docs/task/20261217-user-entropy/T02-frontend-user-entropy.md` |
| `T03` | `@产品` | `0SJ7C58WC02FJ` | 跨端审查、全量门禁与提交 | `docs/plan/20261217-user-entropy.md`、`docs/task/20261217-user-entropy/T03-integration-review-verification.md`、`docs/verification/20261217-user-entropy.md` |

## 2. 验收项（Acceptance Criteria）

- **A01（安全防线：日志密码全脱敏、特权防提权/防锁死、删用户防项目孤立）**：
  - `internal/api/http/middleware/logging.go` 新增密码类 JSON 字段正则（`password|old_password|new_password|current_password`），全量脱敏为 `"******"`（不保留末尾 4 字符），并在 `logging_test.go` 验证。
  - `usersvc` 统一 `canManageUser(ctx, actor, target)`：无 `role:write` 的操作者禁止对拥有 `role:write` 的目标执行 `UpdateByActor`（含改邮箱/改密码/改状态/改用户名）、`SetStatusByActor` 与 `DeleteByActor`。
  - `SetRoles` 阻止操作者移除自身 `user:write`/`role:write`；`SetRoles`/`SetStatusByActor`/`UpdateByActor`/`DeleteByActor` 通过 `CountEnabledUsersWithPermission` 阻止禁用、删除或降权最后一名启用态 `role:write` 或 `user:write` 用户。
  - `projectsvc.RemoveUserFromAllProjects` 先校验目标用户不是任一项目的唯一成员（否则返回 `apperror.KindConflict`）；`usersvc.DeleteByActor` 在删角色/删用户前先调用 `RemoveUserFromAllProjects`。
- **A02（仓储事务原子性、`:execrows`、错误翻译与分页防溢出）**：
  - `sql/query/user/user.sql`：新增 `CountEnabledUsersWithPermission :one`；`UpdateUser`/`SetUserStatus`/`MarkUserLoggedIn`/`DeleteUser`/`TouchUserUpdatedAt` 改为 `:execrows`；`sqlc.yaml` 仅 `user` 段启用 `omit_unused_structs: true` 并重跑 `task sqlc`。
  - `userrepo`：`SetUserRoles` 包裹 `tx.RunInTx` 且 `TouchUserUpdatedAt` 0 行返 `repository.ErrNotFound` 回滚；写路径统一翻译唯一/主键冲突→`repository.ErrDuplicate`、外键冲突→`repository.ErrMissingReference`、0 行→`repository.ErrNotFound`；`ListUsers` 防 `int32` offset 溢出并短路 `total == 0 || offset >= total`；确保 UTC 时间戳。
  - `usersvc`：映射 `ErrDuplicate`→`KindConflict`、`ErrMissingReference`→`KindNotFound`、`ErrNotFound`→`KindNotFound`；`username` 用 `utf8.RuneCountInString` 并拒控制字符、拒纯空白密码、校验邮箱/状态先于 `bcrypt` 哈希。
- **A03（去冗余查库、proto 指针返回、死代码清理与测试补齐）**：
  - `usersvc.Detail` 移除多余 `UserPermissions` 查库（由 `permissionsByRoleId` 派生有序去重权限）；`handler/user` `CreateUser` 直接返回 `userDetailResponse(userdto.Detail{User: user})`（省去 3 次写后回查）；Mapper/Handler 改返回 `*userv1.*Resp` 指针消除 `DoNotCopy` 与 `transport.Ptrs`；清理 `ListUsers` 冗余 `h.logger.Error` 与误包（保留 `New` 签名）及安全转换 `page`。
  - 删除 `internal/model/user.go` 零引用的 `UserRole` / `RolePermission`。
  - 补齐 `PRAGMA foreign_keys = ON` 与全量单测：`handler/user/handler_test.go`（覆盖全部 8 端点）、`usersvc/service_test.go`、`usersvc/service_integration_test.go`、`userrepo/repository_test.go`、`project/usecase/service_test.go`、`middleware/logging_test.go`。
- **A04（前端 P0 路由响应、异步守卫、校验对齐、权限/受控 Tabs 与弹窗保护）**：
  - `UserDetail.vue` 监听 `props.id` 切换时关闭弹窗/清错并重载；`UserPage`/`UserDetail` 全量补齐递增序号/`AbortSignal`/卸载/`operating` 重入守卫；`UserPage` 拆分 `searchText` 与 `appliedSearch` 并禁用操作中行/头按钮。
  - 邮箱上限统一为 255；密码校验统一为 `6..36`（不 `.trim()`，拒纯空白）；`UserDetail.vue` `canAssignRoles` 改为 `USER_WRITE && ROLE_READ && ROLE_WRITE`。
  - `UserRolesCard.vue` `TabsRoot` 改为受控 `v-model` 与 `user?.role_items` 同步，正确处理加载/错误态不闪 `暂无数据`。
  - `UserDetail` 补内联错态与重试按钮；`UserPage` 错误态补 `role="alert"` 与重试且去重 toast，仅在 `loadStatus === 'success' && users.length > 0` 展示 `<ListPagination>`；`UserRolesDialog` 改为打开时懒加载角色选项并提供加载/错误/重试态。
  - `userApi` 全量 `/:id` 路径段补 `encodeURIComponent` 与可选 `signal?: AbortSignal`（100% 兼容 `ProjectMembersCard.vue`）；全部弹窗改 `:open` + `@update:open` Busy 禁关与输入禁用；消费 `update`/`updateRoles` 返回体免重复 `fetchUser`，隔离 `authStore.fetchUser()` 刷新异常；删/新建跳转 `await router.push(...)`。
- **A05（前端 P1 抽离共享弹窗/表单、a11y/i18n 清理与轻量零警告单测）**：
  - 抽离 `userForm.ts`、`UserFormDialog.vue`、`UserRolesDialog.vue`、`UserConfirmDialog.vue` 供 `UserPage` 与 `UserDetail` 共享。
  - 补全 `type="button"`、全字段 `aria-describedby`/`aria-invalid`/`role="alert"`/作用域 ID、`ToolbarRoot`；清理硬编码中文（`用户工具栏`/`用户详情`）与死键（`userManagement.passwordHint`/`permissions`，保留跨域复用键）；本地化状态文本与确认弹窗插值；修复 `<colgroup>` 列数与 `goPage` 边界，移除 obsolete blur hack。
  - 新增 5 组轻量零警告单测：`api/user/user.test.ts`、`views/user/userForm.test.ts`、`views/user/components/UserRolesCard.test.ts`、`views/user/UserPage.test.ts`、`views/user/UserDetail.test.ts`。

## 3. 全量收口门禁（`T03` 独立复跑）

1. `task check`
2. `go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`
3. `cd web && corepack pnpm test --reporter=default --silent=false --no-color`（必须 0 warnings）
4. `git diff --check` 与死符号零残留扫描
5. 更新 `docs/verification/20261217-user-entropy.md`、`docs/plan/20261217-user-entropy.md` 与任务文档状态为 `Accepted`，提交 `develop`（不推送）。
