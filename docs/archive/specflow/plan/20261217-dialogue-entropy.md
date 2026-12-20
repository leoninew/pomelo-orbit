# Plan: `dialogue` / `assistant` 领域单点架构与代码熵减

- **ID**: `20261217-dialogue-entropy`
- **Intent**: `docs/intent/20261217-dialogue-entropy.md`
- **Status**: `Accepted`
- **Base**: `develop` @ `b8eeb024`

## 1. 任务与写范围切分（严格互斥）

| Task | Owner | Conflua Task | 验收项 | 允许写范围 |
|---|---|---|---|---|
| `T01` | `@后端开发` | `0SJ77EKFG03MV` | `A01`–`A03` | `sqlc.yaml`（仅 `dialogue` 段）、`sql/query/dialogue/`、`internal/gen/sqlc/dialogue/`、`internal/repository/impl/sqlc/dialogue/`、`internal/application/dialogue/usecase/`、`internal/api/http/handler/dialogue/`、`internal/api/mcp/orbit/server.go`（及对应单测）、`internal/infrastructure/external/openai/`、`internal/infrastructure/mcp/orbit/`、`docs/task/20261217-dialogue-entropy/T01-backend-dialogue-entropy.md` |
| `T02` | `@前端开发` | `0SJ77EM0C01G7` | `A04`–`A05` | `web/src/api/assistant/`、`web/src/stores/assistant.ts`（删除）、`web/src/stores/index.ts`（仅移除 `useAssistantStore` 导出）、`web/src/views/assistant/`、`web/src/i18n/locales/{zh-CN,en-US}.ts`（仅 `assistant.*` 段）、`docs/task/20261217-dialogue-entropy/T02-frontend-dialogue-entropy.md` |
| `T03` | `@产品` | `0SJ77Q9BG00SQ` | 跨端审查、全量门禁与提交 | `docs/plan/20261217-dialogue-entropy.md`、`docs/task/20261217-dialogue-entropy/T03-integration-review-verification.md`、`docs/verification/20261217-dialogue-entropy.md` |

## 2. 验收项（Acceptance Criteria）

- **A01（SQL 便携、事务级联删与仓储错误翻译）**：
  - `CreateDeploymentDialogueMessage` 改为带 `FROM deployment_dialogue_conversation AS conversation` 的跨方言便携 SQL；新增按 `conversation_id` + `project_id` 清理子消息的 SQL；`TouchDeploymentDialogueConversation` 与 `DeleteDeploymentDialogueConversation` 改为 `:execrows`。
  - `dialoguerepo` 在 `DeleteDeploymentDialogueConversation` 内通过 `tx.RunInTx` 先删子消息再删会话（0 行返 `repository.ErrNotFound`）；`TouchDeploymentDialogueConversation` 0 行返 `repository.ErrNotFound`；`Create*` 统一翻译唯一/外键错误至 `repository.ErrDuplicate`/`repository.ErrMissingReference`；`sqlc.yaml` 为 `dialogue` 启用 `omit_unused_structs: true` 并重跑 `task sqlc`。
- **A02（会话 ID 校验、OpenAI 流式客户端与内部错误脱敏）**：
  - `CompleteTurnWithProgress` 前置 trim 与格式校验 `conversation_id`（`^[A-Za-z0-9_-]{1,26}$`），非法返 `KindValidation`；`persistTurn` 将 `repository.ErrDuplicate` 映射为 `KindConflict`；`waitReminder` 存在非空流式内容时先追加 `assistant` 消息再追加 `user` 提醒；`DeleteConversation` 去除多余预查 `SELECT`（直接依赖 `ErrNotFound` 映射 `KindNotFound`）。
  - `openai/client.go` 移除掐断健康长流的 `http.Client.Timeout`，改用 `http.Transport{ResponseHeaderTimeout: timeout}` + 合理拨号/TLS 超时（流生命周期由 caller `ctx` 控制）；上游超时在 caller `ctx.Err() == nil` 时映射为 `apperror.NewWithCode(apperror.KindUnavailable, "request_timeout", ...)`；为 SSE 行读取与总流字节数设置安全上限（需兼容 ≥70KB 单行 tool arguments 既有单测）；非 2xx 读有界诊断片段并包装进内部 cause，`chunk.Error.Message` 不经公共消息泄露给客户端；0 工具时 `omitempty` 省略 `tools`/`tool_choice`，空 tool `arguments` 归一化为 `{}`。
  - `internal/api/mcp/orbit/server.go` 的 `toolError` 统一经 `apperror.Classify` 脱敏，不再拼接原始 `err`；`dialogue/usecase` 将非受控 `callErr` 脱敏后再写入 SSE/DB/LLM。
  - `handler/dialogue/dialogue.go` 对 `StreamTurn` 使用 `http.MaxBytesReader`（如 2 MiB）并映射 `*http.MaxBytesError` 为 `413 payload_too_large`；trim `project_id` 与 `conversation_id`；`context.DeadlineExceeded` 且 `ctx.Err() != nil` 时静默收口不记 `internal_error`。
- **A03（模块拆分与后端单测补齐）**：
  - 将 `dialogue/usecase/service.go` 按职责拆分为 `service.go`、`conversation.go`、`turn.go`、`prompt.go`。
  - 补齐 `dialoguerepo`、`dialogue/usecase`、`handler/dialogue`、`openai`、`mcp/orbit` 单测，覆盖跨方言 SQL 行为、事务级联删、ID 校验与冲突、OpenAI 超时/空 tools/空 arguments/行上限/脱敏、MCP `toolError` 脱敏、413 与全端点 HTTP 契约。
- **A04（前端 P0 交互、竞态、流式清理与安全边界）**：
  - `AssistantPage.vue`（及拆分模块）：发送快捷键增加 `event.isComposing || event.keyCode === 229` 防护；流式滚动改为粘底判定（用户上翻不劫持）+ `requestAnimationFrame` 合批（同步合批 `content_delta` 渲染）；删除弹窗加 Busy 禁关保护、切项目重置 `deletingConversation`、成功后核对请求序号与挂载态并展示标题与提交错误；解耦 `listLoading` 与 `detailLoading`（点选会话不卸载侧栏，新建会话不被初始自动选锁死）；列表拉取失败提供错误态与重试按钮。
  - `web/src/api/assistant/assistant.ts`：`listConversations`/`getConversation`/`deleteConversation` 支持可选 `AbortSignal`；`readEventStream` 在 `finally` `await reader.cancel().catch(() => undefined)` 后再 `releaseLock()`，`completeTurnStream` `finally` 调用 `controller.abort()`；区分 `onEvent` 抛出的本地异常与网络错误；`content-type` 大小写不敏感检查；消除硬编码中文 API 错误消息（走 error code + i18n）。
  - 删除 `web/src/stores/assistant.ts` 并移除 `web/src/stores/index.ts` 导出，状态由助手域本地 composable 持有并在卸载时随组件释放。
  - 只读权限（`!canWrite`）隐藏新建按钮、不误用深链 `prompt` 阻断历史自动加载并显示只读空状态文案。
- **A05（前端 P1 拆解、UX 修复与轻量零警告单测）**：
  - 将 `AssistantPage.vue` 拆分为专注 composable（如 `useAssistantConversations.ts`、`useAssistantTurn.ts`）与子组件（如 `AssistantMessageThread.vue`、`AssistantComposer.vue`、`AssistantDeleteDialog.vue`）；`v-for` 改用稳定消息 key（包含会话/消息 ID）消除 `<details>` 串态；为 `interrupted` 用户消息提供明确标识；支持展示仅有 `tool_calls` 的流式气泡；`AssistantHistory.vue` 允许对任意非活跃会话打开删除操作，桌面侧栏切换按钮补 `:aria-expanded`；修复 `en-US.ts` `Dialogue` 用词。
  - 扩展 `assistant.test.ts` 并新增助手域 composable/组件轻量零警告单测（遵循 `best-practices:frontend-unit-testing`）。

## 3. 全量收口门禁（`T03` 独立复跑）

1. `task check`
2. `go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`
3. `cd web && corepack pnpm test --reporter=default --silent=false --no-color`（必须 0 warnings）
4. `git diff --check` 与死符号零残留扫描
5. 更新 `docs/verification/20261217-dialogue-entropy.md`、`docs/plan/20261217-dialogue-entropy.md` 与任务文档状态为 `Accepted`，提交 `develop`（不推送）。
