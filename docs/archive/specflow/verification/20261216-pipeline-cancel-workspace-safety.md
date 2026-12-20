# Verification / 验证：pipeline-cancel-workspace-safety

最后修改时间: 2026-12-16 22:20:00

## Review status / 审查状态

Accepted

## Scope and integration / 范围与集成

- 实际变更严格对齐意图 `docs/intent/20261216-pipeline-cancel-workspace-safety.md` 与计划 `docs/plan/20261216-pipeline-cancel-workspace-safety.md`，未触碰工作区内并存的其他 `application` 重构文件，未修改已执行的 `000033` 迁移。
- 修改与新增文件清单：
  - `internal/infrastructure/runner/pipeline/docker.go`、`docker_test.go`
  - `internal/infrastructure/runner/ssh/pipeline.go`、`pipeline_test.go`、`pipeline_posix_test.go`
  - `internal/application/pipeline_run/usecase/workspace_lock.go`、`execution_service.go`、`execution.go`、`execution_test.go`
  - `sql/migration/{sqlite,mysql,postgres}/000069_git_clone_lock_cleanup.{up,down}.sql`
  - `internal/infrastructure/database/migration_test.go`
  - `docs/{intent,plan,verification}/20261216-pipeline-cancel-workspace-safety.md`

## Acceptance results / 验收结果

| 验收 ID | 结果 | 证据或未满足原因 |
| --- | --- | --- |
| A01 | 通过 | `TestRunArgsUseBindMountSyntax`、`TestCommandArgsUseStageWorkspaceWithoutContainerName` 验证 `--init`；`TestStopAndRemoveContainerGracefulOrderAndTolerance` 验证取消时先 `docker stop --time 5` 再按需 `docker rm --force`，并容忍 `No such container` 与 `already in progress`。 |
| A02 | 通过 | `TestWindowsPipelineDockerArgsKeepScriptOutOfShellCommand`、`TestLinuxPipelineDockerArgsUsePosixPathsAndSSHStdin` 验证 `--init`；`TestSSHPipelineRunCancelStopsContainerBeforeForceRemove` 验证取消时立即中断阻塞中的 SSH 会话并按 `stop --time 5` -> `rm --force` 顺序清理远端容器。 |
| A03 | 通过 | `TestExecutionWorkspaceLockSerializesSameWorkspaceAndHonorsCancel` 验证同一 `(environment_id, repository_code)` 串行等待前一次运行释放锁、等待期间自身取消干净退出且不覆盖 `canceled` 状态、不同仓库互不阻塞。 |
| A04 | 通过 | `TestDatabaseMigrationFilesAlign` 验证 sqlite/mysql/postgres 迁移齐平；`TestGitCloneLockCleanupMigrationUpdatesDefaultAndPreservesCustomScripts` 验证 `000069` 升级更新内置 `git clone` 模板与未定制引用/阶段并保留自定义脚本，且可回滚至 `68`。 |
| A05 | 通过 | `task check`（0 issues）、`go test -count=1 ./cmd/... ./internal/... ./sql`（全量通过）及 `-tags=unit` 定向单测全部通过。 |

## Check results / 检查结果

| 命令或检查 | 实际结果或未运行原因 |
| --- | --- |
| `task check` | 通过（`web` typecheck/lint/format 0 错，`golangci-lint` config verify / fmt --diff / run 0 issues，耗时 1m3s） |
| `go test -count=1 ./cmd/... ./internal/... ./sql` | 通过（全部包通过，耗时 18s） |
| `go test -tags=unit -count=1 ./internal/application/pipeline_run/... ./internal/infrastructure/runner/pipeline/... ./internal/infrastructure/runner/ssh/...` | 通过（`pipeline_run/usecase` 0.882s、`runner/pipeline` 0.951s、`runner/ssh` 0.942s） |

## Risks and conclusion / 风险与结论

- **结论**：方案 B 的全部实现与验证均已通过，可交付审查。
- **剩余注意项**：
  1. 本机正在运行的旧 Orbit 实例需在下次重启/迁移生效后才会执行 `000069` 迁移与新 Runner 逻辑；如需立刻恢复本机 `k12-ai-publishing-os` 构建，可手动删除或授权我删除残留的 `E:\Documents\orbit\pipeline\k12-ai-publishing-os\workspace\.git\index.lock`。
  2. 进程内 `workspaceLocker` 覆盖单 Worker 实例多协程执行；多 Worker 实例跨进程异常残留由既有活跃运行检查与 `git clone` 锁清理兜底。
  3. 建议提交信息：
     ```text
     fix(pipeline): gracefully stop canceled containers and guard shared workspaces

     - Pass --init to local and SSH stage containers and stop gracefully before force removal on cancel
     - Serialize same-environment repository workspace execution with a context-aware workspace lock
     - Add migration 000069 to clean stale .git/*.lock files in default git clone stage scripts
     ```
