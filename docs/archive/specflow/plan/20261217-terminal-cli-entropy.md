# Plan: `terminal` / `cli` 后端与 `terminal` / `storage` 前端安全加固与熵减（2026-12-17）

- **状态**: Accepted
- **关联意图**: [20261217-terminal-cli-entropy.md](../intent/20261217-terminal-cli-entropy.md)
- **协作分工（写范围严格隔离）**:
  - **T01（`@后端开发`，任务 `0SJ8XXF4W01QM`）**: `middleware/logging.go`、`runner/local/terminal*.go`、`runner/ssh/terminal.go`、`api/http/terminal/session.go`、`handler/environment/terminal.go`、`application/environment/usecase/terminal.go`、`api/cli/{command,terminal}*.go`、`cmd/migrate/main.go`、`config/config.go`、`bootstrap/app.go` 及对应单测。
  - **T02（`@前端开发`，任务 `0SJ8XXFPR0017`）**: `web/src/stores/{storage.ts,storage.test.ts}`、`web/src/api/project/{environment.ts,environment.test.ts}`、`web/src/views/environment/components/{EnvironmentTerminalDrawer.vue,EnvironmentTerminalDrawer.test.ts}`、`web/src/views/environment/EnvironmentPage.vue`。
  - **T03（`@产品`，验收与门禁收口）**: 审查真实 diff、独立复跑 4 项全量门禁 + Linux 交叉编译验证、落盘验证报告并按单域提交回归 `develop`。

## 后端任务项（A01–A03）

### A01（P0 日志防泄票据、本地终端剥离控制面密钥、goroutine panic 恢复与连接/停机加固）
1. **日志防泄终端票据（`internal/api/http/middleware/logging.go` & `logging_test.go`）**：
   - `shouldSkipBodyLogging` 加入 `"/api/environment/terminal/ticket"` 与 `"/api/environment/terminal"`。
   - `sanitizedRequestURI` 对 `/api/environment/terminal` 防御性脱敏查询参数 `ticket`。
   - 更新 `logging_test.go`（`TestLogRequestRecordsTerminalBodies` 改为断言不记录终端票据请求/响应体，并将无关测试路径替换为 `/api/test`）。
2. **本地终端环境变量隔离（`internal/infrastructure/runner/local/terminal.go`, `terminal_unix.go`, `terminal_windows.go`）**：
   - 新增共享辅助 `sanitizedTerminalEnv(env []string) []string`，大小写无关过滤前缀为 `POMELO_ORBIT_` 与 `ORBIT_` 的全部环境变量，保留 `PATH`/`HOME`/`USERPROFILE`/`DOCKER_HOST`/`SYSTEMROOT`/`COMSPEC`/`TEMP`/`TMP` 等运行必需变量（保持 Unix `TERM=xterm-256color`）。
   - `terminal_windows.go` 将过滤后环境编码为双 NUL 结尾的 UTF-16 块并传入 `windows.CREATE_UNICODE_ENVIRONMENT`。
3. **WS 会话与 CLI 终端可靠性加固（`internal/api/http/terminal/session.go`、`internal/api/cli/terminal.go`）**：
   - `session.go`：
     - 用独立 `connectCtx, connectCancel := context.WithTimeout(ctx, environmentsvc.TerminalConnectLimit)` 包裹 `StartTerminal` 与 `ConfirmConnection`（完成后立即 `connectCancel()`），超时/失败时若父 `ctx.Err() == nil` 则用 `1s` 有界上下文写 `connection_failed` 并记录结构化错误日志。
     - 全部子 goroutine 通过 `sync.WaitGroup` + `defer recover()` 包装（panic 时记录堆栈、发出 `internal_error` 并取消）。
     - 为所有 `conn.Write` 加 `10s` 有界写超时；增加服务端 `30s` 周期 / `10s` 超时的 `conn.Ping` 保活协程。
     - `resize` 控制消息先走 `application.ValidateSession`，且仅在消息与会话校验通过后更新 `lastActivity`。
     - 停机时先取消输入/输出子上下文停止读写，再发送最终控制帧（`1s` 超时）与关闭连接，随后 `cancel()`、`closeSessionOnce()`（去重双重 `session.Close()`）并 `wg.Wait()` 完成后返回。
     - 入口补 `application == nil || runner == nil` 防护与 `logger == nil` 兜底。
   - `cli/terminal.go`：改用独立 `connectCtx` 替代 `connectTimer` 取消主 `ctx`；子 goroutine 补 `defer recover()`；退出前先立即恢复 `term.Restore`/`restoreOutput()` 再等待后台回收并 `wg.Wait()`；错误统一经 `failure()` 映射退出码（保留 `context.Canceled -> 130`）；夹紧本地 TTY 尺寸至 `[1..500]×[1..200]`；补依赖 nil 检查。

### A02（P1 防票据耗尽、对称尺寸校验、Origin 安全与 CLI/Migrate 收口）
1. **单用户票据上限与 nil 守卫（`internal/application/environment/usecase/terminal.go`、`internal/api/http/handler/environment/terminal.go`）**：
   - `IssueTicket` 在 `s.mu` 下限制单用户待兑票据上限（如 `maxUserTerminalTickets = 8`，达到上限时淘汰该用户最旧待兑票据或拒绝，防止单用户耗尽全局 `maxTerminalTickets = 1024`）。
   - `usecase/terminal.go` 守卫 `grant.Target.Access.SSH == nil`；`handler/environment/terminal.go` 守卫 `h.terminal == nil || h.runner == nil`。
2. **对称尺寸校验与 Origin/HTTP 加固**：
   - `internal/infrastructure/runner/ssh/terminal.go` 在 `StartTerminal` 与 `Resize` 均校验 `1 <= cols <= 500 && 1 <= rows <= 200`。
   - `internal/config/config.go` 在 `cors_allowed_origins` 校验中拒绝主机名包含 glob 通配符 `*`/`?`/`[`/`]`。
   - `internal/bootstrap/app.go` 为 `http.Server` 增加 `ReadHeaderTimeout: 10 * time.Second`（保持 `ReadTimeout: 0`, `WriteTimeout: 0`）。
3. **CLI `forward start` 与 `cmd/migrate` 收口**：
   - `internal/api/cli/command.go` 在 `forward start` 调用 `deps.Open` 前校验 `1..65535` 端口范围。
   - `cmd/migrate/main.go` 拆出 `runMain() int` 确保 `defer closeLogger()` 始终执行。

### A03（全层单测补齐）
- 新建 `internal/api/http/terminal/session_test.go`、`internal/api/cli/terminal_test.go`、`cmd/migrate/main_test.go`。
- 扩展 `middleware/logging_test.go`、`runner/local/terminal_test.go`（验证剥离 `POMELO_ORBIT_*`/`ORBIT_*` 与保留 `PATH`）、`runner/ssh/terminal_test.go`（尺寸上下界）、`handler/environment/terminal_test.go`、`application/environment/usecase/terminal_test.go`（单用户票据上限）、`api/cli/command_test.go`（端口校验）与 `config/validation_test.go`（CORS origin 通配符拒绝）。

## 前端任务项（A04–A05）

### A04（P0 `storage.ts`、`EnvironmentTerminalDrawer.vue`、`EnvironmentPage.vue` 修复）
1. **`web/src/stores/storage.ts`**：
   - 新增安全 `getStorage(): Storage | null`（`try/catch` 访问 `localStorage`）；`getItem`/`setItem`/`removeItem` 全量包裹 `try/catch`；非法 JSON 返 `null`；`setItem(key, undefined)` 委托 `removeItem(key)` 不写入 `"undefined"`；严格保持原键名与 JSON 契约不变。
2. **`web/src/api/project/environment.ts`**：
   - `get(projectId, signal?)` 与 `terminalTicket(projectId, signal?)` 补可选 `signal?: AbortSignal`（未传严格省略 `signal` 键）。
3. **`web/src/views/environment/components/EnvironmentTerminalDrawer.vue`**：
   - `fit()` 校验元素可见并安全包裹 `fitAddon.fit()`，将 `cols`/`rows` 夹紧至 `[1..500]×[1..200]`，对已发送的 `(cols, rows)` 去重（新连接/断开重置 `lastSentSize`），并将 `ResizeObserver` 经 `requestAnimationFrame` 合批（隐藏/断开/销毁时 `cancelAnimationFrame`）；守卫 `typeof ResizeObserver !== 'undefined'`。
   - 为 `terminalTicket` 接入 `ticketAbortController`（在 `disconnect()` / `dispose()` 中止，**抽屉关闭隐藏 `open = false` 时绝不中止**，忽略 `isAbortError`），拒绝空 `ticket`。
   - 新增 `closeSocket(target)` 解绑 `onopen`/`onmessage`/`onerror`/`onclose` 后再关闭；在 `connection_failed` 与 `onmessage` JSON 异常路径清理 `connectionTimer` 并关闭 socket；`onclose` 若 `status === 'connecting'` 归为 `'failed'` 并填充 `connectionFailed`。
   - 提升 `textEncoder` 至 `<script setup>` 顶层；跟踪并释放 `onData` disposable 与 `fitAddon.dispose()`；重开抽屉仅在 `status === 'connected'` 时 `terminal.focus()`；补 `:role="status === 'failed' ? 'alert' : 'status'"` 与终端容器 `role="region"`。
4. **`web/src/views/environment/EnvironmentPage.vue`**：
   - 新增 `active` 卸载守卫、`fetchAbort`（`fetchEnvironment` 切项目/卸载中止并立即重置 `environment.value`、弹窗与 `probingAccessId`）与 `sshCommandSeq`。
   - 全部 7 个写/探测/SSH 命令处理器在 `await` 后核对 `active && projectStore.activeProjectId === projectId`（`openSshCommand` 同步核对 `seq === sshCommandSeq`）；错显补 `role="alert"`。

### A05（轻量零警告单测补齐）
- 新建 `web/src/stores/storage.test.ts` 与 `web/src/views/environment/components/EnvironmentTerminalDrawer.test.ts`（覆盖 ticket `AbortSignal` + 子协议、二进制流与尺寸夹紧/去重、关闭抽屉保活、主动断开中止与解绑、`connection_failed`/非法 JSON/预 ready 关闭/超时、主题联动与卸载清理）。
- 扩展 `web/src/api/project/environment.test.ts` 覆盖 `get` 与 `terminalTicket` 的 `signal` 透传。

## 验证矩阵
1. `task check`
2. `go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`
3. `Set-Location web; corepack pnpm test --reporter=default --silent=false --no-color`（必须 0 warnings）
4. `git diff --check` + `GOOS=linux go build ./internal/infrastructure/runner/local/... ./internal/api/cli/...`
