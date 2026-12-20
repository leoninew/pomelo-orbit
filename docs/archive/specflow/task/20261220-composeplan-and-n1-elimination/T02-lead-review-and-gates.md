# Task T02: 纯 ComposePlan 与 N+1 消除验收、门禁与提交收口

最后修改时间: 2026-12-20 13:16:00

- **状态**: Accepted（已完成逐文件审查、零残留扫描、独立 4 项全量门禁复跑与验证归档）
- **负责人**: `@产品` (`0SJ0T41HW03P3`)
- **Conflua 任务 ID**: `0SK6YHKG002SZ`
- **依赖任务**: `T01` (`0SK6YCV9M02GT`)

## 验收与收口清单
1. 逐文件审查 `T01` 真实 `git diff`，重点核对：
   - `internal/model` 保持零内部依赖，`BuildEffectiveServiceEndpoints` 不求值 `ServiceEnv` 占位符，无兼容转发壳；
   - `sqlc` 生成物强类型（无 `interface{}`），所有 `sqlc.slice` 方法在 Go 层去重且空切片短路，跨 SQLite/MySQL/PostgreSQL 兼容；
   - `ListServices` 与 `listActiveGatewayExposures` 均已降至 O(1) 批量查询且保持原有排序/哈希/错误语义；
   - 零残留扫描：`deploymentsvc` 在 `internal/application/service/` 为 0，`modernc.org/sqlite` 在 `internal/repository/impl/sqlc/` 非测试文件为 0。
2. 独立复跑全部 4 项全量门禁：
   - `task check`
   - `go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`
   - `Set-Location web; corepack pnpm test --reporter=default --silent=false --no-color`（零警告）
   - `git diff --check`
3. 落盘 `docs/verification/20261220-composeplan-and-n1-elimination.md`（`Accepted`），回写文档状态为 `Accepted`，将 Conflua `T01`/`T02` 置为 `done`。
4. 仅暂存模块 4 相关路径，本地单域提交至 `develop`（严禁 `git push`），向 `@用户` 汇报后推进模块 5。
