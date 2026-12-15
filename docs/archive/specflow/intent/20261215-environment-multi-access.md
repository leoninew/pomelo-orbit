# Intent / 意图：多主机共享数据库下的环境多接入方式与节点隔离

最后修改时间: 2026-12-15 15:26:00

## Review status / 审查状态

Accepted

## Background and goals / 背景与目标

- **背景**：当多个主机（例如 `wh-zl-wangm25` 与 `DESKTOP-5C03B03`）同时运行 Pomelo Orbit 并共享同一套云端数据库时，现行模型把相对于控制面的连接视角（`target_type = local | ssh`）作为 `environment` 的全局唯一属性，且将 SSH 配置与 `environment_credential` 绑定为互斥项：
  1. 在 `wh-zl-wangm25` 上项目 `wh-zl-wangm25` 为本机（`local`，无 SSH 配置与凭据），切到 `DESKTOP-5C03B03` 上仍被识别为 `local`，既无法连回 `wh-zl-wangm25`，又可能错误操作 `DESKTOP-5C03B03` 本机；
  2. 项目 `DESKTOP-5C03B03` 在 `wh-zl-wangm25` 上为远程 `ssh`，切回 `DESKTOP-5C03B03` 本机后无法直接走本机执行，且切换回 `local` 会直接删除既有 `environment_credential`；
  3. 同一物理目标主机可能面向不同网段提供多套 SSH 地址与凭据；
  4. 多台 Orbit 实例同时在线轮询 `background_task` 时，没有节点认领边界，A 机受理的部署/流水线任务可能被 B 机 Worker 抢走执行，导致在错误宿主机执行 `local` 任务或部署日志落盘错位。
- **目标**：
  1. 维持 `1 Project : 1 Environment` 的物理目标本体模型（`platform`、`workspace_root`、`gateway_application_id`、`target_revision` 保持唯一），本机与各 SSH 路径下的 `workspace_root` 由使用者保证一致；
  2. 在 `Environment` 下拆分 `1:N` 的接入方式（`EnvironmentAccess`，支持最多 1 条绑定宿主机节点的 `local` 与任意多条同形态的 `ssh`，每条 `ssh` 独立持有受管凭据 `environment_credential` 与 Probe 状态）；
  3. 通过按控制面节点隔离的启用映射 `environment_node_access(environment_id, node_id, access_id)`，让每台同时在线的 Orbit 节点独立启用各自最合适的接入方式，互不覆盖配置或凭据；
  4. 为 `background_task` 增加节点认领（`target_node_id`），并将本次模型变更完整贯彻至 HTTP API、Proto、MCP、CLI、Web 前端、运维脚本、项目 Skill 与活文档。
- **约束与原则**：
  - 不依赖网络侧改造解决本机/远端视角冲突；
  - 直接实现当前设计，不保留新旧双轨兼容层；不修改已执行的数据库迁移（`000001`–`000066`）；
  - 不刻意引入复杂的分布式并发异步调度机制，仅以轻量的节点认领边界保证同时在线多主机各跑各的受理任务且不误跑他机 `local`；
  - 严格遵循 `AGENTS.md` 与 `.agents/skills/backend-architecture-governance/SKILL.md` 的分层、事务、单数路由、前端组件及轻量测试边界。

## Scope / 范围

- **纳入本轮**：
  - **配置与节点标识**：在 `config.OrbitConfig` 增加 `orbit.node_id`（`POMELO_ORBIT_ORBIT__NODE_ID`），未配置时默认回退规范化宿主机名，由组合根统一注入。
  - **三库迁移与持久化（SQLite / MySQL / PostgreSQL）**：
    - 新增迁移 `000067_environment_multi_access`（若并行的 `20261215-cd-registry-pull-auth` 先合并，则按实际最新序号顺延）；
    - `environment` 保留物理本体字段并提升 `platform` 为必填本体属性，移除原单连接字段与 Probe 字段；
    - 新增 `environment_access`（`1 Environment : N Access`，每环境最多 1 条 `local`，可配多条 `ssh`，承接 SSH 字段与 Probe 状态）；
    - `environment_credential` 外键由 `environment_id` 迁移至 `access_id (UNIQUE)`，每条 SSH 接入独立持有 0..1 套受管部署密钥；
    - 新增 `environment_node_access(environment_id, node_id, access_id)`，记录各 Orbit 节点对每个环境当前启用的接入方式；
    - `deployment` 与 `pipeline_run` 增加 `environment_access_id`、`environment_access_revision` 快照列；
    - `background_task` 增加 `target_node_id` 列与索引。
  - **后端业务域与运行期**：
    - `environment` 领域支持环境本体更新、接入方式 CRUD、当前节点启用/切换、逐条 SSH 初始化命令生成与逐条 Probe、按当前节点解析执行目标（`TargetResolver`）与终端连接；
    - `queue/task` 与 `queue/worker` 支持按 `target_node_id` 入队与认领；
    - `deployment`、`pipeline_run`、`traefik`、`project_initialization`、`project_handover`、`service/copy` 全面适配“环境本体 + 当前节点启用接入”，实现快照分层校验（排队前校验环境+接入+凭据，历史 `pipeline_run` 日志读取/清理仅校验环境本体并使用当前节点启用的接入）；
    - HTTP 单数路由（`/api/environment`、`/api/environment/access/*`）及 `MutatingUnitOfWork` 排除（`/api/environment/access/:access_id/probe`）。
  - **MCP、CLI、Web 前端、脚本、Skill 与文档**：
    - Proto 定义与 Go/TS 代码生成；
    - MCP `core` 工具集更新与补齐（环境与多接入查询/编辑/创建/删除/启用/探测及 `orbit_get_current_project` 就绪态反馈）；
    - CLI `pomelo-orbit cli env` 适配当前节点启用接入与可选 `--access` 指定，并补充 `cli env access list` / `activate`；
    - Web 前端环境页、终端抽屉与项目初始化向导适配多接入管理与当前节点一键启用；
    - `scripts/migrate_workspace.py` 与 `scripts/merge_orbit_databases.py` 适配新表结构；
    - 同步更新项目内 Skill（`.agents/skills/backend-architecture-governance/references/backend-boundaries.md`）与活文档手册（`docs/README.md`、`docs/handbook/` 对应章节）。
- **非目标**：
  - 不实现一个项目对应多套不同物理主机/独立服务拓扑的“业务多环境（如 dev/staging/prod）”；
  - 不改造网络拓扑（不要求 VPN/Tailscale/本机 SSH 回连）；
  - 不实现部署日志跨主机集中存储、多节点分布式锁或复杂跨节点任务派发调度；
  - 不强行要求同一环境的多条 SSH 接入共享私钥（按接入独立持有即可）。

## Acceptance criteria / 验收标准

- A01 **核心模型与三库迁移**：保持 `1 Project : 1 Environment`（含 `platform`、`workspace_root`、`target_revision`、`gateway_application_id`）；`environment_access` 支持最多 1 条 `local`（带 `local_node_id` 约束）与任意多条 `ssh`（独立 Probe 状态与 `environment_credential(access_id)`）；`environment_node_access` 按 `(environment_id, node_id)` 唯一绑定启用接入；SQLite / MySQL / PostgreSQL 迁移无损转换存量数据且不改动已执行迁移。
- A02 **多主机同时在线与节点隔离**：各 Orbit 实例由 `orbit.node_id`（缺省为规范化宿主机名）标识；同一项目可在节点 A 启用 `local`、在节点 B 启用 `ssh`（同网段多节点可共用同一条 `ssh`，不同网段可各配独立 `ssh` 与凭据），彼此互不覆盖或删凭据；`local` 接入仅允许在 `local_node_id == current_node_id` 的节点启用/探测；当前节点未启用接入时执行调用返回明确校验错误，绝不回退本机。
- A03 **任务节点认领与快照分层校验**：`background_task` 入队记录受理节点的 `target_node_id`，Worker 仅认领归属当前节点或未指定节点的任务；排队执行前校验环境、接入及凭据快照完全一致；历史 `pipeline_run` 日志读取和工作区清理仅校验 `environment_id + target_revision` 并通过当前节点启用接入访问目标主机，A 机本机跑完的流水线可在 B 机经 SSH 读取与清理。
- A04 **HTTP / Proto / MCP / CLI / Handover 契约完整**：`/api/environment` 与 `/api/environment/access/*` 单数路由契约完整、Probe 路径排除请求事务；MCP `core` 工具支持环境本体与接入方式全生命周期及节点启用；CLI `pomelo-orbit cli env` 支持按当前节点启用接入及可选 `--access` 执行 `list`/`exec`/`ssh`/`forward`，并支持 `cli env access list`/`activate`；项目初始化向导保持单步体验（自动创建并启用初始接入）；`project_handover` 支持完整环境与多接入导出/导入。
- A05 **Web 前端交互与样式规范**：环境页清晰区分“环境本体信息（平台/工作区/网关/当前节点）”与“接入方式列表”，支持新增/编辑/删除 `local`/`ssh` 接入、一键在当前节点启用（含存量未绑定 `local` 的“绑定当前节点并启用”）、逐条生成 SSH 初始化命令与探测、基于当前启用接入打开终端；遵循共享组件、`web/src/utils/time.ts`、12px 字号约束与完整 ID 展示规范。
- A06 **脚本、Skill 与活文档同步**：`scripts/migrate_workspace.py` 与 `scripts/merge_orbit_databases.py`（含文档与测试）适配新表结构；`.agents/skills/backend-architecture-governance/references/backend-boundaries.md` 及 `docs/README.md`、`docs/handbook/` 相关手册（核心模型、环境、配置、CLI、MCP）同步更新。
- A07 **全量门禁与验证证据**：`task check`、`task test`、`go test -count=1 ./cmd/... ./internal/... ./sql`、前端 `corepack pnpm lint:fix` / `typecheck` / `test`、脚本测试与 `git diff --check` 全部通过，并产出完整 `docs/verification/20261215-environment-multi-access.md`。

## Workload and decomposition / 工作量与拆分

- 本次变更横跨数据库三方言迁移、后端核心域与队列、Proto/HTTP/MCP/CLI、Web 前端、运维脚本、Skill 与活文档，改动面较大且层次分明，按严格不重叠的写入边界拆分为 5 个子任务：
  - `T01`：三库迁移、节点配置、`background_task` 节点认领与环境/接入核心后端（model/repository/queue/application/infrastructure/bootstrap）
  - `T02`：Proto 定义与生成、HTTP API、MCP 工具、CLI 命令及后端全量测试适配（依赖 `T01`）
  - `T03`：Web 前端环境多接入管理 UI、初始化向导适配与轻量单测（依赖 `T02`，与 `T04` 并行）
  - `T04`：运维脚本（`migrate_workspace.py` / `merge_orbit_databases.py`）、项目 Skill 与活文档同步（依赖 `T02`，与 `T03` 并行）
  - `T05`：合流 diff 审查、全量质量门禁复跑与 Verification 验收记录（依赖 `T03`、`T04`）

## Questions and decisions / 未决问题与决定

- **已确认决定（Conflua 频道 `0SHM41RT800EW`）**：
  1. 多主机 Orbit 同时在线共享云库，不以网络侧改造解决本机/远端冲突，不追求复杂分布式并发异步调度（`seq: 3`）；
  2. 同一物理目标在本机运行与 SSH 接入下的 `workspace_root` 人为保证一致，SSH 与凭据套数按网段需要可有多套、形态统一（`seq: 7`）；
  3. 采纳 `1 Project : 1 Environment` + `1 Environment : N EnvironmentAccess` + 按节点隔离启用表 `environment_node_access(environment_id, node_id, access_id)`（`seq: 9`）；
  4. 不强制多条 SSH 接入共享私钥，采用每条 SSH 接入独立持有 `environment_credential`（`seq: 9`）；
  5. CLI、MCP、Skill 全部纳入本轮跟进范围，使用 SpecFlow 记录并拆分任务（`seq: 9`）。
- **进入实施前可顺带确认的小点**：
  1. 关于 `skill`：当前仓库内受管理的工程 Skill 为 `.agents/skills/backend-architecture-governance/`，活文档位于 `docs/handbook/reference/{cli,mcp}.md`。请确认本轮“skill 跟进”是更新仓库内工程 Skill + 是否需要在 `.agents/skills/` 新增一个面向本仓库/外部调用方的 Orbit 环境与 CLI/MCP 使用 Skill，还是另指仓库外的个人/其他仓库 Skill（若在仓外，实施时再明确路径与授权）。
  2. 若仓库内另一草稿意图 `docs/intent/20261215-cd-registry-pull-auth.md` 先行落地占用了 `000067` 迁移号，本变更 `T01` 自动顺延迁移编号。

## Risks and review / 风险与审查记录

- **授权来源**：Conflua 频道 `0SHM41RT800EW` `messageSeq: 9`（用户确认架构方向并要求使用 `$conflua:specflow` 记录与拆分任务）。
- **主要风险与对策**：
  - **存量数据库升级的 `local` 节点归属**：SQL 迁移执行时无法可靠获知共享云库中原 `local` 行归属哪台主机，因此迁移后存量 `local` 接入保持 `local_node_id = NULL`（未绑定状态），并在界面/CLI/MCP 提供一键「绑定到当前节点并启用」动作，避免启动迁移的节点误认领他机本机环境。
  - **容器化运行 `node_id` 漂移**：容器重建后默认 hostname 会变化；在配置校验/启动日志与文档中明确提示容器部署应固定 `POMELO_ORBIT_ORBIT__NODE_ID`。
  - **HTTP 写事务边界**：新路由 `/api/environment/access/:access_id/probe` 涉及外部 SSH/Docker I/O，必须加入 `internal/bootstrap/http.go` 的 `MutatingUnitOfWork` 排除列表，避免长事务持锁。
  - **实机验证边界**：本地默认门禁覆盖单元测试、SQLite 内存迁移与前端单测；真实 PostgreSQL/MySQL 云库双主机交叉联调与真实 Windows/Linux SSH 联调在验证报告中如实区分已运行与待实机验证项。
