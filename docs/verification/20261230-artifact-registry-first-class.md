# Verification / 验证：artifact-registry-first-class

最后修改时间: 2026-12-30 13:14:30

## Review status / 审查状态

Accepted

## Scope and integration / 范围与集成

- **对照基线与文档**：
  - 工作目录：`d:/sourcecodes/mywork/pomelo-orbit`，基线提交 `c4e0f481`（当前工作区变更 109 个已跟踪文件 + 新增迁移、实现、测试与 SpecFlow 文档，历史迁移文件零修改）。
  - 意图文档：[docs/intent/20261230-artifact-registry-first-class.md](../intent/20261230-artifact-registry-first-class.md)（`Accepted`，验收标准 `A01`–`A06`）。
  - 总计划与子任务：[docs/plan/20261230-artifact-registry-first-class.md](../plan/20261230-artifact-registry-first-class.md)（Rev 1，`Accepted`），子任务 `T01`、`T02`、`T03` 已合流，本报告记录 `T04`（频道任务 `T5`）首轮独立审查发现的 5 项阻断缺陷（`D01`–`D05`）与 2 项加固建议，以及第二轮独立源码复核与全量门禁复验结果。
- **子任务集成核查**：
  - **T01（Schema、核心领域、Proto、HTTP/MCP）**：
    - 三库新增 `000077_artifact_registry_first_class.{up,down}.sql` 未修改任何历史迁移文件；SQLite/MySQL/`sql/schema/mysql.sql` 56 项外键一致性测试通过；`artifact_registry` 双可空凭据（`push_credential_id`/`pull_credential_id`）、`/api/artifact-registry` 与 `/api/artifact` 一次性路由切换（零 `/api/ci/artifact*` 别名、零旧单列 `credential_id` 兼容层）、`EffectiveServicePlanHash` 纳入 `ArtifactRegistryId`、`UpdateVersionComponentBasic` 脏血缘清理、`pipelinesvc`/`pipelinerunsvc` 强制 `PushCredentialId` 均已验证到位。
    - 首轮发现的 `D01`、`D02`、`D04` 及非法 `scope` 校验加固均已在二轮复核源码、生成代码与补测中确认闭环。
  - **T02（共享 `dockerauth` 底座与 CD 隔离鉴权）**：
    - 共享 `internal/infrastructure/runner/dockerauth` 已被 CI（`pipeline/docker.go`、`ssh/pipeline.go`）与 CD（`local/runtime.go`、`ssh/runtime.go`）复用；`deploy`、`restart` 与 `gateway` 均在受理期严格基于显式 `ArtifactRegistryId`（无运行时按 host 隐式猜测）校验与冻结非敏感 `registry_auth_targets` 到 `options_json`，执行期于 `StageWorkspace` 前解密凭据，通过临时隔离 `docker --config`（无 `credsStore`）+ stdin 登录执行 `compose up`，成功/失败/取消（SSH 使用 `context.WithoutCancel` 30s 超时）全路径清理临时目录且不修改宿主机 `~/.docker/config.json`，日志与错误经 `RedactingWriter`/`RedactSecrets` 脱敏。
    - 首轮提出的 SSH `client.MkdirAll(root)` 非阻塞加固建议已在 `internal/infrastructure/runner/ssh/runtime.go:219-222` 完成落地。
  - **T03（前端一等制品仓库、组件绑定与文档）**：
    - 前端 API 路由已切换至 `/api/artifact-registry` 与 `/api/artifact`，零 `/api/ci/artifact*` 与旧 `.credential_id` 残留；制品仓库推/拉双凭据编辑与清空、组件显式仓库绑定与跨项目共享制品选用、`ArtifactPage` 范围切换、既有 `PipelineImagePushCard.vue` 弹窗改动（移除阶段副标题 + 只读 `<AppInput id="archive-preview" />`）及 `PipelineImagePushCard.test.ts` 均完整保留；符合共享组件、非代码文字不使用 `12px`/`text-xs`、表格 ID 列完整展示规范；`docs/README.md` 已更新且旧草案 `docs/intent/20261215-cd-registry-pull-auth.md` 已归档至 `docs/archive/specflow/intent/20261215-cd-registry-pull-auth.md`。
    - 首轮发现的 `D03`（本地制品跳转误带 `scope=shared`）与 `D05`（5 文件 Prettier 格式不通过）均已在二轮复核修复、补测与 `task check` 全绿中确认闭环。

## Acceptance results / 验收结果

| 验收 ID | 结果 | 核验证据 |
| --- | --- | --- |
| A01 | 通过 | 三库新增 `000077_artifact_registry_first_class.{up,down}.sql`（零历史迁移改动）、`sql/schema/mysql.sql`、`sqlc.yaml`、Proto、HTTP（`/api/artifact-registry`、`/api/artifact`，零 `/api/ci/*` 别名）与 MCP 契约一致；双可空凭据支持独立配置与清空，CI 归档强制校验 `push_credential_id`；删除被 `pipeline_stage_registry`/`version_component` 引用的仓库或被 `push_credential_id`/`pull_credential_id` 引用的凭据均受 `ON DELETE RESTRICT` 保护并返回 `409 Conflict`；三库 `000077.up.sql` 回填均已补齐 `artifact_registry` 存在性校验，`TestArtifactRegistryFirstClassMigrationBackfillAndForeignKeys` 与 `TestMySQLForeignKeyParityWithSQLiteAndSchema` 全绿（**D01 已关闭**）。 |
| A02 | 通过 | 创建/编辑版本组件（Web `ComponentBasicDialog` 与 MCP `orbit_create_version`/`orbit_create_version_component`/`orbit_update_version_component_basic`）支持公开镜像、托管制品仓库前缀强校验（`model.ValidateImageMatchesRegistry`）与选用共享仓库制品；CI `ForkVersionForBuild` 透传 `artifact_registry_id`；`UpdateVersionComponentBasic` 修改 `image`/`artifact_registry_id` 自动清理脏 `artifact_*`；`EffectiveServicePlanHash` 已纳入 `ArtifactRegistryId`；`planDefinitionVersions` 保留 `ArtifactRegistryId` 并清空 `ArtifactId`/`Artifact`；`VersionComponentDetail.vue` 与 `ApplicationNodeDetails.vue` 仅在 `artifact_registry_id` 非空时附加 `scope=shared`（**D03 已关闭**）；`resolveComponentImageBinding` 已校验 `reqArtifactId` 对应 `artifact_registry_id` 存在性，`CreateVersionComponent` 与 `versionWriteError` 均已映射 `ErrMissingReference -> KindValidation`（**D04 已关闭**）。 |
| A03 | 通过（本地单测与模拟 SSH/SFTP 服务端全绿；外部真机无缓存 SSH 未运行） | `deploy`、`restart` 与 `gateway` 均经 `command.go` → `resolveRegistryAuthTargets` 按显式 `ArtifactRegistryId`（零运行时按 host 猜测）校验仓库、解密校验拉取凭据、拦截同规范化 host 不同 `credential_id` 冲突（`409 Conflict`），仅冻结非敏感 `registry_auth_targets` 到 `options_json`，`command_text` 零明文；`ExecutionService.renderAndDeployWithOptions` 在 `StageWorkspace` 前解密凭据；本机与 SSH（Linux `0700`/`0600` + `client.MkdirAll(root)`、Windows PowerShell `-EncodedCommand` + stdin）通过共享 `dockerauth` 底座隔离执行 `docker --config <dir> login --password-stdin` 与 `compose up`，成功/失败/取消（SSH `context.WithoutCancel` 30s 超时）全路径清理临时目录且不修改 `~/.docker/config.json`，日志与错误均经 `RedactingWriter`/`RedactSecrets` 脱敏。`dockerauth`、`deployment/usecase`、`localrunner`、`sshrunner` 测试全绿；外部真机无缓存拉取见下方未运行项说明。 |
| A04 | 通过 | `GET /api/artifact-registry/:registry_id/artifact`、`GET /api/artifact?scope=shared`、`GET /api/artifact/:id?scope=shared`、MCP `orbit_list_artifacts`/`orbit_get_artifact` 与前端仓库详情/组件编辑器均按 `project_member` 跨项目返回 `storage_type='registry'` 制品，`storage_type='local'` 严格项目隔离；非法 `scope` 在 HTTP 与 MCP 入口均明确返回 `KindValidation`；`sql/query/artifact_registry/registry_artifact.sql` 全部 5 处 `version_component` 子查询及重新生成的 `internal/gen/sqlc/artifact_registry/registry_artifact.sql.go` 均已限定 `a.project_id = ra.project_id`，`TestSharedRegistryArtifactsMembershipAndVersionComponentFK` 验证跨项目绑定不会泄露他项目应用/版本/组件元数据（**D02 已关闭**）。 |
| A05 | 通过 | 前端 API 已切换至 `/api/artifact-registry` 与 `/api/artifact`，`docs/README.md` 核心模型表已补充 `Artifact Registry` 与 `Artifact` 一级对象；旧草案 `docs/intent/20261215-cd-registry-pull-auth.md` 已归档至 `docs/archive/specflow/intent/20261215-cd-registry-pull-auth.md`；既有 `PipelineImagePushCard.vue` 弹窗改动与 `PipelineImagePushCard.test.ts` 完整保留；无散落 `reka-ui` 原语、非代码 `12px`/`text-xs` 或表格 ID 列截断。 |
| A06 | 通过 | `task check`（前端 `typecheck`、`lint`、`format` + Go `golangci-lint config verify`/`fmt --diff`/`run`）、`task test`（Web 135 文件 457 用例 + Go `-tags=unit` 核心包）、全量无缓存 `go test -count=1 ./cmd/... ./internal/... ./sql` 与 `git diff --check c4e0f481` 全部通过（**D05 已关闭**）。 |

## Round 1 findings and Round 2 resolution / 首轮缺陷与二轮复验闭环

| 编号 | 级别 / 关联 | 首轮问题摘要 | 二轮复核修复与补测证据 | 状态 |
| --- | --- | --- | --- | --- |
| D01 | 高（A01） | 三库 `000077.up.sql` 回填 `version_component.artifact_registry_id` 未校验 `artifact_registry` 存在性，历史已删仓库关联记录会导致 MySQL/PG 迁移外键报错或 SQLite 悬空外键 | SQLite (`000077.up.sql:68-70`)、Postgres (`000077.up.sql:29-31`) 已补充 `AND EXISTS (SELECT 1 FROM artifact_registry AS ar WHERE ar.id = ra.artifact_registry_id)`，MySQL (`000077.up.sql:25`) 已补充 `INNER JOIN artifact_registry AS ar ON ar.id = ra.artifact_registry_id`；`internal/infrastructure/database/artifact_registry_first_class_migration_test.go:25-37,59,72-80` 补测历史已删仓库制品回填 `NULL` 与 `pragma_foreign_key_check` 归零 | 已闭环 |
| D02 | 高（A04） | `sql/query/artifact_registry/registry_artifact.sql` 5 条查询的 `LEFT JOIN version_component` 子查询未限定 `a.project_id = ra.project_id`，跨项目绑定后会向产出方无权限成员泄露消费方应用/版本/组件元数据 | `sql/query/artifact_registry/registry_artifact.sql` 全部 5 处子查询（`ListRegistryArtifacts`、`ListRegistryArtifactsByRun`、`RegistryArtifactById`、`ListSharedRegistryArtifacts`、`SharedRegistryArtifactById`）均改为 `JOIN version AS v ... JOIN application AS a ... WHERE vc.artifact_id = ra.id AND a.project_id = ra.project_id` 且 `internal/gen/sqlc/artifact_registry/registry_artifact.sql.go` 已同步重生成；`internal/repository/impl/sqlc/artifact_registry/repository_test.go:472-502` 对 5 个读取接口全量断言 `assertNoCrossProjectLeak` | 已闭环 |
| D03 | 高（A02） | `VersionComponentDetail.vue` 与 `ApplicationNodeDetails.vue` 对 `artifact_id` 链接无条件附加 `scope: 'shared'`，导致同项目 `storage_type='local'` 制品点击 404 | `web/src/views/application/VersionComponentDetail.vue:90` 与 `web/src/views/application/components/ApplicationNodeDetails.vue:130` 改为 `query: component.artifact_registry_id ? { scope: 'shared' } : undefined`；新增 `web/src/views/application/components/ApplicationNodeDetails.test.ts`（2 用例）分别验证托管制品带 `scope=shared`、本地制品不带 `scope` | 已闭环 |
| D04 | 中（A02） | 按 `artifact_id` 绑定历史已删仓库制品时未校验 `artifact_registry_id` 存在性，且 `CreateVersionComponent`/`versionWriteError` 未映射 `ErrMissingReference`，导致创建接口返 500 | `internal/application/application/usecase/version_component.go:395-412` 查验 `s.artifactRegistries.ArtifactRegistry`（显式传已删仓库返 `KindValidation`，未显式传则清 `regIdCopy = nil` 安全绑定）；`version_component.go:66-68` 与 `version.go:34-36` 补齐 `ErrMissingReference -> KindValidation`；`component_registry_binding_test.go:139-210` 补齐单测断言 | 已闭环 |
| D05 | 中（A06） | `task check` 在前端 Prettier 格式检查阶段报 5 个文件未格式化 | 已在 `web/` 执行格式化，二轮 `task check` 端到端通过（exit 0） | 已闭环 |
| 加固 #1 | 非阻塞（A03） | SSH 创建隔离配置目录前未确保 `workspaceRoot` 目录存在 | `internal/infrastructure/runner/ssh/runtime.go:219-222` 已在 `client.Mkdir(configDir)` 前补充 `client.MkdirAll(root)` | 已落实 |
| 加固 #2 | 非阻塞（A04） | `GetArtifact`（HTTP/MCP）未对非法 `scope` 返回明确 `KindValidation` | `internal/api/http/handler/pipeline_run/artifact.go:59-72` 与 `internal/api/mcp/orbit/ci_run_tools.go:94-104` 均已校验非法 `scope` 返回 `KindValidation`（`"scope must be project or shared"`），并在 `handler/pipeline_run/handler_test.go:338-348` 与 `mcp/orbit/ci_run_tools_test.go:176-178` 补齐单测 | 已落实 |

## Check results / 检查结果

| 命令或检查 | 实际结果或未运行原因（二轮复验实测） |
| --- | --- |
| `git diff --check c4e0f481` | **通过**（exit 0，无空白/换行格式错误；历史 `sql/migration/` 变更数为 0） |
| `task check` | **通过**（exit 0，66.84s）：依次通过 `web` `typecheck`（`vue-tsc --noEmit`）、`lint`（`eslint`）、`format`（`prettier --check`）以及 Go `./bin/golangci-lint config verify`、`fmt --diff ./cmd/... ./internal/... ./sql`、`run ./cmd/... ./internal/... ./sql` |
| `task test` | **通过**（exit 0，18.86s）：前端 `vitest run --passWithNoTests` **135 文件 457 用例全绿**（13.32s，含新增 `ApplicationNodeDetails.test.ts` 2 用例）；Go `-tags=unit` 核心包全绿 |
| `go test -count=1 ./cmd/... ./internal/... ./sql` | **通过**（exit 0，2m36.12s，无缓存全量实测）：涵盖 `internal/infrastructure/database`（123.792s，含三库迁移与 56 项外键一致性校验）、`internal/infrastructure/runner/{docker,dockerauth,local,pipeline,ssh,target}`、`internal/application/{application,artifact_registry,deployment,pipeline,pipeline_run}/usecase`、`internal/repository/impl/sqlc/{application,artifact_registry,credential}`、`internal/api/http/handler/{artifact_registry,pipeline_run}`、`internal/api/http/routes`、`internal/api/mcp/orbit`、`internal/test/e2e`（36.148s）全包通过 |
| 静态残留审计（`/api/ci/artifact*`、旧 `credential_id`、历史迁移、Vue 规范） | **通过**：`/api/ci/artifact*` 仅见于 `internal/api/http/routes/pipeline_run_test.go` 禁止注册断言；历史迁移零修改；变更 `.vue` 无新增 `12px`/`text-xs` 或散落 `reka-ui` 原语 |
| 外部真机无缓存 SSH（Linux/Windows）私有镜像拉取部署 | **未运行**：当前验收处于本地开发/测试环境，未连接外部真机节点执行实际无缓存私有仓库镜像拉取；登录隔离、目录权限、stdin 传密、错误脱敏与成功/失败/取消路径清理均已由 `dockerauth`、`localrunner` 及内置 SFTP+SSH 测试服务端的 `sshrunner` 单测覆盖 |

## Risks and conclusion / 风险与结论

- **最终验收结论**：**通过（Accepted）**。`A01`–`A06` 验收标准全部满足，首轮发现的 5 项阻断缺陷（`D01`–`D05`）及 2 项非阻塞加固建议均已核验真实源码与补测闭环，全量 `task check`、`task test`、`go test -count=1 ./cmd/... ./internal/... ./sql` 与 `git diff --check` 全部通过，可交付合入。
- **已知剩余风险与后续关注点**：
  1. **外部真机无缓存 SSH 私库拉取回归**：当前仅在本地内置 SSH/SFTP 测试服务端验证了协议与目录生命周期，建议在联调/预发环境针对 Linux 与 Windows SSH 目标节点各执行一次无本地镜像缓存的私库 `deploy` / `restart` 实测回归。
  2. **同 host 多凭据冲突策略**：同一 Compose 部署内若不同组件显式绑定规范化后同 `host` 但不同 `pull_credential_id` 的仓库，系统按设计在受理期 Fail-Fast 返回 `409 Conflict`（符合总计划约定）。
  3. **跨 Orbit 实例导入引用校验**：跨不同实例通过 `project_handover` 导入含 `artifact_registry_id` 的应用定义时，若目标实例无对应仓库 ID，已通过 `D04` 的 `ErrMissingReference -> KindValidation` 映射返回明确 `400` 提示（不会返回 500）。

## Follow-up UI refinement / 后续界面精简复验（2026-12-30 13:14）

- **调整内容**：
  1. 移除 `ArtifactPage.vue`、`ArtifactRegistryDetail.vue`、`ArtifactDetail.vue` 中的「跨项目」徽章及跨项目说明文案（保留非当前项目来源信息纯文本降级及制品详情 `?scope=shared` 安全链接）。
  2. 移除 `ArtifactPage.vue` 工具栏的「当前项目 / 共享仓库」分段控件及「筛选存储类型」下拉框，精简 `artifactFilter.ts`（选中制品仓库时自动按 `scope=shared` 查询该仓库下可达已推送制品）。
  3. 重构 `ComponentBasicDialog.vue` 镜像来源为互斥二选一（`自定义镜像` vs `制品仓库`）：`制品仓库` 模式下仅展示必填「制品仓库 *」+「制品选择 *」（由「从仓库制品选择」改名），不渲染手动镜像输入框；`自定义镜像` 模式下仅展示必填「镜像 *」并在编辑切换时清空绑定；删除无引用的 `web/src/utils/artifactRegistry.ts` 与测试。
  4. 移除 `VersionComponentsCard.vue` 中的「制品血缘」列（恢复 `min-w-[960px]`，保留「制品仓库」列）。
- **复验结果**：`task check`（exit 0，54s）、`task test`（exit 0，19s，Web 134 文件 452 用例 + Go `-tags=unit` 全绿）、`git diff --check`（exit 0）全部通过。
