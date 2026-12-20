# Verification: `role` 领域单点架构与代码熵减

- **ID**: `20261217-role-entropy`
- **Status**: `Accepted`
- **Base**: `develop` @ `e835b505`
- **Plan**: `docs/plan/20261217-role-entropy.md`
- **Verified By**: `@产品`（Lead）
- **Date**: `2026-12-17`

## 1. 验收项核验结论

| 验收项 | 归属 | 结论 | 关键证据 |
|---|---|---|---|
| `A01` | `T01` (`@后端开发`) | `Accepted` | `repository.UserRoleReader`（不改 `UserStore`）+ `sql/query/user/user.sql` + `userrepo` 新增 4 个跨方言只读查询；`rolesvc.UpdateByActor` 接入操作者上下文拦截自降权（400）与最后一名启用态管理员锁死（409）；`Create` 返回规范化 `roledto.Detail`；`role.sql` `UpdateRole`/`DeleteRole` 改 `:execrows` + 批量 `PermissionsByCodes`、`sqlc.yaml` 仅 `role` 段启用 `omit_unused_structs: true`（`models.go` 精简 654 行）；`rolerepo` 全量写包裹 `tx.RunInTx`（`DeleteRole` 先删 `role` 防被引用误清再删 `role_permission` 防 MySQL 孤儿）、补齐 `ErrDuplicate`/`ErrNotFound`/`ErrReferenced`/`ErrMissingReference` 与 `ListRoles` `int64` offset 防溢出短路。 |
| `A02` | `T01` (`@后端开发`) | `Accepted` | `rolesvc` `name`/`description` 改 rune 计长并拒控制字符，消除 `Update` 多余查库与 `Create` 多余 `DELETE`，删除死字段 `roledto.SaveInput.Role`；Mapper/Handler 改返 `*rolev1.*Resp` 指针去 `DoNotCopy`/`transport.Ptrs`、`clampInt32`、trim `role_id`、删未用 `Handler.logger`（保留 `New` 签名）；测试补 `SetMaxOpenConns(1)` 与 `PRAGMA foreign_keys = ON`，新建全仓最后一个 0 单测 Handler 测试 `handler/role/handler_test.go`（6 端点）并补齐 `rolerepo`/`rolesvc`/`userrepo` 单测。 |
| `A03` | `T02` (`@前端开发`) | `Accepted` | `roleApi` 补 `encodeURIComponent(id)` 与可选尾参 `signal`（未传省略 `signal` 键，100% 兼容 `UserRolesDialog.vue` 与 `UserDetail.test.ts`）；`RoleDetail` 响应 `props.id` 切换关弹窗/清错并重载；`Page`/`Detail` 脱离 `useStatusAsync` 补序号/`AbortSignal`/卸载/`operating` 守卫、拆 `appliedSearch`、错态重试去重复 toast、非成功/空态隐藏 `<ListPagination>`、`goPage` 边界与末页删唯一项页码回退、`RolePermissionsCard` 补 `loading`/`error` 态；`RolePermissionsDialog` 打开懒加载权限并禁空/错态提交；全弹窗受控 Busy 禁关；隔离 `authStore.fetchUser()` 异常与直接消费 `update` 返回体免重拉。 |
| `A04` | `T02` (`@前端开发`) | `Accepted` | 抽离 `roleForm.ts`、`RoleFormDialog.vue`、`RolePermissionsDialog.vue`、`RoleDeleteDialog.vue`；补 `type="button"`、`aria-hidden="true"`、`useId()` a11y、`<colgroup>` 条件列数、具名路由、`router` 命名规范、删旧 blur hack；清零硬编码中文与 0 直接 `reka-ui` 引用；新增 5 组轻量零警告单测。 |

## 2. 边界与残留扫描

- **禁区核验**：未触碰 `sql/migration/*`、`sql/schema/*`、`proto/*`、`web/src/gen/*`、`web/src/components/ui/*`、`web/src/router/*`、`web/src/views/user/*` 及 `D:/SourceCodes/mywork/pomelo-orbit-1216`。
- **残留扫描**：
  - `rg -n "[\u4e00-\u9fff]" web/src/api/role/ web/src/views/role/ --glob "!*.test.ts"`：0 命中。
  - `rg -n "reka-ui" web/src/views/role/`：0 命中。

## 3. 独立全量门禁复跑结果

1. `task check`：**PASS**（1m53s — `vue-tsc --noEmit`、`eslint src --cache`、`prettier --check`、`golangci-lint run`: `0 issues.`）
2. `go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`：**PASS**（1m4s — 全部包通过，含 `handler/role` 1.148s、`rolerepo` 0.829s、`userrepo` 0.653s、`database` 4.658s、`e2e` 1.318s；全仓 21/21 HTTP Handler 与 18/18 SQLC 仓储均已具备通过单测）
3. `cd web && corepack pnpm test --reporter=default --silent=false --no-color`：**PASS**（14.29s — `Test Files 143 passed (143)`、`Tests 483 passed (483)`，**0 warnings**）
4. `git diff --check`：**PASS**（提交前复验 exit 0）

## 4. 建议提交信息

```text
refactor(role): harden RBAC admin-lockout guards, tx atomicity, handler tests, and role views

- Add actor-aware UpdateByActor with self-demotion (400) and last-enabled-admin lockout (409) checks via UserRoleReader, return normalized permission_codes from Create, wrap CreateRole/UpdateRole/DeleteRole in tx.RunInTx (cleaning role_permission on delete without wiping assigned roles), switch to :execrows with ErrDuplicate/ErrReferenced/ErrMissingReference mapping, batch PermissionsByCodes, guard ListRoles int32 offset overflow, and enable omit_unused_structs for role sqlc
- Validate role name/description rune lengths and control characters, remove redundant lookups and dead SaveInput.Role/logger, return proto pointers with clampInt32, enable PRAGMA foreign_keys in tests, and add full 6-endpoint handler/role tests (100% HTTP handler test coverage across repo)
- Watch props.id in RoleDetail, encode roleApi paths with optional AbortSignal, guard async/re-entrancy/appliedSearch/retry/empty pagination/last-page delete fallback across RolePage and RoleDetail, add loading/error states to RolePermissionsCard, lazy-load permissions with confirm-disabled guard, isolate authStore.fetchUser failures, and consume update responses directly
- Extract shared roleForm and form/permissions/delete dialogs, remove hardcoded Chinese and legacy hacks, fix a11y/button types, and add 5 lightweight zero-warning unit test suites
```
