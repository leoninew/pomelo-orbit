# Task T03: `mcp` 与 `shared-ui` 验收与全量门禁收口

- **状态**: Accepted（4 项全量门禁全部通过，见 `docs/verification/20261217-mcp-ui-entropy.md`）
- **负责人**: `@产品` (`0SJ0T41HW03P3`)
- **Conflua 任务 ID**: `0SJ8RT73M00WR`
- **依赖任务**: `T01` (`0SJ8RJZMR0218`)、`T02` (`0SJ8RK06M03CR`)

## 验收与收口清单
1. 逐文件审阅 `T01` 与 `T02` 真实 `git diff`，核对写边界隔离、控制边界与保护不变量（尤其 `DNSApiToken`/`CF_DNS_API_TOKEN` 脱敏、`registerTool` panic 恢复、`orbit_copy_service` `ScopeFixed` 拒绝、`orbit_create/update_repository` `addExternalWriteTool`、`request.ts` 透传 `CanceledError`、`MarkdownContent.vue` 严格白名单、`useTheme` 独立 `effectScope`、`ComboboxSelect` 关闭复原与全仓 160+ 前端单测零回归）。
2. 独立复跑全部 4 项全量门禁：
   - `task check`
   - `go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`
   - `Set-Location web; corepack pnpm test --reporter=default --silent=false --no-color`（必须 0 warnings）
   - `git diff --check`
3. 落盘 `docs/verification/20261217-mcp-ui-entropy.md`（`Accepted`），回写 `intent`/`plan`/`task` 状态为 `Accepted`，将 Conflua `T01`/`T02`/`T03` 全部置为 `done`。
4. 仅暂存本领域相关改动，在 `develop` 本地单域提交（严禁 `git push`），并向 `@用户` 汇报。
