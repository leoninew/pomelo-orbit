# Plan: 20261220-backend-sqlc-repo-http-dedup

最后修改时间: 2026-12-20 14:10:00

## 关联文档
- Intent: [20261220-backend-sqlc-repo-http-dedup.md](../intent/20261220-backend-sqlc-repo-http-dedup.md)
- Tasks:
  - [T01-backend-sqlc-repo-http-dedup.md](../task/20261220-backend-sqlc-repo-http-dedup/T01-backend-sqlc-repo-http-dedup.md)
  - [T02-lead-review-and-gates.md](../task/20261220-backend-sqlc-repo-http-dedup/T02-lead-review-and-gates.md)

## 架构设计方案

### A01. `sqlc.yaml` 全面启用 `omit_unused_structs: true` + 清理 3 组死查询/仓储方法
1. **`sqlc.yaml` 剩余 11 个目标全部补齐 `omit_unused_structs: true`**：
   - `project`、`environment`、`environment_credential`、`repository`、`pipeline`、`pipeline_run`、`application`、`service`、`deployment`、`gateway`、`route`（使全仓 18/18 目标 100% 启用，净删 ~6,980 行死生成结构体）。
2. **清理 3 组确认零生产调用的仓储方法与 SQL 查询**：
   - `EnvironmentStore.Environment(ctx, id)`：删除 `internal/repository/environment.go` 接口方法、`internal/repository/impl/sqlc/environment/repository.go` 实现、`sql/query/environment/environment.sql` 中 `EnvironmentById` 及 `internal/application/environment/usecase/environment_store_fake_test.go` fake 桩。
   - `AuthStore.MCPAccessTokenForUser(ctx, userId, tokenId)`：删除 `internal/repository/auth.go` 接口方法、`internal/repository/impl/sqlc/auth/repository.go` 实现、`sql/query/auth/auth.sql` 中 `MCPAccessTokenForUser`、`internal/api/http/security/authz_test.go` fake 桩及 `internal/repository/impl/sqlc/auth/repository_test.go` 自测行。
   - `ServiceStore.UpdateServiceStatus(ctx, projectId, id, status)`：删除 `internal/repository/service.go` 接口方法、`internal/repository/impl/sqlc/service/repository.go` 实现、`sql/query/service/service.sql` 中 `UpdateServiceStatus`、`internal/application/deployment/usecase/{deployment_independence,runtime_query}_test.go` 2 处 fake 桩；将 `internal/application/route/usecase/service_integration_test.go` 两处测试数据置态改为本地短 SQL 辅助（`UPDATE service SET status = ? WHERE id = ? AND project_id = ?`）。
3. 运行 `task sqlc` 重新生成并核查零破损。

### A02. 仓储层共享辅助收口（`sqlcommon` & `dbmodel`）
1. **`internal/repository/impl/sqlcommon/errors.go`**（新增 + 补 `errors_test.go`）：
   - `TranslateWriteError(err error) error`：`nil -> nil`，`IsUniqueViolation -> errors.Join(repository.ErrDuplicate, err)`，`IsForeignKeyViolation -> errors.Join(repository.ErrMissingReference, err)`，其余走 `TranslateError(err)`。替换 13 个仓储中的重复 `translateWriteError`（`application`、`artifact_registry`、`auth`、`credential`、`deployment`、`dialogue`、`pipeline`、`pipeline_run`、`project`、`repository`、`role`、`task`、`user`）；保留 `project/repository.go` `AddProjectMember` 的幂等 `IsUniqueViolation -> nil`。
   - `TranslateDeleteError(err error) error`：`nil -> nil`，`IsForeignKeyViolation -> errors.Join(repository.ErrReferenced, err)`，其余走 `TranslateError(err)`。替换 5 处 `translateDeleteError`（`application`、`deployment`、`pipeline`、`pipeline_run`、`repository`）及 3 处内联 FK 删除分支（`artifact_registry`、`credential`、`role`，保留 `"delete <entity> %s: %w"` 错误上下文）。
   - 移除 `pipeline/repository.go` 与 `pipeline_run/repository.go` 中冗余的 `translate(err)` 包装，直接调用 `sqlcommon.TranslateError(err)`。
2. **`internal/repository/impl/sqlc/dbmodel/`**（新增共享函数 + 轻量单测）：
   - `BoundedPageOffset(page, perPage int, total int64) (int32, bool)`：替换 4 处相同 `boundedPageOffset`（`artifact_registry`、`auth`、`credential`、`role`）与 4 处内联实现（`deployment`、`pipeline_run`、`repository`、`user`），并**一次性加固 6 处未防护分页查询**（`application` 2 处、`pipeline` 2 处、`route` 1 处、`service` 1 处），防止超大 `page` `int32` 溢出与越界无效 `SELECT`。
   - `UniqueIds(values []string) []string`：替换 3 处逐字节相同的 `uniqueIds`（`application/version_component.go`、`deployment/repository.go`、`service/repository.go`）。
   - `NormalizeUTC(value, fallback time.Time) time.Time` 与 `UTCTime(value time.Time) time.Time`：替换 4 处 `normalizeUTC`（`artifact_registry`、`auth`、`credential`、`role`）、3 处 `utcTime`（`credential`、`role`、`task`）与 2 处 `timeOrNow`（`pipeline`、`pipeline_run`）。
   - `TrimmedNullString(value string) sql.NullString`：替换 `artifact_registry`、`pipeline_run` 的 `nullableArgument` 等可空过滤参数（**严禁**改动 `application/version_component.go` 保留空白语义的 `optionalText`）。

### A03. HTTP Transport 共享辅助收口（`internal/api/http/transport/`）
1. `transport.ClampInt32(value int) int32`（置于 `internal/api/http/transport/mapper.go`）：替换 6 份完全相同的 `clampInt32`（`artifact_registry`、`auth`、`credential`、`dns`、`role`、`user`）。
2. `transport.VariableResponses(items []variableview.View) []*commonv1.VariableResp` 与 `transport.VariableConfigurationResponse(...)`（新增 `internal/api/http/transport/variable.go`）：替换 `pipeline/mapper.go`、`pipeline_run/mapper.go`、`repository/mapper.go` 中的 3 份重复映射。
3. `transport.ProjectId(c *gin.Context) string`（置于 `internal/api/http/transport/request.go`，返回 `strings.TrimSpace(c.Query("project_id"))`）：替换 3 处 `projectId(c)`（`artifact_registry`、`credential`、`dns`）及全部 18 处 handler 内联 `strings.TrimSpace(c.Query("project_id"))`。
4. 在 `internal/api/http/transport/` 补齐针对 `ClampInt32`、`VariableResponses`/`VariableConfigurationResponse` 与 `ProjectId` 的轻量单测。

### A04. 必跑验证与零残留检查
- `task sqlc`
- `task check`（0 issues）
- `go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`
- `git diff --check`
- 零残留扫描确认：`clampInt32`、`translateWriteError`、`translateDeleteError`、`boundedPageOffset`、`uniqueIds`、`EnvironmentById`、`MCPAccessTokenForUser`、`UpdateServiceStatus` 在业务/仓储/handler 层零重复副本。

## 实施与验收安排
- **T01（`@后端开发`）**：独占后端与 SQL 写范围（严禁触碰 `web/` 与 `sql/migration/`），实施 A01–A04 并回填自验实跑证据。
- **T02（`@产品` Lead）**：逐文件审查 diff 与零残留，独立复跑全量 4 项门禁，落盘 Verification 并在 `develop` 上原子提交。
