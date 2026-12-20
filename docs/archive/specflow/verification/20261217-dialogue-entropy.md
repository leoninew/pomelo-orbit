# Verification: `dialogue` / `assistant` 领域单点架构与代码熵减

- **ID**: `20261217-dialogue-entropy`
- **Status**: `Accepted`
- **Base**: `develop` @ `b8eeb024`
- **Plan**: `docs/plan/20261217-dialogue-entropy.md`
- **Verified By**: `@产品`（Lead）
- **Date**: `2026-12-17`

## 1. 验收项核验结论

| 验收项 | 归属 | 结论 | 关键证据 |
|---|---|---|---|
| `A01` | `T01` (`@后端开发`) | `Accepted` | `sql/query/dialogue/dialogue.sql` 改用 MySQL 便携 `FROM` 插入、新增 `DeleteDeploymentDialogueMessagesByConversation` 并改 `Touch`/`Delete` 为 `:execrows`；`sqlc.yaml` 仅 `dialogue` 段启用 `omit_unused_structs: true`（`models.go` 精简 654 行）；`dialoguerepo` 事务内先删子消息再删会话并补齐 `ErrNotFound`/`ErrDuplicate`/`ErrMissingReference` 与 `sqlcommon.TranslateError`。 |
| `A02` | `T01` (`@后端开发`) | `Accepted` | `CompleteTurnWithProgress` 前置 trim + `^[A-Za-z0-9_-]{1,26}$` 校验，`persistTurn` 映射 `ErrDuplicate`→`KindConflict`，`waitReminder` 保留前置 `assistant` 轮次，`DeleteConversation` 去除多余预查，`callErr` 经 `turnGuardError` + `apperror.Classify` 脱敏；`mcp/orbit/server.go` `toolError` 全量走 `apperror.Classify` 脱敏；`openai/client.go` 改用 `Transport.ResponseHeaderTimeout`（不中断长流）、上游超时映射 `request_timeout`、单行 1 MiB / 总流 16 MiB 有界读、非 2xx 4 KiB 片段与 `chunk.Error` 脱敏、0 工具 `omitempty` 省略 `tools`/`tool_choice`、空 `arguments` 归一化 `{}`；`handler/dialogue/dialogue.go` 加 2 MiB `MaxBytesReader`→`413 payload_too_large`、trim `project_id`/`conversation_id` 与 caller 超时静默收口。 |
| `A03` | `T01` (`@后端开发`) | `Accepted` | `dialogue/usecase/service.go` 拆为 `service.go`/`conversation.go`/`turn.go`/`prompt.go`；补齐 `dialoguerepo`、`dialogue/usecase`、`handler/dialogue`、`mcp/orbit`、`openai`、`infrastructure/mcp/orbit` 单测。 |
| `A04` | `T02` (`@前端开发`) | `Accepted` | `AssistantComposer.vue` 增加 IME 组合态（`isComposing \|\| keyCode === 229`）Enter 防护；`AssistantMessageThread.vue` 与 `useAssistantTurn.ts` 实现 48px 粘底自动滚动与 `rAF` 增量合批；`AssistantDeleteDialog.vue` 与 `useAssistantConversations.ts` 补齐 Busy 禁关、标题/内联错显、切项目/卸载重置与序号核对；解耦 `listLoading`/`detailLoading` 并补齐列表错误重试态；`assistant.ts` 补 CRUD `AbortSignal`、大小写不敏感 `content-type`、`await reader.cancel()` + `controller.abort()`、隔离 `onEvent` 异常并清除硬编码中文；删除 `web/src/stores/assistant.ts` 及导出（0 残留）；只读权限深链防陷阱与隐藏新建入口。 |
| `A05` | `T02` (`@前端开发`) | `Accepted` | `AssistantPage.vue`（799→327 行）拆分为 `assistantTypes.ts`、`useAssistantConversations.ts`、`useAssistantTurn.ts` 及 3 个专注子组件；稳定消息 ID key 防 `<details>` 串态；`interrupted` 用户消息补视觉标识；流式气泡兼容仅含 `tool_calls`；`AssistantHistory.vue` 支持删除任意会话与 `:aria-expanded`；双语 `assistant.*` 对齐（修正 `en-US` `Dialogue` 用词）；补齐 8 组轻量零警告单测。 |

## 2. 边界与残留扫描

- **禁区核验**：未触碰 `sql/migration/*`、`sql/schema/*`、`proto/*`、`web/src/gen/*`、`web/src/components/ui/*`、`web/src/router/*`、其他业务视图及 `D:/SourceCodes/mywork/pomelo-orbit-1216`。
- **残留扫描**：
  - `rg -n "useAssistantStore|stores/assistant" web/src/`：0 命中。
  - `rg -n "[\u4e00-\u9fff]" web/src/api/assistant/assistant.ts`：0 命中。

## 3. 独立全量门禁复跑结果

1. `task check`：**PASS**（1m28s — `vue-tsc --noEmit`、`eslint src --cache`、`prettier --check`、`golangci-lint run`: `0 issues.`）
2. `go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`：**PASS**（55s — 全部包通过，含 `handler/dialogue` 0.270s、`mcp/orbit` 6.410s、`dialogue/usecase` 2.977s、`openai` 1.785s、`infrastructure/mcp/orbit` 0.847s、`dialoguerepo` 0.612s、`database` 4.657s、`e2e` 1.530s）
3. `cd web && corepack pnpm test --reporter=default --silent=false --no-color`：**PASS**（11.75s — `Test Files 121 passed (121)`、`Tests 409 passed (409)`，**0 warnings**）
4. `git diff --check`：**PASS**（提交前复验 exit 0）

## 4. 建议提交信息

```text
refactor(dialogue): harden SQL/OpenAI streaming, error sanitization, and assistant UX/races

- Make CreateDeploymentDialogueMessage portable across MySQL/SQLite/PostgreSQL, atomically delete child messages inside DeleteDeploymentDialogueConversation tx, add :execrows and duplicate/FK error translation, and enable omit_unused_structs for dialogue sqlc
- Validate conversation_id format upfront and map duplicates to conflict, preserve assistant turn before waitReminder, sanitize MCP toolError and tool-call errors, switch OpenAI client to ResponseHeaderTimeout with bounded SSE reads and empty-tools/arguments compatibility, enforce 2 MiB StreamTurn body cap, and split dialogue usecase with expanded tests
- Guard IME composition Enter, add sticky-bottom scrolling and rAF delta batching, protect delete dialog busy state and project/unmount transitions, decouple list/detail loading with error retry, fix SSE reader cleanup and callback error isolation, remove unused global assistant store, and handle read-only deep links cleanly
- Decompose AssistantPage into focused composables and components, use stable message keys, surface interrupted/tool-only states, remove hardcoded Chinese API messages, and add lightweight zero-warning unit tests
```
