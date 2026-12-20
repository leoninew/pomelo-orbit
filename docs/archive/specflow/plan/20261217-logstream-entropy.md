# Plan: `logstream` / `log` 领域架构与代码熵减（2026-12-17）

- **状态**: Accepted
- **关联意图**: [20261217-logstream-entropy.md](../intent/20261217-logstream-entropy.md)
- **协作分工（写范围严格隔离）**:
  - **T01（`@后端开发`，任务 `0SJ8D8CR400MK`）**: `executionlog` 路径/符号链接/读上限加固、`transport.WriteLogStream` panic/Close 加固、`logstream` 截断 409 与取消语义、容器日志去 Scanner 改有界 Reader 与防退出风暴/SSH 会话复用、`local`/`ssh` 取消加固、`middleware.LogRequest` SSE 5xx 记录、全层单测补齐。
  - **T02（`@前端开发`，任务 `0SJ8D8D8R03FN`）**: `LogView.vue` 强制 LF EOL / `runApplying` / `scrollTopChanged` / 累计行偏移、`api/log/log.ts` AbortSignal / Content-Type / key 排序、`event-stream.ts` 边界加固（100% 兼容 `assistant.ts`）、`LogActions` / `useLogStream` / `log-buffer` 修正、清理 `service.logs.*` 8 个死键并补齐 4 组新增 + 3 组扩展零警告单测。
  - **T03（`@产品`，验收与门禁收口）**: 审查真实 diff、独立复跑 4 项全量门禁、落盘验证报告并按单域提交回归 `develop`。

## 后端任务项（A01–A03）

### A01（P0 安全、崩溃、截断死循环与取消挂死修复）
1. **`executionlog` 路径与常规文件防护（`internal/infrastructure/storage/local/executionlog/store.go`）**：
   - `DeploymentStore.path(serviceCode, deploymentId) (string, error)` 严格校验非空 `s.Root` 及单段安全标识（拒 `""`/`.`/`..`/`/`/`\`/`\x00`/控制字符），确认目标位于 `filepath.Join(s.Root, "logs")` 内；阻止符号链接穿越（`os.OpenRoot` 或安全祖先 `EvalSymlinks` 校验，兼容 Windows 路径）并在 `fileReader.Read`/`Store.Read` 校验 `info.Mode().IsRegular()`。
   - `fileReader.Read` 与 `ssh/log_reader.go` 校验 `offset < 0`、`limit <= 0` 并返回 `logport.ErrLogTruncated`（当 `offset > info.Size()`）；`Store.Read` 增加安全读取上限（`int64` offset + 256 KiB 上限或对齐现有接口语义）防 OOM。
2. **`transport.WriteLogStream` panic 恢复与 `Close` 去重（`internal/api/http/transport/log_stream.go`）**：
   - 用 `sync.OnceFunc` 保证 `subscription.Close` 至多执行一次且兼容 nil；`subscription.Run == nil` 安全返回内部错误；在后台 goroutine 内 `defer recover()` 将 panic 转为 `apperror.KindInternal` 并确保 `done <- runErr` 与 `close(events)` 必达不死锁。
3. **截断 409 与取消语义（`internal/application/logstream/{port/reader.go,usecase/stream.go}`、`internal/infrastructure/runner/ssh/log_reader.go`）**：
   - `port/reader.go` 导出 `ErrLogTruncated`；`stream.go` 在 `reader.Read` 报错时：先判 `ctx.Err() != nil` 透传取消，再判 `errors.Is(err, logport.ErrLogTruncated)` 返 `apperror.KindConflict`（409，触发前端清游标），其余映射 `KindUnavailable`。
   - `stream.go` 补 `reader == nil || state == nil` 防护、解码前游标长度上限（`<= 1024`）与去首轮多余 `state(ctx)`（初始化 `lastCheck := time.Now()`，若 `initialStatus` 已终态同步置 `terminalSince := time.Now()`）。
4. **容器日志流有界读取与等待 `scanDone`（`internal/application/deployment/usecase/container_log_stream.go`）**：
   - 用 `bufio.NewReaderSize(reader, logstream.ChunkSize)` + `ReadSlice('\n')` 替换 1 MiB `bufio.Scanner`，支持任意长度单行分段流式输出不报 `ErrTooLong`；仅在行首解析 Docker Compose 前缀时间戳（去掉全行 `strings.Fields` 扫描，防止日志正文未来时间污染游标）。
   - `defer` 确保同时等待 `<-done` 与 `<-scanDone`（避免双重读取），杜绝扫描 goroutine 泄漏。
5. **Local / SSH 流取消加固（`internal/infrastructure/runner/local/log_stream*.go`、`internal/infrastructure/runner/ssh/log_stream.go`）**：
   - `local/log_stream.go` 增加 `strings.TrimSpace(name) == ""` 校验、`command.WaitDelay = 3 * time.Second`、跨平台 `configureLogStreamCommand`（`log_stream_unix.go` `Setpgid: true` + `Cancel` 杀进程组；`log_stream_windows.go` `WaitDelay` 兜底），并在 `command.Run()` 报错且 `ctx.Err() != nil` 时返回 `ctx.Err()`。
   - `ssh/log_stream.go` 注册 `context.AfterFunc(ctx, func() { _ = session.Signal(ssh.SIGTERM); _ = session.Close() })`，`session.Run` 前后检查 `ctx.Err()` 避免取消被掩码为 503。
6. **SSE 流中途 5xx 日志记录（`internal/api/http/middleware/logging.go`）**：
   - `LogRequest` 在 `c.Errors.Last() != nil` 时不再仅限 `status >= 400`，对已提交 200 的流式响应记录中途错误（5xx 类使用 `slog.LevelError`，其余 `slog.LevelWarn`）；同时优化 SSE 响应跳过每帧重复 `mime.ParseMediaType` 判定。

### A02（P1 退出容器风暴/SSH 复用、管道对等与 Hygiene）
1. **容器日志退出态静默与 SSH 会话复用（`internal/infrastructure/runner/docker/container_logs.go`、`internal/application/deployment/usecase/container_log_stream.go`）**：
   - `ContainerLogs` 补 `l.runner == nil` / `Project == ""` / `Tail < 0` 防护与 `"--"` 分隔符，解析 `docker ps --all` `State` 字段区分是否有运行中容器；当 `Follow` 正常退出（`err == nil`）且无运行中容器时，仅静默轮询容器状态变更而不再每 2 秒重放 `docker compose logs --follow`。
   - 容器日志主循环复用单次目标运行时会话（`OpenSession`）供轮询复用，避免 SSH 每 2 秒新建 TCP+SSH 握手；对 `waiting` 事件去重，跳过首轮冗余 `recheckAccess` + `resolveProjectTarget`（同步更新 `container_log_stream_test.go` 断言）；容器游标解码前校验长度（`<= 2048`）。
2. **`pipeline_run/usecase/log_stream.go`**：补齐 `WorkspaceRoot` 与 `TargetType` 变更重检（与 `sameLogTarget` 对齐）。

### A03（全层单测补齐）
- 扩展 `executionlog/store_test.go`（`DeploymentStore` 路径穿越/符号链接/非定期文件/`Read`/`Remove`/`fileReader` 截断与边界）。
- 新建 `internal/infrastructure/runner/ssh/log_reader_test.go`。
- 扩展 `local/log_stream_test.go`、`ssh/log_stream_test.go`、`docker/container_logs_test.go`、`logstream/usecase/stream_test.go`、`transport/log_stream_test.go`、`middleware/logging_test.go`、`deployment/usecase/container_log_stream_test.go`。
- 补充 `handler/deployment/handler_test.go` 与 `handler/pipeline_run/handler_test.go` 对 4 个 SSE 端点的基本认证/错误/流式测试。

## 前端任务项（A04–A05）

### A04（P0 `LogView` / `readLogStream` 修复与 `EventStreamParser` 加固）
1. **`web/src/components/log/LogView.vue`**：
   - `mountEditor` 与每次 `model.setValue(...)` 后调用 `model.setEOL(0)`（`EndOfLineSequence.LF`，保持 `monaco-editor` 仅 `import type`），彻底消除 Windows CRLF 截断错位。
   - 新增异常安全的单调令牌 `runApplying(fn)` 包裹 `mountEditor`、`watch(() => props.state)`、`watch(() => props.state?.version)` 与 `follow()`；已挂载后不再修改 `initialText.value` 防止 prop-watcher 覆盖增量编辑。
   - `onDidScrollChange((event) => ...)` 检查 `event.scrollTopChanged`：非垂直滚动（resize/抽屉动画/Find 栏）不取消 follow（若 `scrollHeightChanged && follow` 则在 `runApplying` 内贴底），仅 `scrollTopChanged` 时更新 `setFollow` 与 `save()`；`mountEditor` 前先 `scrollListener?.dispose()`。
   - 暴露累计 `removedLines`（通过 `LogState`）精确修正合并 `version` 跳变时的非跟随滚动偏移；空/等待覆盖层补 `role="status" aria-live="polite"`。
2. **`web/src/api/log/log.ts`**：
   - 在 `fetch` 前、`fetch` 后与每次 `await reader.read()` 后调用 `controller.signal.throwIfAborted()`，防止取消/超时后派发过期分片及误报 `timedOut`。
   - `Content-Type` 改大小写无关检查并在不匹配时 `await response.body?.cancel().catch(() => undefined)`；`logResourceKey` 纳入 `resource.kind` 并按 key 排序。
3. **`web/src/utils/event-stream.ts`（严守与 `assistant.ts` 100% 兼容）**：
   - 空 `data:` 行计入 `value.length + 1` 防绕过 2MB 上限；循环内对超长非 `data:` 行同样校验 `MAX_EVENT_SIZE`；`finish()` 对孤立尾部 `\r` 先刷新空行再判不完整；在调用 `onData(payload)` 前重置 `this.data`/`this.eventSize`；为 `EventStreamError` 增加可选 `readonly code?: 'incomplete' | 'size_limit'`（保留原错误文本不变），`log.ts` 改用 `error.code !== 'incomplete'` 判定。

### A05（P1 `LogActions` / `useLogStream` / `LogBuffer` / 死 i18n 清理与轻量零警告单测）
1. **`web/src/components/log/LogActions.vue`**：修正 `:aria-pressed="Boolean(state?.follow)"`；历史告警图标改为 `<AppTooltip :content="historyMessage">` 包裹可键盘聚焦（`tabindex="0"`）元素，装饰图标补 `aria-hidden="true"`。
2. **`web/src/composables/useLogStream.ts`**：`complete` 与非重试错误路径补 `this.controller === controller` 校验并清空 `this.controller`、`stop()` 清 `this.retryTimer = undefined`；`invalidated` 同时覆盖 `409` 与 `400 && Boolean(this.cursor)`；`append('')` 为空时不调度无意义 100ms 定时器；暴露累计 `removedLines` 给 `LogView`。
3. **`web/src/utils/log-buffer.ts`**：提升模块级 `TextEncoder`/`TextDecoder`，改零分配 `\n` 计数并加 `Math.max(0, bytes.length - this.maxBytes)` 保护。
4. **清理死 i18n 键**：仅在 `zh-CN.ts`/`en-US.ts` 的 `service.logs.*` 区块删除 8 个废弃键（`description`/`loading`/`streaming`/`empty`/`loadFailed`/`retry`/`autoRefreshing`/`refreshPaused`），完整保留 `service.logs.title`、`service.logs.titleWithComponent` 与 `logs.*`。
5. **补齐轻量零警告单测**：
   - 新增 `web/src/composables/useLogStream.test.ts`、`web/src/components/log/LogActions.test.ts`、`web/src/components/log/LogView.test.ts`、`web/src/components/log/LogDrawer.test.ts`。
   - 扩展 `web/src/utils/event-stream.test.ts`、`web/src/api/log/log.test.ts`、`web/src/utils/log-buffer.test.ts`（并验证 `web/src/api/assistant/assistant.test.ts` 保持全绿）。

## 验证矩阵
1. `task check`
2. `go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`
3. `Set-Location web; corepack pnpm test --reporter=default --silent=false --no-color`（必须 0 warnings）
4. `git diff --check`
