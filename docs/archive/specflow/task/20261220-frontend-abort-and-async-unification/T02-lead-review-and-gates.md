# Task T02: 20261220-frontend-abort-and-async-unification — Lead 逐文件审查、全量门禁与提交收口

最后修改时间: 2026-12-20 14:08:40

## 元信息
- **状态**: `Accepted`
- **负责人**: `@产品`
- **关联 Plan**: [20261220-frontend-abort-and-async-unification.md](../../plan/20261220-frontend-abort-and-async-unification.md)
- **关联 Verification**: [20261220-frontend-abort-and-async-unification.md](../../verification/20261220-frontend-abort-and-async-unification.md)

## 验收结果
- 逐文件审查与零残留扫描通过：`isAbortError` 仅保留 `web/src/utils/request.ts:30` 唯一实现，`useStatusAsync` 0 残留且旧文件已彻底删除。
- 四项全量门禁独立复跑全绿：`task check`（0 issues）、`go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`（exit 0）、`web` Vitest（175 files / 573 tests / 0 warnings）、`git diff --check`（exit 0）。
