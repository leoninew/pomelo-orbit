# Task T03: `task` / `queue` 与 `home` / `layout` 验收与全量门禁收口

- **状态**: Accepted（4 项全量门禁全部通过，见 `docs/verification/20261217-task-shell-entropy.md`）
- **负责人**: `@产品` (`0SJ0T41HW03P3`)
- **Conflua 任务 ID**: `0SJ8JJ9GW023M`
- **依赖任务**: `T01` (`0SJ8JAEA401V4`)、`T02` (`0SJ8JAF0C02Y1`)

## 验收与收口清单
1. 逐文件审阅 `T01` 与 `T02` 真实 `git diff`，核对写边界隔离、控制边界与保护不变量（尤其 `/api/background/*` 彻底移除且 404、Worker panic 恢复与断连持久化、租约栅栏与有界毒丸收割、`pipeline_run` 恢复测试全绿、`sqlc_parameter_test.go` 全绿、`Home.vue` / `AppUserMenu.vue` / `AppTopBar.vue` / `router/index.ts` 硬编码中文清零与零破坏跨领域 API）。
2. 独立复跑全部 4 项全量门禁：
   - `task check`
   - `go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`
   - `Set-Location web; corepack pnpm test --reporter=default --silent=false --no-color`（必须 0 warnings）
   - `git diff --check`
3. 落盘 `docs/verification/20261217-task-shell-entropy.md`（`Accepted`），回写 `intent`/`plan`/`task` 状态为 `Accepted`，将 Conflua `T01`/`T02`/`T03` 全部置为 `done`。
4. 仅暂存本领域相关改动，在 `develop` 本地单域提交（严禁 `git push`），并向 `@用户` 汇报。
