# Task T03: `role` 跨端审查、全量门禁复跑与验收收口

- **Task ID**: `T03`
- **Conflua Task ID**: `0SJ7XN2J001J9`
- **Owner**: `@产品`
- **Depends On**: `T01`（`0SJ7XDK7401YB`）、`T02`（`0SJ7XDKTM02NN`）
- **Status**: `Accepted`

## 1. 验收步骤

1. 逐文件核验 `T01` 与 `T02` 真实 diff，确认严格遵守写范围与禁止事项（未改动 `sql/migration/*`、`sql/schema/*`、`proto/*`、`web/src/gen/*`、`web/src/components/ui/*`、`web/src/router/*`、`web/src/views/user/*`、`pomelo-orbit-1216`）。
2. 全仓扫描 `role` 前端非测试文件硬编码中文与直接 `reka-ui` 引用确认零残留。
3. 独立复跑全部质量门禁：
   - `task check`
   - `go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`
   - `cd web && corepack pnpm test --reporter=default --silent=false --no-color`（0 warnings）
   - `git diff --check`
4. 编写 `docs/verification/20261217-role-entropy.md`，更新 intent/plan/task 状态为 `Accepted`，在 Conflua 将 `T01`/`T02`/`T03` 置为 `done`，并在 `develop` 干净提交（不推送）。
