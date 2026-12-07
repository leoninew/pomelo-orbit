# Verification / 验证：CI 镜像制品推送闭环与可视收尾

最后修改时间: 2026-12-07 11:48:30

## Review status / 审查状态

Accepted（全量门禁与独立代码审查均已通过）

## Scope and integration / 范围与集成

- 意图与计划：[意图](../intent/20261207-ci-image-push.md)、[总计划](../plan/20261207-ci-image-push.md)。
- 交付位置：基于 `72b9e95c` 的共享工作区 diff（未触碰既有未提交文件 `scripts/merge_orbit_databases.{md,py}`）。
- 任务与审查收口：
  - `T01`（`后端开发`）：三库迁移 `000062_artifact_registry_lineage`（原 `000061` 已被 UDP 端点迁移占用，经 `seq: 19` 修订为 `000062`）、SQLC/Proto 生成、`RegistryCredential`、阶段仓库元数据批量补齐、`PipelineRunResp.archive_targets` 与 `ArtifactResp` 来源仓库字段；主责复核通过。
  - `T02`（`后端开发`）：`pipelinerunport.ImagePublisher`、本机与 SSH（Linux/Windows）临时隔离 `docker --config` 登录/打 tag/推送与退出清理、`bindArchiveTargets` 渲染前绑定、远端 tag 写入制品与版本派生关联、移除闲置 `dockerpush/`；主责补 `publishLogWriter` nil 防护与空目录清理；经 `审查`（`seq: 31`）提出 P1 地址归一化口径不一致后返工修复（`seq: 35`），统一由 `archiveRegistryHost` / `archiveImageAddress` 维护。
  - `T03`（`前端开发`）：从「编辑阶段」弹窗彻底移出镜像归档表单恢复同质，新增应用流水线独立「镜像推送」卡片及实时预览弹窗，补齐运行详情冻结目标、制品列表输出与制品详情来源仓库链接；经 `审查`（`seq: 31`）提出 1 项 P1 地址对齐与 3 项 P2 细节后返工修复（`seq: 34`）。
  - 独立代码审查（`审查`，任务 `T6`）：对返工后全量 diff 完成只读复审（`seq: 37`），全部 P1/P2 闭环，最终结论 **通过**。
  - `T04`（原分配 `测试` 会话出现运行时异常，由主责独立完成全量质量门禁并与 `审查` 只读复测相互印证）。

## Acceptance results / 验收结果

| 验收 ID | 结果 | 证据或未满足原因 |
| --- | --- | --- |
| A01 | 通过 | 三库 `000062_artifact_registry_lineage.{up,down}.sql`、schema、SQLC 与 Go/TS Proto 生成一致；SQLite `61→62→61` 往返及 `ON DELETE SET NULL` 保留名称快照测试通过；`RegistryCredential` 隔离与 `PipelineRunResp.archive_targets` 不暴露凭据单测通过。 |
| A02 | 通过 | `Executor` 在 Liquid 渲染前绑定冻结目标；本机及 SSH（Linux/Windows）`PublishImage` 使用隔离 `--config` 目录与 stdin 登录、按本地 `imageId` 打 `run-<runId>` tag 并推送、全路径清理临时目录；推送后写入可读远端 tag 地址与仓库溯源，关联应用版本自动写入该远端 tag 地址；闲置 `dockerpush/` 已彻底移除。 |
| A03 | 通过 | `PipelineDetail.vue`「编辑阶段」弹窗恢复全阶段同质；独立「镜像推送」卡片支持多阶段/多输出各自绑定不同仓库与规范化地址预览、递增请求序号防竞态与弹窗内联报错；`PipelineRunDetail.vue`、`ArtifactPage.vue`、`ArtifactDetail.vue` 补齐冻结推送目标、制品输出摘要与来源仓库链接。 |
| A04 | 通过 | `task check`、`task test`、`go test -count=1 ./cmd/... ./internal/... ./sql` 与 `git diff --check` 全部退出码 `0`。 |

## Check results / 检查结果

| 命令或检查 | 实际结果或未运行原因 |
| --- | --- |
| `task check` | 通过（退出码 `0`：`vue-tsc --noEmit`、`eslint`、`prettier --check`、`golangci-lint` 0 issues） |
| `task test` | 通过（退出码 `0`：前端 Vitest 50 文件 / 219 项单测全过、无警告；Go unit 全过） |
| `go test -count=1 ./cmd/... ./internal/... ./sql` | 通过（退出码 `0`：全仓 Go 包非缓存复跑全部通过） |
| `git diff --check -- . ":(exclude)scripts/merge_orbit_databases.*"` | 通过（退出码 `0`） |
| 真实外部 OCI Registry 推送 / 真实 Linux & Windows SSH 主机联调 | 未运行（本机无对应外部环境；已以本机 Docker CLI 替身与回环 SSH/SFTP 服务单测覆盖命令、日志与取消清理） |
| MySQL / PostgreSQL 真实实例迁移升级与回滚 | 未运行（本机无对应数据库实例；已审查三库 SQL 语法与约束删建顺序一致，SQLite 内存迁移 `61→62→61` 实测通过） |
| 浏览器端到端手工交互联调 | 未运行（按开发约定未启动开发服务器；已通过 `vue-tsc`、`eslint`、Vitest 轻量单测及独立代码审查核验） |

## Risks and conclusion / 风险与结论

- 结论：`A01`–`A04` 全部满足，独立代码审查结论为 **通过**，全量静态检查与非缓存前后端测试均一次通过，可交付用户确认提交。
- 剩余外部验证提示：后续接入真实私库及 SSH 执行机时，建议用一条绑定 2 个不同仓库的测试流水线做一次实际构建推送与版本派生实测；MySQL/PostgreSQL 升级前常规按迁移 `000062` 验证。
- 建议提交信息：`feat(pipeline): complete CI image push and registry visibility`
