# Verification: `logstream` / `log` 领域架构与代码熵减（2026-12-17）

- **验收结论**: Accepted
- **验证日期**: 2026-12-17
- **工作区 / 基线**: `D:/SourceCodes/mywork/pomelo-orbit`（`develop` @ `3979a10b`）
- **关联文档**:
  - Intent: [20261217-logstream-entropy.md](../intent/20261217-logstream-entropy.md)
  - Plan: [20261217-logstream-entropy.md](../plan/20261217-logstream-entropy.md)
  - Tasks: [T01](../task/20261217-logstream-entropy/T01-backend-logstream-entropy.md) / [T02](../task/20261217-logstream-entropy/T02-frontend-logstream-entropy.md) / [T03](../task/20261217-logstream-entropy/T03-lead-review-and-gates.md)

## 1. Diff 与边界审查结论
- **后端（`T01`）**：
  - `executionlog/store.go`：`DeploymentStore.path` 严格校验非空 `Root`、单段安全 `serviceCode`/`deploymentId`、目录边界及祖先符号链接穿越；`fileReader.Read`/`Store.Read` 校验 `IsRegular()`、`offset >= 0`、`limit > 0` 与截断返回 `logport.ErrLogTruncated`，`Store.Read` 增加 `256 KiB` 读取上限。
  - `transport/log_stream.go`：`sync.OnceFunc` 去重 `Close()` 且容忍 nil；守卫 `Run == nil`；后台 goroutine 内 `defer recover()` 将 panic 转为 `KindInternal` 并保证 `done`/`close(events)` 不死锁。
  - `logstream/{port/reader.go,usecase/stream.go}` & `ssh/log_reader.go`：导出 `ErrLogTruncated`；`stream.go` 优先透传 `ctx.Err()`、截断映射 409 `KindConflict`；补 nil 守卫、游标解码前限长（`<= 1024`）及初始化 `lastCheck`/`terminalSince` 消首轮冗余重检。
  - `container_log_stream.go` & `docker/container_logs.go`：以 `bufio.NewReaderSize(reader, ChunkSize)` + `ReadSlice('\n')` 替代 1 MiB `bufio.Scanner`；仅行首解析 Docker Compose 前缀时间戳；`defer` 同步等待 `<-done` 与 `<-scanDone`；解析容器 `State` 使已退出容器静默等待变更消除 2s 重连/SSH 拨号风暴；复用 `openRuntimeSession` 避免每 2s 新建 SSH 握手；去重 `waiting` 事件并跳首轮冗余重检；`pipeline_run/usecase/log_stream.go` 补 `WorkspaceRoot`/`TargetType` 变更检测。
  - `runner/local/log_stream*.go` & `runner/ssh/log_stream.go`：本地补空命令校验、`WaitDelay = 3s`、跨平台进程组清理（`log_stream_unix.go`/`log_stream_windows.go`，已交叉编译验证 `GOOS=linux`）并透传 `ctx.Err()`；SSH 补 `context.AfterFunc` SIGTERM+Close 并透传 `ctx.Err()`。
  - `middleware/logging.go`：`LogRequest` 记录已提交 200 流式响应的 `c.Errors.Last()`（5xx `ERROR` / 4xx `WARN`）并优化 SSE 非缓冲检查；补齐 11 个相关包与 4 个 SSE HTTP handler 单测。
- **前端（`T02`）**：
  - `LogView.vue`：`mountEditor` 与每次 `model.setValue` 后强制 `model.setEOL(0)`（LF，保持 `monaco-editor` 仅 `import type`）修复 Windows CRLF 截断错位；引入异常安全单调令牌 `runApplying` 并在挂载后停止写 `initialText`；`onDidScrollChange` 校验 `event.scrollTopChanged`（非垂直滚动不关 follow）并先 `scrollListener?.dispose()`；结合 `LogState.removedLines` 修正合并 `version` 跳变偏移；空/等待覆盖层补 `role="status" aria-live="polite"`。
  - `api/log/log.ts`：`fetch` 前后与每次 `reader.read()` 后执行 `controller.signal.throwIfAborted()`；大小写无关 `Content-Type` 检查并在不匹配时取消响应体；`logResourceKey` 纳入 `resource.kind` 并按 key 排序。
  - `utils/event-stream.ts`：空 `data:` 行计入 `value.length + 1`、循环内校验超长非 `data:` 行、`finish()` 刷新孤立尾部 `\r`、`onData` 前重置缓冲、新增可选 `EventStreamError.code`（与 `assistant.ts` 100% 兼容）。
  - `LogActions.vue` / `useLogStream.ts` / `log-buffer.ts`：修 `aria-pressed`、`<AppTooltip>` + `tabindex="0"` 键盘可聚焦历史提示、图标 `aria-hidden="true"`、`controller`/`retryTimer` 清理、`400 && cursor` 失效化、空 `append` 去无意义定时器、模块级编解码器与零分配行计数；清理 `service.logs.*` 8 个死键；补齐 4 组新增 + 3 组扩展零警告单测。
- **控制边界**：未修改 `sql/`、`proto/`、`web/src/gen/*`、`web/src/components/ui/*`、`web/src/api/assistant/*`；全部核心流式协议与共享契约完整保持。

## 2. 独立全量门禁实跑记录
1. `task check`：**PASS**（`vue-tsc --noEmit`、`eslint`、`prettier --check`、`golangci-lint run`: `0 issues.`，耗时 1m42s）
2. `go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`：**PASS**（全量 Go 包通过，耗时 1m10s）
3. `Set-Location web; corepack pnpm test --reporter=default --silent=false --no-color`：**PASS**（**153 passed (153) / 511 passed (511)，0 warnings**，耗时 17s）
4. `git diff --check` & `GOOS=linux go build ./internal/infrastructure/runner/local/...`：**PASS**（0 issues）
