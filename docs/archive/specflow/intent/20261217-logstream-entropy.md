# Intent: `logstream` / `log` 领域架构与代码熵减（2026-12-17）

- **状态**: Accepted
- **工作区 / 分支基线**: `D:/SourceCodes/mywork/pomelo-orbit`，直接基于 `develop` @ `3979a10b` 推进（不新开分支）
- **背景与目标**:
  1. 消除后端日志存储、SSE 传输、本地/SSH 容器日志流及中间件中的真实高危隐患：
     - `executionlog.DeploymentStore` 未校验 `s.Root`/`serviceCode`/`deploymentId` 且未隔离符号链接/非常规文件，存在任意路径读/写/删风险，且 `Store.Read` 无上限 `io.ReadAll`；
     - `transport.WriteLogStream` 后台 goroutine 无 `recover()` 一旦 panic 即崩溃整进程，同时重复调用 `Close()` 且未防 nil；
     - 日志截断被包装为 503 可重试错误导致前端用过期游标陷入无限重连循环，取消错误亦被掩码；
     - 容器日志流使用 1 MiB `bufio.Scanner` 遇超长单行永久中断进入 503 死循环且未等待 `scanDone` goroutine；
     - `runner/local/log_stream.go` 取消时子进程组持有 stdout 管道可永久挂死、SSH 缺 `context.AfterFunc` 信号/关闭且取消错误被掩码为 503；
     - `middleware.LogRequest` 对已写 200 的 SSE 流中途 5xx `c.Errors` 静默丢弃；
     - 已退出容器触发每 2 秒重连/SSH 拨号风暴、活跃 SSH 日志流每 2 秒新建 SSH 握手、容器时间戳解析可被正文未来时间跳偏、首轮冗余鉴权/目标重检，以及多处单测空白。
  2. 消除前端日志组件、流式会话与 SSE 解析器中的真实缺陷：
     - Windows 上 `LogView.vue` Monaco 默认 CRLF 换行导致增量截断 `getPositionAt(removedChars)` 错位残留脏行；
     - 切换 `props.state` 时 `setValue` 在 `applying === false` 下触发 `onDidScrollChange` 覆盖新状态的 `follow`/`viewState`，且已挂载时写 `initialText` 与 `applyEdits` 竞态；
     - `onDidScrollChange` 未检查 `event.scrollTopChanged`，导致窗口缩放/抽屉动画/打开查找栏误关闭 follow；
     - `readLogStream` 缺 `AbortSignal` 关键检查点，导致取消/超时后仍派发过期分片并锁死 `timedOut`；
     - `EventStreamParser` 空 `data:` 行绕过 2MB 限制、超长非 `data:` 行绕过上限、EOF 孤立 `\r` 误报不完整；
     - `LogActions` 无状态时错误渲染 `aria-pressed="true"`、历史提示不可键盘聚焦；`useLogStream`/`LogBuffer` 生命周期与边界细节、8 个废弃 `service.logs.*` 键，以及 `useLogStream`/`LogView`/`LogDrawer`/`LogActions` 0 单测缺口。

## 控制边界与保护不变量（严禁破坏）
1. **不动历史迁移与协议结构**：不修改 `sql/`、`proto/orbit/v1/common/log_stream.proto`、`web/src/gen/*`、`web/src/components/ui/*`。
2. **后端日志流核心协议不变量**：
   - `port.Reader` 保持非持柄轮询（不跨轮询持有 OS/SFTP 文件句柄），保持 Windows SFTP 共享重试语义；轮询不存在日志返回 `(nil, false, nil)` 不创建目录或文件。
   - `logstream.File` 保持终态后 `DrainInterval`（3s）排空再发 `complete`；容器日志不随部署完成发 `complete`，跨容器重建发 `source_changed` + `gap`。
   - 保持流中途持续鉴权（403）与目标/修订变更校验（409），源/域不匹配游标返回 409 `KindConflict`；容器游标维持 `-2s` 重放窗口。
   - SSE 响应头与帧契约不变（`text/event-stream; charset=utf-8`、`no-cache`、`X-Accel-Buffering: no`、15s `: heartbeat\n\n`、写后清 deadline、`bodyLogWriter` 不缓冲且可 Unwrap、错误事件经 `apperror.Classify` 脱敏）。
   - `httpServer.BaseContext` 优雅停机取消传播与控制面/远端工作区隔离语义不变。
3. **前端跨领域共享契约不变量**：
   - **`EventStreamParser` / `EventStreamError`** 被 `web/src/api/assistant/assistant.ts` 共用：严禁修改类名、导出名、构造/方法签名或改变既有错误文本。
   - 保持 `LogView`（props `{ state }`，`expose { find, follow }`）、`LogActions`（props `{ state }`，emits `find`/`follow`）、`LogDrawer`（props `{ open, title, state }`，emit `update:open`）、`provideLogStreamCache(scope)`（返回含 `.clear()`）与 `useLogStream(resource, active)`（返回 `{ state }`）全部对外 API 100% 兼容。
   - `LogView.vue` 保持 `monaco-editor` 为 `import type`，通过共享 `<MonacoEditor>`（12px）与 `<AppDrawer>` 渲染（0 直接 `reka-ui` 引用）；非日志 UI 文本保持 >=14px。
   - `readLogStream` 保持 Bearer token、`handleUnauthorized(token)` 与不完整 EOF 映射 `network_error`。
4. **不做兼容层或新旧并存**，提交前必须通过全部 4 项全量门禁。
