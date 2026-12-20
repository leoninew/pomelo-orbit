# Plan: `task` / `queue` 后端与 `home` / `layout` 前端壳层熵减（2026-12-17）

- **状态**: Accepted
- **关联意图**: [20261217-task-shell-entropy.md](../intent/20261217-task-shell-entropy.md)
- **协作分工（写范围严格隔离）**:
  - **T01（`@后端开发`，任务 `0SJ8JAEA401V4`）**: 移除未鉴权遗留 `/api/background/*` HTTP 层与 `task.proto`（重跑 `task proto`）、`sql/query/task/task.sql` + `sqlc.yaml`（重跑 `task sqlc`）、`taskrepo`、`queue/{task,dispatch,worker}`、`config`/`bootstrap/runtime` 及后端全层单测。
  - **T02（`@前端开发`，任务 `0SJ8JAF0C02Y1`）**: 4 个 API `list` 方法可选 `signal` 扩展、`Home.vue`、`App.vue`、`AppTopBar.vue`、`AppUserMenu.vue`、`passwordChangeForm.ts`、`AppVerticalNav.vue`、`router/index.ts`、`navigation.ts`、i18n 清理与 4 组零警告轻量单测。
  - **T03（`@产品`，验收与门禁收口）**: 审查真实 diff、独立复跑 4 项全量门禁、落盘验证报告并按单域提交回归 `develop`。

## 后端任务项（A01–A03）

### A01（P0 安全移除 `/api/background/*` + Worker 崩溃与停机持久化加固）
1. **彻底移除未鉴权且零调用的 `/api/background/*` HTTP 入口与废弃 `task.proto`**：
   - 删除 `internal/api/http/routes/task.go`、`internal/api/http/handler/task/`（全目录）、`proto/orbit/v1/task/task.proto`、`internal/gen/proto/orbit/v1/task/`、`web/src/gen/proto/orbit/v1/task/`（运行 `task proto` 确认生成物干净）。
   - 从 `internal/api/http/routes/routes.go`（`Dependencies.TaskService`、`r.registerTask(engine)`）与 `internal/bootstrap/http.go`（`applicationServices.TaskService`、`routes.Dependencies.TaskService`）移除不再对外暴露的路由接线（`newApplicationServices` 内部继续构造 `taskService` 供 `PipelineRunDispatcher` 与 `DeploymentDispatcher` 使用）。
   - 删除未使用的死常量 `internal/common/constant/status.go:TaskCanceled`（全仓核查零引用后删除）。
   - 在 `internal/api/http/routes/` 补充测试确认 `/api/background/task` 不再暴露（返回 404）。
2. **Worker panic 恢复、停机断连持久化与配置守卫（`internal/queue/worker/worker.go`）**：
   - 新增 `executeHandler` 使用 `defer recover()` 捕获任意 handler panic，记录 panic 值与 `debug.Stack()` 至 `logger.Error` 并返回错误，避免崩溃进程或泄漏 worker slot。
   - `Complete` / `Fail` 改用 `context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)` 持久化终态，确保优雅停机时已完成/失败的在途任务不会卡死 `running`。
   - `Worker.Run` 校验 `repo == nil`、`router == nil`、`pollInterval <= 0`、`leaseDuration <= 0`（返回错误），`worker.New` 在 `logger == nil` 时默认 `slog.Default()`；`runSlot` 在 `ctx.Err() != nil` 时直接退出并静默取消日志。
   - `internal/bootstrap/runtime.go`：`httpServer.Shutdown` 改用有界超时（如 `15 * time.Second`）防止停机无限挂起。

### A02（P0 租约栅栏、有界重领与过期收割 + SQLC/仓储/配置加固）
1. **租约栅栏与有界重领（`sql/query/task/task.sql`、`sqlc.yaml`、`internal/repository/impl/sqlc/task/repository.go`）**：
   - `sqlc.yaml` 仅在 `task` 段新增 `omit_unused_structs: true`。
   - `sql/query/task/task.sql`：
     - `CompleteTask` 与 `FailTask` 改为 `:execrows`，`WHERE` 增加 `AND locked_by = sqlc.arg(locked_by) AND attempts = sqlc.arg(attempts)` 租约栅栏。
     - `TaskToClaim` 与 `ClaimTask` 约束过期重领条件：`status = pending`（且 `attempts < max_attempts`）或 `status = running AND locked_at IS NOT NULL AND locked_at < lock_cutoff AND attempts <= max_attempts`（保留 `max_attempts == 1` 时最多 1 次中断恢复投递给 `pipeline_run` `Attempt == 2` 清理锁，杜绝无限循环）。
     - 新增 `FailExpiredTasks :execrows`：将 `status = running AND locked_at IS NOT NULL AND locked_at < lock_cutoff AND attempts > max_attempts` 且节点匹配（`target_node_id = '' OR target_node_id = node_id`）的毒丸任务收割为 `failed`。
   - 运行 `task sqlc` 刷新 `internal/gen/sqlc/task/`（大幅精简 `models.go`）。
   - `taskrepo.Repository`：
     - 补编译期断言 `var _ tasksvc.Repository = Repository{}` 与 `var _ worker.Repository = Repository{}`。
     - `ClaimNext` 先收割超限过期毒丸任务，在 `tx.RunInTx` 内完成 `TaskToClaim` + `ClaimTask`（乐观锁 `rows == 0` 最多重试 3 次）+ 事务内 `FindTaskById` 回读；`Complete`/`Fail` 接收 `(ctx, id, lockedBy, attempts, ...)` 并在 `affected == 0` 时返回 `repository.ErrStateConflict`；`Fail` 对 `error_message` 做 UTF-8 安全 16 KiB 截断。
     - `Enqueue` 翻译唯一/主键冲突为 `repository.ErrDuplicate`；`FindById` 走 `sqlcommon.TranslateError` 返回 `repository.ErrNotFound`。
2. **`tasksvc` / `dispatch` / `worker handler` / `config` 收口**：
   - `queue/task/service.go`：`Create` 校验 `len(input.Id) <= 26`、映射 `ErrDuplicate -> KindConflict`、构造返回内存对象省去 `Create` 后多余 `FindById` 回查；`FindById` 校验非空 `id` 并映射 `ErrNotFound -> KindNotFound`。
   - `queue/worker/handler/{deployment,pipeline_run}/handler.go`：复用 `dispatch` 共享 payload 结构并 `strings.TrimSpace` 校验必填 ID。
   - `internal/config/config.go`：`Config.Validate()` 新增 `c.Worker.LeaseDuration <= c.Deployment.ExecutionTimeout` 校验（并补 `validation_test.go`）。

### A03（全层单测补齐）
- 扩展 `taskrepo/repository_test.go`（过期重领 vs 活跃租约保护、超限毒丸收割、`Complete`/`Fail` 租约栅栏与 `ErrStateConflict`、`FindById` `ErrNotFound`、`Enqueue` `ErrDuplicate`、`error_message` 截断、FIFO）。
- 扩展 `queue/task/service_test.go`、`queue/worker/worker_test.go`（`Worker.Run` 校验与优雅停机、panic 恢复、已取消 ctx 持久化、未注册类型、租约丢失日志）、`queue/worker/handler/{deployment,pipeline_run}/handler_test.go`、`routes/`（确认 `/api/background/task` 404）。

## 前端任务项（A04–A05）

### A04（P0 `Home.vue`、`AppUserMenu.vue`、`AppTopBar.vue` 与 `router/index.ts` 修复）
1. **跨领域 API 可选 `signal`（兼容零破坏）**：
   - 为 `repositoryApi.list`、`applicationApi.list`、`deploymentApi.list`、`projectApi.list` 及 `projectStore.fetchProjects(signal?)` 增加可选 `signal?: AbortSignal`（未传时严格省略 Axios config 中的 `signal` 键，确保既有全部单测零破坏）。
2. **`Home.vue` 竞态、降级与本地化修复**：
   - 脱离 `useStatusAsync()`，改为 `active` + `loadSeq` + `AbortController` + `onBeforeUnmount` 清理。
   - 按需 `authStore.fetchUser(signal)`（仅当 `!authStore.user`）；引导项目后监听 `() => projectStore.activeProjectId` 避免首次挂载双拉并在切项目前调用 `resetOverview()`。
   - 拆分 CI（`buildsStatus`/`buildsError`）与 CD（`deploysStatus`/`deploysError`）采用 `Promise.allSettled` 独立降级，错误态补 `<button type="button">` 重试按钮（`common.retry`），移除重复/硬编码中文 toast 与 `:aria-label`，改用稳定 `card.key`、`type="button"` / `encodeURIComponent` 跳转、`<AppEmptyState :message="t('home.noBuilds' | 'home.noDeploys')" />`，装饰图标/插图补 `aria-hidden="true"` / `alt=""`。
3. **`AppUserMenu.vue` 修改密码弹窗加固**：
   - 抽离纯校验模块 `web/src/components/layout/passwordChangeForm.ts`：严格对齐后端规则（`old_password` 非空、`new_password` 非空且非纯空白、长度 `6..36` 且不 `.trim()`、`confirm_password` 必填且一致）。
   - `<AppDialog :open="isPasswordDialogOpen" @update:open="handlePasswordDialogOpenChange">` 阻止 `passwordLoading` 时关闭、任何关闭（含 Esc/遮罩）均清表单与错误；改 `<form novalidate @submit.prevent="handleChangePassword">` 支持 Enter 提交；用 `useId()` 关联 `label`/`input`/`error`（`:aria-invalid`/`:aria-describedby`/`role="alert"`、`:disabled="passwordLoading"`、`:clearable="false"`、`autocomplete`、按字段清错）；替换 `useStatusAsync` 为显式 `passwordLoading` + `AbortController` + `onBeforeUnmount` 中止并清密；`handleLogout` 补防重入 `loggingOut` 并保持清理 `projectStore`/`projectInitializationStore` 顺序。
4. **`AppTopBar.vue` & `router/index.ts` 修复**：
   - `AppTopBar.vue`：项目下拉菜单改 `@update:open="(open) => { if (open) void handleProjectMenuOpen(); }"` 支持键盘打开懒加载；补 `active` 卸载守卫、加载失败内联错误 + 重试按钮、切换防重入 `switchingProject`、去硬编码中文 fallback、主题按钮补 `:title`、装饰图标/Logo 补 `aria-hidden="true"`/`alt=""`。
   - `router/index.ts` & `i18n/index.ts`：将 `'首页'`/`'登录'`/`'Google 登录'`/`'无权访问'` 及两处硬编码中文 toast 切至 i18n key（切换语言时同步更新 `document.title`）。

### A05（P1 `AppVerticalNav` / `App.vue` / `navigation.ts` / 死 i18n 清理与轻量零警告单测）
1. **`AppVerticalNav.vue` & `App.vue`**：
   - `AppVerticalNav.vue`：`<nav :aria-label="t('app.secondaryNavAria')">`、折叠态链接补 `:aria-label="branch.label"`、所有子/折叠项补 `:aria-current="... ? 'page' : undefined"`、图标补 `aria-hidden="true"` 与 `motion-reduce:transition-none`、去掉 `watch(..., { deep: true })` 对 Lucide 组件构造函数的深度监听。
   - `App.vue`：折叠按钮补 `type="button"` 与 `aria-controls`、图标补 `aria-hidden="true"`、移动端不应用桌面折叠状态。
2. **`navigation.ts` & i18n 清理**：
   - 移除 `navigation.ts` 未读取的静态硬编码中文 `label` 字段；对齐 `app.versionLabel` 中英文格式；仅清理确认 0 引用的 7 个死键（`home.title`/`home.subtitle`/`nav.pipeline`/`nav.deployment`/`nav.buildStages`/`nav.pipelineTemplates`/`user.profile`），保留并接入 `home.noBuilds`/`home.noDeploys` 与全部 `settings.passwordDialog.*`。
3. **补齐轻量零警告单测**：
   - 新增 `web/src/components/layout/passwordChangeForm.test.ts`、`AppUserMenu.test.ts`、`AppTopBar.test.ts`、`AppVerticalNav.test.ts`、`web/src/views/home/Home.test.ts`，并扩展 `web/src/navigation.test.ts` 覆盖 `getProjectSwitchListPath`。

## 验证矩阵
1. `task check`
2. `go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`
3. `Set-Location web; corepack pnpm test --reporter=default --silent=false --no-color`（必须 0 warnings）
4. `git diff --check`
