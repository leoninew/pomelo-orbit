# Verification: `terminal` / `cli` 后端与 `terminal` / `storage` 前端安全加固与熵减（2026-12-17）

- **状态**: Accepted
- **验收人**: `@产品`（Lead，`0SJ0T41HW03P3`）
- **基线**: `develop` @ `4d578455`（单域直接回归 `develop`，不新开分支）
- **关联文档**:
  - Intent: [20261217-terminal-cli-entropy.md](../intent/20261217-terminal-cli-entropy.md)
  - Plan: [20261217-terminal-cli-entropy.md](../plan/20261217-terminal-cli-entropy.md)
  - Tasks: [T01-backend-terminal-cli-entropy.md](../task/20261217-terminal-cli-entropy/T01-backend-terminal-cli-entropy.md) (`0SJ8XXF4W01QM`), [T02-frontend-terminal-storage-entropy.md](../task/20261217-terminal-cli-entropy/T02-frontend-terminal-storage-entropy.md) (`0SJ8XXFPR0017`), [T03-lead-review-and-gates.md](../task/20261217-terminal-cli-entropy/T03-lead-review-and-gates.md) (`0SJ8Y4808028H`)

## 一、逐文件 Diff 审查结论

### 1. 后端 `terminal` / `cli`（`T01`）
- **日志防泄终端票据（`internal/api/http/middleware/{logging.go,logging_test.go}`）**：
  - `shouldSkipBodyLogging` 加入 `"/api/environment/terminal/ticket"` 与 `"/api/environment/terminal"`，`sanitizedRequestURI` 对 `/api/environment/terminal` 脱敏 `ticket` 查询参数；回归单测已核验不记录票据响应体并脱敏查询串。
- **本地 PTY 控制面密钥隔离（`internal/infrastructure/runner/local/{terminal.go,terminal_unix.go,terminal_windows.go,terminal_test.go}`）**：
  - 共享 `sanitizedTerminalEnv` 大小写无关剥离 `POMELO_ORBIT_*` 与 `ORBIT_*`，保留 `PATH`/`HOME`/`USERPROFILE`/`DOCKER_HOST`/`SYSTEMROOT`/`COMSPEC`/`TEMP`/`TMP` 与 Unix `TERM=xterm-256color`；Windows 端编码双 NUL 结尾 UTF-16 环境块并传入 `windows.CREATE_UNICODE_ENVIRONMENT` 与 `runtime.KeepAlive(envBlock)`。
- **WebSocket 会话与 CLI 终端可靠性（`internal/api/http/terminal/{session.go,session_test.go}`、`internal/api/cli/{terminal.go,terminal_test.go,command.go,command_test.go}`、`cmd/migrate/{main.go,main_test.go}`）**：
  - `session.go` 使用独立 `connectCtx` + `context.AfterFunc` 保护连接与主机密钥确认（超时/失败向存活客户端发送 `connection_failed` 并记错误日志）；全部子 goroutine 通过 `sync.WaitGroup` + `defer recover()` 管理；写操作加 `10s` 超时，新增 `30s`/`10s` `conn.Ping` 保活；`resize` 先执行 `ValidateSession` 再更新 `lastActivity`；停机先 `cancelIO()` 再发结束控制帧与关闭连接，最后 `cancelConn()`/`cancelSession()`/`closeSession()`/`wg.Wait()`。
  - `cli/terminal.go` 独立 `connectCtx`、子 goroutine 补 `defer recover()`、退出前优先执行 `restoreTerminal()` 恢复原始 TTY 再回收后台并 `wg.Wait()`、错误统一走 `failure()` 映射退出码（取消返回 `130`）、夹紧本地 TTY 尺寸至 `[1..500]×[1..200]`；`cli/command.go` 在 `forward start` 前校验 `1..65535` 端口；`cmd/migrate/main.go` 拆出 `runMain() int` 确保 `defer closeLogger()` 执行。
- **防票据耗尽、对称尺寸校验、Origin 与 HTTP 头超时（`internal/application/environment/usecase/{terminal.go,terminal_test.go}`、`internal/api/http/handler/environment/{terminal.go,terminal_test.go}`、`internal/infrastructure/runner/ssh/{terminal.go,terminal_test.go}`、`internal/config/{config.go,validation_test.go}`、`internal/bootstrap/app.go`）**：
  - `IssueTicket` 限制单用户最多 `8` 张待兑票据（超限淘汰该用户最旧待兑票据），补 `SSH == nil` 与 handler nil 守卫；`ssh/terminal.go` 对 `StartTerminal` 与 `Resize` 对称校验 `[1..500]×[1..200]`；`cors_allowed_origins` 拒绝 `*`/`?`/`[`/`]` 通配符；`http.Server` 增加 `ReadHeaderTimeout: 10 * time.Second`。

### 2. 前端 `terminal` / `storage`（`T02`）
- **安全存储降级（`web/src/stores/{storage.ts,storage.test.ts}`）**：
  - 新增安全 `getStorage()`，`getItem`/`setItem`/`removeItem` 全部 `try/catch`，非法 JSON 返回 `null`，`setItem(key, undefined)` 委托 `removeItem(key)`；原键名与 JSON 契约未改。
- **API 取消透传（`web/src/api/project/{environment.ts,environment.test.ts}`）**：
  - `get` 与 `terminalTicket` 补可选 `signal?: AbortSignal`，未传时严格省略 `signal` 键。
- **终端抽屉加固（`web/src/views/environment/components/{EnvironmentTerminalDrawer.vue,EnvironmentTerminalDrawer.test.ts}`）**：
  - `fit()` 校验非折叠并夹紧尺寸至 `[1..500]×[1..200]`、去重 `lastSentSize`、`requestAnimationFrame` 合批 `ResizeObserver`（隐藏/断开/销毁时取消）并守卫 `ResizeObserver` 存在性；`terminalTicket` 接入 `ticketAbortController`（仅 `disconnect`/`dispose` 中止，关闭隐藏抽屉绝不断开）；新增 `closeSocket` 解绑回调；清理 `connection_failed`/非法 JSON 路径定时器；连接中意外断连归为 `'failed'`；提升 `textEncoder`、显式释放 `onData` 与 `fitAddon`、仅已连接态 `focus()`、补 `role="alert"`/`role="status"`/`role="region"`。
- **环境页竞态守卫（`web/src/views/environment/EnvironmentPage.vue`）**：
  - 补 `active`、`fetchAbort`、`sshCommandSeq` 与 7 个写/探测/SSH 处理器后置 `isCurrentProject(projectId)` 守卫，切项目清空旧状态，错态补 `role="alert"`。

### 3. 控制边界核对
- 未触碰 `sql/`、`proto/`、`web/src/gen/*`、`web/src/components/ui/*`；无兼容层或别名兜底。
- 保持 `orbit-terminal-v1` 子协议、`Sec-WebSocket-Protocol` 票据传输、`Cache-Control: no-store`、TOFU 先于 `ready`、Unix/Windows 双平台构建对等、前端关抽屉隐藏保活不变量与 12px 仅限终端内容。

## 二、Lead 独立复跑全量门禁结果

| 门禁 | 命令 | 结果 |
| --- | --- | --- |
| 静态检查与格式 | `task check`（`vue-tsc --noEmit` + `eslint` + `prettier --check` + `golangci-lint`） | **PASS**（`0 issues.`，2m7s） |
| 全量 Go 单测 | `go test -p 4 -count=1 ./cmd/... ./internal/... ./sql` | **PASS**（全绿，1m5s） |
| 全量前端零警告单测 | `Set-Location web; corepack pnpm test --reporter=default --silent=false --no-color` | **PASS**（**168 files / 543 tests**，**0 warnings**，15.67s） |
| 空白/补丁规范 | `git diff --check` | **PASS**（exit 0，0 输出） |
| Linux 跨平台编译 | `$env:GOOS='linux'; go build ./internal/infrastructure/runner/local/... ./internal/api/cli/...` | **PASS**（exit 0，0 输出） |

## 三、验收结论
- **Accepted**：所有 P0/P1 项、控制边界与独立全量门禁 100% 通过，准予单域提交回归 `develop`。
