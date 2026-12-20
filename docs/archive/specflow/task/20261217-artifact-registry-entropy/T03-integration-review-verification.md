# Task T03: `artifact_registry` 跨端审查、全量门禁复跑与验收收口

- **Task ID**: `T03`
- **Conflua Task ID**: `0SJ7H0KBW01J8`
- **Owner**: `@产品`
- **Depends On**: `T01`（`0SJ7GSVJW02KS`）、`T02`（`0SJ7GSW7W03FT`）
- **Status**: `Accepted`

## 1. 验收步骤

1. 逐文件核验 `T01` 与 `T02` 真实 diff，确认严格遵守写范围与禁止事项（未改动 `sql/migration/*`、`sql/schema/*`、`proto/*`、`web/src/gen/*`、`web/src/components/ui/*`、`pomelo-orbit-1216`）。
2. 全仓扫描 `artifact_registry` 前端非测试文件硬编码中文确认零残留，核对 `zh-CN.ts`/`en-US.ts` `artifactRegistry.*` 1:1 完整。
3. 独立复跑全部质量门禁：
   - `task check`
   - `go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`
   - `cd web && corepack pnpm test --reporter=default --silent=false --no-color`（0 warnings）
   - `git diff --check`
4. 编写 `docs/verification/20261217-artifact-registry-entropy.md`，更新 intent/plan/task 状态为 `Accepted`，在 Conflua 将 `T01`/`T02`/`T03` 置为 `done`，并在 `develop` 干净提交（不推送）。
