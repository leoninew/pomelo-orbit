# Intent / 意图：pipeline-cancel-workspace-safety

最后修改时间: 2026-12-16 22:13:00

## Review status / 审查状态

Accepted

## Background and goals / 背景与目标

- **场景**：用户在流水线运行中（特别是 `git clone` 阶段执行 `git checkout` / `git fetch` 时）取消流水线，随后重新触发或重试同一仓库的流水线。
- **问题**：
  1. 本地与 SSH Pipeline Runner 启动阶段容器时未传 `--init`，取消阶段时直接调用 `docker rm --force`（`SIGKILL`），导致容器内 `git` 进程来不及删除 `/workspace/.git/index.lock` 等锁文件即被强杀。
  2. 取消接口（`CancelPipelineRun`）仅更新数据库状态即返回，Worker 通过轮询异步停止旧容器；由于同仓库流水线共用 `<workspace_root>/pipeline/<repo_code>/workspace`，取消后立刻重试或并发执行可能与仍在退出的旧容器同时操作同一工作区。
  3. 模板 `git clone` 脚本未清理复用工作区中因异常中断残留的 `.git/*.lock` 文件，导致后续运行持续失败。
- **预期结果**：保持按仓库复用工作区（避免按次隔离导致磁盘膨胀），确保取消运行中的流水线时先优雅停止容器、同一环境同仓库的工作区访问严格串行，并在 `git clone` 模板脚本中对异常中断残留的 `.git/*.lock` 做兜底清理。
- **约束**：不修改已执行的数据库迁移；不改变 HTTP/MCP API 契约；仅补轻量单元测试与必要的迁移校验，不新增耗时集成或并发压测。

## Scope / 范围

- **本轮交付**：
  1. 本地 Docker Pipeline Runner（`internal/infrastructure/runner/pipeline/docker.go`）：`docker run` 增加 `--init`；取消清理先执行 `docker stop --time 5` 优雅停止，再按需 `docker rm --force` 兜底，并容忍容器已退出或正在删除的状态。
  2. SSH Docker Pipeline Runner（`internal/infrastructure/runner/ssh/pipeline.go`）：`docker run` 增加 `--init`；`runDocker` 显式绑定 `ctx` 取消关闭会话；取消清理同样先执行 `docker stop --time 5` 再按需 `docker rm --force` 兜底。
  3. 流水线执行层（`internal/application/pipeline_run/usecase/`）：为 `ExecutionService` 增加按 `(environment_id, repository_code)` 维度的上下文感知工作区互斥锁，保证旧运行（含取消停止过程）彻底释放工作区后，下一次运行才开始操作同一工作区；若等待锁期间自身被取消则立即退出。
  4. `git clone` 模板清理兜底：新增数据库迁移 `000069_git_clone_lock_cleanup`（sqlite/mysql/postgres），在未改动的内置 `git clone` 模板及关联阶段脚本的 `chown` 之后、`git init` 之前增加 POSIX 兼容的 `.git/*.lock` 清理。
- **不在范围内**：不改为按 `run_id` 隔离工作区；不修改已执行的 `000033` 迁移；不改动同工作区其他进行中的 `application` 重构文件；不重启运行中的开发服务。

## Acceptance criteria / 验收标准

- A01：本地 `DockerRunner` 生成的 `docker run` 参数包含 `--init`；当 `ctx` 取消时，先执行 `docker stop --time 5 <container>` 再按需 `docker rm --force <container>`，且忽略 `No such container` / `already in progress`。
- A02：SSH `pipelineDockerRunner` 生成的 `docker run` 参数包含 `--init`；`Run` 在 `ctx` 取消时中断正在执行的远端 SSH 会话，并先执行 `docker stop --time 5 <container>` 再按需 `docker rm --force <container>`。
- A03：`ExecutionService` 对同一 `(environment_id, repository_code)` 串行化工作区执行，前一次运行退出前后续运行不会进入目录创建或阶段执行，且等待锁期间若自身 `ctx` 取消会立即返回。
- A04：新增 `000069_git_clone_lock_cleanup`（sqlite/mysql/postgres up/down）正确更新内置 `git clone` 模板及其未定制引用/阶段脚本以清理 `/workspace/.git` 下的 `*.lock`，同时不覆盖用户已定制脚本，且支持回滚。
- A05：`task check`、`go test ./cmd/... ./internal/... ./sql` 全部通过。

## Workload and decomposition / 工作量与拆分

- 单一后端变更（Runner、执行层互斥、数据库迁移及单测），写入范围清晰且无多成员并行协作需求，使用单一计划推进。

## Questions and decisions / 未决问题与决定

- **工作区策略**：用户明确否定按 `run_id` 隔离（担心工作目录体积膨胀），选定方案 B（复用 `<repo_code>/workspace` + Runner 优雅取消 + 同仓库工作区互斥 + `git clone` 锁清理）。

## Risks and review / 风险与审查记录

- **剩余风险**：跨进程/多 Worker 实例部署时，进程内工作区互斥锁只保护同一 Worker 进程内的取消收尾竞态（单实例多协程有效）；不同进程间的异常残留由数据库活跃运行校验 + `git clone` 锁清理兜底。
- **用户确认与授权来源**：Conflua 频道 `0SJ1BXVT001RQ`（`messageSeq: 11`），用户指定按方案 B 通过 SpecFlow 记录任务后直接实施。
