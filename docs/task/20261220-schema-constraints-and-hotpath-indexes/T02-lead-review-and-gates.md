# Task T02: 20261220-schema-constraints-and-hotpath-indexes — Lead 逐文件审查、全量门禁与提交收口

最后修改时间: 2026-12-20 13:47:00

## 元信息
- **状态**: `Accepted`
- **负责人**: `@产品`
- **关联 Plan**: [20261220-schema-constraints-and-hotpath-indexes.md](../../plan/20261220-schema-constraints-and-hotpath-indexes.md)
- **关联 Verification**: [20261220-schema-constraints-and-hotpath-indexes.md](../../verification/20261220-schema-constraints-and-hotpath-indexes.md)

## 验收结果
- 全部三方言 `000072.{up,down}.sql`、`sql/schema/mysql.sql`、`route.revision`、`database.go`/`bootstrap` 改动与单测已逐文件审查通过（并补齐 `cloneRouteDefinition` `copy.Revision = 0` 与 `rule_fixture_test.go` `Revision` 一致性）。
- 四项全量门禁独立复跑全绿：`task check`（0 issues）、`go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`（exit 0）、`web` Vitest（172 files / 566 tests / 0 warnings）、`git diff --check`（exit 0）。
