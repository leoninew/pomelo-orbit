# Verification: `task` / `queue` 后端与 `home` / `layout` 前端壳层熵减（2026-12-17）

- **验收结论**: Accepted
- **验证日期**: 2026-12-17
- **工作区 / 基线**: `D:/SourceCodes/mywork/pomelo-orbit`（`develop` @ `e5c1248f`）
- **关联文档**:
  - Intent: [20261217-task-shell-entropy.md](../intent/20261217-task-shell-entropy.md)
  - Plan: [20261217-task-shell-entropy.md](../plan/20261217-task-shell-entropy.md)
  - Tasks: [T01](../task/20261217-task-shell-entropy/T01-backend-task-queue-entropy.md) / [T02](../task/20261217-task-shell-entropy/T02-frontend-home-layout-entropy.md) / [T03](../task/20261217-task-shell-entropy/T03-lead-review-and-gates.md)

## 1. Diff 与边界审查结论
- **后端 `task` / `queue`（`T01`）**：
  - 彻底删除 6 个未鉴权且零调用的 `/api/background/*` 遗留路由与 `handler/task/`、`proto/orbit/v1/task/task.proto` 及对应 Go/TS 生成物（已运行 `task proto`），从 `routes.Dependencies` 与 `bootstrap/http.go` 移除无用 `TaskService` 暴露并删除零引用常量 `TaskCanceled`，新增 `routes_test.go` 验证 6 条路由均返 404。
  - `queue/worker/worker.go` 新增 `executeHandler` `defer recover()` 记录堆栈并返回错误；`Complete`/`Fail` 改用 `context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)` 防止优雅停机孤立在途任务；`Run` 校依赖与配置参数、`New` 容忍 `logger == nil`、`runSlot` 遇取消静默退出；`bootstrap/runtime.go` 为 `httpServer.Shutdown` 增加 15s 有界超时。
  - `sqlc.yaml` 仅 `task` 段启 `omit_unused_structs: true`；`sql/query/task/task.sql` 将 `CompleteTask`/`FailTask` 改 `:execrows` 加 `locked_by` + `attempts` 租约栅栏，`TaskToClaim`/`ClaimTask` 约束待领 `attempts < max_attempts` 与重领 `attempts <= max_attempts`，新增 `FailExpiredTasks :execrows` 收割 `attempts > max_attempts` 毒丸，已运行 `task sqlc`。
  - `taskrepo/repository.go` 补编译期接口断言；`ClaimNext` 在单事务内先收割毒丸再 `TaskToClaim` + `ClaimTask`（乐观锁最多重试 3 次）+ 事务内回读 `FindTaskById`；`Complete`/`Fail` 0 行返 `repository.ErrStateConflict`；`Fail` 16 KiB UTF-8 安全截断 `error_message`；`Enqueue` 翻译唯一/主键冲突→`ErrDuplicate`、`FindById` 走 `sqlcommon.TranslateError`。
  - `queue/task/service.go` 校 `len(id) <= 26`、映射 `ErrDuplicate`/`ErrNotFound` 并省去写后回查；worker handlers 复用 `dispatch` payload 结构并 `TrimSpace` 校必填字段；`config/config.go` `Validate()` 补 `worker.lease_duration > deployment.execution_timeout`；补齐全层单测。
- **前端 `home` / `layout`（`T02`）**：
  - `repositoryApi.list` / `applicationApi.list` / `deploymentApi.list` / `projectApi.list` 与 `projectStore.fetchProjects` 补可选 `signal?: AbortSignal`（未传严格省略键，全仓既有单测零破坏）。
  - `Home.vue` 脱离 `useStatusAsync()`，引入 CI/CD 独立状态 + 序号 + `AbortController` + `onBeforeUnmount` + `activeProjectId` 监听 + `Promise.allSettled` 降级与内联重试按钮，清理硬编码中文，接入 `home.noBuilds`/`home.noDeploys` 与稳定 `card.key`/`type="button"`/`encodeURIComponent`。
  - `AppUserMenu.vue` & `passwordChangeForm.ts` 对齐后端密码校验（`6..36` 拒纯空白、不 trim、无冗余 `*`），补 `<form>` Enter 提交、`useId()` a11y、Busy 禁关、关闭与卸载清密/中止及登出防重入。
  - `AppTopBar.vue` 改 `@update:open` 支持键盘懒加载、补卸载守卫与失败重试、切换防重入；`router/index.ts` & `i18n/index.ts` 本地化路由标题与 toast 并在切语言时同步更新 `document.title`；`AppVerticalNav.vue` & `App.vue` 补全 `aria-label`/`aria-current`/`aria-controls`/`type="button"`/`aria-hidden`、移除 `deep: true` 且移动端不应用桌面折叠态；`navigation.ts` 删未读静态中文 `label`；清理 7 个死 i18n 键并补齐 5 组新增 + 1 组扩展零警告单测。
- **控制边界**：未改动 `sql/migration/`、`sql/schema/`、`web/src/components/ui/*`；`pipeline_run` 恢复语义与跨方言 SQL 规范完整保持；非测试壳层文件除语言短标 `'中'` 外硬编码中文 0 命中。

## 2. 独立全量门禁实跑记录
1. `task check`：**PASS**（`vue-tsc --noEmit`、`eslint`、`prettier --check`、`golangci-lint run`: `0 issues.`，耗时 1m55s）
2. `go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`：**PASS**（全量 Go 包通过，耗时 1m5s）
3. `Set-Location web; corepack pnpm test --reporter=default --silent=false --no-color`：**PASS**（**158 passed (158) / 523 passed (523)，0 warnings**，耗时 17s）
4. `git diff --check`：**PASS**（0 issues）
