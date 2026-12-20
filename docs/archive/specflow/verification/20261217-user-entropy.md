# Verification: `user` 领域单点架构与代码熵减

- **ID**: `20261217-user-entropy`
- **Status**: `Accepted`
- **Base**: `develop` @ `cbb8ca91`
- **Plan**: `docs/plan/20261217-user-entropy.md`
- **Verified By**: `@产品`（Lead）
- **Date**: `2026-12-17`

## 1. 验收项核验结论

| 验收项 | 归属 | 结论 | 关键证据 |
|---|---|---|---|
| `A01` | `T01` (`@后端开发`) | `Accepted` | `middleware/logging.go` 新增 `passwordJSONField` 对 `password|old_password|new_password|current_password` 全量脱敏为 `"******"`（不留末尾 4 字符）并补 `logging_test.go`；`usersvc` 统一 `canManageUser` 拦截无 `role:write` 操作者改/禁/删 `role:write` 目标、`SetRoles` 拦截自降权、全写入口通过 `CountEnabledUsersWithPermission` 拦截最后一名启用态 `role:write`/`user:write` 锁定；`projectsvc.RemoveUserFromAllProjects` 拦截项目唯一成员并由 `DeleteByActor` 前置调用。 |
| `A02` | `T01` (`@后端开发`) | `Accepted` | `user.sql` 新增 `CountEnabledUsersWithPermission :one`、5 条写 SQL 改 `:execrows`、`sqlc.yaml` 仅 `user` 段启用 `omit_unused_structs: true`（`models.go` 精简 663 行）；`userrepo` `SetUserRoles` 包 `tx.RunInTx` 且 `Touch` 0 行返 `ErrNotFound` 回滚，补齐 `ErrDuplicate`/`ErrMissingReference`/`ErrNotFound` 翻译、`ListUsers` 防 `int32` offset 溢出短路与 UTC 零时间戳保护；`usersvc` 映射仓储错误、`username` 用 `utf8.RuneCountInString` 并拒控制字符、拒纯空白密码、校验先于 `bcrypt`。 |
| `A03` | `T01` (`@后端开发`) | `Accepted` | `usersvc.Detail` 移除多余 `UserPermissions` 查库；`handler/user` `CreateUser` 直返响应省 3 次回查，Mapper/Handler 改返 `*userv1.*Resp` 指针消除 `DoNotCopy` 与 `transport.Ptrs`，清理 `ListUsers` 冗余 `h.logger.Error` 与未使用 `Handler.logger`（保留 `New` 签名）并安全转换 `int32`；删除 `model.UserRole`/`model.RolePermission`；测试补 `PRAGMA foreign_keys = ON` 并补齐 `handler/user/handler_test.go`（8 端点）、`usersvc`、`userrepo`、`projectsvc` 单测（主责验收期同步在 `internal/api/http/security/authz_test.go` 补齐 `fakeAuthStore.CountEnabledUsersWithPermission` 桩方法）。 |
| `A04` | `T02` (`@前端开发`) | `Accepted` | `UserDetail.vue` 监听 `props.id` 切用户关弹窗/清错并重载；`UserPage`/`UserDetail` 全量补递增序号/`AbortSignal`/卸载/`operating` 守卫，`UserPage` 拆 `searchText`/`appliedSearch` 并禁用操作中按钮；邮箱上限统一 255、密码 6..36 不 trim 且拒纯空白；`canAssignRoles` 补 `PERMISSIONS.USER_WRITE`；`UserRolesCard` 改受控 `TabsRoot` `v-model` 与 `loading`/`error` 态；补详情与列表 `role="alert"` 错态重试、非成功/空态隐藏 `<ListPagination>`、懒加载角色选项；`userApi` 全量 `encodeURIComponent(id)` + 可选 `signal`；全弹窗 Busy 禁关与禁用输入；消费 `update`/`updateRoles` 返回体免重拉并隔离 `authStore.fetchUser()` 异常。 |
| `A05` | `T02` (`@前端开发`) | `Accepted` | 抽离 `userForm.ts`、`UserFormDialog.vue`、`UserRolesDialog.vue`、`UserConfirmDialog.vue`；补 `type="button"`、`useId()` 作用域 ID、`aria-describedby`/`aria-invalid`/`role="alert"`、`ToolbarRoot`；清零硬编码中文与 `userManagement.{passwordHint,permissions}` 死键（完整保留跨域复用键），本地化状态标签与确认插值；修复 `<colgroup>` 列数与 `goPage` 边界；新增 5 组轻量零警告单测。 |

## 2. 边界与残留扫描

- **禁区核验**：未触碰 `sql/migration/*`、`sql/schema/*`、`proto/*`、`web/src/gen/*`、`web/src/components/ui/*`、`web/src/router/*`、`web/src/views/project/*` 及 `D:/SourceCodes/mywork/pomelo-orbit-1216`。
- **残留扫描**：
  - `rg -n "\b(UserRole|RolePermission)\b" internal/model/ internal/application/ internal/repository/ internal/api/`：0 命中。
  - `rg -n "userManagement\.(passwordHint|permissions)\b" web/src/`：0 命中。
  - `rg -n "[\u4e00-\u9fff]" web/src/api/user/ web/src/views/user/ --glob "!*.test.ts"`：0 命中。

## 3. 独立全量门禁复跑结果

1. `task check`：**PASS**（1m53s — `vue-tsc --noEmit`、`eslint src --cache`、`prettier --check`、`golangci-lint run`: `0 issues.`）
2. `go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`：**PASS**（54s — 全部包通过，含 `handler/user` 0.261s、`middleware` 0.263s、`security` 0.220s、`userrepo` 0.665s、`database` 4.633s、`e2e` 2.224s）
3. `cd web && corepack pnpm test --reporter=default --silent=false --no-color`：**PASS**（12.31s — `Test Files 126 passed (126)`、`Tests 418 passed (418)`，**0 warnings**）
4. `git diff --check`：**PASS**（提交前复验 exit 0）

## 4. 建议提交信息

```text
refactor(user): harden password log redaction, RBAC/project-orphan guards, SQL/tx atomicity, and user views

- Fully redact password fields in HTTP request logs without revealing trailing characters, unify privilege-tier checks across update/status/delete, block self-demotion and last-enabled-admin lockout, and prevent deleting the last member of any project
- Wrap SetUserRoles in tx.RunInTx with :execrows rollback on missing users, translate duplicate/FK/not-found errors, guard ListUsers int32 offset overflow, enable omit_unused_structs for user sqlc, eliminate redundant Detail/CreateUser queries, return proto pointers, remove dead model structs, and add full handler/service/repo tests
- Watch props.id in UserDetail, guard async races/unmount/re-entrancy and split appliedSearch in UserPage, align email (255) and untrimmed password (6..36) validation, require user:write for role assignment, make UserRolesCard tabs controlled, lazy-load role options with retry, encode userApi paths with AbortSignal, and protect busy dialogs
- Extract shared userForm and form/roles/confirm dialogs, clean hardcoded Chinese and dead i18n keys, fix form a11y/type="button", and add 5 lightweight zero-warning unit test suites
```
