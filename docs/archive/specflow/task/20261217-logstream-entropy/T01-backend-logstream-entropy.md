# Task T01: `logstream` 后端熵减与安全加固

- **状态**: Accepted
- **负责人**: `@后端开发` (`0SJ0T53Y8010Y`)
- **Conflua 任务 ID**: `0SJ8D8CR400MK`
- **分配编号**: `T01-r1-20261217-1407`
- **计划参考**: [20261217-logstream-entropy.md](../../plan/20261217-logstream-entropy.md)

## 写文件范围（严格边界，禁止触碰前端文件与 `web/`）
- `internal/application/logstream/port/reader.go`
- `internal/application/logstream/usecase/stream.go`
- `internal/application/logstream/usecase/stream_test.go`
- `internal/infrastructure/storage/local/executionlog/store.go`
- `internal/infrastructure/storage/local/executionlog/store_test.go`
- `internal/infrastructure/runner/local/log_stream.go`
- `internal/infrastructure/runner/local/log_stream_unix.go`（新增，`//go:build unix`）
- `internal/infrastructure/runner/local/log_stream_windows.go`（新增，`//go:build windows`）
- `internal/infrastructure/runner/local/log_stream_test.go`
- `internal/infrastructure/runner/ssh/log_stream.go`
- `internal/infrastructure/runner/ssh/log_stream_test.go`
- `internal/infrastructure/runner/ssh/log_reader.go`
- `internal/infrastructure/runner/ssh/log_reader_test.go`（新增）
- `internal/infrastructure/runner/docker/container_logs.go`
- `internal/infrastructure/runner/docker/container_logs_test.go`
- `internal/application/deployment/usecase/container_log_stream.go`
- `internal/application/deployment/usecase/container_log_stream_test.go`
- `internal/application/deployment/usecase/log_stream.go`（按需）
- `internal/application/pipeline_run/usecase/log_stream.go`
- `internal/api/http/transport/log_stream.go`
- `internal/api/http/transport/log_stream_test.go`
- `internal/api/http/middleware/logging.go`（仅补流式 5xx `c.Errors` 记录与 SSE 非缓冲优化）
- `internal/api/http/middleware/logging_test.go`
- `internal/api/http/handler/deployment/handler_test.go`（补充 3 个 SSE handler 单测）
- `internal/api/http/handler/pipeline_run/handler_test.go`（补充 `StreamStageLog` 单测）
- 本任务文档回填：`docs/task/20261217-logstream-entropy/T01-backend-logstream-entropy.md`

## 明确禁止修改
- `proto/`、`sql/`、`web/`、`docs/intent/`、`docs/plan/`、`docs/verification/`
- 不要新开 git 分支，不要 `git commit` 或 `git push`
- 保持 `port.Reader` 非持柄轮询契约、不存在文件返回 `(nil, false, nil)` 不创建目录/文件、`DrainInterval` 3s 排空、容器日志跨重建发 `source_changed`+`gap`、SSE 响应头与 `LogStreamEvent` 线协议不变

## 实施清单（A01–A03）
1. **A01 — 路径安全、panic 恢复、截断 409、有界容器读取、取消加固与日志记录**：
   - `executionlog/store.go`：`DeploymentStore.path` 校验非空 `s.Root` 与单段安全 `serviceCode`/`deploymentId`（拒 `""`/`.`/`..`/`/`/`\`/`\x00`/控制字符），校验目录边界与防符号链接穿越，校验 `IsRegular()`；`fileReader.Read` 校验 `offset < 0`、`limit <= 0` 并在 `offset > info.Size()` 返回 `logport.ErrLogTruncated`；`Store.Read` 加 `int64` offset 与读取上限防 OOM。
   - `transport/log_stream.go`：`sync.OnceFunc` 去重 `Close()` 且容忍 nil；守卫 `subscription.Run == nil`；后台 goroutine 加 `defer recover()` 将 panic 转为 `KindInternal` 并保证 `done <- runErr` 与 `close(events)` 不死锁。
   - `logstream/{port/reader.go,usecase/stream.go}` & `ssh/log_reader.go`：导出 `ErrLogTruncated`；`stream.go` `reader.Read` 错误优先透传 `ctx.Err()`、截断映射 `KindConflict`（409）、其余 `KindUnavailable`；补 nil 依赖守卫、游标解码前长度限制（`<= 1024`）及初始化 `lastCheck := time.Now()`（终态同步初始化 `terminalSince`）消除首轮冗余 `state(ctx)`；`ssh/log_reader.go` 校验 `offset`/`limit` 并返 `ErrLogTruncated`。
   - `deployment/usecase/container_log_stream.go`：以 `bufio.NewReaderSize(reader, logstream.ChunkSize)` + `ReadSlice('\n')` 替代 1 MiB `bufio.Scanner`，支持任意长度单行分段流式传输；仅在行首解析 Docker Compose 前缀时间戳（去全行 `strings.Fields`）；`defer` 同时等待 `<-done` 与 `<-scanDone`。
   - `runner/local/log_stream*.go` & `runner/ssh/log_stream.go`：本地补空命令校验、`WaitDelay = 3 * time.Second`、跨平台进程组清理（`log_stream_unix.go` / `log_stream_windows.go`）与取消透传 `ctx.Err()`；SSH 补 `context.AfterFunc` 发 `SIGTERM`+`Close()` 并透传 `ctx.Err()`。
   - `middleware/logging.go`：`LogRequest` 对 `c.Errors.Last() != nil`（含已写 200 的 SSE 流）记录中途错误，并对 SSE 响应跳过重复 JSON 解析检查。
2. **A02 — 退出容器静默、SSH 会话复用与管道重检对等**：
   - `docker/container_logs.go`：补 `runner == nil`/`Project == ""`/`Tail < 0` 防护与 `"--"` 分隔符，解析容器 `State` 区分是否有运行中容器；`container_log_stream.go` 在 `Follow` 正常退出且无运行中容器时静默等待容器变更（消除 2s 重放风暴），复用 `OpenSession` 供轮询避免每 2s 新建 SSH 握手，去重 `waiting` 事件，跳过首轮冗余 `recheckAccess`/`resolveProjectTarget`（同步更新单测），游标解码前限长（`<= 2048`）。
   - `pipeline_run/usecase/log_stream.go`：补齐 `WorkspaceRoot` 与 `TargetType` 变更检测。
3. **A03 — 全层单测补齐**：
   - 补齐 `executionlog/store_test.go`、新建 `ssh/log_reader_test.go`、扩展 `local/log_stream_test.go`、`ssh/log_stream_test.go`、`docker/container_logs_test.go`、`logstream/usecase/stream_test.go`、`transport/log_stream_test.go`、`middleware/logging_test.go`、`deployment/usecase/container_log_stream_test.go` 以及 4 个 SSE HTTP handler 单测。

## 必跑自验命令
1. `go test -tags=unit -count=1 ./internal/application/logstream/... ./internal/application/deployment/... ./internal/application/pipeline_run/...`
2. `go test -count=1 ./internal/application/logstream/... ./internal/infrastructure/storage/local/executionlog/... ./internal/infrastructure/runner/local/... ./internal/infrastructure/runner/ssh/... ./internal/infrastructure/runner/docker/... ./internal/api/http/transport/... ./internal/api/http/middleware/... ./internal/api/http/handler/deployment/... ./internal/api/http/handler/pipeline_run/... ./internal/application/deployment/... ./internal/application/pipeline_run/...`
3. `./bin/golangci-lint run ./internal/application/logstream/... ./internal/infrastructure/storage/local/executionlog/... ./internal/infrastructure/runner/local/... ./internal/infrastructure/runner/ssh/... ./internal/infrastructure/runner/docker/... ./internal/api/http/transport/... ./internal/api/http/middleware/... ./internal/api/http/handler/deployment/... ./internal/api/http/handler/pipeline_run/... ./internal/application/deployment/... ./internal/application/pipeline_run/...`
4. `go build ./cmd/... ./internal/... ./sql`
5. `git diff --check`

## 交付回填区

### 接收记录
- **接收角色**：`@后端开发`（`0SJ0T53Y8010Y`）
- **分配编号**：`T01-r1-20261217-1407`（频道任务 `0SJ8D8CR400MK`）
- **核对基线**：`develop` @ `3979a10b`（主目录 `D:/SourceCodes/mywork/pomelo-orbit`，未新开分支，状态已置为 `in_progress`）

### 交付与实跑证据
- **A01（6 项 P0 安全、崩溃、截断 409、有界容器读取、取消加固与 SSE 日志记录）**：
  - [store.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/infrastructure/storage/local/executionlog/store.go)：`DeploymentStore.path` 严校非空 `Root` 及单段安全 `serviceCode`/`deploymentId`、日志根目录边界与防符号链接穿越（祖先 `EvalSymlinks` 校验，不创建目录/文件）；`fileReader.Read` 与 `Store.Read` 校验 `IsRegular()`、非负 `offset`、正 `limit`、截断返回 `logport.ErrLogTruncated`，`Store.Read` 加 `maxDirectReadBytes = 256 KiB` 上限防 OOM。
  - [log_stream.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/api/http/transport/log_stream.go)：`sync.OnceFunc` 去重 `Close()` 并容忍 nil；守卫 `subscription.Run == nil` 返 500 JSON；后台 goroutine 加 `defer recover()` 将 panic 转为 `KindInternal` 并保证 `done <- runErr` 与 `close(events)` 必达不死锁。
  - [reader.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/application/logstream/port/reader.go)、[stream.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/application/logstream/usecase/stream.go) & [log_reader.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/infrastructure/runner/ssh/log_reader.go)：导出 `ErrLogTruncated`；`stream.go` `reader.Read` 错误优先透传 `ctx.Err()`、截断映射 409 `KindConflict`、其余 `KindUnavailable`；补 nil 依赖守卫、游标解码前限长（`<= 1024`）及初始化 `lastCheck := now`（终态同步初始化 `terminalSince`）消首轮冗余 `state(ctx)`；`ssh/log_reader.go` 校验 `offset`/`limit`/`IsRegular()` 并返 `ErrLogTruncated`。
  - [container_log_stream.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/application/deployment/usecase/container_log_stream.go)：以 `bufio.NewReaderSize(reader, logstream.ChunkSize)` + `ReadSlice('\n')` 替代 1 MiB `bufio.Scanner`，支持任意长度单行分段流式输出；仅在行首用 `extractComposeLineTimestamp` 解析 Docker Compose 前缀时间戳（防正文未来时间污染游标）；`defer` 同步等待 `<-done` 与 `<-scanDone`（由 `scanWaited` 防双读）。
  - [local/log_stream.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/infrastructure/runner/local/log_stream.go)、[log_stream_unix.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/infrastructure/runner/local/log_stream_unix.go)、[log_stream_windows.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/infrastructure/runner/local/log_stream_windows.go) & [ssh/log_stream.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/infrastructure/runner/ssh/log_stream.go)：本地补空命令校验、`WaitDelay = 3s`、Unix 进程组清理（`Setpgid`+`SIGKILL` 进程组）与取消透传 `ctx.Err()`；SSH 补 `context.AfterFunc` 发 `SIGTERM`+`Close()` 并透传 `ctx.Err()`。
  - [logging.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/api/http/middleware/logging.go)：`LogRequest` 对任意 `c.Errors.Last() != nil`（含已写 200 的 SSE 流）记录中途错误（5xx 级 `ERROR`，4xx 级 `WARN`），并在 `bodyLogWriter` 缓存媒体类型判定跳过 `text/event-stream` 重复解析。
- **A02（退出容器静默 + SSH 会话复用 + 管道重检对等）**：
  - [container_logs.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/infrastructure/runner/docker/container_logs.go)：补 `runner == nil`/`Project == ""`/`Tail < 0` 防护与 `"--"` 分隔符，新增 `ContainerStates` 解析容器 `State` 区分是否有运行中容器。
  - [container_log_stream.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/application/deployment/usecase/container_log_stream.go)：退出容器无运行态时进入静默轮询等待变更（消除 2s 重放风暴）；通过 `s.openRuntimeSession` 复用单次 SSH/本地会话；去重连续 `waiting` 事件；跳过首轮冗余 `recheckAccess` + `resolveProjectTarget`；游标解码前限长 `<= 2048`。
  - [pipeline_run/usecase/log_stream.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/application/pipeline_run/usecase/log_stream.go)：补齐 `WorkspaceRoot` 与 `TargetType` 变更检测。
- **A03（全层单测补齐）**：
  - 扩展 [store_test.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/infrastructure/storage/local/executionlog/store_test.go)、新建 [log_reader_test.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/infrastructure/runner/ssh/log_reader_test.go)、扩展 [local/log_stream_test.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/infrastructure/runner/local/log_stream_test.go)、[ssh/log_stream_test.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/infrastructure/runner/ssh/log_stream_test.go)、[container_logs_test.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/infrastructure/runner/docker/container_logs_test.go)、[stream_test.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/application/logstream/usecase/stream_test.go)、[transport/log_stream_test.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/api/http/transport/log_stream_test.go)、[logging_test.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/api/http/middleware/logging_test.go)、[container_log_stream_test.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/application/deployment/usecase/container_log_stream_test.go) 及 4 个 SSE HTTP handler 单测（[handler/deployment/handler_test.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/api/http/handler/deployment/handler_test.go)、[handler/pipeline_run/handler_test.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/api/http/handler/pipeline_run/handler_test.go)）。
- **必跑自验实跑结果（全部通过）**：
  1. `go test -tags=unit -count=1 ./internal/application/logstream/... ./internal/application/deployment/... ./internal/application/pipeline_run/...`：全部 PASS
  2. `go test -count=1`（全部 11 个相关包树）：全部 PASS
  3. `./bin/golangci-lint run`（全部 11 个相关包树）：0 issues
  4. `go build ./cmd/... ./internal/... ./sql`：exit 0
  5. `git diff --check` & `gofmt -l`：均无问题（基线 `develop` @ `3979a10b`，未新开分支，未提交/推送，严守写范围）
