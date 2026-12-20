# Plan / 计划：project-ai-assistant

最后修改时间: 2026-12-08 09:35:00

## Review status / 审查状态

Accepted

## Intent basis / 意图依据

- 总意图：[docs/intent/20261208-project-ai-assistant.md](../intent/20261208-project-ai-assistant.md)（`Accepted`，`0SF9EFPP001B2` `messageSeq: 7`、`9`）。
- 已确认核心约束与决策：
  - 目标为升级为**覆盖 CI+CD 的项目级 AI 助手**，实现与架构治理并行，本地 stdio MCP 与 Web 内置 AI 助手共享同一 Go MCP Core。
  - **工具契约干净治理（A）**：统一 `orbit_*` 前缀、移除伪 HTTP `request_summary` / 模板 `steps`、解除 MCP 入参对 HTTP Proto 结构体的耦合、合并重叠组件写工具，不留兼容层。
  - **Web 入口形态（A）**：升级为项目级独立一级入口页面（`/assistant`，脱离 `持续部署 → 交付`）+ CI/CD 详情页「交给 AI 排查」一键带上下文跳转。
  - **接口/Proto/前端去 `deployment-dialogue` 化（A）**：API 收敛为 `/api/assistant/*`、Proto 收敛为 `proto/orbit/v1/assistant/assistant.proto`、前端路由/Store 收敛为 `assistant`；底层历史表名沿用 `deployment_dialogue_*` 并通过新迁移 `000063` 扩展字段。
  - **实验项目聚焦原则**：不在安全工程（审批流/重型脱敏/权限大改）上投入大量精力，仅保留既有项目成员校验、凭据仅返回元数据、CI 不隐式触发部署三条零成本底线。
  - **3 阶段可闭环提交约束（`messageSeq: 9`）**：拆分为 **3 个垂直闭环任务（`T01` → `T02` → `T03`）**，每个任务完成后仓库必须处于编译通过、前后端契约一致、全量检查与测试全绿、可独立审查并直接 `git commit` 的稳定状态。
- 对应验收编号：`A01`–`A05`。

## Technical decisions / 技术设计与决策

### 1. 统一 MCP Core 与 Toolset 分层（`internal/api/mcp/orbit`）

- **包替换**：新建 `internal/api/mcp/orbit` 与 `internal/infrastructure/mcp/orbit`，替换并删除旧 `internal/api/mcp/delivery` 与 `internal/infrastructure/mcp/delivery`。`cmd/server` 与 `internal/bootstrap` 同步切换装配，不保留旧包别名。
- **核心骨架与模块对称拆分**：
  - `server.go`：Server 构造、`SessionOptions`（`Toolsets`、`ReadOnly`）、PAT 认证中间件、统一工具错误映射。
  - `registry.go`：定义 `Toolset` 枚举（`core`/`ci_config`/`ci_run`/`cd_config`/`cd_deploy`/`cd_ingress`）与注册包装（`addReadTool` / `addWriteTool` / `addExternalWriteTool`），按 `Toolsets` 与 `ReadOnly` 在注册期强过滤。
  - `scope.go`：拆清三级前提：
    1. `currentProjectId()`（项目成员级）：全局 CI 资源（仓库/凭据元数据/制品库/流水线模板/阶段模板）及应用/版本查询；`orbit_select_project` 仅校验成员身份与项目存在，返回当前环境/网关就绪摘要，不再因无网关拒绝选中。
    2. `requireReadyEnvironment(ctx)`（环境就绪级）：CI 运行与日志、服务与部署、运行时诊断。
    3. `requireReadyGateway(ctx)`（网关就绪级）：网关管理、路由配置与同步、DNS。
- **契约与 Mapper 治理**：
  - 移除 `writeResult` 中的伪 HTTP `request_summary` 和固定 `steps`，写工具统一返回简洁结构：`{"operation", "resource_ids", ...业务主体}`。
  - 所有工具入参使用 `internal/api/mcp/orbit` 原生 Go struct（带 `json` / `jsonschema` tag），不再引用 `internal/gen/proto/orbit/v1/*`。
  - 统一 `orbit_*` 前缀（`runtime_*` → `orbit_runtime_*`、`verify_deployment` → `orbit_verify_deployment`）；移除与 `orbit_update_version_component_advanced` 重叠的 `resources`/`tmpfs`/`ulimits` 三个先读再写补丁工具；清理 `mapper.go` 重复赋值。
- **事务边界**：纯 DB 写入走 `addWriteTool`（短 UoW `TransactionRunner.RunInTransaction`）；异步派发/外部 I/O/运行时操作走 `addExternalWriteTool` / `addReadTool`，不持有长 DB 事务。

### 2. CI 应用层补齐与 CI Toolset（`T02`）

- **`internal/application/pipeline_run`**：
  - 新增 `StageLog(ctx, userId, projectId, runId, stageRunId string, offset int64, maxBytes int) (pipelinerundto.StageLog, error)`：默认 `65536` 字节、上限 `262144` 字节，复用现有本地/SSH 运行时日志读取抽象，返回 `Logs`、`Offset`、`Truncated`、`IsComplete`、`Status`。
  - 新增 `WaitPipelineRun(ctx, userId, projectId, runId string, timeout *time.Duration) (pipelinerundto.PipelineRunWaitResult, error)`：对齐 `WaitDeployment`（默认 `300s`，范围 `1..1800s`，响应 `ctx.Done()`）。
- **CI MCP Toolsets（`ci_config` + `ci_run`）**：
  - `ci_config`：仓库 CRUD、凭据列表/单查（仅非敏感元数据，绝不接解密/导出）、制品库 CRUD、阶段模板 CRUD、流水线模板/应用流水线 CRUD、实例化、阶段节点增改删、模板更新预览/应用、快照读取。
  - `ci_run`：运行列表/详情、`trigger`、`retry`、`cancel`、`delete`、`wait`、`stage_log`、制品列表/详情。
- **Dialogue CI+CD 护栏同步闭环**：
  - 在 `T02` 同步升级 Dialogue 的 System Prompt 与 `execution.go`（新增 CI 防单轮重复 `trigger`/`retry`、有界等待提示、CI→CD 显式交接边界），使 `T02` 提交后无论是 stdio MCP 还是现有 Web 对话都能即刻跑通 CI+CD 全链路。

### 3. 项目级 AI 助手全栈升级（`T03`）

- **OpenAI 流式客户端（`internal/infrastructure/external/openai/client.go`）**：实现 `CompleteStream(ctx, req, onDelta)`，请求 `stream: true`，实时回调 `delta.content`、按 `index` 聚合 `delta.tool_calls`、支持 `ctx.Done()` 即时中止。
- **轨迹持久化新迁移 `000063`**：新增 SQLite / MySQL / PostgreSQL `000063_dialogue_message_tool_calls.{up,down}.sql`（不修改旧迁移），在 `deployment_dialogue_message` 增加 `tool_calls_json` 字段；更新 `sql/schema/{sqlite,mysql}.sql`、`sql/query/dialogue/dialogue.sql` 并运行 `task sqlc`。
- **前后端契约一次性垂直切换（避免断层）**：
  - 新增 `proto/orbit/v1/assistant/assistant.proto`，移除 `proto/orbit/v1/dialogue/`，运行 `task proto` 生成 Go & TS 代码；
  - HTTP 路由收敛为 `/api/assistant/conversation`、`/api/assistant/conversation/:conversation_id`、`/api/assistant/turn/stream`（移除无前端调用方的同步 `/turn`，透传 `toolsets` / `read_only`，SSE 事件覆盖 `ready` / `content_delta` / `tool_call_started` / `tool_call_completed` / `complete` / `error`），权限沿用 `dialogue:read` / `dialogue:write`。
  - Web 前端同步切换为 `web/src/api/assistant/`、`web/src/stores/assistant.ts`、`web/src/views/assistant/` 与一级入口 `/assistant`（删除旧 `/dialogue` 与旧文件），支持范围切换（`全部 CI+CD` / `仅 CI` / `仅 CD`）、`只读排查` 开关、实时流式渲染、主动「停止生成」、历史工具轨迹完整还原，以及流水线运行/部署详情页「交给 AI 排查」一键带上下文跳转。
  - 同步收口项目 AI 助手活文档并完成全仓门禁验证。

## Implementation steps / 实施步骤

每个阶段为一个独立闭环交付，串行推进、逐段审查、逐段可提交：

1. **阶段 1（`T01`）**：MCP Core 架构治理 + CD 全量缺口补齐 + stdio/内存适配 + `mcp.md` CD 契约同步 → 审查与提交。
2. **阶段 2（`T02`，依赖 `T01`）**：`pipeline_run` 日志/等待用例 + MCP CI 全域 Toolset（`ci_config` + `ci_run`）+ Dialogue CI+CD Prompt/护栏升级 + `mcp.md` CI 说明同步 → 审查与提交。
3. **阶段 3（`T03`，依赖 `T02`）**：OpenAI 流式 + 迁移 `000063` 轨迹持久化 + `/api/assistant/*` & `assistant.proto` + Web `/assistant` 一级入口与详情页联动 + AI 助手指南文档与全仓验证 → 审查与提交。

## Tasks and coordination / 子任务与协调

- 方案修订、权威协调根与主责：`rev-2`（按 `messageSeq: 9` 收敛为 3 个独立闭环可提交任务），工作区与权威协调根均为 `d:/sourcecodes/mywork/pomelo-orbit`（频道 `0SF9EFPP001B2`），主责 `架构（0SF9EJJER0009）`。
- 阶段授权：用户于 `0SF9EFPP001B2` `messageSeq: 7` 接受推荐、`messageSeq: 9` 确定 3 阶段闭环、`messageSeq: 11`/`12` 授权以 `/conflua:lead` 统筹推进（拉起 Codex `group/gpt` `xhigh` 作为 `开发` 与 `测试`，主责 `架构` 负责统筹与验收）。

### 依赖图

```text
T01 (MCP Core 治理 + CD 缺口补齐) ──▶ T02 (CI 用例 + CI MCP Toolset + CI+CD 护栏) ──▶ T03 (项目级 AI 助手全栈升级 + 活文档收口)
      [独立审查 & 提交 1]                         [独立审查 & 提交 2]                                [独立审查 & 提交 3]
```

### 任务定义表

| ID | 任务文档 | 直接前置任务与版本要求 | 预期交付、闭环边界与验收归属 |
| --- | --- | --- | --- |
| T01 | `docs/task/20261208-project-ai-assistant/T01-mcp-core-governance-and-cd-gaps.md` | 无 | `internal/api/mcp/orbit` + `internal/infrastructure/mcp/orbit` 治理重构、Toolset 与 `readOnly` 骨架、三级作用域解耦、CD 缺口补齐、stdio/现有对话适配、单测与 `mcp.md` 同步；提交后现有 MCP 与 Web 对话完整可用（`A01`、`A02`、`A03`、`A05`） |
| T02 | `docs/task/20261208-project-ai-assistant/T02-ci-mcp-toolsets-and-guardrails.md` | `T01`（已审查验收并提交/稳定基线） | `pipeline_run.StageLog` + `WaitPipelineRun`、`ci_config` + `ci_run` Toolset 与 `bootstrap` 注入、Dialogue CI+CD Prompt 与 `execution.go` 护栏升级、单测与 `mcp.md` 同步；提交后 stdio 与现有 Web 对话即可完整执行 CI+CD 全链路（`A01`、`A02`、`A03`、`A05`） |
| T03 | `docs/task/20261208-project-ai-assistant/T03-project-assistant-fullstack-upgrade.md` | `T02`（已审查验收并提交/稳定基线） | OpenAI SSE 流式、三库迁移 `000063`+SQLC 轨迹持久化、`proto/orbit/v1/assistant` + `/api/assistant/*`、Web `/assistant` 一级入口与范围/只读/中止/轨迹/详情页联动、活文档与全仓验证；提交后前后端完整一致闭环（`A04`、`A05`） |

### 执行登记表（同步维护于 Conflua 频道 Task）

| ID | 执行状态 | 执行者 | 分配编号 | 工作基线或交付位置 | 审查结论或阻塞 |
| --- | --- | --- | --- | --- | --- |
| T01 | accepted | 开发 / 测试 / 审查 / 架构 | A-T01-01 | `develop@9f01b9ab` | 已完成审查、全量门禁与本地提交（闭环 1，提交 `9f01b9ab`） |
| T02 | accepted | 开发 / 开发2 / 开发3 / 测试 / 审查 / 架构 | A-T02-01 | `develop@3b9038d9` | 已完成审查、全量门禁与本地提交（闭环 2，提交 `3b9038d9`） |
| T03 | accepted | 开发 / 开发2 / 开发3 / 测试 / 审查 / 架构 | A-T03-01 | `develop@3b9038d9` 工作树 | 经独立测试核验（T03.3）+ 深度审查放行（T03.3.5，0 项 P0/P1），全量门禁绿灯；待用户审阅提交（闭环 3） |

- 集成顺序与责任：
  - 三个任务严格按 `T01` → `T02` → `T03` 串行闭环，每个任务完成后由 `测试（0SF9RXFV401GX）` 独立核验补强并由主责 `架构` 审查真 diff，形成可提交快照，避免跨任务契约漂移或半成品滞留工作区。
- 分配历史：
  - 2026-12-08 09:35：`T01` / `A-T01-01` 派发给 `开发（0SF9RXEKR00GE）`（依据 `0SF9EFPP001B2` `messageSeq: 11`/`12`，基线 `develop@8574cfc9`）。

## Checks and review / 检查与审查记录

- **每阶段闭环提交前必跑门禁**：
  - `T01` / `T02`（纯 Go + 文档）：`task check`、`go test -count=1 ./cmd/... ./internal/...`、`git diff --check`。
  - `T03`（含迁移 + Proto + 前后端 + 活文档）：`task sqlc`、`task proto`、`task check`、`go test -count=1 ./cmd/... ./internal/... ./sql`、前端 `corepack pnpm lint:fix` / `typecheck` / `test`、`git diff --check`。
- **风险与关注点**：
  - `T01` 中统一工具命名（`orbit_runtime_*`、`orbit_verify_deployment`）须同步核对 `dialogue/usecase` 中是否有旧名称引用，确保 `T01` 提交时现有对话与单测零回归。
  - `T03` 一次性完成 `/api/deployment-dialogue/*` → `/api/assistant/*` 与旧目录清理，提交前通过全仓 grep 核对无旧路由/旧包/旧页面残留（`docs/archive/` 历史文档不改）。
- **审查记录**：
  - 2026-12-08 (`rev-1`)：初版拆分 6 个细粒度任务。
  - 2026-12-08 (`rev-2`)：按用户 `messageSeq: 9` 要求收敛为 3 个垂直闭环、可独立审查与提交的阶段任务（`T01` → `T02` → `T03`）。
