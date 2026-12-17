# Task T01: `terminal` / `cli` 后端安全加固与熵减

- **状态**: Accepted
- **负责人**: `@后端开发` (`0SJ0T53Y8010Y`)
- **Conflua 任务 ID**: `0SJ8XXF4W01QM`
- **分配编号**: `T01-r1-20261217-1520`
- **计划参考**: [20261217-terminal-cli-entropy.md](../../plan/20261217-terminal-cli-entropy.md)

## 写文件范围（严格边界，禁止触碰 `web/`、`sql/`、`proto/`）
- `internal/api/http/middleware/{logging.go,logging_test.go}`
- `internal/api/http/terminal/{session.go,session_test.go}`
- `internal/api/http/handler/environment/{terminal.go,terminal_test.go}`
- `internal/application/environment/usecase/{terminal.go,terminal_test.go}`
- `internal/infrastructure/runner/local/{terminal.go,terminal_unix.go,terminal_windows.go,terminal_test.go}`
- `internal/infrastructure/runner/ssh/{terminal.go,terminal_test.go}`
- `internal/api/cli/{command.go,command_test.go,terminal.go,terminal_test.go}`
- `cmd/migrate/{main.go,main_test.go}`
- `internal/config/{config.go,validation_test.go}`（仅 `cors_allowed_origins` 拒通配符）
- `internal/bootstrap/app.go`（仅 `http.Server` 补 `ReadHeaderTimeout: 10 * time.Second`）
- 本任务文档回填：`docs/task/20261217-terminal-cli-entropy/T01-backend-terminal-cli-entropy.md`

## 明确禁止修改
- `web/`、`sql/`、`proto/`、`docs/intent/`、`docs/plan/`、`docs/verification/`
- 不要新开 git 分支，不要 `git commit` 或 `git push`
- 保持 `orbit-terminal-v1` 子协议、票据仅走 `Sec-WebSocket-Protocol`、`Cache-Control: no-store`、Docker Probe 独立性、TOFU 主机密钥先于 `ready`、Unix 进程组与 Windows ConPTY Job Object 零句柄泄漏、`DOCKER_HOST`/`PATH`/`HOME`/`SYSTEMROOT` 保留、`--help` 免配置与 `forward status/stop` 免开 DB

## 实施清单（A01–A03）
1. **A01 — 5 项 P0 安全与可靠性加固**：
   - `middleware/logging.go` & `logging_test.go`：`shouldSkipBodyLogging` 加入 `"/api/environment/terminal/ticket"` 与 `"/api/environment/terminal"`；`sanitizedRequestURI` 对 `/api/environment/terminal` 脱敏 `ticket` 查询参数；更新 `logging_test.go` 断言不记录终端票据体。
   - `runner/local/terminal*.go`：新增 `sanitizedTerminalEnv(env []string) []string` 大小写无关过滤 `POMELO_ORBIT_*` 与 `ORBIT_*`，Unix 与 Windows（UTF-16 双 NUL 环境块 + `windows.CREATE_UNICODE_ENVIRONMENT`）均应用，保留 `DOCKER_HOST`/`PATH`/`HOME`/`USERPROFILE`/`SYSTEMROOT`/`COMSPEC`/`TEMP`/`TMP`。
   - `api/http/terminal/session.go`：独立 `connectCtx`（超时/失败用 1s 上下文发 `connection_failed` 并记录错误日志）；全部子 goroutine `sync.WaitGroup` + `defer recover()`；所有 `conn.Write` 加 10s 超时；新增 30s/10s `conn.Ping` 保活；`resize` 前调 `ValidateSession` 且校验通过后再更新 `lastActivity`；停机先取消输入/输出子上下文再发结束帧与关闭，`closeSessionOnce` 去重并 `wg.Wait()`；补 nil 守卫。
   - `api/cli/terminal.go`：独立 `connectCtx`、子 goroutine `defer recover()`、先立即 `term.Restore`/`restoreOutput()` 再等后台清理并 `wg.Wait()`、错误经 `failure()` 映射退出码（保留取消→130）、夹紧本地 TTY 尺寸至 `[1..500]×[1..200]`、补 nil 守卫。
2. **A02 — 票据防耗尽、尺寸校验、Origin/HTTP 与 CLI/Migrate 收口**：
   - `usecase/terminal.go`：限制单用户待兑票据上限（`maxUserTerminalTickets = 8`，超限淘汰该用户最旧待兑票据防跨用户耗尽全局 1024 配额），补 `grant.Target.Access.SSH == nil` 守卫；`handler/environment/terminal.go` 补 `h.terminal == nil || h.runner == nil` 守卫。
   - `runner/ssh/terminal.go`：`StartTerminal` 与 `Resize` 均校验 `1 <= cols <= 500 && 1 <= rows <= 200`。
   - `config/config.go`：`cors_allowed_origins` 拒绝主机名包含 `*`/`?`/`[`/`]`；`bootstrap/app.go` 为 `http.Server` 加 `ReadHeaderTimeout: 10 * time.Second`。
   - `api/cli/command.go`：`forward start` 在 `deps.Open` 前校验 `1..65535` 端口；`cmd/migrate/main.go` 拆 `runMain() int` 确保 `defer closeLogger()` 执行。
3. **A03 — 全层单测补齐**：
   - 新建 `api/http/terminal/session_test.go`、`api/cli/terminal_test.go`、`cmd/migrate/main_test.go`；扩展 `middleware/logging_test.go`、`runner/local/terminal_test.go`、`runner/ssh/terminal_test.go`、`handler/environment/terminal_test.go`、`usecase/terminal_test.go`、`api/cli/command_test.go`、`config/validation_test.go`。

## 必跑自验命令
1. `go test -count=1 ./internal/api/http/terminal/... ./internal/api/http/handler/environment/... ./internal/api/http/middleware/... ./internal/application/environment/... ./internal/infrastructure/runner/local/... ./internal/infrastructure/runner/ssh/... ./internal/api/cli/... ./internal/config/... ./internal/bootstrap/... ./cmd/...`
2. `./bin/golangci-lint run ./internal/api/http/terminal/... ./internal/api/http/handler/environment/... ./internal/api/http/middleware/... ./internal/application/environment/... ./internal/infrastructure/runner/local/... ./internal/infrastructure/runner/ssh/... ./internal/api/cli/... ./internal/config/... ./internal/bootstrap/... ./cmd/...`
3. `$env:GOOS='linux'; go build ./internal/infrastructure/runner/local/... ./internal/api/cli/...`（再切回确认 Windows `go build ./cmd/... ./internal/... ./sql`）
4. `git diff --check`

## 交付回填区
### 接收记录
- 接收时间：2026-12-17
- 承接人：`@后端开发` (`0SJ0T53Y8010Y`)
- 分配编号：`T01-r1-20261217-1520` / 频道任务 `0SJ8XXF4W01QM`
- 核对基线：`D:/SourceCodes/mywork/pomelo-orbit`，分支 `develop` @ `4d578455`（不新开分支，不提交/推送）
- 计划状态：已将频道任务置为 `in_progress`，按 `A01`–`A03` 实施并跑全 4 项必跑自验命令（含 `GOOS=linux` 交叉编译）。

### 交付记录与实跑证据
- **交付时间**：2026-12-17
- **改动清单**：
  - **A01 — 5 项 P0 安全与可靠性加固**：
    - `internal/api/http/middleware/logging.go` & `logging_test.go`：`shouldSkipBodyLogging` 加入 `"/api/environment/terminal/ticket"` 与 `"/api/environment/terminal"`；`sanitizedRequestURI` 对 `/api/environment/terminal` 脱敏 `ticket` 查询参数；更新 `logging_test.go` 验证不记录终端票据体并脱敏查询票据，无关私钥掩码测试路径切至 `/api/test`。
    - `internal/infrastructure/runner/local/{terminal.go,terminal_unix.go,terminal_windows.go}`：新增 `sanitizedTerminalEnv` 大小写无关过滤 `POMELO_ORBIT_*` 与 `ORBIT_*`（保留 `PATH`/`HOME`/`USERPROFILE`/`DOCKER_HOST`/`SYSTEMROOT`/`COMSPEC`/`TEMP`/`TMP` 及 Unix `TERM=xterm-256color`）；Windows 通过 `windowsEnvironmentBlock` 编码双 NUL 结尾 UTF-16 环境块并传入 `windows.CREATE_UNICODE_ENVIRONMENT`（含 `runtime.KeepAlive`）。
    - `internal/api/http/terminal/session.go`：补齐 `c`/`application`/`runner`/`logger` nil 防护；采用独立 `connectCtx` + `context.AfterFunc(connectCtx, cancelSession)` 既实现有界连接超时又不中断存活终端会话，超时/失败以 1s 有界上下文发 `connection_failed` 并记录结构化错误日志；全部子 goroutine 经 `sync.WaitGroup` + `defer recover()` 管理；全部 `conn.Write` 加 10s 超时；新增 30s/10s `conn.Ping` 保活；`resize` 先校合法性与 `ValidateSession` 再更新 `lastActivity`；停机先 `cancelIO()` 停止读写，再发终态控制帧与关闭连接，最后 `cancelConn()`/`cancelSession()`/`closeSessionOnce()` 并 `wg.Wait()`。
    - `internal/api/cli/terminal.go`：补依赖 nil 防护；以 `clampTerminalSize` 夹紧本地 TTY 尺寸至 `[1..500]×[1..200]`；改用独立 `connectCtx` + `stopConnectTimeout`；子 goroutine 补 `defer recover()` 并由 `sync.WaitGroup` 收敛；退出前先立即执行 `term.Restore` + `restoreOutput()` 再取消上下文、关闭会话并 `wg.Wait()`；错误统一经 `failure()` 映射退出码（取消→130）。
  - **A02 — 票据防耗尽、尺寸校验、Origin/HTTP 与 CLI/Migrate 收口**：
    - `internal/application/environment/usecase/terminal.go`：`IssueTicket` 限制单用户待兑票据上限 `maxUserTerminalTickets = 8`（超限淘汰该用户最旧待兑票据防耗尽全局 1024 配额）；补齐 `grant.Target.Access.SSH == nil` 守卫。
    - `internal/api/http/handler/environment/terminal.go`：`IssueTerminalTicket`/`ConnectTerminal` 补 `h.terminal == nil || h.runner == nil` 503 守卫。
    - `internal/infrastructure/runner/ssh/terminal.go`：`StartTerminal` 与 `Resize` 均校验 `1 <= cols <= 500 && 1 <= rows <= 200`。
    - `internal/config/config.go`：`cors_allowed_origins` 拒绝主机名包含通配符 `*`/`?`/`[`/`]`（兼容合法 IPv6 如 `http://[::1]:5173`）。
    - `internal/bootstrap/app.go`：`http.Server` 增加 `ReadHeaderTimeout: 10 * time.Second`（保持 `ReadTimeout: 0`, `WriteTimeout: 0`）。
    - `internal/api/cli/command.go`：`forward start` 在 `deps.Open` 前校验本地与远端端口 `1..65535`。
    - `cmd/migrate/main.go`：拆出 `runMain(args, stdout, stderr) int` 确保 `defer closeLogger()` 在成功与失败路径均执行。
  - **A03 — 全层单测补齐**：
    - 新建 `internal/api/http/terminal/session_test.go`、`internal/api/cli/terminal_test.go`、`cmd/migrate/main_test.go`。
    - 扩展 `middleware/logging_test.go`、`runner/local/terminal_test.go`（含实跑子 shell 环境变量隔离测试）、`runner/ssh/terminal_test.go`、`handler/environment/terminal_test.go`、`usecase/terminal_test.go`、`api/cli/command_test.go` 与 `config/validation_test.go`。
- **必跑自验实跑结果**：
  1. `go test -count=1 ./internal/api/http/terminal/... ./internal/api/http/handler/environment/... ./internal/api/http/middleware/... ./internal/application/environment/... ./internal/infrastructure/runner/local/... ./internal/infrastructure/runner/ssh/... ./internal/api/cli/... ./internal/config/... ./internal/bootstrap/... ./cmd/...`：exit 0（11/11 测试包全绿）。
  2. `./bin/golangci-lint run ./internal/api/http/terminal/... ./internal/api/http/handler/environment/... ./internal/api/http/middleware/... ./internal/application/environment/... ./internal/infrastructure/runner/local/... ./internal/infrastructure/runner/ssh/... ./internal/api/cli/... ./internal/config/... ./internal/bootstrap/... ./cmd/...`：exit 0，`0 issues.`。
  3. `$env:GOOS='linux'; go build ./internal/infrastructure/runner/local/... ./internal/api/cli/...` & `$env:GOOS='windows'; go build ./cmd/... ./internal/... ./sql`：均 exit 0。
  4. `git diff --check` & `gofmt -l`：exit 0，无格式/空白告警。
- **任务状态**：频道任务 `0SJ8XXF4W01QM` 保持 `in_progress`，已向 `@产品` 定向回报等待验收。
