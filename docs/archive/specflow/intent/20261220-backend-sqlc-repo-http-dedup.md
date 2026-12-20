# Intent: 20261220-backend-sqlc-repo-http-dedup

最后修改时间: 2026-12-20 14:10:00

## 背景与问题
在完成 M1–M5（任务队列租约心跳、应用层短事务、纯 ComposePlan 下沉与 N+1 消除、Schema 000072 约束/索引与 MySQL 加固）之后，后端生成层、仓储实现层与 HTTP 适配层仍存在三类高体量机械冗余与局部防御遗漏：
1. **SQLC 生成模型严重膨胀 + 3 组零生产调用死查询残留**：`sqlc.yaml` 仅 7/18 个目标启用了 `omit_unused_structs: true`，其余 11 个目标每个仍转储全库 53 张表结构（单文件 687 行，合计 7,557 行，其中约 6,980 行为零引用死结构体）；同时 `EnvironmentStore.Environment`（`EnvironmentById`）、`AuthStore.MCPAccessTokenForUser`（`MCPAccessTokenForUser`）、`ServiceStore.UpdateServiceStatus`（`UpdateServiceStatus`）已无任何生产调用方却仍占接口与 SQLC 代码面。
2. **16 个 SQLC 仓储间存在 30+ 处复制粘贴辅助函数，且 6 处分页查询缺偏移溢出防护**：
   - `translateWriteError`（13 份）、`translateDeleteError`（5 份 + 3 处内联 FK 删除分支）、冗余 `translate`（2 份）、`boundedPageOffset`（4 份 + 4 处内联）、`uniqueIds`（3 份）、`normalizeUTC`（4 份）、`utcTime`（3 份）、`timeOrNow`（2 份）、`nullableArgument`（2 份）在各仓储独立复制；
   - `application`（2 处）、`pipeline`（2 处）、`route`（1 处）、`service`（1 处）共 6 处分页查询尚未做 `int64` 偏移防溢出与越界短路。
3. **HTTP Handler 存在多处完全一致的机械样板**：`clampInt32`（6 份）、`variableResponses` + `variableConfigurationResponse`（3 份）、`projectId(c)`（3 份）与 18 处内联 `strings.TrimSpace(c.Query("project_id"))`。

## 目标与价值
- 将 `sqlc.yaml` 全部 18/18 目标统一启用 `omit_unused_structs: true`，净删 ~6,980 行死生成代码，并移除 3 组确认零生产调用的仓储接口方法与对应 SQL 查询。
- 在 `internal/repository/impl/sqlcommon` 与 `internal/repository/impl/sqlc/dbmodel` 收拢共享错误翻译、分页溢出防护、ID 去重、UTC 时间归一化与去空白可空字符串辅助函数，消除 30+ 处复制粘贴并一次性补齐 6 处未防护分页列表查询的溢出与越界短路。
- 在 `internal/api/http/transport` 收拢 `ClampInt32`、`VariableResponses` / `VariableConfigurationResponse` 与 `ProjectId(c)`，消除全部 27 处跨 handler 重复辅助。

## 范围与控制边界
- **包含**：
  - `sqlc.yaml`（11 个剩余目标加 `omit_unused_structs: true`）、3 条死 SQL 查询清理（`sql/query/{environment,auth,service}/`）及 `task sqlc` 生成刷新、3 个仓储接口与对应实现/fake/测试清理；
  - `internal/repository/impl/sqlcommon/errors.go`（+ 单测）与 `internal/repository/impl/sqlc/dbmodel/`（+ 单测）及全部受影响 SQLC 仓储收口；
  - `internal/api/http/transport/{mapper,request,variable}.go`（+ 单测）及受影响 HTTP handlers 收口。
- **不包含**：
  - 不改动任何数据库 Schema/迁移（`sql/migration/`、`sql/schema/`）或对外 HTTP/MCP/Proto 契约；
  - 不触碰 `web/`；
  - 不改动 `taskrepo.FindById`（为单测状态断言复用）、不改动 `application/version_component.go` 的非裁剪 `optionalText`、不改动 `project/repository.go` 的幂等 `AddProjectMember`；
  - 不修改 HTTP handler 或 usecase 构造器签名（跳过未使用的 `_` 参数清理，避免无谓测试签名扰动）。

## 成功标准
1. `sqlc.yaml` 全部 18/18 目标均配置 `omit_unused_structs: true`，`task sqlc` 生成干净无残留，11 个 `models.go` 净减约 6,980 行；3 组死接口/SQL 查询零残留。
2. 仓储层 30+ 处重复辅助全部收口至 `sqlcommon` / `dbmodel` 并补齐单测，6 处原未防护分页查询全部接入 `dbmodel.BoundedPageOffset`。
3. HTTP 适配层 `clampInt32`、`variableResponses`/`variableConfigurationResponse`、`projectId(c)` 与内联 `strings.TrimSpace(c.Query("project_id"))` 全部收口至 `transport` 并补齐单测。
4. 全量四项门禁零错误零警告通过：`task check`、`go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`、前端 `corepack pnpm test`、`git diff --check`。
