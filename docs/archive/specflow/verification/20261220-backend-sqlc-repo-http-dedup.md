# Verification: 20261220-backend-sqlc-repo-http-dedup

最后修改时间: 2026-12-20 14:22:15

## 验收结论
- **状态**: `Accepted`
- **关联文档**:
  - Intent: [20261220-backend-sqlc-repo-http-dedup.md](../intent/20261220-backend-sqlc-repo-http-dedup.md)
  - Plan: [20261220-backend-sqlc-repo-http-dedup.md](../plan/20261220-backend-sqlc-repo-http-dedup.md)
  - T01: [T01-backend-sqlc-repo-http-dedup.md](../task/20261220-backend-sqlc-repo-http-dedup/T01-backend-sqlc-repo-http-dedup.md)
  - T02: [T02-lead-review-and-gates.md](../task/20261220-backend-sqlc-repo-http-dedup/T02-lead-review-and-gates.md)

## 逐项审查核验（A01–A04）
1. **A01（`sqlc.yaml` 18/18 全面瘦身 + 清理 3 组死查询/仓储方法）**：
   - `sqlc.yaml` 全部 18/18 目标启用 `omit_unused_structs: true`，`internal/gen/sqlc/` 净删 **7,104 行**死生成代码。
   - 已彻底清理 `EnvironmentStore.Environment`（`EnvironmentById`）、`AuthStore.MCPAccessTokenForUser`（`MCPAccessTokenForUser`）与 `ServiceStore.UpdateServiceStatus`（`UpdateServiceStatus`），同步清理 fake 桩与自测行，`route/usecase/service_integration_test.go` 改用本地短 SQL 置态辅助。
2. **A02（仓储层共享辅助收口）**：
   - `internal/repository/impl/sqlcommon/errors.go` 新增 nil 安全 `TranslateWriteError`/`TranslateDeleteError` 并补齐 `errors_test.go`；替换 13 份 `translateWriteError`、5 份 `translateDeleteError`、3 处内联 FK 删除分支与 2 处冗余 `translate(err)`，完整保留 `project/repository.go` 幂等 `AddProjectMember`。
   - `internal/repository/impl/sqlc/dbmodel/` 新增 `BoundedPageOffset`、`UniqueIds`、`NormalizeUTC`、`UTCTime`、`TrimmedNullString` 及 `helpers_test.go`；替换全部重复私有实现并一次性补齐 6 处原未防护分页查询（`application` 2、`pipeline` 2、`route` 1、`service` 1），完整保留 `application/version_component.go` 非裁剪 `optionalText`。
3. **A03（HTTP Transport 共享辅助收口）**：
   - `internal/api/http/transport/` 新增 `ClampInt32`、`ProjectId(c)`、`VariableResponses`/`VariableConfigurationResponse` 及 `helpers_test.go`，替换全部 6 份 `clampInt32`、3 份变量映射、3 份 `projectId(c)` 与 18 处内联 `strings.TrimSpace(c.Query("project_id"))`；零改动构造器签名。
4. **写边界与零残留**：未触碰 `web/`、`sql/migration/`、`sql/schema/`、`proto/`；全部私有重复辅助、3 组死查询与内联 `project_id` 读取扫描均归零。

## 独立门禁实跑结果
- `task check`（`vue-tsc` + `eslint` + `prettier --check` + `golangci-lint`）：**exit 0 (`0 issues.`)**
- `go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`：**exit 0（全仓通过，41s）**
- `Set-Location web; corepack pnpm test --reporter=default --silent=false --no-color`：**exit 0（175 files / 573 tests passed，0 warnings，8.51s）**
- `git diff --check`：**exit 0**
