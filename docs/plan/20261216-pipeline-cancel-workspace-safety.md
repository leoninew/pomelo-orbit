# Plan / 计划：pipeline-cancel-workspace-safety

最后修改时间: 2026-12-16 22:13:00

## Review status / 审查状态

Accepted

## Intent basis / 意图依据

- 意图文档：`docs/intent/20261216-pipeline-cancel-workspace-safety.md`（已接受）
- 验收编号：A01、A02、A03、A04、A05

## Technical decisions / 技术设计与决策

1. **容器优雅停止与 `--init`**：
   - 本地 Runner（`internal/infrastructure/runner/pipeline/docker.go`）与 SSH Runner（`internal/infrastructure/runner/ssh/pipeline.go`）在 `docker run` 参数加入 `--init`，确保 `tini` 作为 PID 1 转发 `SIGTERM` 给脚本子进程（如 `git`）。
   - 取消清理统一先调用 `docker stop --time 5 <containerName>`；若返回 `No such container` 直接视为已清理；否则继续调用 `docker rm --force <containerName>` 兜底，并将 `No such container` 与 `already in progress` 视为已清理。
   - SSH `runDocker` 在启动会话后通过 `context.AfterFunc(ctx, func() { _ = session.Close() })` 显式解阻塞正在执行的会话，并立即检查 `ctx.Err()`。
2. **执行层按工作区互斥**：
   - 在 `internal/application/pipeline_run/usecase/` 新增轻量 `workspaceLocker`（复用 `ssh/runtime.go` 同款 `sync.Map` + 缓冲为 1 的 channel 门控，支持 `ctx.Done()` 中断等待）。
   - `NewExecutionService` 初始化共享 `*workspaceLocker`；`ExecutePipelineRun` 在解析完 `target`、`repo` 并建立 `executionCtx` 后、创建目录与执行阶段前获取锁（键为 `target.Environment.Id + "\x00" + repo.Code`），通过 `defer unlock()` 保证直到容器完全停止退出后才释放工作区。
   - 等待锁期间若 `executionCtx` 被取消（用户取消该等待中的运行），直接检查 DB 状态为 `canceled` 后干净返回，不误标为 `faulted`。
3. **`git clone` 模板兜底清理（迁移 `000069`）**：
   - 新增 `sql/migration/{sqlite,mysql,postgres}/000069_git_clone_lock_cleanup.{up,down}.sql`（不修改已执行的 `000033`）。
   - 仅当脚本精确匹配 `000033` 原始 `git clone` 脚本时，在 `chown -R $(id -u):$(id -g) /workspace` 之后插入：
     ```sh
     if [ -d /workspace/.git ]; then
       find /workspace/.git -type f -name '*.lock' -exec rm -f {} +
     fi
     ```
   - 同步将模板 `01M38WMQDCY38G5B09PD7JG1YW` 的 `version` 从 `2` 升至 `3`，并同步更新匹配原始脚本的 `pipeline_stage_reference` 与应用 `pipeline_stage` 记录（`source_template_stage_version = 2` 时同步升至 `3`）；`down.sql` 对称回滚。
   - 同步更新 `internal/infrastructure/database/migration_test.go` 的预期版本号并补充迁移验证用例。
4. **恢复安排**：
   - 若迁移需要回滚，执行 `000069` down 脚本即可恢复原始 `git clone` 脚本与版本号。

## Implementation steps / 实施步骤

1. 修改本地 Runner `internal/infrastructure/runner/pipeline/docker.go` 及单测 `docker_test.go`（覆盖 `--init`、取消时先 `stop` 后 `rm --force` 以及容忍 `No such container` / `already in progress`）。
2. 修改 SSH Runner `internal/infrastructure/runner/ssh/pipeline.go` 及单测 `pipeline_test.go`、`pipeline_posix_test.go`（覆盖 `--init`、取消中断会话及先 `stop` 后 `rm --force`）。
3. 在 `internal/application/pipeline_run/usecase/` 新增 `workspace_lock.go` 并在 `execution_service.go`、`execution.go` 接入，在 `execution_test.go` 补充确定性单测（覆盖同工作区阻塞释放与等待期间取消）。
4. 新增 `sql/migration/{sqlite,mysql,postgres}/000069_git_clone_lock_cleanup.{up,down}.sql`，更新 `internal/infrastructure/database/migration_test.go`。
5. 运行 `task check` 与 `go test ./cmd/... ./internal/... ./sql`，补齐 `docs/verification/20261216-pipeline-cancel-workspace-safety.md` 并更新频道任务状态。

## Tasks and coordination / 子任务与协调

小变更不拆分独立子任务文档，动态任务登记在 Conflua 频道 `0SJ1BXVT001RQ` 任务 `T1`（`0SJ1JZ36W01GQ`）。

- 方案修订、权威协调根与主责：`d:\sourcecodes\mywork\pomelo-orbit`，主责 `开发（0SJ1C0TG00323）`
- 阶段授权：Conflua 频道 `0SJ1BXVT001RQ` `messageSeq: 11`（用户授权按方案 B 连续推进记录、实施与验证）

## Checks and review / 检查与审查记录

- 已完成 `task check`（0 issues）、`go test -count=1 ./cmd/... ./internal/... ./sql`（全量通过）及 `-tags=unit` 定向单测，详见 `docs/verification/20261216-pipeline-cancel-workspace-safety.md`。
