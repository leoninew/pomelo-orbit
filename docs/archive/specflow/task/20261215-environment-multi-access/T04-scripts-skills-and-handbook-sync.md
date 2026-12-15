# Task / 子任务 T04：scripts-skills-and-handbook-sync

最后修改时间: 2026-12-15 15:37:00

## Review status / 审查状态

Accepted

## Parent and scope / 父任务与范围

- 总意图与权威总计划：`docs/intent/20261215-environment-multi-access.md`、`docs/plan/20261215-environment-multi-access.md`（`T04`，`rev-1`）。
- 交付与验收：适配 `scripts/migrate_workspace.py` 与 `scripts/merge_orbit_databases.py`（含文档与测试），更新项目 Skill（`.agents/skills/backend-architecture-governance/` 及用户确认需新增/同步的 Orbit Skill）和全部受影响活文档；覆盖 `A06` 与 `A07` 脚本/文档部分。
- 工作范围与直接依赖：
  - **直接前置任务**：`T02`（已审查接受，最终数据库表结构、MCP 工具名与 CLI 子命令已定型；与 `T03` 写入完全隔离可并行）。
  - **可写文件**：
    - `scripts/migrate_workspace.py`
    - `scripts/merge_orbit_databases.py`、`scripts/merge_orbit_databases.md`、`scripts/test_merge_orbit_databases.py`
    - `.agents/skills/**`
    - `docs/README.md`、`docs/handbook/concepts/core-model.md`、`docs/handbook/guides/environments.md`、`docs/handbook/operations/configuration.md`、`docs/handbook/reference/cli.md`、`docs/handbook/reference/mcp.md`
  - **禁止修改**：`internal/**`、`cmd/**`、`sql/**`、`proto/**`、`web/**`。
- 技术方案与检查：
  1. **`scripts/migrate_workspace.py` 适配**：
     - 读取当前主机 `node_id`（优先读取配置/环境变量 `POMELO_ORBIT_ORBIT__NODE_ID`，回退规范化 `socket.gethostname()`）；
     - 更新 `select_environment`、`inventory`、`connection_for`、`same-host-environments`、`build_mutations`：从 `environment` + `environment_access` + `environment_node_access` + `environment_credential(access_id)` 加载当前节点启用的接入与凭据；
     - `workspace_root` 迁移继续原子更新唯一的 `environment` 本体行与 `target_revision`；`pipeline_run` 快照搬运仅依赖环境本体与有效接入绑定，避免路径搬迁破坏多接入记录。
  2. **`scripts/merge_orbit_databases.py` 适配**：
     - 将 `environment_access` 与 `environment_node_access` 加入“按库保留、不同步”表清单（与 `environment`、`environment_credential` 同级），同步更新 `scripts/merge_orbit_databases.md` 与 `scripts/test_merge_orbit_databases.py`。
  3. **项目 Skill 同步**：
     - 更新 `.agents/skills/backend-architecture-governance/references/backend-boundaries.md`，记录 Environment 本体与 `EnvironmentAccess` / `environment_node_access` 边界、`Worker` 节点认领、`MutatingUnitOfWork` 排除路径及对应代表测试；
     - 按用户审查确认决定是否同步新增仓内 Orbit 操作 Skill 或记录外部 Skill 同步指引。
  4. **活文档同步**：
     - 更新 `docs/README.md`、`docs/handbook/concepts/core-model.md`、`docs/handbook/guides/environments.md`（多主机共享数据库配置流程、节点启用与存量 `local` 认领）、`docs/handbook/operations/configuration.md`（新增 `orbit.node_id` / `POMELO_ORBIT_ORBIT__NODE_ID` 与容器部署注意事项）、`docs/handbook/reference/cli.md`（`cli env access list/activate` 与 `--access` 选项）、`docs/handbook/reference/mcp.md`（更新后的 `core` 环境与多接入工具契约）。
  5. **检查入口**：`python -m py_compile scripts/migrate_workspace.py scripts/merge_orbit_databases.py`、`uv run pytest scripts/test_merge_orbit_databases.py`（或项目现有 Python 测试命令）、核对 Markdown 相对链接与 Skill frontmatter。
  6. **风险**：确认 `scripts/migrate_workspace.py` 引用的 Go runtime bridge（如有改动需在 `T01`/`T02` 对齐接口，不跨界修改 Go 源码）。

## Handoff and reception / 交接与接收

- 分配与授权：登记于 `docs/plan/20261215-environment-multi-access.md` 与频道任务 `T4`（`0SHMCTDGM031S`），分配编号 `A-T04-1`，执行者 `后端开发（0SHMEMYDR012P）`，授权依据 Conflua 频道 `0SHM41RT800EW` `messageSeq: 11`。
- 工作区、基线和前置版本：`d:/sourcecodes/mywork/pomelo-orbit`，前置 `T02`（`A-T02-1`）已在当前共享工作区审查验收。
- 回报位置与渠道：执行者在本任务文档 `Progress and submission` 写入接收、进展与证据，并在 Conflua 频道 `0SHM41RT800EW` 定向回报主责 `架构（0SHM44VBC0333）`。
- 接收记录：已由 `后端开发（0SHMEMYDR012P）` 接收（分配编号 `A-T04-1`，频道 `0SHM41RT800EW` `messageSeq: 17`），频道任务 `T4`（`0SHMCTDGM031S`）已置为 `in_progress`。

## Progress and submission / 进展与交付

- 进展与阻塞：已完成全部范围并自检通过，提交主责审查；无阻塞。
- 交付：
  1. **`scripts/migrate_workspace.py`**：
     - 新增 `normalize_node_id` / `resolve_node_id`（按配置 `node_id` -> 环境变量 `POMELO_ORBIT_ORBIT__NODE_ID` -> 规范化 `socket.gethostname()` 解析，匹配 `^[a-z0-9][a-z0-9._-]{0,127}$`）；
     - 新增 `environment_select_sql` / `require_active_access`，适配 `environment` + `environment_node_access` + `environment_access` + `environment_credential(access_id)` 查询当前节点已启用接入与 SSH 凭据，并拒绝未启用接入或未绑定当前节点的 `local` 接入；
     - 更新 `inventory`、`select_environment`、`connection_for`、`local_target`、`same-host-environments`、`plan_migration`、`apply_migration` 与 `build_mutations`：原子搬迁仅更新唯一 `environment` 物理本体行（剔除全部联查扩展列）、保持 `environment_access`/`environment_node_access` 不受破坏并锁表防并发，同时按 `environment_id + environment_target_revision` 延续历史 `pipeline_run` 的有效物理环境绑定而不篡改历史接入快照。
  2. **`scripts/merge_orbit_databases.py`、`scripts/merge_orbit_databases.md`、`scripts/test_merge_orbit_databases.py`**：
     - 将 `environment_access` 与 `environment_node_access` 加入 `PRESERVE_SIDE_TABLES`（与 `environment`、`environment_credential` 同级按库保留、不同步）及 `PREFLIGHT_COUNT_TABLES`；
     - 移除 `NATURAL_KEYS` 中过时的 `environment_credential(environment_id)`，在 `REFERENCES` 补充 `access_id` 与 `environment_access_id`，更新 `scopes()`（`environment_access` / `environment_node_access` 按 `environment_id`，`environment_credential` 按 `access_id -> environment_access`）、`merged_rows_by_side()`（本地重映射规范化后的 `environment_id` 而保留各侧接入与凭据）与 `audit()`（放行历史 `deployment`/`pipeline_run` 的 `environment_access_id` 与 `ssh_credential_id` 快照引用）；
     - 同步手册说明与全部 17 个单元测试用例（覆盖 `scopes` 分类、`environment_access`/`environment_node_access`/`environment_credential(access_id)` 按库保留与跨库 `environment.id` 对齐、`verify` 保留差异表判定）。
  3. **项目 Skill 同步（`.agents/skills/backend-architecture-governance/references/backend-boundaries.md`）**：
     - 补充 `Environment` 物理本体、`environment_access`（`local_slot`/`local_node_id`）、`environment_credential(access_id)`、`environment_node_access` 职责边界、节点级 `Worker` 认领（`target_node_id`）与有效 `nodeId` 解析、`MutatingUnitOfWork` 排除路径 `/api/environment/access/:access_id/probe`、MCP `core` 写/外部写工具边界，以及对应代表测试条目（`access_test.go`、`repository_test.go`）。
  4. **活文档同步**：
     - 更新 `docs/README.md`、`docs/handbook/concepts/core-model.md`、`docs/handbook/guides/environments.md`（多主机共享数据库配置、节点启用、存量 `local` 认领与跨节点保护、`/api/environment/access/*` 路由）、`docs/handbook/operations/configuration.md`（`orbit.node_id` / `POMELO_ORBIT_ORBIT__NODE_ID`、规范化规则与容器回退 `WARN` 注意事项）、`docs/handbook/reference/cli.md`（`cli env list` 节点级语义、`cli env access list/activate` 与 `--access` 参数）、`docs/handbook/reference/mcp.md`（更新后的 `core` 环境与多接入工具契约、`environment_ready` 语义、`ReadOnly`/事务边界与 `POMELO_ORBIT_ORBIT__NODE_ID` 可选配置）。
- 版本和证据：
  - 修改文件严格限定在 `T04` 授权范围（11 个追踪文件：`scripts/migrate_workspace.py`、`scripts/merge_orbit_databases.py`、`scripts/merge_orbit_databases.md`、`scripts/test_merge_orbit_databases.py`、`.agents/skills/backend-architecture-governance/references/backend-boundaries.md`、`docs/README.md`、`docs/handbook/concepts/core-model.md`、`docs/handbook/guides/environments.md`、`docs/handbook/operations/configuration.md`、`docs/handbook/reference/cli.md`、`docs/handbook/reference/mcp.md`；零触碰 `web/**`、`internal/**`、`cmd/**`、`sql/**`、`proto/**` 与既有暂存区文件）。
- 检查和验收：
  - `python -m py_compile scripts/migrate_workspace.py scripts/merge_orbit_databases.py`：通过（exit 0）。
  - `uv run --with cryptography python -m unittest -v scripts/test_merge_orbit_databases.py`：17/17 全部通过（0.167s）。
  - `migrate_workspace.py` 内存冒烟校验（`resolve_node_id`、`environment_select_sql`、`require_active_access`、`build_mutations`、`migration_sql`、`same-host-environments`）：通过（exit 0）。
  - Skill YAML frontmatter（`name`/`description`）及全部 9 份受影响 Markdown 相对路径与标题锚点校验：0 issues。
  - `git diff --check -- scripts/ .agents/skills/ docs/README.md docs/handbook/ docs/task/20261215-environment-multi-access/T04-scripts-skills-and-handbook-sync.md`：通过（exit 0）。
- 风险与未完成项：
  - `scripts/migrate_workspace.py` 历史上引用的 Go bridge `scripts/workspace_migration_runtime.go` 已在先前提交（`15fc9928`）被移除；本任务按边界约束仅完成 Python 侧新表结构与 `node_id` 适配，未跨界改动任何 Go 源码。
  - 仓内仅维护 `.agents/skills/backend-architecture-governance/`，本次已同步其边界文档；如需新增仓内 Orbit 操作 Skill 或同步外部 Skill，可由主责在后续决定。
