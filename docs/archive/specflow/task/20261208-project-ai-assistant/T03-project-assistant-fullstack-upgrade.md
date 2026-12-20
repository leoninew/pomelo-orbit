# Task / 子任务 T03：project-assistant-fullstack-upgrade

最后修改时间: 2026-12-08 09:35:00

## Review status / 审查状态

Accepted

## Parent and scope / 父任务与范围

- 总意图与权威总计划：`docs/intent/20261208-project-ai-assistant.md`、`docs/plan/20261208-project-ai-assistant.md`（`T03`，`rev-2`）。
- 交付与闭环目标：端到端垂直完成项目级 AI 助手全栈升级（OpenAI SSE 流式 + 迁移 `000063` 轨迹持久化 + `/api/assistant/*` & `assistant.proto` 契约收敛 + Web `/assistant` 一级入口与详情页联动 + 活文档收口），确保前后端零断层、**可独立审查、测试并提交**（对应验收 `A04`、`A05` 及全项终验 `A01`–`A05`）。
- 工作范围与直接依赖：
  - **直接前置**：`T02`（已审查验收并形成稳定提交基线）。
  - **可写范围**：
    - 迁移与 SQLC：`sql/migration/{sqlite,mysql,postgres}/000063_dialogue_message_tool_calls.{up,down}.sql`、`sql/schema/{sqlite,mysql}.sql`、`sql/query/dialogue/dialogue.sql`、`internal/gen/sqlc/dialogue/*`
    - Proto 与生成物：新增 `proto/orbit/v1/assistant/assistant.proto`，删除 `proto/orbit/v1/dialogue/`，执行 `task proto` 生成 Go & `web/src/gen/proto/orbit/v1/assistant/*`（清理旧生成文件）
    - 后端：`internal/model/dialogue.go`、`internal/repository/dialogue.go`、`internal/repository/impl/sqlc/dialogue/*`、`internal/infrastructure/external/openai/*`、`internal/application/dialogue/*`、`internal/api/http/routes/dialogue.go`、`internal/api/http/handler/dialogue/*`
    - 前端：新增 `web/src/api/assistant/`、`web/src/stores/assistant.ts`、`web/src/views/assistant/`，删除旧 `api/dialogue/`、`stores/deploymentDialogue.ts`、`views/deployment/DeploymentDialoguePage.vue` 及旧历史组件；更新 `web/src/navigation.ts`、`web/src/router/index.ts`、`web/src/i18n/locales/{zh-CN,en-US}.ts` 及流水线运行/部署详情页「交给 AI 排查」入口
    - 活文档：`docs/handbook/guides/deployment-dialogue.md`（或升级为项目 AI 助手指南并同步所有活文档链接）、`docs/handbook/reference/mcp.md` 终校
  - **禁止修改**：不修改已执行的 `000001`–`000062` 迁移文件；不改动 `docs/archive/` 历史文档。
- 技术方案与检查：
  1. **OpenAI 流式客户端与 Dialogue 编排**：
     - `openai/client.go` 实现 `CompleteStream(ctx, req, onDelta)`，发送 `stream: true`，实时回调 `delta.content`、按 `index` 聚合 `delta.tool_calls`、支持 `ctx.Done()` 即时中止。
     - Dialogue 支持透传 `toolsets` / `read_only` 给 `MCPClientFactory.Connect`，向 SSE 推送 `ready` / `content_delta` / `tool_call_started` / `tool_call_completed` / `complete` / `error`，并在落库时保存 `tool_calls_json`。
  2. **迁移 `000063` 与 SQLC**：
     - 在 `deployment_dialogue_message` 新增 `tool_calls_json`（SQLite/PostgreSQL `TEXT NOT NULL DEFAULT ''`；MySQL `LONGTEXT NULL` 由仓储读取规范为空串），运行 `task sqlc`，在会话详情接口返回完整 `tool_calls`。
  3. **Proto & HTTP 契约去 `deployment-dialogue` 化**：
     - `proto/orbit/v1/assistant/assistant.proto` 定义 `AssistantConversation`、`AssistantMessage`（含 `repeated AssistantToolCall tool_calls`）、`AssistantTurnReq`（含 `repeated string toolsets`、`bool read_only`）、`AssistantStreamEvent`（含 `delta`），运行 `task proto`。
     - HTTP 路由收敛为 `/api/assistant/conversation`、`/api/assistant/conversation/:conversation_id`、`/api/assistant/turn/stream`，移除无前端调用方的同步 `/turn`；权限保持 `dialogue:read` / `dialogue:write`。
  4. **Web 项目级 AI 助手与详情页联动**：
     - `/assistant` 提升为项目级独立一级入口，移除旧 `/dialogue`；使用现有共享组件与样式，代码/工具 JSON 遵循 12px 规范、时间使用 `web/src/utils/time.ts`。
     - 顶部工具条支持切换范围（`全部 CI+CD` / `仅 CI` / `仅 CD`）与 `只读排查` 开关；实时流式渲染文本、折叠展示进行中/历史 `tool_calls`；支持「停止生成」（透出 `AbortSignal`，区分主动中止与超时）。
     - 流水线运行详情页与部署详情页增加「交给 AI 排查」按钮，带资源上下文与对应范围跳转 `/assistant`。
  5. **文档收口与全仓终验命令**：
     - 核对全仓无残留旧路径/旧路由引用（`/api/deployment-dialogue`、`/dialogue`、`deploymentDialogue` 等）；
     - 运行 `task sqlc`、`task proto`、`task check`、`go test -count=1 ./cmd/... ./internal/... ./sql`、前端 `corepack pnpm lint:fix` / `typecheck` / `test`、`git diff --check`。

## Handoff and reception / 交接与接收

- 分配与授权：用户于频道 `0SF9EFPP001B2` `#61`/`#62`/`#66` 授权基于 `develop@3b9038d9` 推进 T03 全栈开发，拆分为 `T03.1a`（`#28`，开发）、`T03.1b`（`#29`，开发2）、`T03.1c`（`#30`，开发3）、`T03.2a`（`#31`，开发）、`T03.2b`（`#32`，开发2）、`T03.3`（`#16`，测试）、`T03.3.5`（`#21`，审查）与 `T03.4`（`#18`，架构）。
- 工作区、基线和前置版本：`d:/sourcecodes/mywork/pomelo-orbit`，前置基线 `develop@3b9038d9`（T01 `9f01b9ab` + T02 `3b9038d9`）。
- 回报位置与渠道：写入本文档「进展与交付」、全项验证报告 `docs/verification/20261208-project-ai-assistant.md`，并在频道 `0SF9EFPP001B2` 定向回报主责与用户。

## Progress and submission / 进展与交付

- **T03.1（`#10`）后端交付**：`internal/infrastructure/external/openai/client.go` 实现 `CompleteStream`（实时回调 `delta.content`、按 `index` 聚合 `id`/`function.name`/`function.arguments`、长行安全解析、`context.Canceled`/`DeadlineExceeded` 原样透传）；新增三库迁移 `000063_dialogue_message_tool_calls.{up,down}.sql` 并更新 `sql/schema/{sqlite,mysql}.sql`、`sql/query/dialogue/dialogue.sql` 与 SQLC 生成物；新增 `proto/orbit/v1/assistant/assistant.proto`（移除 `proto/orbit/v1/dialogue/`），`task proto` 与 `task sqlc` 幂等通过；HTTP 路由收敛为 `/api/assistant/*`（移除同步 `/turn`），透传 `toolsets`/`read_only`、`content_delta` 与持久化 `tool_calls`。
- **T03.2（`#13`）前端与活文档交付**：升级项目级独立一级入口 `/assistant`（移除 `/dialogue`、`api/dialogue`、`stores/deploymentDialogue`、`DeploymentDialoguePage.vue`），实现范围切换（`CI+CD` / `仅 CI` / `仅 CD`）、`只读排查` 开关、实时流式 Markdown 渲染、主动「停止生成」（区分 `request_aborted` 与 `request_timeout`）、历史 `tool_calls` 折叠展示，并在 `PipelineRunDetail.vue` 与 `DeploymentDetail.vue` 增加「交给 AI 排查」一键带上下文跳转；升级 `docs/handbook/guides/assistant.md` 与 VitePress 侧栏及所有交叉链接。
- **T03.3（`#16`）与 T03.3.5（`#21`）双门禁**：独立测试抓出并回归锁定 `openai/client.go` `function.name` 分片覆盖缺陷（已修复先红后绿），补齐 Gin 路由 SSE/权限/取消测试与前端截断流单测，核实三库迁移配对、`task sqlc`/`task proto` 幂等及旧契约零残留；独立深度审查放行（0 项 P0/P1），T03.4 已落实 4 项 P2 中的多轮流式衔接、移除未使用的 `openai.Client.Complete` 死代码、保留流内错误摘要、`DeploymentPage.vue` 权限守卫与错误文案收敛，复跑全量门禁全绿，待用户授权本地提交（闭环 3）。
