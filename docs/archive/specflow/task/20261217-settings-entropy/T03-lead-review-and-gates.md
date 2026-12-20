# Task T03: `settings` 领域验收与全量门禁收口

- **状态**: Accepted（4 项全量门禁全部通过，见 `docs/verification/20261217-settings-entropy.md`）
- **负责人**: `@产品` (`0SJ0T41HW03P3`)
- **Conflua 任务 ID**: `0SJ864PN803KM`
- **依赖任务**: `T01` (`0SJ85XB580062`)、`T02` (`0SJ85XBNC02JS`)

## 验收与收口清单
1. 逐文件审阅 `T01` 与 `T02` 真实 `git diff`，核对写边界隔离、控制边界与保护不变量（尤其 `/api/setting/config` 日志豁免、`writeInPlace`/WAL 不变、`Config.Validate()` 与既有测试兼容、前端秘密最小化与脏值追踪、保留 `AppUserMenu.vue` 使用的 12 个 `settings.passwordDialog.*` 键、0 `reka-ui` / 0 硬编码 CJK）。
2. 独立复跑全部 4 项全量门禁：
   - `task check`
   - `go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`
   - `Set-Location web; corepack pnpm test --reporter=default --silent=false --no-color`（必须 0 warnings）
   - `git diff --check`
3. 落盘 `docs/verification/20261217-settings-entropy.md`（`Accepted`），回写 `intent`/`plan`/`task` 状态为 `Accepted`，将 Conflua `T01`/`T02`/`T03` 全部置为 `done`。
4. 仅暂存 `settings` 领域相关改动，在 `develop` 本地单域提交（严禁 `git push`），随后向 `@用户` 汇报 `settings` 验收结果及全部 19 个业务领域熵减总收口汇总。
