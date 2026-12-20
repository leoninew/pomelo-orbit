# Intent: `terminal` / `cli` 后端与 `terminal` / `storage` 前端安全加固与熵减（2026-12-17）

- **状态**: Accepted
- **工作区 / 分支基线**: `D:/SourceCodes/mywork/pomelo-orbit`，直接基于 `develop` @ `4d578455` 推进（不新开分支）
- **背景与目标**:
  1. **后端 `terminal` / `cli` 安全、可靠性与清理加固**：
     - 阻断 `POST /api/environment/terminal/ticket` 一次性 256-bit 终端票据明文进入 HTTP 访问日志，并防御性脱敏 `/api/environment/terminal` 查询串中的 `ticket` 参数；
     - 阻断本地 PTY 终端继承 Orbit 控制面环境变量（剥离 `POMELO_ORBIT_*` 与 `ORBIT_*`，含 Unix 与 Windows UTF-16 环境块），防止普通项目成员经本地终端直接读取 `POMELO_ORBIT_JWT__SECRET_KEY`/`POMELO_ORBIT_DATABASE__URL` 等主密钥；
     - 为 `http/terminal/session.go` 与 `api/cli/terminal.go` 全部子 goroutine 补齐 `defer recover()` 防止崩溃整进程或遗留原始 TTY 模式；
     - 用独立子上下文 `connectCtx` 替代取消会话主 `ctx` 的 `connectTimer`，确保超时可靠发送 `connection_failed` 且不误杀已建立会话；
     - 为 WebSocket 补齐有界写超时、服务端 Ping 保活、先停输入/输出再关连接的停机顺序与 `sync.WaitGroup` 全协程收敛；
     - 补齐单用户待兑票据上限（防跨用户 DoS）、`resize` 前 `ValidateSession`、`sshrunner` 与 `cli` 尺寸上下界校验、`cors_allowed_origins` 拒绝通配符、`cli` 优先恢复 TTY 与端口校验、`cmd/migrate` `runMain()`、`http.Server` `ReadHeaderTimeout` 及三层单测补齐。
  2. **前端 `terminal` 抽屉与 `storage` Store 加固**：
     - 修复 `web/src/stores/storage.ts` 缺失 `localStorage`/`JSON.parse` 异常捕获致启动崩溃及 `setItem(key, undefined)` 写入字面量 `"undefined"` 自毁的问题；
     - 修复 `EnvironmentTerminalDrawer.vue` 尺寸未夹紧至 `[1..500]×[1..200]`（超宽屏全屏触发后端强杀）、未去重与未用 `rAF` 合批 `ResizeObserver` 导致握手期输入通道溢出、缺 `terminalTicket` `AbortSignal`、关闭未解绑 WS 句柄、`connection_failed`/非法 JSON 泄漏定时器及连接中关闭误报 `disconnected`；
     - 修复 `EnvironmentPage.vue` 7 个写/探测/SSH 命令处理器缺跨项目竞态守卫、切项目未清理旧 `environment.value` 与缺失 `get` `AbortSignal`；
     - 补齐 `storage.test.ts` 与 `EnvironmentTerminalDrawer.test.ts` 轻量零警告单测。

## 控制边界与保护不变量（严禁破坏）
1. **不动历史迁移与协议**：不修改 `sql/`、`proto/`、`web/src/gen/*`、`web/src/components/ui/*`。
2. **后端终端与 CLI 核心不变量**：
   - 保持 `orbit-terminal-v1` 子协议且票据仅通过 `Sec-WebSocket-Protocol: orbit-terminal-v1, ticket.<token>` 传输；保持 `Cache-Control: no-store` 与 `/api/environment/terminal/ticket` 位于 `MutatingUnitOfWork` `skipPaths`。
   - 保持终端连通性独立于 Docker Probe 状态、SSH TOFU 主机密钥落盘先于 `ready`、`coder/websocket` 拒绝跨源且 `InsecureSkipVerify: false`。
   - 保持 Unix 进程组清理、Windows ConPTY Job Object + 零句柄泄漏、DooD `DOCKER_HOST`/`PATH`/`HOME`/`SYSTEMROOT` 正常保留；保持 `--help` 免配置与 `forward status/stop` 免开 DB，以及 Unix/Windows 构建标签对等。
3. **前端终端与 Storage 核心不变量**：
   - 关闭抽屉仅隐藏，保留 `Terminal` 实例、离屏 `terminalContainer`、scrollback 与活跃/连接中 WS；仅手动断开、`projectId`/target/access 修订变化或卸载才销毁；断连后仅手动重连。
   - `terminalDrawerKey` 不包含 `last_probe_*` 字段；二进制帧原样透传 `Uint8Array` 供 xterm 流式 UTF-8 解码；12px 仅限 xterm 终端内容。
   - `useStorageStore` 原样读写调用方传入的键名（绝不二次加前缀），保持 `JSON.stringify`/`JSON.parse` 契约不变。
