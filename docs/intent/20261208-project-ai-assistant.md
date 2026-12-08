# Intent / 意图：project-ai-assistant

最后修改时间: 2026-12-08 09:14:00

## Review status / 审查状态

Accepted

## Background and goals / 背景与目标

- **背景与现状问题**：
  - 当前 Pomelo Orbit 的 MCP Core（`internal/api/mcp/delivery`，67 个工具）与 Web 内置 AI「部署对话」（`internal/application/dialogue`，`/dialogue`）仅面向 CD 交付域，完全未覆盖 CI 全链路（仓库、凭据元数据、制品库、流水线/阶段模板、运行记录、制品、阶段日志），且 CD 既有域也存在多处高频能力缺口（如 `get/list/delete/copy service`、`status-check`、`fork/unpublish version`、`list/cancel deployment`、`delete_route`、Route HTTPS/Traefik 实态查询）。
  - 经过多轮迭代，MCP 与 Dialogue 积累了明显架构债，若直接堆砌新工具会导致代码和模型上下文双重失控：
    1. **模块与命名错位**：MCP 包名仍为 `delivery`，`server.go` 单文件混杂核心骨架与多个业务域工具；Web 端及接口全部命名为 `deployment-dialogue` 并挂在 `持续部署 → 交付` 下。
    2. **契约杂质与碎片化**：`writeResult` 残留旧 Python HTTP 包装器的伪 `request_summary`；`mapper.go` 存在重复赋值；MCP 工具入参直接耦合 HTTP Proto 结构体；工具命名不统一（`orbit_*` / `runtime_*` / `verify_deployment` 混用）；组件更新工具过度碎片化且在 MCP 层做先读再写合并（`advanced` 与 `resources/tmpfs/ulimits` 重叠）。
    3. **作用域前提过重**：`scope.go` 要求项目同时具备 Environment + Gateway + Gateway Service 才可选中，阻塞未配置网关项目的 CI 使用。
    4. **应用层缺少 AI 友好的 CI 观测用例**：`pipeline_run` 仅有 SSE 流式日志，缺少有界增量日志读取与有界终态等待。
    5. **AI 交互体验受限**：LLM 仅支持非流式阻塞调用；工具调用记录未持久化（刷新丢失）；前端无法中止进行中的对话轮次；存在无调用方的冗余同步 `/turn` 接口；System Prompt 与 MCP Instructions 分散维护。
- **目标**：
  1. **能力升级**：将当前仅覆盖 CD 的 MCP 与「部署对话」升级为**覆盖 CI+CD 全链路的项目级 AI 助手**，且本地 stdio MCP（`pomelo-orbit mcp`）与 Web 内置 AI 助手继续共享同一 Go MCP Core。
  2. **同步治理**：借本次升级系统清理 MCP Core、应用边界、Dialogue 编排与前端入口的历史技术债，建立按域分层的 Toolset 机制控制上下文膨胀，遵循「直接实现当前设计、不保留兼容层与新旧并存」的项目约定。
  3. **实验性项目聚焦原则**：明确**不在安全工程上投入过多精力**（不做复杂审批流、重型日志脱敏引擎或细粒度 RBAC 改造），仅维持零成本底线（复用既有项目成员校验、凭据仅返回元数据不接解密接口、CI 构建不隐式触发部署）。

## Scope / 范围

### 1. 架构与契约治理

1. **统一 MCP Core 包结构与 Toolset 分层**：
   - 将 `internal/api/mcp/delivery` 与 `internal/infrastructure/mcp/delivery` 演进为面向项目级 CI+CD 的统一 MCP 包（如 `internal/api/mcp/orbit`、`internal/infrastructure/mcp/orbit`），同步更新 `bootstrap` 装配。
   - 拆清核心骨架（server / auth / scope / registry / write runner）与业务域 Toolset 模块：`core`、`ci_config`、`ci_run`、`cd_config`、`cd_deploy`、`cd_ingress`。
   - 支持按 Toolset 组合装配与 `readOnly` 过滤，避免每轮对话把全部工具 Schema 一次性塞给模型。
2. **清理 MCP 契约历史债**：
   - 移除 `writeResult` 中的伪 HTTP `request_summary` 与模板化 `steps`，返回直接、简洁的业务结果与关键资源 ID。
   - 清理 `mapper.go` 重复赋值逻辑；解除 MCP 输入结构对 HTTP Proto 生成类型（`applicationv1` / `servicev1`）的直接耦合，改用清晰的 Go/JSON Schema 输入类型。
   - 统一工具命名与粒度：统一使用 `orbit_*` 前缀（收敛 `runtime_*`、`verify_deployment`）；收敛重叠的组件更新工具（消除 MCP 层先读再写拼接，保留清晰、正交的更新工具）。
3. **三级作用域前置解耦**：
   - 在 `scope.go` 明确区分：① 项目成员级（项目信息、全局共享 CI 仓库/凭据元数据/制品库/模板、应用/版本配置）；② 环境就绪级（CI 运行与日志、服务预览与部署、运行时诊断）；③ 网关就绪级（网关、路由同步/证书、DNS）。
   - 项目选择不再因未初始化网关而一刀切拒绝 CI 与基础操作。

### 2. 业务能力覆盖面扩展

1. **应用层补齐（`internal/application/pipeline_run/usecase`）**：
   - 新增 `StageLog`：复用本地/SSH 运行时日志读取抽象，提供按字节 offset 与上限的有界增量日志读取。
   - 新增 `WaitPipelineRun`：对齐 `WaitDeployment`，提供有界终态等待。
2. **CD 既有域缺口补齐**：
   - 应用与版本：`update_application`、`preview_version`、`fork_version`、`unpublish_version`、`delete_version_component`。
   - 服务：项目级 `list_services`、`get_service`、`delete_service`、`copy_service`、`service_status_check`（preview / confirm）。
   - 部署与路由：`list_deployments`、`cancel_deployment`、`delete_route`、Route HTTPS 配置（`cert`/`letsencrypt`/`mkcert`/禁用 HTTPS）、`list_traefik_routes` / `get_traefik_route_config`。
3. **CI 全域纳入**：
   - `ci_config`：仓库 CRUD、凭据列表/详情（**仅非敏感元数据**）、制品库 CRUD、阶段模板 CRUD、流水线模板与应用流水线 CRUD、模板实例化、阶段节点导入/更新/删除、模板更新预览与应用、快照读取。
   - `ci_run`：运行列表/详情、`trigger`、`retry`、`cancel`、`wait`、阶段增量日志读取、制品列表/详情。

### 3. 项目级 AI 助手（Dialogue 与前端）升级

1. **后端编排与体验治理**：
   - 重构 System Prompt 与 `execution.go` 护栏，覆盖 CI+CD 全链路（保留 CD 回读/预览/单轮单部署/必等待规则；新增 CI 防单轮重复触发与有界等待规则；保持 CI→CD 显式交接）；收敛与 MCP Instructions 的重复维护。
   - `openai/client.go` 支持 SSE 流式响应，向前端实时推送文本增量（`delta`）与工具调用进度。
   - 持久化每轮工具调用轨迹（新增 SQLite / MySQL / PostgreSQL 迁移，不修改已执行迁移），刷新页面不丢 `tool_calls` 与关键资源 ID。
   - 清理前端未使用的冗余非流式 `/turn` 调用路径，统一走流式接口并支持用户主动中止进行中的轮次。
2. **Web 产品入口升级**：
   - 将 AI 助手从 `持续部署 → 交付 → 对话` 提升为项目级入口（具体呈现为独立一级入口或全局抽屉待拍板），支持切换能力范围（如 `CI+CD` / `仅 CI` / `仅 CD` / `只读排查`）。
   - 支持从流水线运行详情、部署详情等高频排障页一键携带资源上下文进入 AI 助手排查。

### 4. 非目标（明确边界）

- 不纳入系统管理域（用户、角色、系统配置、登录历史）与远程 SSH 任意命令执行。
- 不建设复杂人工审批工作流、重型日志正则脱敏引擎、多租户 OAuth/OIDC 或远程 HTTP MCP 传输（保持本地 stdio + Web 内存传输架构）。
- 不修改任何已执行的数据库迁移文件。

## Acceptance criteria / 验收标准

- A01：**统一 MCP Core 治理完成**：旧 `internal/api/mcp/delivery` 与历史伪 HTTP 包装残留、Proto 入参耦合、重复 mapper 逻辑已清理；MCP 按 6 个 Toolset 模块清晰组织，支持按 Toolset 与 `readOnly` 装配，工具命名统一且无重叠补丁工具。
- A02：**作用域解耦有效**：仅有项目成员身份与就绪环境（无网关）的项目可正常通过 MCP 与 AI 助手执行 CI 配置查询/编排、触发运行、查看日志与制品；网关/路由工具在缺失网关时仍明确报错。
- A03：**CD 缺口与 CI 全链路打通**：应用层提供 `pipeline_run.StageLog` 与 `WaitPipelineRun`；MCP 与 AI 助手覆盖上述 CD 缺口与 CI 读写闭环；凭据工具绝不返回解密明文。
- A04：**项目级 AI 助手体验闭环**：Web 端升级为项目级 CI+CD AI 助手，支持工具范围切换、SSE 文本流式输出、进行中轮次中止、工具调用轨迹持久化回看，且 CI+CD 护栏在单测中有明确验证。
- A05：**质量门禁与测试边界合规**：遵循 `backend-architecture-governance` 与 `frontend-unit-testing`，`task check`、`go test -count=1 ./cmd/... ./internal/... ./sql`（含新迁移）、前端 `corepack pnpm lint:fix` / `typecheck` / 单测全部通过。

## Workload and decomposition / 工作量与拆分

本变更横跨应用层（`pipeline_run`）、MCP Core 重构与扩容、Dialogue/LLM 流式与持久化、以及 Web 前端入口升级，属于中大型多阶段演进，建议拆分为 **3 个可独立验收的交付阶段**（每阶段形成清晰子任务，可按 `/conflua:lead` 拆给后端/前端/测试协同）：

1. **阶段 1（治理底座 + CD 缺口 + CI 只读）**：
   - MCP Core 包重构、Toolset 架构、契约/命名/Proto 耦合治理、三级作用域解耦；
   - `pipeline_run` 补齐 `StageLog` / `WaitPipelineRun`；
   - 补齐 CD 缺失工具 + 接入 CI 全量只读工具；
   - 更新 stdio `pomelo-orbit mcp` 与内存传输装配及单测。
2. **阶段 2（CI 完整写入 + 护栏升级）**：
   - 开放 CI 配置写工具与运行控制工具（`trigger`/`retry`/`cancel`/`wait`）；
   - 重构 Dialogue System Prompt 与 `execution.go` CI+CD 护栏；
   - 补齐 CI 写操作与跨 CI/CD 护栏测试。
3. **阶段 3（AI 助手产品化升级：流式 + 轨迹持久化 + 项目级入口）**：
   - `openai/client.go` 流式输出 + Dialogue SSE delta 协议 + 清理冗余同步接口 + 前端中止能力；
   - 三数据库新迁移实现工具调用轨迹持久化；
   - Web 端升级为项目级 AI 助手入口、能力范围/只读切换与详情页上下文联动。

## Questions and decisions / 未决问题与决定

### 已确认决定
1. **总体方向（2026-12-08 `messageSeq: 3`、`5`）**：目标升级为覆盖 CI+CD 的项目级 AI 助手；采纳架构分析，**实现与架构治理并行**；作为实验性质项目，**不在安全相关话题投入大量精力**。
2. **工具契约收敛策略（2026-12-08 `messageSeq: 7` 采纳推荐 A）**：直接做一次干净治理——统一 `orbit_*` 命名、移除伪 `request_summary`、脱离 Proto 入参耦合、合并重叠的组件更新工具，不保留兼容层与旧契约。
3. **Web 端项目级 AI 助手入口形态（2026-12-08 `messageSeq: 7` 采纳推荐 A）**：升级为项目级独立一级入口页面（`/assistant`，脱离 `持续部署 → 交付`）+ CI/CD 高频详情页「交给 AI 排查」一键带上下文跳转。
4. **会话与接口命名去 `deployment-dialogue` 化（2026-12-08 `messageSeq: 7` 采纳推荐 A）**：API（`/api/assistant/*`）、Proto（`orbit.v1.assistant`）、前端路由（`/assistant`）与 Store 统一收敛为项目级命名；底层历史表名沿用 `deployment_dialogue_*` 并通过新迁移扩展字段以控制迁移风险。

## Risks and review / 风险与审查记录

- **风险**：
  1. **工具面扩容导致模型调用退化**：即使通过 Toolset 分组，单次“CI+CD 全量模式”仍可能有 70–90 个工具；Plan 阶段需通过合并碎片化写工具、精简 Schema 描述与按场景选择默认 Toolset 控制在合理体积内。
  2. **破坏性治理影响存量外部 stdio MCP 会话**：若采纳契约收敛（决定 1-A），外部 Codex/Agent 需重启 stdio 会话以拉取新工具表，并在 `docs/handbook/reference/mcp.md` 同步更新说明。
  3. **三数据库迁移一致性**：阶段 3 持久化工具调用轨迹需同步覆盖 SQLite / MySQL / PostgreSQL 迁移与 SQLC 生成，并通过 `./sql` 嵌入测试验证。
- **审查与频道记录**：
  - 频道 `0SF9EFPP001B2`：`messageSeq: 1`（盘点 MCP/AI 现状与扩大覆盖面）、`messageSeq: 3`（确定目标为覆盖 CI+CD 的项目级 AI 助手）、`messageSeq: 5`（采纳分析，实现与治理并行，不重度投入安全工程）、`messageSeq: 7`（接受全部三项推荐方案 A/A/A，确认 Intent 并授权拆分子任务进入 Plan）、`messageSeq: 9`（要求调整为 3 个可独立闭环、审查与提交的阶段任务）。
