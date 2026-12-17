# Intent: `task` / `queue` 后端与 `home` / `layout` 前端壳层熵减（2026-12-17）

- **状态**: Accepted
- **工作区 / 分支基线**: `D:/SourceCodes/mywork/pomelo-orbit`，直接基于 `develop` @ `e5c1248f` 推进（不新开分支）
- **背景与目标**:
  1. **后端 `task` / `queue` 安全与可靠性加固**：
     - 彻底移除 6 个完全未鉴权、零调用且其中 4 个载荷永久损坏（缺少 `project_id`）的遗留 `/api/background/*` HTTP 路由与废弃 `task.proto`，消除未授权远程触发部署/停服/删卷与跨项目载荷泄露高危风险；
     - 为 Worker goroutine 增加 `defer recover()` 防止单个任务 panic 崩溃整进程；
     - 优雅停机时通过 `context.WithoutCancel` 有界超时持久化 `Complete`/`Fail`，避免在途任务被孤立卡死 `running`；
     - 为 `CompleteTask`/`FailTask` 增加 `locked_by` + `attempts` 租约栅栏与 `:execrows` 冲突检测，同时约束租约重领次数并收割超限过期毒丸任务（保留 `pipeline_run` `Attempt > 1` 恢复语义）；
     - 修正 `ClaimNext` 事务外回读、`taskrepo` 错误翻译（`ErrNotFound`/`ErrDuplicate`/`ErrStateConflict`）、`error_message` 16KiB UTF-8 截断、`sqlc.yaml` `task` `omit_unused_structs: true`、`config.Validate` 校验 `worker.lease_duration > deployment.execution_timeout`、`bootstrap/runtime.go` 有界 `httpServer.Shutdown` 超时，并补齐队列/Worker/仓储全层单测。
  2. **前端 `home` / `layout` 壳层缺陷修复与单测补齐**：
     - 修复 `Home.vue` 异步竞态、无 `AbortController`/卸载/项目切换监听、重复 `fetchUser()`、全有或全无 `Promise.all`、缺重试按钮及硬编码中文；
     - 修复 `AppUserMenu.vue` 修改密码弹窗未对齐后端规则（`6..36` 拒纯空白不 trim）、无 `<form>` Enter 提交、无 `useId()`/a11y/Busy 禁关及关闭/卸载不清理明文密码；
     - 修复 `AppTopBar.vue` 键盘打开项目菜单不懒加载、失败误显无项目、无防重入与硬编码中文，以及 `router/index.ts` 硬编码中文标题/提示；
     - 修复 `AppVerticalNav.vue`/`App.vue` 无障碍（`aria-label`/`aria-current="page"`/`type="button"`/`aria-hidden`）、清理死 i18n 键与 `navigation.ts` 死 `label`，补齐 4 组零警告轻量单测。

## 控制边界与保护不变量（严禁破坏）
1. **不动历史迁移与共享底层 UI**：不修改 `sql/migration/`、`sql/schema/`、`web/src/components/ui/*`。
2. **后台任务核心不变量**：
   - `Worker` 严禁在 `router.Handle(ctx, *taskItem)` 外层持数据库事务；`taskrepo.q(ctx)` 保持走 `dbmodel.Queries(ctx, ...)` 保证入队与业务写同事务原子提交。
   - 保持 `target_node_id` 小写+trim 归一化及空值任意节点可领、非空按节点隔离语义。
   - 保留 `pipeline_run` 在 `Attempt > 1` 时的中断恢复语义（`execution_integration_test.go` 全绿），同时消除无限重领循环。
   - 跨方言 SQL 兼容（SQLite/MySQL/Postgres），UTC 时间戳；停机顺序保持 `backgroundWorker.Run` 与 `httpServer.Shutdown` 结束后再 `database.Close()`，正常取消返回 `ctx.Err()`。
3. **前端壳层与跨领域 API 兼容不变量**：
   - 为 `repositoryApi.list` / `applicationApi.list` / `deploymentApi.list` / `projectApi.list` 新增的可选 `signal?: AbortSignal`（或 `config`）**未传时必须省略 `signal` 键**，保证全部跨领域既有单测 100% 兼容。
   - 保持 `router.beforeEach` 鉴权与 `resolveLoginRedirect`、`/project/:id/initialization` 切项目不刷新、详情页切项目先 `router.replace(listPath)` 再 `setActiveProject` + `router.go(0)`、登出清理 `projectStore` + `projectInitializationStore` 顺序不变。
   - 密码提交不 `.trim()`，修改密码弹窗不加冗余 `*`；保持非代码 UI 文字 >=14px，全部新单测零警告。
