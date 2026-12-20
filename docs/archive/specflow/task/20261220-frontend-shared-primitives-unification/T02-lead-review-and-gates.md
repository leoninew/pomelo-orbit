# Task T02: 20261220-frontend-shared-primitives-unification — Lead 逐文件审查、全量门禁与提交收口

最后修改时间: 2026-12-20 13:59:45

## 元信息
- **状态**: `Accepted`
- **负责人**: `@产品`
- **关联 Plan**: [20261220-frontend-shared-primitives-unification.md](../../plan/20261220-frontend-shared-primitives-unification.md)
- **关联 Verification**: [20261220-frontend-shared-primitives-unification.md](../../verification/20261220-frontend-shared-primitives-unification.md)

## 验收结果
- 逐文件审查完成并补齐 `sse-client.ts` `parser.finish()` 后 `if (!stopped)` 尾帧防护；业务层 `reka-ui` 直接导入严格 0 残留且 `web/eslint.config.js` 永久生效。
- 四项全量门禁独立复跑全绿：`task check`（0 issues）、`go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`（exit 0）、`web` Vitest（175 files / 574 tests / 0 warnings）、`git diff --check`（exit 0）。
