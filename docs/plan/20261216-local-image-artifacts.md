# Plan / 计划：本地镜像纳入一等镜像制品模型

最后修改时间: 2026-12-16 15:40:00

## Review status / 审查状态

Accepted（`r1` 获 `seq: 5` 授权并完成交付；`r2` 熵减阶段获频道 `0SHXCV9H8036B` 用户消息 `seq: 29`、`seq: 31` 授权在主目录 `D:/SourceCodes/mywork/pomelo-orbit` 的 `feat/local-image-artifacts` 分支实施 P0 + P1）

## Intent basis / 意图依据

- 总意图：[docs/intent/20261216-local-image-artifacts.md](../intent/20261216-local-image-artifacts.md)（`Review status: Accepted`）
- 纳入范围：三库迁移 `000068_local_image_artifacts`、Schema/SQLC/Proto 契约、后端仓储/执行器/版本派生/HTTP/MCP、前端列表/详情/运行详情三态展示与筛选联动、全量测试与质量门禁。
- 验收标准：`A01`–`A05`。

## Technical decisions / 技术设计与决策

### 1. 存储模型与迁移策略（`000068_local_image_artifacts`）
- **保留物理表名 `registry_artifact`**，不重命名表（避免破坏 `scripts/merge_orbit_databases.py`、`sql/query/project/project.sql` 与既有外键关系），通过 `000068` 新增 `storage_type` 列区分两类容器镜像制品：
  - `'registry'`：已绑定并推送到远程制品仓库的容器镜像（历史行与新推送行）。
  - `'local'`：未绑定远程制品仓库的本地构建容器镜像（`artifact_registry_id = NULL`、`artifact_registry_name = ''`、`registry_host = ''`、`registry_namespace = ''`、`remote_digest = NULL`）。
- **三库 DDL**：
  - SQLite：`ALTER TABLE registry_artifact ADD COLUMN storage_type TEXT NOT NULL DEFAULT 'registry' CHECK (storage_type IN ('registry', 'local'));` + `CREATE INDEX IF NOT EXISTS idx_registry_artifact_project_storage ON registry_artifact(project_id, storage_type, id);`。
  - MySQL：`ALTER TABLE registry_artifact ADD COLUMN storage_type VARCHAR(16) NOT NULL DEFAULT 'registry', ADD CONSTRAINT chk_registry_artifact_storage_type CHECK (storage_type IN ('registry', 'local')), ADD INDEX idx_registry_artifact_project_storage (project_id, storage_type, id);`。
  - PostgreSQL：`ALTER TABLE registry_artifact ADD COLUMN storage_type TEXT NOT NULL DEFAULT 'registry' CHECK (storage_type IN ('registry', 'local'));` + `CREATE INDEX IF NOT EXISTS idx_registry_artifact_project_storage ON registry_artifact(project_id, storage_type, id);`。
- **历史数据无损迁移（`000068.up.sql`）**：
  1. 从 `pipeline_run_output` 中将所有 `collector = 'docker_image'` 行迁入 `registry_artifact`（保留原 `id` 与 `created_at`），设 `storage_type = 'local'`，`project_id = COALESCE(o.project_id, pr.project_id, (SELECT id FROM project ORDER BY id LIMIT 1))`，通过 `LEFT JOIN pipeline_run_output AS sa ON sa.id = o.source_output_id AND sa.value_format = 'git_object_id'` 保留 `source_commit_sha`。
  2. `image_ref` 解析规则（三库 SQL 与 Go 保持一致）：先剥离首个 `@` 及其后的 digest；仅当最后一个 `:` 出现在最后一个 `/` 之后时拆出 `tag` 与 `image_name`，否则 `tag = ''`、`image_name` 为去除 digest 后的完整名称；若解析结果为空则回退 `name`（覆盖 `app:dev`、`local/app:v1`、`localhost:5000/team/app:v1`、`localhost:5000/app`、`app`、`app@sha256:...`）。
  3. 通过 `pipeline_run_version_binding` 与快照字段（`artifact_local_image_sha256`、`artifact_name`、`artifact_image_ref`）回填此前被置空的 `version_component.artifact_id`（取 `MIN(ra.id)`）。
  4. 删除 `pipeline_run_output` 中已迁移的 `collector = 'docker_image'` 行；保留 `pipeline_run_output` 既有表结构列不删列，以保证 `000068.down.sql` 可逆及合并脚本兼容。
- **回滚策略（`000068.down.sql`）**：
  1. 将 `registry_artifact` 中 `storage_type = 'local'` 的行还原回 `pipeline_run_output`（`collector = 'docker_image'`，并通过同 `pipeline_run_id` 下 `collector = 'command' AND value_format = 'git_object_id' AND value = ra.source_commit_sha` 尽力还原 `source_output_id`）。
  2. 将指向本地镜像的 `version_component.artifact_id` 置空。
  3. 删除 `registry_artifact` 中 `storage_type = 'local'` 的行。
  4. 移除新增索引、检查约束（MySQL `DROP CHECK chk_registry_artifact_storage_type`）与 `storage_type` 列。

### 2. SQLC、Proto 与仓储契约
- `internal/model/artifact_registry.go`：新增常量 `ArtifactStorageTypeRegistry = "registry"`、`ArtifactStorageTypeLocal = "local"`，在 `RegistryArtifact` 增加 `StorageType string`。
- `internal/repository/artifact_registry.go`：`RegistryArtifactFilter` 新增 `StorageType string`。
- `sql/schema/{sqlite,mysql}.sql`：同步 `registry_artifact.storage_type` 与索引。
- `sql/query/artifact_registry/registry_artifact.sql`：`InsertRegistryArtifact` 显式写入 `storage_type`；`CountRegistryArtifacts`、`ListRegistryArtifacts` 增加 `(CAST(sqlc.narg(storage_type) AS CHAR) IS NULL OR ra.storage_type = sqlc.narg(storage_type))`；所有查询投影返回 `ra.storage_type`。
- `proto/orbit/v1/pipeline_run/artifact.proto`：`ArtifactResp` 新增 `string storage_type = 31;`，通过 `task sqlc` 与 `task proto` 同步生成 Go 与 TypeScript 契约。

### 3. 后端执行、版本派生、HTTP 与 MCP
- `Executor.archiveContainerImageArtifact`：统一写入 `registry_artifact`。
  - `target != nil`：`StorageType = model.ArtifactStorageTypeRegistry`，走原推送与仓库坐标落库路径。
  - `target == nil`：`StorageType = model.ArtifactStorageTypeLocal`，使用 `parseLocalImageRef(artifact.Reference, artifact.Name)` 拆出 `imageName`、`tag`，保存 `ImageRef`、`LocalImageSha256`、`SourceCommitSha`，不再写 `pipeline_run_output`。
  - `resolveSourceCommit` 简化为直接返回 `(*string, error)`（不再需要 `sourceOutputId`）。
- `Executor.forkBuildVersion`：移除对 `ListPipelineRunOutputsByRun` 的依赖，统一从 `ListRegistryArtifactsByRun` 读取本次运行的容器镜像制品（远程 + 本地），并对两类镜像均向 `version_component.artifact_id` 写入真实制品 ID。
- `validatePipelineRunOutputPayload`：收敛为仅接受 `file` 与 `command`，拒绝 `docker_image`。
- `Service.ListArtifacts` 与 DTO：接收可选 `StorageType`，校验仅允许 `""` / `"registry"` / `"local"`（否则返回 `apperror.KindValidation`）。
- HTTP `GET /api/ci/artifact`：绑定 `storage_type` query 参数；`artifactResponse` 映射 `StorageType`。
- MCP：`ciArtifactOutput` 输出 `"storage_type"`；`orbit_list_artifacts` 增加可选 `storage_type` 筛选并更新工具描述与 [docs/handbook/reference/mcp.md](../handbook/reference/mcp.md)。

### 4. 前端展示与筛选交互
- **统一三态渲染规则**（适用于 `ArtifactPage.vue`、`ArtifactDetail.vue`、`PipelineRunDetail.vue`）：
  1. `artifact.storage_type === 'local'` → 展示 `<AppBadge>本地镜像</AppBadge>`（不展示「已删除」徽标，详情页不展示空白远端 Digest，Tag 为空时显示 `—`）。
  2. `artifact.storage_type === 'registry' && artifact.artifact_registry_id` → 展示指向 `/artifact-registry/${artifact.artifact_registry_id}` 的链接。
  3. `artifact.storage_type === 'registry' && !artifact.artifact_registry_id` → 展示 `artifact.artifact_registry_name` 快照 + `<AppBadge>已删除</AppBadge>`。
- `ArtifactRegistrySelect.vue`：透传 `disabled?: boolean` 到 `ComboboxSelect`。
- `ArtifactPage.vue`：默认展示全部镜像制品（远程 + 本地）；工具栏新增 `SelectControl` 存储类型筛选（全部 / 远程仓库 / 本地镜像），与 `ArtifactRegistrySelect` 联动（选择 `local` 时清空并禁用仓库选择；选择具体仓库时若当前为 `local` 则重置存储类型筛选）；空状态文案改为「暂无镜像制品记录」。
- `PipelineRunDetail.vue` & `artifactOutput.ts` & i18n：卡片标题改为「镜像制品」/ `Image Artifacts`；运行制品表应用三态展示；`artifactOutput.ts` 收敛为仅处理 `file`/`command` 输出并更新对应轻量单测。

### 5. `r2` 架构与熵减收口（P0 + P1，基于 `ef141e88`）
- **P0-1（清除 `PipelineRunOutput` 僵尸镜像字段与无用 SQL 自连接）**：
  - 保留数据库物理表 `pipeline_run_output` 的历史列（确保 `000068.down.sql` 可逆与 `scripts/merge_orbit_databases.py` 兼容，不新增破坏性重建表迁移）。
  - 移除 `model.PipelineRunOutput`、SQLC 查询（`InsertPipelineRunOutput` 去 3 列、`ListPipelineRunOutputsByRun` 去无用 `LEFT JOIN` 自连接）、`proto/orbit/v1/pipeline_run/artifact.proto`（`PipelineRunOutputResp` 移除 `image_ref`/`local_image_sha256`/`source_commit_sha`）、HTTP mapper、MCP `ciPipelineRunOutputItem`、`validatePipelineRunOutputPayload` 中的僵尸字段引用，并修正 `pipeline_run/repository_test.go` 的 `docker_image` 测试漂移。
- **P0-2（清理版本派生过渡态抽象与死接口方法）**：
  - 删除 `executionStore.ListPipelineRunOutputsByRun` 与 `executor.go` 的 `buildImageCandidate` 中转结构。
  - 将 `BuildVersionComponentUpdate.ArtifactId` 收紧为 `string`（保留 `application/repository.go` 读库对历史空 `artifact_id` 行的兼容，仅收紧新构建写入契约），清理 `version_fork.go` 空指针分支与 `version_fork_test.go` 冗余 `buildVersionForkerStoreAdapter` / `ArtifactId: nil` 旧断言，同步更新 `version_definition_integration_test.go`、`executor_test.go`。
- **P1-3（前端抽离共享制品展示组件、消除跨视图耦合与重复模板）**：
  - 在 `web/src/components/artifact/` 下抽离 `artifactStorage.ts`、`ArtifactStorageDisplay.vue`、`ArtifactPipelineRunLink.vue`（均支持表格截断与详情不截断模式），替换 `ArtifactPage.vue`、`ArtifactDetail.vue`、`ArtifactRegistryDetail.vue`、`PipelineRunDetail.vue` 中的 6 处重复模板并切断 `views/pipeline_run -> views/artifact` 跨视图依赖。
  - 删除 `artifactFilter.ts` 中 1 行纯转发函数 `isRegistryFilterDisabled`，保留列表筛选逻辑；将 i18n key `pipelineRun.registryArtifacts` 统一重命名为 `pipelineRun.imageArtifacts`。
- **P1-4（后端筛选互斥校验、内部兜底与测试装配边界收口）**：
  - `Service.ListArtifacts` 校验当 `storage_type == "local"` 且 `artifact_registry_id != ""` 时返回 `apperror.KindValidation`（与前端互斥筛选一致）。
  - `artifact_test.go` 改走正常构造入口 `New(...)` 并修正矛盾测试夹具、补充互斥校验断言；删除 `executor.go` 中 `archiveContainerImageArtifact` 的冗余 `resolvedProjectId` 兜底。

## Implementation steps / 实施步骤

1. **T01（契约与迁移先行）**：落地三库迁移 `000068`、更新 `sql/schema/{sqlite,mysql}.sql`、`sql/query/artifact_registry/registry_artifact.sql`、`proto/orbit/v1/pipeline_run/artifact.proto`，执行 `task sqlc` 与 `task proto`，更新 `internal/model/artifact_registry.go`、`internal/repository/artifact_registry.go`、`internal/repository/impl/sqlc/artifact_registry/repository.go` 及迁移/仓储单测；主责复核并验收后解锁 `T02`、`T03`。
2. **T02（后端执行、API 与 MCP）与 T03（前端 UI 与单测）并行**：
   - `T02` 仅改 Go 业务/HTTP/MCP/文档；
   - `T03` 仅改 `web/src/` 非生成文件与前端轻量单测；
   - 写入边界完全不重叠。
3. **T04（集成审查与全量验证）**：在 `T02`、`T03` 均验收后，主责基于真实 `git diff` 复查跨端一致性，运行完整前后端检查与测试，产出 `docs/verification/20261216-local-image-artifacts.md` 并向用户汇报结果。
4. **`r2` 熵减阶段（`T05` || `T06` → `T07`，在主目录 `D:/SourceCodes/mywork/pomelo-orbit` 分支 `feat/local-image-artifacts` @ `ef141e88` 执行）**：
   - `T05`（后端熵减：P0-1、P0-2、P1-4，含 `task sqlc` 与 `task proto`）与 `T06`（前端熵减：P1-3，仅写非生成 `web/src/`）写入边界零重叠，并行推进；
   - `T07`（主责集成审查、全量门禁与验证报告更新）：待 `T05`、`T06` 均验收后收口。

## Tasks and coordination / 子任务与协调

- 方案修订、权威协调根与主责：`r2` / `D:/SourceCodes/mywork/pomelo-orbit`（分支 `feat/local-image-artifacts`，基线 `ef141e88`）/ 主责：`产品（0SHXCXVQM00W5）`
- 阶段授权：`r1` 见频道 `0SHXCV9H8036B` `seq: 5`；`r2` 熵减见 `seq: 29`、`seq: 31`（在主目录 `feat/local-image-artifacts` 采纳 P0 + P1 建议，记录任务、派发工作、统筹验收）。

| ID | 任务文档 | 直接前置任务与版本要求 | 预期交付与验收归属 |
| --- | --- | --- | --- |
| T01 | [T01-backend-migration-contract.md](../task/20261216-local-image-artifacts/T01-backend-migration-contract.md) | 无（基线 `a6497946`） | 三库迁移 `000068`、Schema/SQLC/Proto（Go+TS）生成、Model 与 Repository 实现及单测（对应 `A01`） |
| T02 | [T02-backend-execution-api-mcp.md](../task/20261216-local-image-artifacts/T02-backend-execution-api-mcp.md) | `T01`（`accepted`） | 执行器本地镜像落库与版本派生、输出校验收敛、Usecase/HTTP/MCP 改造及单测、MCP 手册更新（对应 `A02`、`A03`） |
| T03 | [T03-frontend-local-image-artifacts-ui.md](../task/20261216-local-image-artifacts/T03-frontend-local-image-artifacts-ui.md) | `T01`（`accepted`，消费生成的 TS Proto） | 前端 API 参数、列表存储类型筛选联动、三态展示（列表/详情/运行详情）、i18n 与轻量单测（对应 `A03`、`A04`） |
| T04 | [T04-integration-review-verification.md](../task/20261216-local-image-artifacts/T04-integration-review-verification.md) | `T02`、`T03`（均 `accepted`） | 跨端集成审查、全量质量门禁与验证报告 `docs/verification/20261216-local-image-artifacts.md`（对应 `A01`–`A05`） |
| T05 | [T05-backend-entropy-reduction.md](../task/20261216-local-image-artifacts/T05-backend-entropy-reduction.md) | `T04`（`ef141e88`） | 清理 `PipelineRunOutput` 僵尸字段与 SQL 自连接、收紧 `BuildVersionComponentUpdate.ArtifactId` 与 `executionStore`、补齐筛选互斥校验与测试装配治理（P0-1、P0-2、P1-4） |
| T06 | [T06-frontend-entropy-reduction.md](../task/20261216-local-image-artifacts/T06-frontend-entropy-reduction.md) | `T04`（`ef141e88`） | 抽离 `web/src/components/artifact/` 共享展示组件消除 6 处重复模板与跨视图耦合、清理纯转发 helper、统一 `imageArtifacts` i18n key 及轻量单测（P1-3） |
| T07 | [T07-entropy-integration-verification.md](../task/20261216-local-image-artifacts/T07-entropy-integration-verification.md) | `T05`、`T06`（均 `accepted`） | 主责核对 `r2` 跨端真实 diff、复跑全量前后端质量与测试门禁并更新验证报告（对应 `A01`–`A05`） |

| ID | 执行状态 | 执行者 | 分配编号 | 工作基线或交付位置 | 审查结论或阻塞 |
| --- | --- | --- | --- | --- | --- |
| T01 | accepted | 后端开发（0SHXJ2A3R00VA） | T01-r1-20261216-1255 | `conflua/1216` @ `a6497946` + 工作区已验收改动 | 已验收（2026-12-16 13:01，真实 diff 与三库/仓储单测复跑全部通过） |
| T02 | accepted | 后端开发（0SHXJ2A3R00VA） | T02-r1-20261216-1301 | `conflua/1216`（基于 `T01` 已验收工作区） | 已验收（2026-12-16 13:07，真实 diff 与 usecase/HTTP/MCP 单测复跑全过） |
| T03 | accepted | 前端开发（0SHXMMQ1G02YJ） | T03-r1-20261216-1301 | `conflua/1216`（基于 `T01` 已验收工作区） | 已验收（2026-12-16 13:07，真实 diff 与 web lint/typecheck/279 tests 全过） |
| T04 | accepted | 产品（0SHXCXVQM00W5） | T04-r1-20261216-1307 | `conflua/1216`（提交 `7db131a8` + UI 优化 `ef141e88`） | 已验收（2026-12-16 13:10，全量门禁全绿，验证报告已落盘） |
| T05 | accepted | 后端开发（0SHXJ2A3R00VA） | T05-r2-20261216-1531 | `D:/SourceCodes/mywork/pomelo-orbit`（`feat/local-image-artifacts` @ `ef141e88`） | 已验收（2026-12-16 15:37，净减 89 行，P0-1/P0-2/P1-4 全部闭环） |
| T06 | accepted | 前端开发（0SHXMMQ1G02YJ） | T06-r2-20261216-1531 | `D:/SourceCodes/mywork/pomelo-orbit`（`feat/local-image-artifacts` @ `ef141e88`） | 已验收（2026-12-16 15:35，抽离共享展示组件并切断跨视图耦合，68 files / 285 tests 零警告全过） |
| T07 | accepted | 产品（0SHXCXVQM00W5） | T07-r2-20261216-1537 | `D:/SourceCodes/mywork/pomelo-orbit`（`feat/local-image-artifacts`） | 已验收（2026-12-16 15:40，全量 `task check`/`task test`/`go test -count=1` 全部通过） |

- 集成顺序与责任：`r1`（`T01` → `T02` || `T03` → `T04`）已交付为 `ef141e88`；`r2`（`T05` || `T06` → `T07`）在主目录 `D:/SourceCodes/mywork/pomelo-orbit`（分支 `feat/local-image-artifacts`）推进，`T05` 仅写 Go/SQL/Proto 与生成产物，`T06` 仅写非生成 `web/src/`，双方零写入重叠，验收后由主责完成 `T07`。
- 分配历史：
  - `2026-12-16 12:55`：`T01` / `T01-r1-20261216-1255` / 派发给 `后端开发（0SHXJ2A3R00VA）`（`antigravity` / `gemini-4-neon` / `high`），依据频道 `0SHXCV9H8036B` 用户消息 `seq: 5`。
  - `2026-12-16 13:01`：`T01` 验收通过（频道任务 `0SHXK06Q4016G` 已置 `done`）；并行派发 `T02`（`T02-r1-20261216-1301` → `后端开发（0SHXJ2A3R00VA）`）与 `T03`（`T03-r1-20261216-1301` → `前端开发（0SHXMMQ1G02YJ）`，`antigravity` / `gemini-4-neon` / `high`）。
  - `2026-12-16 13:07`：`T02`（`0SHXK12P802M2`）与 `T03`（`0SHXK132R01RJ`）验收通过，主责开始执行 `T04`（`T04-r1-20261216-1307` / `0SHXK38AC01N1`）。
  - `2026-12-16 13:10`：`T04` 全量门禁通过并产出 [验证报告](../verification/20261216-local-image-artifacts.md)，频道任务 `0SHXK38AC01N1` 已置 `done`。
  - `2026-12-16 15:31`：已完成上一轮 UI 调整提交 `ef141e88` 并在主目录 `D:/SourceCodes/mywork/pomelo-orbit` 切出 `feat/local-image-artifacts`；依据 `seq: 29`、`seq: 31` 并行派发 `T05`（`T05-r2-20261216-1531` → `后端开发（0SHXJ2A3R00VA）`）与 `T06`（`T06-r2-20261216-1531` → `前端开发（0SHXMMQ1G02YJ）`）。
  - `2026-12-16 15:35`–`15:37`：`T06`（`0SHYQ4ZAG034K`）与 `T05`（`0SHYQ4YKR00GY`）验收通过，主责执行 `T07`（`T07-r2-20261216-1537` / `0SHYQ7EE401W6`）。
  - `2026-12-16 15:40`：`T07` 全量门禁通过并更新验证报告，频道任务 `0SHYQ7EE401W6` 已置 `done`。

## Checks and review / 检查与审查记录

- 环境准备：已在工作区 `d:/sourcecodes/mywork/pomelo-orbit-1216` 就绪 `web/node_modules` 及 `./bin/{sqlc,buf,protoc-gen-go,golangci-lint,air}.exe`，`task deps` 验证通过。
- 检查入口：
  - `T01`：`task sqlc`、`task proto`、`go test -count=1 ./internal/infrastructure/database/... ./internal/repository/impl/sqlc/artifact_registry/... ./internal/repository/impl/sqlc/pipeline_run/...`
  - `T02`：`go test -count=1 ./internal/application/pipeline_run/... ./internal/api/http/handler/pipeline_run/... ./internal/api/mcp/orbit/...`
  - `T03`：`cd web && corepack pnpm lint:fix && corepack pnpm typecheck && corepack pnpm test`
  - `T04`：`task check`、`task test`、`go test -count=1 ./cmd/... ./internal/... ./sql`、`git diff --check`
- 待审关注点：MySQL 与 PostgreSQL 迁移 SQL 仅作静态/语法审查（若本地无对应实例，须在验证报告中明确标注未实库运行的范围）。
