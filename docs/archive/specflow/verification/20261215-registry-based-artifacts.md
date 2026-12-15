# Verification / 验证：制品记录过渡到基于制品仓库的实现

最后修改时间: 2026-12-15 13:21:00

## Review status / 审查状态

Accepted（`A01`–`A05` 全量核对通过，全量静态检查与非缓存前后端测试均一次通过）

## Scope and integration / 范围与集成

- 意图与计划：[意图](../intent/20261215-registry-based-artifacts.md)（`Accepted`）、[总计划](../plan/20261215-registry-based-artifacts.md)（`Accepted`，方案修订 1）。
- 交付位置：代码与测试已提交为 `eb7bfea1`（基于 `e4e13827`），包含验收后补充的侧边栏分组命名优化（`集成资源` / `代码仓库` / `制品仓库` / `制品` / `凭据`，图标 `Boxes`）及本机/SSH Runner 错误诊断与并发输出加固；下期草稿 `docs/intent/20261215-cd-registry-pull-auth.md` 保持独立未受干扰，未修改已执行迁移 `000001`–`000065`。
- 子任务交付与审查闭环：
  - `T01`（频道 `T1`，`开发（0SHJKGNS403QV）`，`T01-r1-20261215-1133`）：交付三库迁移 `000066_registry_based_artifacts.{up,down}.sql`、Schema/SQLC/Proto 生成、`RegistryArtifact` / `PipelineRunOutput` Model 与仓储实现，并同步修复 `project` 删项目引用与 `application` 本地镜像无 `artifact_id` 快照回读；主责核对真实 diff 并独立复跑 `go test -count=1 ./internal/infrastructure/database/... ./internal/repository/... ./sql/...` 全过，接受 `A01`。
  - `T02`（频道 `T2`，`开发（0SHJKGNS403QV）`，`T02-r1-20261215-1148`）：交付本机与 SSH（Linux/Windows）共享 `PublishWithDocker` 远端 `remote_digest` 采集（`docker push` 输出正则 + `RepoDigests` 静默回退，非阻断）、执行器运行输出/仓库制品分流、本地镜像版本派生兼容（`ArtifactId *string`）、删 Run 保制品与版本血缘、新 HTTP 路由 `/api/ci/artifact` & `/api/pipeline-run/:run_id/output` 及 MCP 适配；主责核对真实 diff 确认无旧路由残留与无删除入口，接受 `A02`/`A03`/后端 `A04`。
  - `T03`（频道 `T3`，`前端开发（0SHJT8S2800B6）`，`T03-r1-20261215-1148`）：与 `T02` 零文件重叠并行交付侧边栏导航移位（`仓库 / 制品仓库 / 制品 / 凭据`）、`/artifact` & `/artifact/:id` 路由、`ArtifactRegistryDetail` 按项目隔离制品列表、顶层制品页/详情页（含已删运行与已删仓库降级展示、无删除入口）、`PipelineRunDetail` 分区展示仓库制品与运行输出及轻量单测；主责核对真实 diff 并独立复跑 `vue-tsc` 与 Vitest（59 文件 / 255 用例）全过，接受前端 `A03`/`A04`。
  - `T04`（频道 `T4`，主责 `产品（0SHJHJK1M03YQ）`）：完成全仓旧路由/删除入口残留扫描、全量质量门禁实跑与本验证报告收口。

## Acceptance results / 验收结果

| 验收 ID | 结果 | 证据或未满足原因 |
| --- | --- | --- |
| A01 | 通过 | 三库 `000066_registry_based_artifacts.{up,down}.sql`、Schema、`sqlc.yaml`、SQLC 与 Go/TS Proto 生成一致；`registry_artifact` 与 `pipeline_run_output` 结构清晰，持久化 `remote_digest`（可空）与 `source_commit_sha` 快照；SQLite 内存迁移 `65→66→65` 往返测试（覆盖仓库仍存/Docker Hub/仓库已删、本地镜像、`command` 提交回填、`version_component.artifact_id` 清理与 `foreign_key_check`）与仓储单测全过。 |
| A02 | 通过 | 本机 `DockerRunner` 与 SSH `pipelineDockerRunner` 共享 `PublishWithDocker`，推送成功后写入 `registry_artifact` 并采集远端 `remote_digest`（不可得时非阻断降级）；未绑定仓库的本地 `docker_image` 与 `command`/`file` 写入 `pipeline_run_output`；本地 `docker_image` 派生应用版本保留完整镜像/提交快照且 `version_component.artifact_id` 为 `NULL`（`executor_test.go`、`version_fork_test.go`、`docker_test.go`、`ssh/pipeline_test.go` 通过）。 |
| A03 | 通过 | `DeletePipelineRun` 仅清理运行、阶段运行、版本绑定与 `pipeline_run_output`，保留 `registry_artifact`；`registry_artifact` 经 `LEFT JOIN pipeline_run` 得出 `pipeline_run_exists`（前端已删运行降级纯文本 + `已删除` 徽标不给死链），经 `version_component → version → application` 保留版本血缘且直接存储 `source_commit_sha`；删除 `ArtifactRegistry` 保留活跃流水线外键保护、对历史制品仅 `ON DELETE SET NULL` 保留仓库名快照；全仓无任何手动删除仓库制品的 SQL/API/MCP/UI 入口。 |
| A04 | 通过 | 侧边栏「制品」已移至「仓库」组紧邻「制品仓库」；路由切换至 `/artifact` 与 `/artifact/:id`（全仓扫描零 `/pipeline-run/artifact` 残留）；`ArtifactRegistryDetail` 按当前激活项目隔离展示该仓库制品并防竞态；顶层制品页支持按制品仓库/代码仓库/镜像地址与仓库名检索，ID 列完整展示无截断；`PipelineRunDetail` 分区展示「仓库制品」与「运行输出」；HTTP 路由与 MCP `orbit_list_artifacts` / `orbit_get_artifact` / `orbit_list_pipeline_run_artifacts` 对齐新筛选与字段。 |
| A05 | 通过 | `task check`、`task test`、`go test -count=1 ./cmd/... ./internal/... ./sql` 与 `git diff --check` 全部退出码 `0`。 |

## Check results / 检查结果

| 命令或检查 | 实际结果或未运行原因 |
| --- | --- |
| `task check` | 通过（退出码 `0`：`vue-tsc --noEmit`、`eslint src --cache`、`prettier src --check`、`golangci-lint config verify`、`golangci-lint fmt --diff`、`golangci-lint run` 0 issues） |
| `task test` | 通过（退出码 `0`：前端 Vitest 59 文件 / 255 用例全过零警告；Go `-tags=unit` 全过） |
| `go test -count=1 ./cmd/... ./internal/... ./sql` | 通过（退出码 `0`，耗时 1m6s，全仓非缓存 Go 包测试含迁移、仓储、执行器、Runner、HTTP、MCP 与 e2e 全部通过） |
| `git diff --check` | 通过（退出码 `0`，无空白/行尾格式问题） |
| 验收后补充复测（导航命名 + Runner 异常处理优化） | 通过（前端 `lint:fix`、`typecheck`、`format`、`vitest` 59 文件 / 255 用例全过；Go `runner/...`、`pipeline_run/...`、`deployment/...` `-count=1` 与 `golangci-lint` 0 issues） |
| 真实外部 OCI Registry 推送与远端 digest 采集 / 真实 Linux & Windows SSH 主机联调 | 未运行（本机无对应外部环境；已以伪 `docker` CLI、内存 SSH/SFTP 替身及 `PublishWithDocker` 单元测试覆盖） |
| MySQL / PostgreSQL 真实实例 `000066` 升级与回滚 | 未运行（本机无对应数据库实例；已人工审查三库方言对称性，SQLite 内存 `65→66→65` 往返实测通过） |
| 浏览器端到端手工交互联调 | 未运行（按 `AGENTS.md` 约定未启动开发服务器；已通过静态类型检查、lint、Vitest 轻量单测及真实源码逐文件复核） |

## Risks and conclusion / 风险与结论

- 结论：`A01`–`A05` 全部满足，无遗留阻塞项，可交付用户确认提交。
- 后续提示：
  - 升级生产/测试 MySQL 或 PostgreSQL 实例前，常规在预发库实测迁移 `000066` 升级与回滚脚本。
  - 下期 CD 环境拉取凭据与部署期隔离登录拉取已沉淀为独立草稿 `docs/intent/20261215-cd-registry-pull-auth.md`，待按需启动。
- 建议提交信息：`feat(artifact): transition artifacts to registry-backed records`
