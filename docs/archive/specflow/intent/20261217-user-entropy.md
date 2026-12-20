# Intent: `user` 领域单点架构与代码熵减

- **ID**: `20261217-user-entropy`
- **Status**: `Accepted`
- **Base**: `develop` @ `cbb8ca91`（不新开分支，不擅自推送）
- **Owner**: `@产品`（Lead）
- **Participants**: `@后端开发`（`T01`）、`@前端开发`（`T02`）

## 1. 目标与背景

完成 Pomelo Orbit `user`（用户 CRUD、密码设置/重置、状态启停、角色分配、成员关联保护与前后端用户管理界面）的单点架构与代码熵减，根除明文密码日志泄露、提权/锁死与删用户致项目孤立隐患，修复前端表单校验漂移、路由切用户不重载、权限门禁错位与弹窗/异步竞态，并补齐前后端测试覆盖。

## 2. 问题清单（P0 / P1）

### 后端 P0
1. **P0-1（HTTP 请求日志明文记录密码）**：
   - `internal/api/http/middleware/logging.go` 未遮蔽 `password`/`old_password`/`new_password`/`current_password` 字段，开启 HTTP 日志时会在 `INFO` 日志明文记录用户密码；且 `maskPrivateKeyJSONLogBody` 保留末尾 4 字符不适用于密码脱敏，密码类字段必须全量脱敏为 `"******"`。
2. **P0-2（提权与管理员锁死漏洞）**：
   - `user/usecase/service.go` 仅在密码重置时校验“无 `role:write` 的操作者不可修改拥有 `role:write` 的目标”，允许 `user:write` 角色篡改管理员邮箱（结合 Google OAuth 邮箱绑定实现接管）或禁用/删除高权限管理员。
   - `SetRoles` 未阻止操作者自降权移除自身 `role:write`/`user:write`；`SetRoles`/`SetStatusByActor`/`UpdateByActor`/`DeleteByActor` 未阻止禁用、删除或降权系统中最后一名启用态 RBAC 管理员（`role:write` / `user:write`）。
3. **P0-3（删除用户导致项目孤立）**：
   - `DeleteByActor` 调用 `RemoveUserFromAllProjects` 未校验目标用户是否为某项目唯一成员，删除后该项目将永久无人可访问（违背 `projectsvc.RemoveMember` 不允许移除最后一名成员的不变量）。
4. **P0-4（仓储非原子多步写、缺失错误翻译与分页溢出）**：
   - `userrepo.SetUserRoles` 执行删旧角色 + 循环插入 + `TouchUserUpdatedAt` 未包 `tx.RunInTx`，且 5 条写 SQL 使用 `:exec` 忽略 0 行更新/删除，缺失唯一/主键/外键错误翻译导致并发冲突返回 500。
   - `ListUsers` 的 `int32((page - 1) * perPage)` 在大页码溢出为负数，且缺少 `total == 0 || offset >= total` 短路。

### 后端 P1
- **P1-1**：`sqlc.yaml` 为 `user` 段启用 `omit_unused_structs: true`（削减 682 行无关表结构）；消除 `Detail` 中多余 `UserPermissions` 查库与 `Handler.CreateUser` 写后多余 3 次回查；Handler/Mapper 改为返回 `*userv1.*Resp` 指针消除 protobuf 值拷贝与 `transport.Ptrs`，清理 `ListUsers` 重复 `h.logger.Error`（保留 `New` 签名）及错误误包。
- **P1-2**：`username` 改用 `utf8.RuneCountInString` 并拒控制字符、拒纯空白密码、校验邮箱/状态先于 `bcrypt` 哈希；删除 `internal/model/user.go` 中零引用的 `UserRole` / `RolePermission`；测试库补 `PRAGMA foreign_keys = ON` 并补齐 `handler/user`（目前 0 单测）、`usersvc`、`userrepo` 与 `middleware/logging` 单测。

### 前端 P0
1. **P0-5（路由切换不重载、异步竞态与提交前校验漂移）**：
   - `UserDetail.vue` 未监听 `props.id`，导航 `/user/a` → `/user/b` 滞留旧用户数据与弹窗。
   - `UserPage.vue` / `UserDetail.vue` 缺少递增请求序号、`AbortSignal`、卸载与 `operating` 重入守卫；`UserPage` 分页直接读取未提交的 `searchText`。
   - 邮箱 `maxlength="36"` 截断合法长邮箱（后端上限 255）；密码编辑允许 255 字符无上限校验且前后端对 `.trim()` 行为不一致（前端 `.trim()` 静默篡改密码）。
2. **P0-6（权限错位、受控 Tabs 失效、错误/重试/分页与弹窗 Busy 保护）**：
   - `UserDetail.vue` `canAssignRoles` 遗漏 `PERMISSIONS.USER_WRITE`（后端 `PUT /api/user/:id/role` 同时要求 `user:write` + `role:write`）。
   - `UserRolesCard.vue` 非受控 `TabsRoot :default-value` 在切用户或移除选中角色后内容空白，且缺加载/错误态闪现 `暂无数据`。
   - `UserDetail` 加载失败无错误态与重试，`UserPage` 错误态无 `role="alert"`/重试且多弹 toast、非成功/空态仍渲染 `<ListPagination>`；角色选项改为弹窗懒加载并支持加载/错态重试。
   - `userApi` 全路径段缺少 `encodeURIComponent` 与可选 `AbortSignal`；全部弹窗缺少 `:open` + `@update:open` Busy 禁关与提交态禁用输入；消费 `update`/`updateRoles` 返回体免重复 `fetchUser`，隔离 `authStore.fetchUser()` 刷新失败避免误报保存失败。

### 前端 P1
- **P1-3**：补齐 `type="button"`、全字段 `aria-describedby`/`aria-invalid`/`role="alert"` 与作用域 ID、`ToolbarRoot`；清零硬编码中文（`用户工具栏`/`用户详情`）与 `userManagement.*` 死键，本地化状态标签与确认弹窗插值；修复 `<colgroup>` 列数与 `goPage` 边界；抽离 `userForm.ts`、`UserFormDialog.vue`、`UserRolesDialog.vue`、`UserConfirmDialog.vue` 消除跨页重复并补齐轻量零警告单测（目前 0 单测）。

## 3. 控制边界与不可破坏不变量

- **禁止修改**：`sql/migration/*`、`sql/schema/*`、`proto/*`、`web/src/gen/*`、`web/src/components/ui/*`、`web/src/router/*`、其他域非授权文件及 `D:/SourceCodes/mywork/pomelo-orbit-1216`。
- **保持契约不变**：
  - 全部 8 条 `/api/user` 路由、权限与 `MutatingUnitOfWork` 覆盖不变；保留密码长度 `6..36` 字节规则、状态 `"enabled"`/`"disabled"`、删用户保留 `login_history` 审计记录、种子管理员账户不变量。
  - 保留 `internal/model/user.go` 中跨域共享模型（`User`/`Role`/`Permission`/`LoginHistory`/`MCPAccessToken`）与 `repository.UserStore`/`UserRoleReader` 既有方法签名向后兼容。
  - 保留 `userApi` 全部 8 个方法签名与返回体对 `ProjectMembersCard.vue`、`ProjectDetail.test.ts` 的 100% 兼容，以及跨域复用的 `userManagement.{basicInfo,username,email,authSource,lastLoginAt}` 与 `user.*` i18n 键。
