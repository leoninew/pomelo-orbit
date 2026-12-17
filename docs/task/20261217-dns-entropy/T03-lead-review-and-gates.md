# Task T03: `dns` 领域验收与全量门禁收口

- **状态**: Accepted（4 项全量门禁全部通过，见 `docs/verification/20261217-dns-entropy.md`）
- **负责人**: `@产品` (`0SJ0T41HW03P3`)
- **Conflua 任务 ID**: `0SJ81VBW80378`
- **依赖任务**: `T01` (`0SJ81MGDG02JQ`)、`T02` (`0SJ81MGX8032D`)

## 验收与收口清单
1. 逐文件审阅 `T01` 与 `T02` 真实 `git diff`，核对写边界隔离、控制边界与保护不变量（尤其 `TestCNAMEManagementDoesNotValidateContent`、`dns_not_configured`/`dns_permission_denied`/`81053`、`MutatingUnitOfWork` `skipPaths`、前端 `reka-ui`/硬编码 CJK/死 i18n 键 0 残留）。
2. 独立复跑全部 4 项全量门禁：
   - `task check`
   - `go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`
   - `Set-Location web; corepack pnpm test --reporter=default --silent=false --no-color`（必须 0 warnings）
   - `git diff --check`
3. 落盘 `docs/verification/20261217-dns-entropy.md`（`Accepted`），回写 `intent`/`plan`/`task` 状态为 `Accepted`，将 Conflua `T01`/`T02`/`T03` 全部置为 `done`。
4. 仅暂存 `dns` 领域相关改动，在 `develop` 本地单域提交（严禁 `git push`），通过 Conflua 向 `@用户` 汇报并启动下一领域 `settings`。
