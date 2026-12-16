# Verification / 验证：多主机共享数据库下的环境多接入方式与节点隔离

最后修改时间: 2026-12-15 17:23:00

## Review status / 审查状态

Accepted

## Scope and integration / 范围与集成

- **意图与计划对齐**：对照已接受的 [Intent](../intent/20261215-environment-multi-access.md) 与 [Plan](../plan/20261215-environment-multi-access.md)（`rev-1`），全部 7 项验收标准（`A01`–`A07`）均已按当前设计直接实现，无新旧双轨兼容层，未触碰任何已执行迁移（`000001`–`000066`），工作区既有 11 个无关暂存文件保持原样未改动。
- **范围统计**：工作区未暂存变更共 228 个已有文件（`+8894 / -3870`）及 20 个新增文件（三库迁移 `000067_{up,down}.sql` 共 6 个、前端新增组件与单测 6 个、SpecFlow 过程文档 8 个）。
- **唯一计划微调**：`T01` 实施阶段将 `internal/bootstrap/**` 装配归口至 `T02`，以确保 `T01` 全部内层包与 SQLite 迁移单测可在 `internal/api/**` 适配前独立编译与验证；该微调未改变最终交付范围。
- **子任务有效交付与集成审查**：
  - **`T01`（频道任务 `T1` / `0SHMCR0SC03ES`，分配 `A-T01-1`，执行者 `后端开发`）**：`accepted`。交付 `orbit.node_id` 集中配置与校验、SQLite/MySQL/PostgreSQL 三库迁移 `000067_environment_multi_access.{up,down}.sql`、Schema 与 SQLC 生成、模型/仓储、`background_task.target_node_id` 写入与 Worker 节点认领、`environment` 多接入全用例与 `TargetResolver`、快照分层校验、Runner/Traefik/Handover/ProjectInit 适配。主责审查补充 `internal/application/environment/usecase/view.go` 中存量未绑定 `local` 接入的平台匹配判断与单测（`view_test.go`），复跑全部内层包与迁移测试通过。
  - **`T02`（频道任务 `T2` / `0SHMCRZKM03R9`，分配 `A-T02-1`，执行者 `后端开发`）**：`accepted`。承接 `T01`，交付 Proto 定义与 `task proto` Go/TS 代码生成、HTTP 单数路由与 Handler、MCP `core` 环境与多接入工具集（事务内 `addWriteTool` / 事务外 `addExternalWriteTool` / `ReadOnly` 过滤）、CLI `env` 与 `env access list|activate` 及 `--access` 参数、`internal/bootstrap/**` 节点 ID 解析（含容器内缺省 `WARN`）、`MutatingUnitOfWork` 排除 `/api/environment/access/:access_id/probe` 与 `pipeline_workspace` 适配。主责审查并独立复跑 `golangci-lint`（`0 issues`）与全量 Go 测试通过。
  - **`T03`（频道任务 `T3` / `0SHMCTC5W0325`，分配 `A-T03-1`，执行者 `前端开发`；主责 `架构` 按用户反馈二次对齐 `docs/frontend-design.md`）**：`accepted`。承接 `T02` 已生成 TS Proto，交付 `web/src/api/project/environment.ts`、`EnvironmentBaseDialog.vue`、`EnvironmentAccessDialog.vue`、`EnvironmentAccessTable.vue`、`EnvironmentPage.vue`、`EnvironmentTerminalDrawer.vue`、`ProjectInitializationPage.vue`、`useDeploymentDirectory.ts`、中英双语文案与轻量单测。按用户反馈对照 `docs/frontend-design.md` 完成原生 UI 语言对齐：回归纯 `DetailPageHeader` 顶栏与 `生成初始化命令`/`终端` 页面级入口、三张共享 `DetailInfoCard`（「基本信息」/「接入方式」/「部署就绪」）、子卡片 `#actions` `+ 添加`、单行 52px `.app-data-table`（一列一值、`<AppTruncatedText />`、无底色 `<AppBadge variant="status">`、`<AppTableTime />`、短动词操作与 `AppActionMenu`），无 `reka-ui` 散落与非代码 `12px`，未触碰 `web/src/gen/**` 与既有暂存 UI 文件，前端门禁复跑全绿。
  - **`T04`（频道任务 `T4` / `0SHMCTDGM031S`，分配 `A-T04-1`，执行者 `后端开发`）**：`accepted`。承接 `T02`，交付 `scripts/migrate_workspace.py`、`scripts/merge_orbit_databases.{py,md}`、`scripts/test_merge_orbit_databases.py`、项目 Skill `.agents/skills/backend-architecture-governance/references/backend-boundaries.md` 及 `docs/README.md`、`docs/handbook/{concepts/core-model,guides/environments,operations/configuration,reference/cli,reference/mcp}.md`。主责审查并独立复跑 `py_compile` 与 17/17 单元测试通过。
  - **`T05`（频道任务 `T5` / `0SHMCV85C01F2`，主责 `架构`）**：`accepted`。完成全仓 diff 边界核验、独立复跑全部质量门禁并产出本验证报告。

## Acceptance results / 验收结果

| 验收 ID | 结果 | 证据或未满足原因 |
| --- | --- | --- |
| A01 | 通过 | 三库迁移 `sql/migration/{sqlite,mysql,postgres}/000067_environment_multi_access.{up,down}.sql` 保持 `environment` 单项目 1:1 物理本体并提升 `platform` 必填；`environment_access` 通过 `local_slot` + `UNIQUE(environment_id, local_slot)` 在三库统一强制单环境至多 1 条 `local`（存量 `local` 迁移后 `local_node_id = NULL`）并支持多条 `ssh` 独立 Probe 状态；`environment_credential` 外键迁至 `access_id UNIQUE`；`environment_node_access` 主键 `(environment_id, node_id)`；已执行迁移 `000001`–`000066` 零改动。`internal/infrastructure/database` 与 `internal/repository/impl/sqlc/{environment,environment_credential}` 测试全绿。 |
| A02 | 通过 | `configs/config.yaml`、`.env.example`、`internal/config/**` 与 `internal/bootstrap` 实现 `orbit.node_id`（`POMELO_ORBIT_ORBIT__NODE_ID`）集中校验与宿主机名规范化回退（容器缺省输出 `WARN`）。`internal/application/environment/usecase/{access,target,configuration,credential_lifecycle_integration,view}_test.go` 验证节点 A 启用 `local`、节点 B 启用 `ssh` 互不覆盖或删除凭据，跨节点 `local` 启用/探测与平台不匹配认领被拒绝，未启用接入返回 `environment_access_not_selected` 且绝不回退本机。 |
| A03 | 通过 | `background_task` 增加 `target_node_id` 与复合索引；`internal/queue/{task,worker}` 与 `internal/repository/impl/sqlc/task/repository_test.go` 验证任务按受理节点入队且 Worker 仅认领 `target_node_id = '' OR target_node_id = node_id`。`deployment` 与 `pipeline_run` 用例测试验证排队执行前校验完整环境/接入/凭据快照，历史 `pipeline_run` 日志读取与工作区清理仅校验 `environment_id + environment_target_revision` 并走当前节点启用接入。 |
| A04 | 通过 | `proto/orbit/v1/{environment,project_initialization}/*.proto` 与 `task proto` 生成物同步；HTTP 单数路由 `/api/environment` 与 `/api/environment/access/*` 完备，`/api/environment/access/:access_id/probe` 已登记于 `internal/bootstrap/http.go` `MutatingUnitOfWork` 排除表并由测试覆盖；MCP `core` 完整支持环境与多接入增删改/启用/探测及 `orbit_get_current_project` 就绪态与 `ReadOnly` 隔离；CLI 支持 `cli env list/exec/ssh/forward`（含 `--access`）及 `cli env access list/activate`；`project_initialization` 与 `project_handover` 适配并通过全套协议、Schema 与用例测试。 |
| A05 | 通过 | `EnvironmentPage.vue` 严格对齐 `docs/frontend-design.md` 与原环境页结构：纯 `DetailPageHeader` 顶栏配 `生成初始化命令`（当前 SSH 时）与 `终端` 按钮；下方依次为「基本信息」（平台/工作目录/当前节点/当前接入/网关，可编辑）、「接入方式」（`#actions` `+ 添加` 与贴顶单行 `.app-data-table`：名称/类型/目标/无底色状态徽章/探测状态/`AppTableTime`/单行短动词与 `AppActionMenu`）、「部署就绪」（当前节点启用接入的完整探测状态/时间/主机身份校验/指纹/诊断及 `探测` 按钮）；`EnvironmentBaseDialog.vue` 与 `EnvironmentAccessDialog.vue` 含内联校验、防重复提交与错误聚焦；无底层 `reka-ui` 引用与非代码 `12px` 字号；62 文件 / 259 前端单测全绿。 |
| A06 | 通过 | `scripts/migrate_workspace.py` 与 `scripts/merge_orbit_databases.{py,md}` 及 `scripts/test_merge_orbit_databases.py` 适配 `environment_access`/`environment_node_access`/`environment_credential(access_id)` 并通过 `py_compile` 与 17/17 单测；`.agents/skills/backend-architecture-governance/references/backend-boundaries.md` 与 `docs/README.md`、`docs/handbook/{concepts/core-model,guides/environments,operations/configuration,reference/cli,reference/mcp}.md` 全部同步更新并核验链接零错误。 |
| A07 | 通过 | 主责独立复跑 `task check`、`task test`、`go test -count=1 ./cmd/... ./internal/... ./sql`、前端 `lint:fix`/`typecheck`/`test`、Python `py_compile` 与 `unittest`、`git diff --check` 全部通过，详见下方检查结果。 |

## Check results / 检查结果

| 命令或检查 | 实际结果或未运行原因 |
| --- | --- |
| `task check` | 通过（48s，exit 0：`vue-tsc --noEmit`、`eslint src --cache`、`prettier src --check`、`golangci-lint config verify`、`golangci-lint fmt --diff`、`golangci-lint run` 输出 `0 issues.`） |
| `task test` | 通过（26s，exit 0：前端 Vitest `62 test files / 259 tests passed` + Go `-tags=unit` 全部应用/模型/通用/队列包通过） |
| `go test -count=1 ./cmd/... ./internal/... ./sql` | 通过（54s，exit 0：无缓存全量 Go 测试，含 `cmd/server`、`internal/api/{http,mcp,cli}`、`internal/bootstrap`、`internal/application/**`、`internal/infrastructure/**`、`internal/queue/**`、`internal/repository/**`、`internal/test/e2e` 全绿） |
| `cd web && corepack pnpm lint:fix && corepack pnpm typecheck && corepack pnpm test --reporter=default --silent=false --no-color` | 通过（15s，exit 0：`62 passed (62)` / `259 passed (259)`，0 Vue/Vitest 警告） |
| `python -m py_compile scripts/migrate_workspace.py scripts/merge_orbit_databases.py` | 通过（exit 0） |
| `uv run --with cryptography python -m unittest -v scripts/test_merge_orbit_databases.py` | 通过（0.175s，exit 0：`Ran 17 tests — OK`） |
| `git diff --check` | 通过（exit 0，无空白或冲突标记错误） |
| `rg -n "reka-ui\|text-xs\|12px" web/src/components/environment web/src/views/environment` | 通过（0 匹配） |
| 既有 11 个无关暂存文件保护检查（`git diff --cached --name-status` + `git diff -- <11 files>`） | 通过（11 个预暂存文件在工作树无任何额外修改） |
| 真实云端 PostgreSQL / MySQL 双主机同时在线交叉联调、实机 Windows/Linux SSH & Docker 端到端与浏览器手工点击验证 | 未运行（需两台在线宿主机、共享云端 PostgreSQL/MySQL 实例与真实 Docker/SSH 目标环境；本地未启动或重启开发服务器） |

## Risks and conclusion / 风险与结论

- **结论**：本变更满足 `A01`–`A07` 全部自动化验证与静态架构审查标准，已具备合入与实机联调条件。
- **上线与实机操作注意事项**：
  1. **云库备份与存量 `local` 认领**：对生产/云端共享 PostgreSQL 或 MySQL 执行迁移 `000067` 前，建议先做逻辑备份（如 `dbtalk postgres dump`）；迁移完成后原 `local` 接入处于 `local_node_id = NULL`（待认领）状态，请在各自对应的宿主机 Web 环境页点击「绑定当前节点并启用」或通过 `pomelo-orbit cli env access activate` / MCP `orbit_activate_environment_access` 显式认领，切勿在错误主机认领他机本机接入。
  2. **容器化部署 `orbit.node_id`**：容器重建会导致宿主机名变化，容器部署务必在配置或环境变量中显式固定 `POMELO_ORBIT_ORBIT__NODE_ID`（未配置时启动日志会输出 `WARN`）。
  3. **`scripts/migrate_workspace.py` 历史遗留提示**：该脚本既有 `LOCK TABLE` 语句仍包含迁移 `000066` 已删除的 `artifact` 表名（本轮未越界修改历史表清理），后续若实际执行工作区迁移脚本可一并清理该表名。
  4. **未运行外部环境项**：真实云端双机（如 `wh-zl-wangm25` 与 `DESKTOP-5C03B03`）同时在线交叉部署、A 机本机流水线在 B 机经 SSH 读日志/清理、以及 Web UI 实机浏览器交互需待部署到目标主机后做现场冒烟确认。
- **待用户确认事项**：
  1. 是否继续执行 Git 提交（注意暂存区已有 11 个先前的无关改动，提交时需明确范围）以及将本次 SpecFlow 文档归档至 `docs/archive/specflow/`？
     - 建议提交信息：`feat(environment): support multi-access methods and per-node activation`
  2. 仓库外是否还有独立的 Orbit Skill 需要按新 MCP/CLI 契约同步？
  3. 本轮任务拉起的 2 名临时协作角色（`后端开发`、`前端开发`）是否保留或关闭清理？
