# Task T01: 后端 `dialogue` 领域 P0/P1 熵减与缺陷修复

- **Task ID**: `T01`
- **Conflua Task ID**: `0SJ77EKFG03MV`
- **Assignment ID**: `T01-r1-20261217-1121`
- **Owner**: `@后端开发`
- **Status**: `Accepted`
- **Base**: `develop` @ `b8eeb024`（不新开分支、不执行 `git commit`/`push`）

## 1. 目标与验收项（`A01`–`A03`）

### A01：SQL 跨方言修复、事务级联删与仓储收口
1. `sql/query/dialogue/dialogue.sql`：
   - 修复 `CreateDeploymentDialogueMessage`（MySQL `ERROR 1064`）：改为 `INSERT INTO deployment_dialogue_message (...) SELECT sqlc.arg(id), conversation.id, sqlc.arg(role), sqlc.arg(content), sqlc.arg(created_at), sqlc.arg(tool_calls_json) FROM deployment_dialogue_conversation AS conversation WHERE conversation.id = sqlc.arg(conversation_id) AND conversation.project_id = sqlc.arg(project_id);`。
   - 新增 `DeleteDeploymentDialogueMessagesByConversation :exec`（按 `conversation_id` + 归属 `project_id` 校验删除子消息），保证 MySQL 无外键级联时不留孤儿消息且无 ID 复用复活风险。
   - `TouchDeploymentDialogueConversation` 与 `DeleteDeploymentDialogueConversation` 改为 `:execrows`。
2. `sqlc.yaml`：仅在 `dialogue` 配置项新增 `omit_unused_structs: true`，重跑 `task sqlc` 精简 `internal/gen/sqlc/dialogue/models.go`。
3. `internal/repository/impl/sqlc/dialogue/repository.go`：
   - `DeleteDeploymentDialogueConversation` 在 `tx.RunInTx` 内先删子消息再删会话，会话删除 0 行返 `repository.ErrNotFound`。
   - `TouchDeploymentDialogueConversation` 0 行返 `repository.ErrNotFound`。
   - 写路径补齐错误翻译：唯一/主键冲突→`repository.ErrDuplicate`，外键缺失→`repository.ErrMissingReference`；读路径统一走 `sqlcommon.TranslateError`。

### A02：会话 ID 校验、OpenAI 流式客户端与错误脱敏
1. `internal/application/dialogue/usecase/`：
   - `CompleteTurnWithProgress`：对 `input.ConversationId` 执行 `strings.TrimSpace`；非空时校验正则 `^[A-Za-z0-9_-]{1,26}$`，不合法直接返 `apperror.KindValidation`（在 LLM/MCP 执行前拦截）。
   - `persistTurn`：若 `CreateDeploymentDialogueConversation` 返回 `repository.ErrDuplicate`，映射为 `apperror.KindConflict`（不返 500）。
   - `waitReminder`：当 `reminder := execution.waitReminder(); reminder != ""` 时，若 `strings.TrimSpace(completion.Content) != ""`，先追加 `port.Message{Role: "assistant", Content: completion.Content}` 再追加 `port.Message{Role: "user", Content: reminder}`。
   - `DeleteConversation`：移除多余 `loadConversationForUser` 预查，直接 `ensureProjectMembership` + `DeleteDeploymentDialogueConversation`（映射 `repository.ErrNotFound`→`apperror.KindNotFound`）。
   - `callErr != nil` 写入 `toolResult` 前脱敏：仅透出受控 `apperror`/守卫文案（非 `apperror` 且非 `turnExecution` 守卫错误走 `apperror.Classify(callErr).Message`），避免原始 SQL/OS/网络错误进入 SSE/DB/LLM。
2. `internal/api/mcp/orbit/server.go`：
   - `toolError(err)` 统一使用 `classification := apperror.Classify(err)` 返回 `fmt.Errorf("%s: %s", classification.Code, classification.Message)`，杜绝非 `apperror` 拼接原始 `err`。
3. `internal/infrastructure/external/openai/client.go`：
   - 移除按整条流总时长掐断连接的 `http.Client{Timeout: timeout}`，改用克隆的 `http.Transport` 配置 `ResponseHeaderTimeout: timeout`（并设合理 `DialContext` / `TLSHandshakeTimeout`）；流整体生命周期由 caller `ctx` 掌控。
   - `providerError`：当 caller `ctx.Err() == nil` 但底层返回 `context.DeadlineExceeded` 或 `net.Error` timeout 时，映射为 `apperror.NewWithCode(apperror.KindUnavailable, "request_timeout", "AI assistant provider timed out")`（不再泄露原始 `context.DeadlineExceeded` 导致 500）。
   - `CompleteStream`：为单行读取（如 1 MiB，需确保兼容现有 70KB+ 长 tool arguments 单测）与总流读取（如 16 MiB）增加安全上限，超限返回 `apperror.KindUnavailable`。
   - 错误脱敏与诊断保留：非 2xx 读有界片段（如 4 KiB）并包装进内部 `err` cause（公共消息保持 `"AI assistant provider rejected the request"`）；`chunk.Error.Message` 仅放入内部 cause，公共消息保持 `"AI assistant provider reported a stream error"`。
   - 线协议兼容：`completionRequest` 的 `Tools` 与 `ToolChoice` 加 `omitempty`，无工具时不发送 `tools`/`tool_choice`；`decodeToolCall` 对空白 `arguments` 归一化为 `json.RawMessage("{}")`。
4. `internal/api/http/handler/dialogue/dialogue.go`：
   - `StreamTurn` 使用 `http.MaxBytesReader(c.Writer, c.Request.Body, 2<<20)`，遇到 `*http.MaxBytesError` 返回 `413` + `code: "payload_too_large"`。
   - 全部接口对 `project_id` query 与 `conversation_id` param 执行 `strings.TrimSpace`。
   - `ctx.Err() != nil` 且 `errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)` 时静默退出，不误记 `internal_error` 日志。

### A03：拆分 `service.go` 与单测补齐
1. 按职责拆分 `internal/application/dialogue/usecase/service.go`（如 `service.go`、`conversation.go`、`turn.go`、`prompt.go`），保持对外 `Service` 接口与 `New(...)` 签名不变。
2. 补齐并更新测试：
   - `internal/repository/impl/sqlc/dialogue/repository_test.go`：跨项目隔离、级联删子消息与 `ErrNotFound`、`Touch` `ErrNotFound`、`Create` 重复 `ErrDuplicate`、`CreateMessage` 跨项目 `ErrNotFound`。
   - `internal/application/dialogue/usecase/service_test.go`：修正 27 字符测试 ID 为 ≤26 字符，新增非法/超长 `conversation_id` 拒审、`ErrDuplicate`→`KindConflict`、`waitReminder` 保留 assistant 消息、成员校验失败（空 `project_id`/404/403）、`DeleteConversation` 404、`callErr` 脱敏、`MCPFactory`/`ListTools` 失败、损坏 `ToolCallsJSON`、`persistTurn` 事务失败单测。
   - `internal/api/http/handler/dialogue/dialogue_test.go`：`ListConversations`、`DeleteConversation`、非法 JSON 400、超大 body 413、空白 `project_id` 400、`partialTurnResult` SSE 帧、caller `context.DeadlineExceeded` 静默退出。
   - `internal/api/mcp/orbit/`：补 `toolError` 非 `apperror` 脱敏断言。
   - `internal/infrastructure/external/openai/client_test.go`：0 工具不发 `tools`/`tool_choice`、空 `arguments` 归一化 `{}`、`ResponseHeaderTimeout` 返回 `request_timeout`、长流超过 `Timeout` 仍可正常完成、上游 `chunk.Error` 不泄露原始消息、超限流拒绝。
   - `internal/infrastructure/mcp/orbit/client_test.go`：补充 `Connect` 参数校验与非结构化返回回退测试。

## 2. 写范围与禁区

- **允许写**：`sqlc.yaml`（仅 `dialogue` 段）、`sql/query/dialogue/`、`internal/gen/sqlc/dialogue/`、`internal/repository/impl/sqlc/dialogue/`、`internal/application/dialogue/usecase/`、`internal/api/http/handler/dialogue/`、`internal/api/mcp/orbit/server.go`（及对应单测）、`internal/infrastructure/external/openai/`、`internal/infrastructure/mcp/orbit/`、本任务文档交付记录区。
- **严禁触碰**：`sql/migration/*`、`sql/schema/*`、`proto/*`、`web/*`、`D:/SourceCodes/mywork/pomelo-orbit-1216`，严禁新开分支或执行 `git commit`/`push`，严禁启停开发服务器。

## 3. 必跑检查清单

1. `task sqlc`
2. `go test -tags=unit -count=1 ./internal/application/dialogue/...`
3. `go test -count=1 ./internal/application/dialogue/... ./internal/repository/impl/sqlc/dialogue/... ./internal/api/http/handler/dialogue/... ./internal/api/mcp/orbit/... ./internal/infrastructure/external/openai/... ./internal/infrastructure/mcp/orbit/... ./internal/infrastructure/database/...`
4. `./bin/golangci-lint run ./internal/repository/impl/sqlc/dialogue/... ./internal/application/dialogue/... ./internal/api/http/handler/dialogue/... ./internal/api/mcp/orbit/... ./internal/infrastructure/external/openai/... ./internal/infrastructure/mcp/orbit/...`
5. `go build ./cmd/... ./internal/... ./sql`
6. `git diff --check`

## 4. 交付记录（由 `@后端开发` 完成后回填）

- 接收记录：`2026-12-17 11:23` 由 `后端开发`（`0SJ0T53Y8010Y`）核对并接收（分配编号 `T01-r1-20261217-1121` / 频道任务 `0SJ77EKFG03MV`），基于主目录 `D:/SourceCodes/mywork/pomelo-orbit` 分支 `develop` @ `b8eeb024` 开始实施。
- 交付内容（`2026-12-17 11:31`）：
  - **A01（SQL 跨方言修复、事务级联删与仓储收口）**：
    - `sql/query/dialogue/dialogue.sql`：`CreateDeploymentDialogueMessage` 改用 `FROM deployment_dialogue_conversation AS conversation` 便携写法（修复 MySQL `ERROR 1064`）；新增 `DeleteDeploymentDialogueMessagesByConversation :exec` 按 `(conversation_id, project_id)` 清理子消息；`TouchDeploymentDialogueConversation` 与 `DeleteDeploymentDialogueConversation` 改为 `:execrows`。
    - `sqlc.yaml`：仅 `dialogue` 段新增 `omit_unused_structs: true` 并重跑 `task sqlc`，`internal/gen/sqlc/dialogue/models.go` 净减 654 行。
    - `internal/repository/impl/sqlc/dialogue/repository.go`：`DeleteDeploymentDialogueConversation` 在 `tx.RunInTx` 内先删子消息再删会话（0 行返 `repository.ErrNotFound`）；`TouchDeploymentDialogueConversation` 0 行返 `repository.ErrNotFound`；写路径补齐唯一/主键冲突→`repository.ErrDuplicate`、FK 违例→`repository.ErrMissingReference`，读路径统一走 `sqlcommon.TranslateError`。
  - **A02（会话 ID 校验、OpenAI 流式客户端与错误脱敏）**：
    - `internal/application/dialogue/usecase/`：`CompleteTurnWithProgress` 前置 trim 并按 `^[A-Za-z0-9_-]{1,26}$` 校验 `conversation_id`（非法直返 `KindValidation`）；`persistTurn` 将 `repository.ErrDuplicate` 映射为 `KindConflict`；`waitReminder` 存在非空流式内容时先补 `assistant` 轮次再追加 `user` 提醒；`DeleteConversation` 去多余预查 `SELECT` 并映射 `ErrNotFound`→`KindNotFound`；`callErr` 通过 `turnGuardError` + `apperror.Classify` 脱敏后再写入 SSE/DB/LLM。
    - `internal/api/mcp/orbit/server.go`：`toolError` 统一经 `apperror.Classify(err)` 脱敏，不再拼接原始 `err`。
    - `internal/infrastructure/external/openai/client.go`：移除掐断长流的 `http.Client.Timeout`，改用克隆 `http.Transport`（`ResponseHeaderTimeout: timeout`、`DialContext`、`TLSHandshakeTimeout`）；上游超时在 caller `ctx.Err() == nil` 时映射为 `apperror.KindUnavailable` + `code: "request_timeout"`；增加单行 1 MiB 与总流 16 MiB 有界读取（兼容 70KB+ 长 tool arguments）；非 2xx 有界 4 KiB 片段与 `chunk.Error.Message` 仅放入内部 cause，公共消息脱敏；0 工具 `omitempty` 省略 `tools`/`tool_choice`，空 `arguments` 归一化 `{}`。
    - `internal/api/http/handler/dialogue/dialogue.go`：`StreamTurn` 增加 2 MiB `http.MaxBytesReader`→`413 payload_too_large`；4 端点统一 trim `project_id`/`conversation_id`；`ctx.Err() != nil` 且 `context.Canceled`/`context.DeadlineExceeded` 静默收口不记错误日志。
  - **A03（拆分 `service.go` 与单测补齐）**：
    - 按职责将 `internal/application/dialogue/usecase/service.go` 拆为 `service.go`、`conversation.go`、`turn.go`、`prompt.go`（对外 `Service` 与 `New` 签名不变）。
    - 补齐 `dialoguerepo`、`dialogue/usecase`、`handler/dialogue`、`mcp/orbit`、`openai`、`infrastructure/mcp/orbit` 全部单测（含 26 字符 ID 修正、跨项目隔离、禁 FK 显式级联删、重复冲突、raw 错误脱敏、413 限流、长流与 header 超时、空 tools/arguments、无结构化 MCP 返回）。
- 实跑验证结果（全部通过）：
  1. `task sqlc`：exit 0
  2. `go test -tags=unit -count=1 ./internal/application/dialogue/...`：PASS（0.620s）
  3. `go test -count=1 ./internal/application/dialogue/... ./internal/repository/impl/sqlc/dialogue/... ./internal/api/http/handler/dialogue/... ./internal/api/mcp/orbit/... ./internal/infrastructure/external/openai/... ./internal/infrastructure/mcp/orbit/... ./internal/infrastructure/database/...`：全部 PASS
  4. `./bin/golangci-lint run ./internal/repository/impl/sqlc/dialogue/... ./internal/application/dialogue/... ./internal/api/http/handler/dialogue/... ./internal/api/mcp/orbit/... ./internal/infrastructure/external/openai/... ./internal/infrastructure/mcp/orbit/...`：`0 issues.`
  5. `go build ./cmd/... ./internal/... ./sql`：exit 0
  6. `git diff --check`：exit 0
