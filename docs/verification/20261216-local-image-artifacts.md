# Verification / 验证：本地镜像纳入一等镜像制品模型

最后修改时间: 2026-12-16 15:40:00

## Review status / 审查状态

Accepted（`r1` 与 `r2` 熵减阶段 `A01`–`A05` 全量核对通过，全量静态检查与非缓存前后端测试均一次通过）

## Scope and integration / 范围与集成

- 意图与计划：[意图](../intent/20261216-local-image-artifacts.md)（`Accepted`）、[总计划](../plan/20261216-local-image-artifacts.md)（`Accepted`，方案修订 `r2`）。
- 交付位置：主目录 `D:/SourceCodes/mywork/pomelo-orbit`（分支 `feat/local-image-artifacts`，基于 `ef141e88`，`r2` 熵减改动待提交）；未修改任何已执行迁移 `000001`–`000067` 或 `000068` 物理表列，全仓无手动删除镜像制品入口，无兼容层/隐式默认值兜底。
- 子任务交付与审查闭环：
  - `T01`（频道任务 `0SHXK06Q4016G` / seq 1，`后端开发（0SHXJ2A3R00VA）`，`T01-r1-20261216-1255`）：交付三库迁移 `000068_local_image_artifacts.{up,down}.sql`、`sql/schema/{sqlite,mysql}.sql`、`sql/query/artifact_registry/registry_artifact.sql`、`proto/orbit/v1/pipeline_run/artifact.proto`（`storage_type = 31`）、SQLC 与 Go/TS Proto 生成产物、`RegistryArtifact.StorageType` 与 `RegistryArtifactFilter.StorageType`、仓储实现及迁移/仓储单测；主责核对三库方言对称性、MySQL Error 1093 规避及真实 diff，并独立复跑 `go test -count=1 ./internal/infrastructure/database/... ./internal/repository/impl/sqlc/artifact_registry/... ./internal/repository/impl/sqlc/pipeline_run/...` 全过，验收 `A01`。
  - `T02`（频道任务 `0SHXK12P802M2` / seq 2，`后端开发（0SHXJ2A3R00VA）`，`T02-r1-20261216-1301`）：基于已验收 `T01` 交付执行器 `parseLocalImageRef` 与本地镜像统一落库 `registry_artifact`（`storage_type = 'local'`）、简化 `resolveSourceCommit`、`forkBuildVersion` 移除 `ListPipelineRunOutputsByRun` 并对本地与远程镜像统一写入非空 `version_component.artifact_id`、`validatePipelineRunOutputPayload` 收敛为仅接受 `file`/`command`、Usecase `storage_type` 校验、HTTP `GET /api/ci/artifact?storage_type=...`、MCP `orbit_list_artifacts`/`orbit_get_artifact`/`orbit_list_pipeline_run_artifacts` 对齐与 [docs/handbook/reference/mcp.md](../handbook/reference/mcp.md) 更新；主责核对真实 diff 并独立复跑 `go test -count=1 ./internal/application/pipeline_run/... ./internal/api/http/handler/pipeline_run/... ./internal/api/mcp/orbit/...` 全过，验收 `A02`、`A03`。
  - `T03`（频道任务 `0SHXK132R01RJ` / seq 3，`前端开发（0SHXMMQ1G02YJ）`，`T03-r1-20261216-1301`）：与 `T02` 零写入重叠并行交付 `web/src/api/artifact/artifact.ts` 的 `storage_type` 参数、`ArtifactRegistrySelect.vue` 的 `disabled` 透传、纯逻辑模块 `web/src/views/artifact/artifactFilter.ts`（三态展示解析与筛选联动）、`ArtifactPage.vue` 存储类型/仓库联动筛选与「暂无镜像制品记录」空态、`ArtifactDetail.vue` 与 `PipelineRunDetail.vue` 统一三态展示及「镜像制品」/ `Image Artifacts` 标题更新、`artifactOutput.ts` 收敛为纯 `file`/`command` 与对应轻量单测；主责核对真实 diff 并独立复跑 `lint:fix`、`typecheck` 与 Vitest（66 文件 / 279 用例全过零警告），验收前端 `A03`、`A04`。
  - `T04`（频道任务 `0SHXK38AC01N1` / seq 4，主责 `产品（0SHXCXVQM00W5）`）：完成 `r1` 跨端残留扫描、全量质量门禁实跑与首版验证报告收口（交付为 `7db131a8` + UI 优化 `ef141e88`）。
  - `T05`（频道任务 `0SHYQ4YKR00GY` / seq 5，`后端开发（0SHXJ2A3R00VA）`，`T05-r2-20261216-1531`）：在主目录 `D:/SourceCodes/mywork/pomelo-orbit` 完成 P0-1（清除 `PipelineRunOutput` 在 Model/SQLC/Proto/HTTP/MCP/校验/仓储测试中的 4 个僵尸镜像字段并去掉无用自连接 SQL）、P0-2（删除 `pipelineExecutionStore.ListPipelineRunOutputsByRun` 与 `buildImageCandidate`，将 `BuildVersionComponentUpdate.ArtifactId` 收紧为 `string` 并清理 `version_fork_test.go` 漂移与无用 adapter）、P1-4（`Service.ListArtifacts` 校验 `storage_type=local` 与 `artifact_registry_id` 互斥、`artifact_test.go` 改走 `New(...)`、清理 `executor.go` 冗余 `resolvedProjectId` 兜底），后端代码净减 89 行。
  - `T06`（频道任务 `0SHYQ4ZAG034K` / seq 6，`前端开发（0SHXMMQ1G02YJ）`，`T06-r2-20261216-1531`）：在主目录 `D:/SourceCodes/mywork/pomelo-orbit` 完成 P1-3（抽离 `web/src/components/artifact/{artifactStorage.ts,ArtifactStorageDisplay.vue,ArtifactPipelineRunLink.vue}`，消除 4 个视图中 6 处重复模板并彻底切断 `views/pipeline_run -> views/artifact` 跨视图依赖，移除 1 行纯转发 `isRegistryFilterDisabled`，将 `pipelineRun.registryArtifacts` 统一重命名为 `pipelineRun.imageArtifacts`），既有视图净减 156 行。
  - `T07`（频道任务 `0SHYQ7EE401W6` / seq 7，主责 `产品（0SHXCXVQM00W5）`）：核对 `T05`、`T06` 真实 diff 并独立复跑主目录全量质量与测试门禁（零警告、0 issues）。

## Acceptance results / 验收结果

| 验收 ID | 结果 | 证据或未满足原因 |
| --- | --- | --- |
| A01 | 通过 | 三库新增 `000068_local_image_artifacts.{up,down}.sql` 并同步 `sql/schema/{sqlite,mysql}.sql`、`sql/query/artifact_registry/registry_artifact.sql`、`proto/orbit/v1/pipeline_run/artifact.proto` 及 SQLC / Go+TS Proto 生成代码；`TestLocalImageArtifactsMigrationRoundTrip` 实测 SQLite 内存库 `67 -> 68 -> 67 -> 68` 往返、7 种 `image_ref` 形态解析、`source_commit_sha` 留存、`version_component.artifact_id` 回填与回滚、`CHECK` 约束及 `PRAGMA foreign_key_check` 全部通过；原有 `TestRegistryBasedArtifactsMigrationRoundTrip`（`65 -> 66 -> 65`）与 `TestDatabaseMigrationFilesAlign` 均通过。 |
| A02 | 通过 | `Executor.archiveContainerImageArtifact` 对未绑定仓库的 `docker_image` 统一写入 `registry_artifact`（`storage_type = 'local'`，`parseLocalImageRef` 规则与 `000068` 迁移一致，保留 `image_ref`/`local_image_sha256`/`source_commit_sha`）；`forkBuildVersion` 仅读 `ListRegistryArtifactsByRun` 并对远程和本地镜像均写入非空 `version_component.artifact_id`；`validatePipelineRunOutputPayload` 拒绝 `docker_image`；删除 `PipelineRun` 后远程与本地镜像制品记录及版本血缘均保留（`executor_test.go`、`windows_remote_test.go`、`artifact_registry/repository_test.go`、`pipeline_run/repository_test.go` 均通过）。 |
| A03 | 通过 | `GET /api/ci/artifact`、`GET /api/ci/artifact/:artifact_id`、`GET /api/pipeline-run/:run_id/output` 及 MCP `orbit_list_artifacts`、`orbit_get_artifact`、`orbit_list_pipeline_run_artifacts` 均完整返回 `storage_type`，列表接口支持 `storage_type`（`registry` / `local`）筛选，非法值在 `Service.ListArtifacts` 返回 `apperror.KindValidation`；`ArtifactRegistryDetail.vue` 仍传 `artifact_registry_id` 仅展示该仓库制品（`artifact_test.go`、`mapper_test.go`、`ci_run_tools_test.go`、`web/src/api/artifact/artifact.test.ts` 均通过）。 |
| A04 | 通过 | `ArtifactPage.vue` 默认展示全部镜像制品（远程 + 本地），工具栏 `SelectControl` 存储类型筛选与 `ArtifactRegistrySelect` 双向联动（选 `local` 清空并禁用仓库选择，选仓库重置 `local`），ID 列完整展示无截断，制品列表与制品仓库详情页统一展示「来源流水线记录」（替换原「阶段 / 名称」列）；`ArtifactPage.vue`、`ArtifactDetail.vue`、`PipelineRunDetail.vue` 共享 `resolveArtifactStorageDisplay` 严格区分「本地镜像」「现存仓库」「已删除仓库」三态，绝不把本地镜像误标为「已删除」；所有表格与制品详情空值占位统一使用 `-` 且不渲染空白远端 Digest；`PipelineRunDetail.vue` 卡片更新为「镜像制品」/ `Image Artifacts` 且运行输出仅处理 `file`/`command`（`artifactFilter.test.ts`、`artifactOutput.test.ts`、`RouteTargetServiceLink.test.ts` 等 67 文件 / 285 用例全过）。 |
| A05 | 通过 | `task check`、`task test`、`go test -count=1 ./cmd/... ./internal/... ./sql`、前端 `corepack pnpm lint:fix` / `typecheck` / `test` 及 `git diff --check` 全部退出码 `0`。 |

## Check results / 检查结果

| 命令或检查 | 实际结果或未运行原因 |
| --- | --- |
| `task check`（`r2` 主目录复跑） | 通过（退出码 `0`，耗时 `2m26s`：`vue-tsc --noEmit`、`eslint src --cache`、`prettier src --check`、`golangci-lint config verify`、`golangci-lint fmt --diff`、`golangci-lint run ./cmd/... ./internal/... ./sql` 返回 `0 issues.`） |
| `task test`（`r2` 主目录复跑） | 通过（退出码 `0`，耗时 `15s`：前端 Vitest 68 files / 285 tests passed 零警告；Go `-tags=unit` 全部包通过） |
| `go test -count=1 ./cmd/... ./internal/... ./sql`（`r2` 主目录复跑） | 通过（退出码 `0`，耗时 `35s`，全仓非缓存 Go 包测试含迁移、仓储、执行器、Runner、HTTP、MCP 与 e2e 全部通过） |
| `cd web && corepack pnpm format && corepack pnpm lint:fix && corepack pnpm typecheck && corepack pnpm test --reporter=default --silent=false --no-color` | 通过（退出码 `0`，耗时 `30s`，68 files / 285 tests passed，显式日志模式零警告） |
| `git diff --check` | 通过（退出码 `0`，无空白/行尾格式问题） |
| MySQL / PostgreSQL 真实实例 `000068` 升级与回滚 | 未运行（本机无对应数据库实例；已完成三库对齐测试与方言语法、MySQL Error 1093 及 CHECK 约束删除的逐行人工审查，SQLite 内存库 `67 -> 68 -> 67 -> 68` 往返实测通过） |
| 真实本机/远端 SSH Docker 构建与浏览器手工联调 | 未运行（按 `AGENTS.md` 约定未启动开发服务器，远端 `windows_remote_e2e_test.go` 需远端 SSH 环境默认跳过；已通过执行器替身单测、SQLite 仓储/迁移单测、Vitest 轻量单测与逐文件源码核对覆盖） |

## Risks and conclusion / 风险与结论

- 结论：`A01`–`A05` 全部满足，无遗留阻塞项，代码与 SpecFlow 文档处于待提交状态，可交由用户确认提交、归档及临时成员去留。
- 后续提示：
  - 变更上线前如部署环境使用 MySQL 或 PostgreSQL，建议在预发库执行一次 `000068` 迁移干跑验证；
  - 现有历史库升级后，此前在 `000066` 中落入 `pipeline_run_output` 的本地 `docker_image` 将自动出现在顶层「制品」页并标示为「本地镜像」，可匹配的 `version_component.artifact_id` 也会同步恢复。
