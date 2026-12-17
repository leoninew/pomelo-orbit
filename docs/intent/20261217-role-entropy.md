# Intent: `role` 领域单点架构与代码熵减

- **ID**: `20261217-role-entropy`
- **Status**: `Accepted`
- **Base**: `develop` @ `e835b505`（不新开分支，不擅自推送）
- **Owner**: `@产品`（Lead）
- **Participants**: `@后端开发`（`T01`）、`@前端开发`（`T02`）

## 1. 目标与背景

完成 Pomelo Orbit `role`（RBAC 角色 CRUD、权限分配、防管理员锁死与自降权、MySQL 事务级联清理及前后端角色管理页面）的单点架构与代码熵减，关闭通过编辑角色权限绕过 `usersvc` 锁死全部管理员的 P0 安全漏洞，补齐全仓最后一块零单测 HTTP Handler（`handler/role`），消除前端路由不重载、弹窗 Busy 逃逸与权限编辑器空提交缺陷。

## 2. 问题清单（P0 / P1）

### 后端 P0
1. **P0-1（`UpdateRole` 绕过管理员锁死与自降权防线）**：
   - `PUT /api/role/:role_id` 未传入操作者上下文且未检查被移除的 `role:write`/`user:write` 权限，调用方可通过清空 `admin` 角色权限一次性锁死全系统 RBAC 管理或自我降权。
2. **P0-2（仓储非原子多步写、MySQL 孤儿 `role_permission` 泄露与 `:exec` 静默无操作）**：
   - `CreateRole`/`UpdateRole`/`DeleteRole` 未包裹 `tx.RunInTx`，`DeleteRole` 未清理 `role_permission`（MySQL 迁移 `000015` 无外键级联），且 `UpdateRole`/`DeleteRole` 用 `:exec` 忽略 0 行更新/删除。
3. **P0-3（缺失仓储/用例写错误翻译、分页 `int32` 溢出与 `CreateRole` 返回未规范化权限）**：
   - `rolerepo` 未翻译唯一/SQLite `PRIMARYKEY`→`ErrDuplicate`、外键冲突→`ErrReferenced`、缺失权限→`ErrMissingReference`；`ListRoles` `int32((page-1)*perPage)` 存在溢出风险且未短路、`handler` 未夹紧 `int32`；`POST /api/role` 直接回显原始未 trim/排序的 `req.PermissionCodes`。

### 后端 P1
- **P1-1**：`sqlc.yaml` 为 `role` 启用 `omit_unused_structs: true`（削减 682 行死结构体）；Mapper/Handler 改返 `*rolev1.*Resp` 指针去 `DoNotCopy`/`transport.Ptrs`；清理 `ListRoles`/`ListPermissions` 重复 `h.logger.Error` 与误包（保留 `New` 签名）；删除死字段 `roledto.SaveInput.Role`。
- **P1-2**：`name`/`description` 改用 `utf8.RuneCountInString` 并拒控制字符；消除 `UpdateById` 3 次 `RoleById`、`CreateRole` 多余 `DELETE`、未变更 `code`/`name` 的冗余查重及 `setRolePermissions` N+1 查权限；测试补 `SetMaxOpenConns(1)` 与 `PRAGMA foreign_keys = ON`，新建 `handler/role/handler_test.go`（6 端点）并补齐 `rolerepo`/`rolesvc` 单测。

### 前端 P0
1. **P0-4（`RoleDetail.vue` 路由不响应与全量异步/重入/取消守卫缺失）**：
   - `RoleDetail.vue` 仅在 `onMounted` 加载，切换 `/role/a` → `/role/b` 滞留旧角色与旧弹窗；`RolePage`/`RoleDetail` 缺序号/`AbortSignal`/卸载/`operating` 重入守卫；`roleApi` 未 `encodeURIComponent(id)` 且缺可选 `signal`。
2. **P0-5（错态/加载态/空态/分页/权限编辑器与弹窗 Busy 保护缺陷）**：
   - `RoleDetail`/`RolePermissionsCard`/`RolePage` 缺内联 `role="alert"` 错态与重试按钮，`<ListPagination>` 在加载/错误/空态仍可见；`RolePage` 翻页耦合实时 `searchText` 且 `goPage` 无边界。
   - 权限编辑弹窗未懒加载且在加载中/失败时未禁用确定按钮（允许误提交清空权限）。
   - 全部弹窗用原始 `v-model:open` 缺 Busy 禁关与关窗清错；`authStore.fetchUser()` 放在保存/删除同一 `try` 块导致刷新失败掩盖已成功写操作或阻断删后跳转。

### 前端 P1
- **P1-3**：直接消费 `roleApi.update` 返回体免冗余回查、`RolePage` 删末页唯一项回退页码；抽离 `roleForm.ts`、`RoleFormDialog.vue`、`RolePermissionsDialog.vue`、`RoleDeleteDialog.vue` 消除重复；补齐 `type="button"`、`useId()` a11y、前端最大长度校验（`code<=50`/`name<=100`/`description<=500`）、清零硬编码中文（`角色工具栏`/`角色详情`）、修复 `<colgroup>` 列数与具名路由、移除旧 blur hack 与 `$router` 命名；新增 5 组轻量零警告单测（目前 0 单测）。

## 3. 控制边界与不可破坏不变量

- **禁止修改**：`sql/migration/*`、`sql/schema/*`、`proto/*`、`web/src/gen/*`、`web/src/components/ui/*`、`web/src/router/*`、`web/src/views/user/*` 及 `D:/SourceCodes/mywork/pomelo-orbit-1216`。
- **保持契约不变**：
  - 全部 6 条 `/api/role` 路由、权限（`role:read`/`role:write`）、状态码（含已分配角色拒删 `400 KindValidation`）与 `MutatingUnitOfWork` 覆盖不变；保持 `repository.RoleStore` 既有方法签名向后兼容（新增查询放在 `repository.UserRoleReader`）。
  - 保留 `roleApi` 全部 6 个方法与返回体对 `UserRolesDialog.vue` 和 `UserDetail.test.ts` 的 100% 兼容（未传 `signal` 时不在 Axios config 中附带 `signal` 键）；保持 0 直接 `reka-ui` 引用与 12px 字体规范。
