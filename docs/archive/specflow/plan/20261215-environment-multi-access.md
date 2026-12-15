# Plan / 计划：多主机共享数据库下的环境多接入方式与节点隔离

最后修改时间: 2026-12-15 16:53:00

## Review status / 审查状态

Accepted

## Intent basis / 意图依据

- 依据已接受的 [Intent](../intent/20261215-environment-multi-access.md)（`Review status: Accepted`，Conflua 频道 `0SHM41RT800EW` `messageSeq: 9` 确认核心模型并授权按 SpecFlow 记录与拆分任务）。
- 覆盖全部验收标准 `A01`–`A07`：物理环境本体 1:1 保持、多接入方式 `environment_access` 与独立凭据、按控制面节点隔离启用 `environment_node_access`、`background_task` 节点认领、快照分层校验、Proto/HTTP/MCP/CLI/Handover 契约、Web 前端多接入管理 UI、运维脚本、项目 Skill 与活文档同步。

## Technical decisions / 技术设计与决策

### 1. 控制面节点标识（`orbit.node_id`）
- 在 `internal/config/config.go` 的 `OrbitConfig` 新增 `NodeId string`（`configs/config.yaml` 默认 `""`，环境变量 `POMELO_ORBIT_ORBIT__NODE_ID`），同步更新 `.env.example` 与配置文档。
- 新增集中规范化与校验逻辑：去除首尾空白并转小写，允许 `^[a-z0-9][a-z0-9._-]{0,127}$`（兼容 Windows/Linux 宿主机名，避免 PostgreSQL 区分大小写与 MySQL 不区分大小写导致跨库行为不一致）。
- 在 `internal/bootstrap` 的组合根统一解析有效 `nodeId`：优先使用 `cfg.Orbit.NodeId`，为空时回退规范化后的 `os.Hostname()`；若 `runtimepath.IsRunningInContainer()` 为真且未显式配置 `orbit.node_id`，启动时输出 `WARN` 提示固定 `POMELO_ORBIT_ORBIT__NODE_ID`。
- `localEnvironmentDisplay()` 同步携带 `NodeId`，确保 Web/MCP/CLI 与日志可见当前控制面节点身份；业务用例不直接读取 `os.Hostname()` 或环境变量。

### 2. 数据模型与三库迁移（`000067_environment_multi_access`）
- 严禁修改已执行迁移（`000001`–`000066`）。新增三库迁移 `sql/migration/{sqlite,mysql,postgres}/000067_environment_multi_access.{up,down}.sql`（若并行需求先行占号则顺延）并同步更新 `sql/schema/{sqlite,mysql}.sql` 与 SQLC 查询。
- **`environment` 表（1:1 归属 `Project`，物理运行时本体）**：
  - 保留字段：`id`、`project_id (UNIQUE)`、`code (UNIQUE)`、`platform (NOT NULL CHECK IN ('linux','windows'))`、`workspace_root`、`target_revision (>= 1)`、`gateway_application_id (UNIQUE)`、`created_at`、`updated_at`。
  - 存量迁移 `platform` 补齐规则：已有 `platform` 原样保留；为空时若 `SUBSTR(workspace_root, 2, 1) = ':'` 推导为 `'windows'`，否则 `'linux'`。
  - 移除单连接与 Probe 列：`target_type`、`host`、`port`、`username`、`host_key_fingerprint`、`host_identity_policy`、`last_probe_revision`、`last_probe_status`、`last_probe_at`、`last_probe_diagnostic`。
- **`environment_access` 表（1 Environment : N Access）**：
  - 列：`id`（PK，26 字符 ULID）、`environment_id`（FK `environment(id) ON DELETE RESTRICT`）、`name`（1..100 字符，`UNIQUE(environment_id, name)`）、`target_type`（`'local'|'ssh'`）、`local_slot`（`INTEGER NULL`，`local` 固定 `1`、`ssh` 固定 `NULL`，配 `UNIQUE(environment_id, local_slot)` 在三库统一强制单环境最多 1 条 `local`）、`local_node_id`（`TEXT/VARCHAR(128) NULL`，`ssh` 必空，`local` 存规范化节点 ID，仅存量迁移行可暂为空待认领）、`host`、`port (1..65535)`、`username`、`host_key_fingerprint`、`host_identity_policy ('negotiated'|'stable')`、`revision (>= 1)`、`last_probe_revision`、`last_probe_status`、`last_probe_at`、`last_probe_diagnostic`、`created_at`、`updated_at`。
  - 存量数据迁移：为每条既有 `environment` 生成 1 条初始 `environment_access`，直接复用 `environment.id` 作为初始 `access.id`（确定性、三库零 ULID 函数依赖）：
    - 原 `ssh` 行：`name = 'SSH'`、`target_type = 'ssh'`、`local_slot = NULL`、`local_node_id = NULL`，搬迁 SSH 字段与 Probe 字段，`revision = target_revision`；
    - 原 `local` 行：`name = 'Local'`、`target_type = 'local'`、`local_slot = 1`、`local_node_id = NULL`（不猜测共享库中原本机归属哪个节点），搬迁 Probe 字段，`revision = target_revision`。
- **`environment_credential` 表（0..1 per SSH Access）**：
  - 将外键列由 `environment_id` 重建为 `access_id (NOT NULL UNIQUE REFERENCES environment_access(id) ON DELETE RESTRICT)`，存量数据直接按 `access_id = environment_id` 无损迁移（与初始 `access.id` 精确对应）。
- **`environment_node_access` 表（按节点隔离启用状态）**：
  - 列：`environment_id`（FK `environment(id) ON DELETE CASCADE`）、`node_id`（NOT NULL）、`access_id`（FK `environment_access(id) ON DELETE CASCADE`）、`updated_at`。
  - 主键：`PRIMARY KEY (environment_id, node_id)`；辅以 `idx_environment_node_access_access (access_id)`。
  - 业务与持久化约束：`access_id` 必须属于 `environment_id`；当目标接入为 `local` 时，必须满足 `local_node_id == node_id`（若为存量 `local_node_id IS NULL` 行，执行「绑定到当前节点并启用」时在同一事务内原子写入 `local_node_id = node_id` 并 upsert 绑定）。
- **`deployment` 与 `pipeline_run` 表**：
  - 新增可空列：`environment_access_id`、`environment_access_revision`。存量历史行中 `environment_id IS NOT NULL` 者回填 `environment_access_id = environment_id`、`environment_access_revision = environment_target_revision`。
- **`background_task` 表**：
  - 新增 `target_node_id TEXT/VARCHAR(128) NOT NULL DEFAULT ''` 及复合索引 `idx_background_task_node_status_created (target_node_id, status, created_at)`。

### 3. 业务规则、运行时解析与事务边界
- **模型拆分（`internal/model/environment.go`）**：
  - `Environment` 保存物理本体（`Id`、`ProjectId`、`Code`、`Platform`、`WorkspaceRoot`、`TargetRevision`、`GatewayApplicationId`、`CreatedAt`、`UpdatedAt`）。
  - `EnvironmentAccess` 保存单条接入（`Id`、`EnvironmentId`、`Name`、`TargetType`、`LocalNodeId`、`SSH *EnvironmentSSHTarget`、`Revision`、`LastProbe*`、`CreatedAt`、`UpdatedAt`）。
  - `EnvironmentTarget`（用于 `environment/port.Target`）组合 `Environment` + 选中的有效 `Access` + 解密后的可选 `PrivateKey`；`TargetRunner` / `LocalRunner` / `SSHRunner` / `Traefik RouteManager` 统一基于 `target.Access.TargetType`、`target.Environment.Platform` 与 `target.Environment.WorkspaceRoot` 分发，绝不隐式降级本机。
- **目标解析（`TargetResolver`）**：
  - 构造时注入 `currentNodeId`。
  - `ResolveProjectTarget(ctx, projectId)`：加载 `Environment` → 查询 `environment_node_access(environment.Id, currentNodeId)` → 加载对应 `EnvironmentAccess`；未启用接入时返回 `KindValidation`（错误码 `environment_access_not_selected`）；若为 `local` 再次核验 `access.LocalNodeId == currentNodeId`；若为 `ssh` 校验 `HasHostKeyFingerprint()` 并按 `access.Id` 读取解密 `environment_credential`。
  - 另提供按指定 `accessId` 解析的方法（供 CLI `--access` 与按条 Probe 使用，仍校验成员权限与目标完整性）。
- **快照分层校验（`deployment` 与 `pipeline_run`）**：
  - **入队冻结**：记录 `environment_id`、`environment_target_revision`、`environment_access_id`、`environment_target_type`、`environment_access_revision`，以及 SSH 时的 `ssh_credential_id`、`ssh_credential_revision`。
  - **队列执行前校验（pending → running）**：校验上述全部快照字段与当前节点解析出的 `Environment + Access + Credential` 完全一致。
  - **历史 `pipeline_run` 读取日志/清理工作区（`runEnvironment` / `runtimeForRun`）**：仅校验 `run.EnvironmentId == environment.Id && run.EnvironmentTargetRevision == environment.TargetRevision`（物理工作目录未迁移），再通过**当前节点启用的 `Access`**（无论是 `local` 还是 `ssh`）打开工作区和日志流，实现跨主机无缝查看/清理历史流水线。
- **Worker 节点认领（`internal/queue/{task,worker}`）**：
  - `tasksvc.New(repo, defaultMaxAttempts, nodeId)` 入队写入 `target_node_id = nodeId`；
  - `worker.Config` 新增 `NodeId string`；`TaskToClaim` 与 `ClaimTask` 增加条件 `AND (target_node_id = '' OR target_node_id = sqlc.arg(node_id))`。
  - 同时保留 `worker.id` 作为 `locked_by` 标识（组合根中若 `worker.id == "default"` 可组合 `nodeId + ":" + workerId` 或保持配置语义，并在日志记录 `node_id`）。
- **事务边界**：
  - `POST /api/environment/access/:access_id/probe` 与 `POST /api/project-initialization/probe` 均注册在 `MutatingUnitOfWork` 排除列表中（`internal/bootstrap/http.go`）；Probe 在事务外执行 SSH/Docker 探测，再用条件更新 `RecordAccessHostKey` / `RecordAccessProbe` 短写入库。
  - `POST /api/environment/access/:access_id/ssh-command` 不含远端 I/O，保持在 HTTP 写 UoW 内原子写入或复用 `environment_credential`。
  - `DELETE /api/environment/access/:access_id` 在事务内检查无活动部署/流水线占用后，删除关联 `environment_node_access`、`environment_credential` 与 `environment_access`。
  - MCP 数据库写工具走 `addWriteTool`（事务），`orbit_probe_project_environment` 走 `addExternalWriteTool`（无外层事务）。
- **共享目标告警（`EnvironmentByTarget`）**：
  - 按每条接入分别检查是否存在其他活跃项目的接入冲突：`local` 比较 `(target_type='local', local_node_id)`，`ssh` 比较 `(target_type='ssh', host, port)`。
- **Handover 导出/导入（`internal/application/project_handover/`）**：
  - `TargetDefinition` 携带 `Platform`、`WorkspaceRoot`、`TargetRevision` 与 `Accesses []AccessDefinition`（每条含名称、类型、SSH 配置及加密私钥）；导出 `local` 接入时剥离源节点 `local_node_id`（导入后以未绑定 `local` 落地，供目标主机显式绑定），SSH 凭据按现行 Fernet 加解密流程处理。

### 4. API、Proto、MCP 与 CLI 契约
- **HTTP 单数路由（`internal/api/http/routes/environment.go`）**：
  - `GET /api/environment?project_id=...` → 返回环境本体、`current_node_id`、`local_display`、`active_access_id` 与 `accesses[]`；
  - `PUT /api/environment?project_id=...` → 更新 `platform` 与 `workspace_root`；
  - `POST /api/environment/access?project_id=...` → 创建 `local` 或 `ssh` 接入（含可选 `activate`，默认在当前节点可执行时为 `true`）；
  - `PUT /api/environment/access/:access_id?project_id=...` → 更新接入名称、SSH 参数或绑定未认领 `local` 到当前节点；
  - `DELETE /api/environment/access/:access_id?project_id=...` → 删除接入及其凭据与节点绑定；
  - `POST /api/environment/access/:access_id/activate?project_id=...` → 为当前节点启用该接入（存量未绑定 `local` 可一并绑定 `local_node_id = current_node_id`）；
  - `POST /api/environment/access/:access_id/ssh-command?project_id=...` → 创建/复用该接入的 SSH 凭据并返回公钥与初始化元数据；
  - `POST /api/environment/access/:access_id/probe?project_id=...` → 探测指定接入并记录结果与主机指纹；
  - `POST /api/environment/terminal/ticket` & `GET /api/environment/terminal` → 使用当前节点启用接入；
  - `/api/project-initialization/*` 保持原有端点，内部自动创建/更新环境本体 + 初始接入并为当前节点启用。
- **MCP `core` 工具集（`internal/api/mcp/orbit/core_tools.go`）**：
  - `orbit_get_current_project`：`environment_ready` 表示“环境存在且当前节点已启用接入”，并输出 `current_node_id`、`active_access_id` 与接入摘要；
  - `orbit_get_project_environment`：返回完整环境本体、当前节点信息与全部 `accesses`（不含私钥）；
  - `orbit_update_project_environment`：更新环境本体 `platform` 与 `workspace_root`；
  - `orbit_create_environment_access`：创建 `local` 或 `ssh` 接入（可选 `activate`）；
  - `orbit_update_environment_access`：更新指定 `access_id` 的名称或 SSH 字段；
  - `orbit_delete_environment_access`：删除指定 `access_id`；
  - `orbit_activate_environment_access`：在当前节点启用指定 `access_id`（存量未绑定 `local` 支持绑定并启用）；
  - `orbit_probe_project_environment`：接收可选 `access_id`（缺省为当前节点启用接入），在事务外探测。
- **CLI（`internal/api/cli/command.go`）**：
  - `pomelo-orbit cli env list [--json]`：列出当前成员可见且当前节点启用接入为 SSH 的项目（JSON 附带 `node_id`、`access_id`、`access_name`）；
  - `pomelo-orbit cli env access list --project CODE [--json]`：列出项目环境的全部接入方式、类型、绑定节点与当前节点启用标记；
  - `pomelo-orbit cli env access activate --project CODE --access ID_OR_NAME`：为当前节点启用指定接入（支持认领未绑定 `local`）；
  - `pomelo-orbit cli env exec / ssh / forward start`：默认使用当前节点启用的 SSH 接入，支持可选 `--access ID_OR_NAME` 显式指定目标 SSH 接入；`ForwardSpec` 同步记录 `access_id` 与 `access_revision`。

### 5. Web 前端、运维脚本、Skill 与文档
- **Web 前端（`web/src/`）**：
  - `EnvironmentPage.vue` 拆分为两大信息区块：
    1. **环境本体卡片**：展示 `platform`、`workspace_root`、`gateway` 与 `current_node_id`，支持弹窗编辑 `platform` / `workspace_root`；
    2. **接入方式列表**：以共享卡片/表格完整展示所有接入（ID 完整展示、名称、类型 `local`/`ssh`、目标地址或绑定节点、Probe 状态与时间使用 `web/src/utils/time.ts`、主机指纹与策略、共用目标提示、当前节点状态徽章），行内提供「在此节点启用 / 绑定本机并启用」、「探测」、「生成初始化命令（SSH）」、「编辑」、「删除」，顶部提供「新增接入方式」与「终端（基于当前启用接入）」。
  - `ProjectInitializationPage.vue`：保持现有向导步骤与交互体验，提交环境表单时透明适配新 Proto 契约。
- **运维脚本（`scripts/`）**：
  - `scripts/migrate_workspace.py`：改查 `environment` + `environment_access` + `environment_node_access` + `environment_credential(access_id)`，按当前主机 `node_id`（优先读取 `POMELO_ORBIT_ORBIT__NODE_ID` / 配置，回退规范化宿主机名）解析有效接入连接数据主机；迁移路径变更仅更新唯一 `environment.workspace_root` 与 `target_revision`，同步维护有效 `pipeline_run` 绑定。
  - `scripts/merge_orbit_databases.py`、`scripts/merge_orbit_databases.md` 与 `scripts/test_merge_orbit_databases.py`：把 `environment_access` 和 `environment_node_access` 纳入“按库保留、不同步”的环境配置表集合。
- **项目 Skill 与活文档**：
  - 更新 `.agents/skills/backend-architecture-governance/references/backend-boundaries.md`（更新 Environment 多接入、节点认领与事务排除边界）；
  - 更新 `docs/README.md`、`docs/handbook/concepts/core-model.md`、`docs/handbook/guides/environments.md`、`docs/handbook/operations/configuration.md`、`docs/handbook/reference/cli.md`、`docs/handbook/reference/mcp.md`；
  - 若用户在 Plan 审查中指定需新增仓内 Orbit 使用 Skill 或同步外部 Skill，在 `T04` 中一并执行。

## Implementation steps / 实施步骤

1. **T01（数据库三库迁移、节点配置、任务节点认领与核心后端）**：落地 `orbit.node_id`、迁移 `000067`、Schema/SQLC 生成、Model/Repository、`background_task` 节点认领、`environment` 多接入全用例与 `TargetResolver`、快照分层校验、Runner/Traefik/Handover/ProjectInit 适配，确保所有内层包与迁移测试独立编译通过（`task sqlc` 与 `./sql` + 内层包 `go test`）。
2. **T02（Proto、HTTP API、MCP 工具、CLI、Bootstrap 装配与后端全量测试）**：更新 Proto 并运行 `task proto`（同步产出 Go 与 TS 类型）、实现 HTTP/MCP/CLI 契约、`ForwardSpec` 与 `internal/bootstrap`（含 `nodeId` 注入、Probe 事务排除与 `pipeline_workspace`）适配、补齐并跑通后端单测、三库迁移/SQLite 持久化测试、HTTP/MCP/CLI 协议测试，确保 `task check` 与 `go test -count=1 ./cmd/... ./internal/... ./sql` 全绿。
3. **T03（Web 前端多接入管理 UI 与轻量单测，依赖 T02）**：基于最新 TS Proto 改造 `environment` API、表单组件、`EnvironmentPage.vue`、`EnvironmentTerminalDrawer.vue`、`ProjectInitializationPage.vue`、双语文案与轻量单测，跑通 `corepack pnpm lint:fix`、`corepack pnpm typecheck`、`corepack pnpm test`。
4. **T04（运维脚本、项目 Skill 与活文档同步，依赖 T02，与 T03 并行）**：适配 `scripts/migrate_workspace.py` 与 `scripts/merge_orbit_databases.py`（及测试）、更新项目 Skill 与 `docs/handbook/` / `docs/README.md` 活文档并核验链接与脚本测试。
5. **T05（集成审查与全量验收，依赖 T03、T04）**：主责审阅全部真实 `git diff`、独立复跑全量前后端/脚本/迁移门禁、核对 `A01`–`A07` 证据并交付 `docs/verification/20261215-environment-multi-access.md`。

## Tasks and coordination / 子任务与协调

- 方案修订、权威协调根与主责：`rev-1`，权威协调根 `d:/sourcecodes/mywork/pomelo-orbit`，主责 `架构（0SHM44VBC0333）`。
- 阶段授权：Conflua 频道 `0SHM41RT800EW` `messageSeq: 9`（Intent 确认与任务拆分）、`messageSeq: 11`（用户授权按 `$conflua:lead` 拉起 `antigravity` + `gemini-4-neon` 成员推进实现、统筹与验收）。

| ID | 任务文档 | 直接前置任务与版本要求 | 预期交付与验收归属 |
| --- | --- | --- | --- |
| T01 | `docs/task/20261215-environment-multi-access/T01-core-model-migration-and-worker-affinity.md` | 无（基线 `db8957a6`） | 三库迁移 `000067`、Schema/SQLC、`orbit.node_id`、`background_task` 节点认领、核心域/Runner/Traefik 适配；覆盖 `A01`、`A02`、`A03` |
| T02 | `docs/task/20261215-environment-multi-access/T02-proto-http-mcp-cli-contracts.md` | `T01`（已审查接受，核心域与 SQLC 就绪） | Proto 与 Go/TS 生成物、HTTP 单数路由、MCP `core` 工具集、CLI `env` 与 `env access` 命令、`internal/bootstrap` 装配、后端单测/迁移/协议全量通过；覆盖 `A01`–`A04`、`A07` 后端部分 |
| T03 | `docs/task/20261215-environment-multi-access/T03-web-environment-multi-access-ui.md` | `T02`（已审查接受，`web/src/gen/proto/` 已更新） | Web 环境页多接入管理、初始化向导、终端抽屉、双语文案与轻量单测；覆盖 `A05`、`A07` 前端部分 |
| T04 | `docs/task/20261215-environment-multi-access/T04-scripts-skills-and-handbook-sync.md` | `T02`（已审查接受，最终表结构与 MCP/CLI 契约定型） | `migrate_workspace.py` 与 `merge_orbit_databases.py` 适配、项目 Skill 与活文档更新、脚本测试；覆盖 `A06`、`A07` 脚本与文档部分 |
| T05 | `docs/task/20261215-environment-multi-access/T05-integration-review-and-verification.md` | `T03`、`T04`（均已审查接受） | 全量 `git diff` 审查、全量质量门禁复跑与 `docs/verification/20261215-environment-multi-access.md`；覆盖 `A01`–`A07` 终验 |

依赖图：`T01 → T02 → {T03, T04} → T05`。

| ID | 执行状态 | 执行者 | 分配编号 | 工作基线或交付位置 | 审查结论或阻塞 |
| --- | --- | --- | --- | --- | --- |
| T01 | accepted | 后端开发（`0SHMEMYDR012P`） | `A-T01-1` | 共享工作区（基线 `db8957a6`，已由主责顺手补齐 `view.go` 未绑定 `local` 平台匹配判断） | 已验收，`task sqlc`、`git diff --check` 与全部内层包/迁移测试独立复跑通过 |
| T02 | accepted | 后端开发（`0SHMEMYDR012P`） | `A-T02-1` | 共享工作区（承接 `T01`） | 已验收，`task proto`、`golangci-lint`（`0 issues`）与全量 Go 测试独立复跑通过 |
| T03 | accepted | 前端开发（`0SHMWWMSM02DG`） | `A-T03-1` | 共享工作区 `web/src/`（承接 `T02` 已生成 TS Proto） | 已验收，`lint:fix`、`typecheck`、`vitest`（62 文件 / 259 用例，0 警告）独立复跑通过，无 Reka 散落与非代码 12px |
| T04 | accepted | 后端开发（`0SHMEMYDR012P`） | `A-T04-1` | 共享工作区 `scripts/`、`.agents/skills/`、`docs/`（承接 `T02`） | 已验收，`py_compile`、`test_merge_orbit_databases.py`（17/17）、`git diff --check` 独立复跑通过 |
| T05 | accepted | 架构（`0SHM44VBC0333`） | `A-T05-1` | `docs/verification/20261215-environment-multi-access.md` | 已验收，全仓真实 diff 边界核验及全量前后端/脚本/迁移门禁独立复跑全绿 |

- 集成顺序与责任：
  - `T01`（频道任务 `T1` / `0SHMCR0SC03ES`）独占 `configs/`、`.env.example`、`sql/`、`internal/config/`、`internal/model/`、`internal/repository/`、`internal/gen/sqlc/`、`internal/queue/`、`internal/application/`、`internal/infrastructure/`；
  - `T02`（频道任务 `T2` / `0SHMCRZKM03R9`）独占 `proto/`、`internal/gen/proto/`、`web/src/gen/proto/`、`internal/api/{http,mcp,cli}/`、`internal/bootstrap/`、`cmd/server/` 及后端全量测试适配；
  - `T03`（频道任务 `T3` / `0SHMCTC5W0325`）严格限定 `web/src/`（不含 `web/src/gen/`）；
  - `T04`（频道任务 `T4` / `0SHMCTDGM031S`）严格限定 `scripts/`、`.agents/skills/`、`docs/README.md` 与 `docs/handbook/`；
  - `T05`（频道任务 `T5` / `0SHMCV85C01F2`）由主责完成合流审查、全量门禁与验证报告（动态状态同步维护于 Conflua 频道 `0SHM41RT800EW` 任务列表）。
- 分配历史：
  - `2026-12-15 15:37`：`T01`（频道任务 `T1`）分配给 `后端开发（0SHMEMYDR012P）`，编号 `A-T01-1`，依据频道 `0SHM41RT800EW` `messageSeq: 11`。
  - `2026-12-15 16:24`：`T01` 审查验收通过；立即将 `T02`（频道任务 `T2`）分配给 `后端开发（0SHMEMYDR012P）`，编号 `A-T02-1`，依据频道 `0SHM41RT800EW` `messageSeq: 11`。
  - `2026-12-15 16:40`：`T02` 审查验收通过；拉起 `前端开发（0SHMWWMSM02DG）` 并行派发 `T03`（频道任务 `T3`，编号 `A-T03-1`）与 `T04`（频道任务 `T4`，编号 `A-T04-1`，复用 `后端开发 0SHMEMYDR012P`），依据频道 `0SHM41RT800EW` `messageSeq: 11`。
  - `2026-12-15 16:49`：`T04` 与 `T03` 均审查验收通过；主责 `架构（0SHM44VBC0333）` 承接 `T05`（频道任务 `T5`，编号 `A-T05-1`）完成合流审查、全量门禁复跑与 `docs/verification/20261215-environment-multi-access.md` 验收闭环。

## Checks and review / 检查与审查记录

- **必跑检查入口**：
  - SQLC / Proto 代码生成：`task sqlc`、`task proto`
  - 后端静态检查与全量测试：`task check`、`task test`、`go test -count=1 ./cmd/... ./internal/... ./sql`
  - 前端检查与单测：`web/` 下 `corepack pnpm lint:fix`、`corepack pnpm typecheck`、`corepack pnpm test`
  - 脚本测试：`uv run pytest scripts/test_merge_orbit_databases.py`（或项目现有 Python 测试入口）与 `python -m py_compile scripts/migrate_workspace.py`
  - 差异与格式检查：`git diff --check`
- **恢复与回退策略**：
  - 本变更新增迁移 `000067` 提供对称 `down.sql`（单接入回退回单列 `environment`）；上线前建议先按 `scripts/merge_orbit_databases.md` / 备份文档对云端 PostgreSQL 执行 `dbtalk postgres dump` 备份。
  - 任意子任务未通过审查时仅回退或返工对应子任务范围，不向后兼容双轨保留旧列。
- **审查记录**：`rev-1` 已由用户授权进入实施与统筹验收（频道 `0SHM41RT800EW` `messageSeq: 11`），微调 `internal/bootstrap/**` 归口 `T02` 以保证 `T01` 内层包可独立编译与单测。`T01`–`T05` 全部审查通过，完整门禁与验收证据见 [Verification](../verification/20261215-environment-multi-access.md)。
