# Intent: `dialogue` / `assistant` 领域单点架构与代码熵减

- **ID**: `20261217-dialogue-entropy`
- **Status**: `Accepted`
- **Base**: `develop` @ `b8eeb024`（不新开分支，不擅自推送）
- **Owner**: `@产品`（Lead）
- **Participants**: `@后端开发`（`T01`）、`@前端开发`（`T02`）

## 1. 目标与背景

完成 Pomelo Orbit `dialogue` / `assistant`（AI 助手对话执行引擎、SSE 流式接口、OpenAI/MCP 适配器、对话历史持久化与前端助手页）的单点架构与代码熵减，解决跨数据库兼容性、错误泄露、流式超时与内存上限、前端流式交互与竞态锁死以及巨石页可维护性问题。

## 2. 问题清单（P0 / P1）

### 后端 P0
1. **P0-1（MySQL 兼容与级联删除缺陷）**：
   - `sql/query/dialogue/dialogue.sql` 的 `CreateDeploymentDialogueMessage` 使用无 `FROM` 子句的 `SELECT ... WHERE EXISTS (...)`，在 MySQL 触发 `ERROR 1064`。
   - MySQL 历史迁移 `000030` 缺少 `ON DELETE CASCADE` 外键，删除会话会遗留孤儿消息且复用 `conversation_id` 时导致旧消息复活；需在仓储事务中先按项目作用域清理子消息再删会话，且不得修改已执行迁移。
2. **P0-2（未校验 `conversation_id` 与冲突/行计数映射）**：
   - 客户端传入的 `conversation_id` 未 trim 或校验长度/字符集，超长 ID（>26）在跑完整个 LLM/MCP 写操作后才在 MySQL `VARCHAR(26)` 失败为 `500`；主键冲突也直接泄露 `500`。
   - `dialoguerepo` 缺少唯一/外键错误翻译，且 `TouchDeploymentDialogueConversation` / `DeleteDeploymentDialogueConversation` 使用 `:exec` 忽略 0 行更新/删除。
3. **P0-3（OpenAI 流式客户端超时误杀、有界读取、错误脱敏与线协议兼容）**：
   - `openai.New` 使用 `http.Client{Timeout: timeout}` 会按总耗时掐断健康长流，且超时返回原始 `context.DeadlineExceeded` 在用例/SSE 层被分类为 `internal_error`。
   - `CompleteStream` 无行长/总流大小上限，存在 OOM 风险；`chunk.Error.Message` 通过公共 `KindUnavailable` 泄露上游原始诊断；非 2xx 响应无界丢弃 body 且不记录状态/截断诊断。
   - `completionRequest` 的 `tools`/`tool_choice` 缺 `omitempty`（0 工具时发 `"tools":[],"tool_choice":"auto"` 致 400）；`decodeToolCall` 对空参数 `""` 报错。
4. **P0-4（内部错误泄露、请求体无界与 `waitReminder` 轮次缺失）**：
   - `internal/api/mcp/orbit/server.go` `toolError` 对非 `apperror` 直接拼接原始 `err`，`dialogue/usecase/service.go` 将 `callErr.Error()` 原文写入 SSE/DB/LLM。
   - `handler/dialogue/dialogue.go` 未限制 `POST /api/assistant/turn/stream` 请求体大小，未 trim `project_id`/`conversation_id`，且未区分处理 `context.DeadlineExceeded`。
   - `waitReminder` 追加 `user` 提醒前未补齐已流出的 `assistant` 消息，可能违反严格交替轮次校验。

### 后端 P1
- **P1-1**：`sqlc.yaml` 为 `dialogue` 启用 `omit_unused_structs: true`（削减 682 行无关表结构）；`DeleteConversation` 去除多余预查 `SELECT`；按职责拆分 `service.go`（`service.go` / `conversation.go` / `turn.go` / `prompt.go`）。
- **P1-2**：补齐 `dialoguerepo`、`dialogue/usecase`、`handler/dialogue`、`openai`、`mcp/orbit` 关键路径单测。

### 前端 P0
1. **P0-5（IME 误发送与流式滚屏劫持）**：
   - `AssistantPage.vue` `@keydown.enter.exact.prevent="send"` 未检查 `event.isComposing`（与 `keyCode === 229`），中文输入法确认候选词即误发送。
   - 流式输出每个 delta 无条件强制 `scrollTop = scrollHeight`，用户无法上翻查看前文且每片触发同步重排。
2. **P0-6（删除弹窗 Busy 保护、加载态耦合、列表错态与 SSE/Store 生命周期）**：
   - 删除弹窗未拦截 Busy 关闭且切项目不重置 `deletingConversation`，`deleteConversation` 成功后未核对请求序号即弹 toast。
   - `listLoading || detailLoading` 耦合导致点选会话卸载整个侧边栏，且新建打断首次自动选会话会锁死 `listLoading`。
   - 会话列表拉取失败无错误态与重试入口，误显空状态。
   - `assistantApi.completeTurnStream` 的 `reader.cancel` 未 await 且 `finally` 未 `controller.abort()`，`catch` 将 `onEvent` 内部异常误报为中文网络错误；CRUD 方法缺 `AbortSignal`。
   - 移除无跨页收益却在登出/401 后残留前用户对话内存的全局 `useAssistantStore`，改由助手域本地 composable 持有。
   - 只读用户（`DIALOGUE_READ` 无 `DIALOGUE_WRITE`）通过深链进入时不误设隐藏 `draft` 阻断历史加载，不展示不可用的新建会话入口。

### 前端 P1
- **P1-3**：拆分 799 行 `AssistantPage.vue` 为专注 composable + 子组件；修复 `v-for` index key 导致 `<details>` 跨会话串态、中断用户消息无视觉标识、`streamingMessage` 隐藏仅含 tool_calls 状态；清理硬编码中文错误与 `en-US.ts` `Dialogue` 用词漂移；支持在侧栏直接删除非当前会话、补 `:aria-expanded` 与删除弹窗标题/提交错显；按 `best-practices:frontend-unit-testing` 补齐轻量零警告单测。

## 3. 控制边界与不可破坏不变量

- **禁止修改**：`sql/migration/*`、`sql/schema/*`、`proto/*`、`web/src/gen/*`、`web/src/components/ui/*`、`web/src/router/*`、其他业务域视图（`deployment`/`pipeline_run`）及 sibling 目录 `D:/SourceCodes/mywork/pomelo-orbit-1216`。
- **保持契约不变**：
  - HTTP 路由与权限不变：`GET/DELETE /api/assistant/conversation[/:conversation_id]`、`POST /api/assistant/turn/stream?project_id=...`，继续注册在 `MutatingUnitOfWork` 之前。
  - SSE 帧格式与事件类型不变：`ready`、`content_delta`、`tool_call_started`、`tool_call_completed`、`complete`、`error`；流前错误返回标准 JSON `ErrorResp`（含 `assistant_not_configured` 503）；客户端取消静默结束不落库。
  - 保留 `turnExecution` 全部工具安全守卫、MCP `ScopeFixed: true` 隔离、`assistantScope.ts` 与深链查询参数 `/assistant?scope=...&readonly=...&prompt=...` 兼容。
  - 前端继续遵守 `AGENTS.md` 字体规范（仅代码/日志/命令使用 12px）与轻量零警告单测规范。
