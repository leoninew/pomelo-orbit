# Task T03: `terminal` / `cli` 与 `storage` 验收与全量门禁收口

- **状态**: Accepted（已完成逐文件审查、独立 5 项全量门禁复跑与验证归档）
- **负责人**: `@产品` (`0SJ0T41HW03P3`)
- **Conflua 任务 ID**: `0SJ8Y4808028H`
- **依赖任务**: `T01` (`0SJ8XXF4W01QM`)、`T02` (`0SJ8XXFPR0017`)

## 验收与收口清单
1. 逐文件审阅 `T01` 与 `T02` 真实 `git diff`，核对写边界隔离、控制边界与保护不变量（尤其终端票据不落日志、本地终端剥离 `POMELO_ORBIT_*`/`ORBIT_*` 环境变量且 Windows UTF-16 块正确、WS goroutine `recover` + `WaitGroup` + `Ping` + 写超时、`storage.ts` 安全降级、`EnvironmentTerminalDrawer` 尺寸夹紧/去重与关抽屉保活不变量）。
2. 独立复跑全部 4 项全量门禁 + Linux 交叉编译验证：
   - `task check`
   - `go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`
   - `Set-Location web; corepack pnpm test --reporter=default --silent=false --no-color`（必须 0 warnings）
   - `git diff --check` + `GOOS=linux go build ./internal/infrastructure/runner/local/... ./internal/api/cli/...`
3. 落盘 `docs/verification/20261217-terminal-cli-entropy.md`（`Accepted`），回写 `intent`/`plan`/`task` 状态为 `Accepted`，将 Conflua `T01`/`T02`/`T03` 全部置为 `done`。
4. 仅暂存本领域相关改动，在 `develop` 本地单域提交（严禁 `git push`），并向 `@用户` 汇报。
