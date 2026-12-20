# Task T03: `logstream` / `log` 领域验收与全量门禁收口

- **状态**: Accepted（4 项全量门禁与 Linux 交叉编译验证全部通过，见 `docs/verification/20261217-logstream-entropy.md`）
- **负责人**: `@产品` (`0SJ0T41HW03P3`)
- **Conflua 任务 ID**: `0SJ8DGJ5M00M3`
- **依赖任务**: `T01` (`0SJ8D8CR400MK`)、`T02` (`0SJ8D8D8R03FN`)

## 验收与收口清单
1. 逐文件审阅 `T01` 与 `T02` 真实 `git diff`，核对写边界隔离、控制边界与保护不变量（尤其 `executionlog` 路径/符号链接安全、`WriteLogStream` panic 恢复与 `Close` 去重、截断 409、`bufio.NewReaderSize` 无 1MiB 限制、跨平台 local/ssh 取消、SSE 5xx 日志、`LogView` LF EOL/`runApplying`/`scrollTopChanged`、`EventStreamParser` 与 `assistant.ts` 兼容、0 直接 `reka-ui`）。
2. 独立复跑全部 4 项全量门禁：
   - `task check`
   - `go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`
   - `Set-Location web; corepack pnpm test --reporter=default --silent=false --no-color`（必须 0 warnings）
   - `git diff --check`
3. 落盘 `docs/verification/20261217-logstream-entropy.md`（`Accepted`），回写 `intent`/`plan`/`task` 状态为 `Accepted`，将 Conflua `T01`/`T02`/`T03` 全部置为 `done`。
4. 仅暂存 `logstream`/`log` 领域相关改动，在 `develop` 本地单域提交（严禁 `git push`），向 `@用户` 汇报后继续推进下一个高价值领域（`task`/`queue` + `home`/`layout`）。
