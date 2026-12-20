# Task T01: 20261220-backend-sqlc-repo-http-dedup — 后端 SQLC 全面瘦身、死查询清理及仓储/HTTP 共享辅助收口

最后修改时间: 2026-12-20 14:22:15

## 元信息
- **状态**: `Accepted`
- **负责人**: `@后端开发`
- **关联 Plan**: [20261220-backend-sqlc-repo-http-dedup.md](../../plan/20261220-backend-sqlc-repo-http-dedup.md)
- **基线提交**: `7a073f81`（分支 `develop`，不新开分支、不提交）

## 写范围（严格限制在后端与 `sql/query/` + `sqlc.yaml`，严禁触碰 `web/`、`sql/migration/`、`sql/schema/`、`proto/`）
- `sqlc.yaml`、`sql/query/{environment,auth,service}/` 及 `task sqlc` 刷新的 `internal/gen/sqlc/**`
- `internal/repository/{environment,auth,service}.go`
- `internal/repository/impl/sqlcommon/`、`internal/repository/impl/sqlc/**`
- `internal/application/{environment,deployment,route}/usecase/*_test.go`、`internal/api/http/security/authz_test.go`
- `internal/api/http/transport/`、`internal/api/http/handler/**`

## 验收条款（A01–A04）

### A01. `sqlc.yaml` 全量 `omit_unused_structs: true` + 清理 3 组死查询/仓储方法
1. `sqlc.yaml` 剩余 11 个目标（`project`、`environment`、`environment_credential`、`repository`、`pipeline`、`pipeline_run`、`application`、`service`、`deployment`、`gateway`、`route`）全部补齐 `omit_unused_structs: true`（实现 18/18 全覆盖）。
2. 清理 3 组确认零生产调用的仓储方法与 SQL 查询（不动 `taskrepo.FindById`）：
   - `EnvironmentStore.Environment` + `sql/query/environment/environment.sql:EnvironmentById` + `environment_store_fake_test.go`；
   - `AuthStore.MCPAccessTokenForUser` + `sql/query/auth/auth.sql:MCPAccessTokenForUser` + `authz_test.go` + `auth/repository_test.go`；
   - `ServiceStore.UpdateServiceStatus` + `sql/query/service/service.sql:UpdateServiceStatus` + 2 个 deployment fake 桩；`route/usecase/service_integration_test.go` 改用本地短 SQL 置态辅助。
3. 运行 `task sqlc` 刷新生成代码，确认 ~6,980 行死 `models.go` 结构体被清理且无破损。

### A02. 仓储层共享辅助收口（`sqlcommon` & `dbmodel`）
1. `internal/repository/impl/sqlcommon/errors.go` 新增 `TranslateWriteError` 与 `TranslateDeleteError`（nil 安全，使用 `errors.Join` 保持 `errors.Is` 语义），替换 13 份 `translateWriteError`、5 份 `translateDeleteError`、3 处内联 FK 删除分支（保留 `"delete <entity> %s: %w"` 上下文，保留 `project/repository.go` 幂等 `AddProjectMember`），移除 `pipeline`/`pipeline_run` 冗余 `translate(err)`。
2. `internal/repository/impl/sqlc/dbmodel/` 新增 `BoundedPageOffset`、`UniqueIds`、`NormalizeUTC`、`UTCTime`、`TrimmedNullString`：
   - 替换 4+4 份 `boundedPageOffset` 并**补齐 6 处原未防护分页列表查询**（`application` 2、`pipeline` 2、`route` 1、`service` 1）；
   - 替换 3 份 `uniqueIds`、4 份 `normalizeUTC`、3 份 `utcTime`、2 份 `timeOrNow`、2 份 `nullableArgument`（**不可**合并 `application/version_component.go` 的非裁剪 `optionalText`）。
3. 为 `sqlcommon` 与 `dbmodel` 新增轻量单测。

### A03. HTTP Transport 共享辅助收口（`internal/api/http/transport/`）
1. `transport/mapper.go` 新增 `ClampInt32`，替换 6 份 `clampInt32`（`artifact_registry`、`auth`、`credential`、`dns`、`role`、`user`）。
2. 新增 `transport/variable.go` 导出 `VariableResponses` 与 `VariableConfigurationResponse`，替换 `pipeline`/`pipeline_run`/`repository` 3 份重复映射。
3. `transport/request.go` 新增 `ProjectId(c *gin.Context) string`，替换 3 份 `projectId(c)` 与全部 18 处内联 `strings.TrimSpace(c.Query("project_id"))`。
4. 补齐 `internal/api/http/transport/` 对应轻量单测；**不改动** handler/usecase 构造器签名。

### A04. 必跑验证与零残留扫描
- `task sqlc`
- `task check`（`0 issues.`）
- `go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`
- `git diff --check`
- 零残留扫描确认上述重复私有辅助与 3 组死查询全部归零。

## 交付与自验记录

- **分配编号 / 频道任务**: `M8-T01-r1-20261220-1410` / `0SK7AYS1C01D9`（保持 `in_progress` 待 `@产品` 验收）
- **基线与工作区**: `D:/SourceCodes/mywork/pomelo-orbit`，分支 `develop` @ `7a073f81`（未新开分支、未提交/推送）
- **总变更统计**: `71 files changed, 471 insertions(+), 8030 deletions(-)`（另新增 3 个文件：`internal/api/http/transport/variable.go`、`internal/api/http/transport/helpers_test.go`、`internal/repository/impl/sqlc/dbmodel/helpers_test.go`）
- **禁区核验**: `git diff --stat -- web/ sql/migration/ sql/schema/ proto/` 输出为空；未修改 handler/usecase 构造器签名；未触碰 `taskrepo.FindById`、`application/version_component.go` 非裁剪 `optionalText` 及 `project/repository.go` 幂等 `AddProjectMember`。

### 交付摘要（A01–A04）
1. **A01 — `sqlc.yaml` 全量瘦身与死查询清理**：
   - `sqlc.yaml` 剩余 11 个目标全部启用 `omit_unused_structs: true`（实现 18/18 全覆盖）。
   - 移除 3 组零生产调用方法及 SQL 查询：`EnvironmentStore.Environment`（`EnvironmentById`）、`AuthStore.MCPAccessTokenForUser`（`MCPAccessTokenForUser`）、`ServiceStore.UpdateServiceStatus`（`UpdateServiceStatus`）；同步清理对应 fake 桩与 `auth/repository_test.go` 自测行；`internal/application/route/usecase/service_integration_test.go` 改用本地短 SQL `UPDATE service SET status = ? WHERE id = ? AND project_id = ?`。
   - `task sqlc` 刷新结果：`internal/gen/sqlc/` `17 files changed, 7104 deletions(-)`。
2. **A02 — 仓储层共享辅助收口**：
   - `internal/repository/impl/sqlcommon/errors.go` 新增 nil 安全的 `TranslateWriteError` 与 `TranslateDeleteError`（`errors.Join`），替换 13 份 `translateWriteError`、5 份 `translateDeleteError`、3 处内联 FK 删除分支（保留 `"delete <entity> %s: %w"` 上下文）及 2 处冗余 `translate(err)`；清理 `artifact_registry`/`pipeline`/`project` 未使用 `"errors"` 导入。
   - `internal/repository/impl/sqlc/dbmodel/` 新增 `BoundedPageOffset`、`UniqueIds`、`TrimmedNullString`（`query.go`）及 `NormalizeUTC`、`UTCTime`（`convert.go`），替换 4+4 份分页偏移计算并补齐 6 处原未防护分页查询（`application` 2、`pipeline` 2、`route` 1、`service` 1）；替换 3 份 `uniqueIds`、4 份 `normalizeUTC`、3 份 `utcTime`（保留零值）、2 份 `timeOrNow`（改调 `dbmodel.NormalizeUTC(val, time.Now().UTC())`）、2 份 `nullableArgument`。
   - 新增/扩展单测：`internal/repository/impl/sqlcommon/errors_test.go`、`internal/repository/impl/sqlc/dbmodel/helpers_test.go`。
3. **A03 — HTTP Transport 共享辅助收口**：
   - `internal/api/http/transport/mapper.go` 新增 `ClampInt32`（`< 0` → `0`，`> math.MaxInt32` → `math.MaxInt32`），替换 6 份 `clampInt32` 及 `role`/`dns`/`credential` handler 测试中的调用。
   - `internal/api/http/transport/request.go` 新增 `ProjectId(c *gin.Context) string`，替换 3 份 `projectId(c)` 与全部内联 `strings.TrimSpace(c.Query("project_id"))`；清理 `project_initialization/initialization.go` 未使用 `"strings"` 导入。
   - 新增 `internal/api/http/transport/variable.go`（`VariableResponses` / `VariableConfigurationResponse`），替换 `pipeline`/`pipeline_run`/`repository` 3 份重复映射（`handler/repository/mapper.go` 保留 `variableDeclarationRequestMaps` 与 `variableDeclarationRequestMap`；`handler/pipeline/mapper.go` 保留 `commonv1` 导入）。
   - 新增单测：`internal/api/http/transport/helpers_test.go`。

### 实跑验证证据（A04）
- `task sqlc`: **exit 0**（`internal/gen/sqlc/`: `17 files changed, 7104 deletions(-)`）
- `task check`: **exit 0**（`vue-tsc --noEmit`、`eslint src --cache`、`prettier src --check`、`golangci-lint config verify`、`golangci-lint fmt --diff`、`golangci-lint run ./cmd/... ./internal/... ./sql` → `0 issues.`；期间通过 `golangci-lint fmt` 修复 `handler/dns/dns.go` 一处多余空行）
- `go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`: **exit 0**（全包通过，耗时 45s；仅在后续对 `handler/dns/dns.go` 做了纯空行格式化调整）
- `git diff --check`: **exit 0**（无输出）
- 零残留扫描：`rg -n "func (clampInt32|translateWriteError|translateDeleteError|boundedPageOffset|uniqueIds|normalizeUTC|utcTime|timeOrNow|nullableArgument)\(|EnvironmentById|MCPAccessTokenForUser|UpdateServiceStatus" internal/ sql/` → `ZERO_MATCHES`
