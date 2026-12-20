# Task / 子任务 T01：backend-route-entropy

最后修改时间: 2026-12-16 20:04:00

## Review status / 审查状态

Accepted

## Parent and scope / 父任务与范围

- **总意图与权威总计划**：`D:/SourceCodes/mywork/pomelo-orbit/docs/intent/20261216-route-entropy.md`、`D:/SourceCodes/mywork/pomelo-orbit/docs/plan/20261216-route-entropy.md`（任务 ID `T01` / 频道任务 `0SJ0KKG3M02V1`，方案修订 `r1`）
- **交付与验收**：完成 `route` 领域后端 P0-1 ~ P0-3、P1-2、P1-3 熵减与缺陷修复并通过相关包单测与静态检查；对应意图验收标准 `A01`–`A04`。
- **工作范围与直接依赖**：
  - **可写文件**：
    - `proto/orbit/v1/route/route.proto`
    - `sql/query/route/route.sql`
    - `internal/gen/proto/orbit/v1/route/route.pb.go`、`web/src/gen/proto/orbit/v1/route/route.ts`、`internal/gen/sqlc/route/...`（通过 `task proto` / `task sqlc` 生成）
    - `internal/repository/impl/sqlc/route/...`
    - `internal/application/route/...`
    - `internal/api/http/handler/route/...`（如有对应单测调整）
    - 本任务文档 `docs/task/20261216-route-entropy/T01-backend-route-entropy.md` 的接收与交付章节
  - **禁止修改**：
    - `sql/migration/*` 与 `sql/schema/*`（不动历史迁移与表结构）
    - `web/src/` 下除 `web/src/gen/proto/orbit/v1/route/route.ts` 外的任何前端文件（由 `T02` 独占）
    - 不改 HTTP `POST /enable`、`/disable` 线协议契约；不删 `verifySyncRoute` 发布前二次读库并发防护；不跨领域修改 `deployment`
    - 不执行 `git commit` / `git push`
    - 不触碰 `D:/SourceCodes/mywork/pomelo-orbit-1216` 工作区
- **技术方案与检查**：
  1. **P0-1**：修复 `service.go:740-752` `ListTraefikRoutes` 拷贝 `routeport.TraefikRouter` 时遗漏 `Protocol` 与 `TLSConfig` 的问题（保留 `Entrypoints` 深拷贝），补充单测验证 `Protocol` 与 `TLSConfig` 透传。
  2. **P0-2**：
     - 删除纯别名 `resolveGatewayForRoute`，统一使用 `resolveGatewayForRender` 与新增 `optionalGatewayConfig(ctx, projectId) (*model.GatewayConfig, error)`（仅忽略 `repository.ErrNotFound`，真实 DB 错误返回 `KindInternal`）；
     - `enrichRouteView` 与 `ListRoutes` 改用 `optionalGatewayConfig` 并正确处理/上抛 DB 错误；
     - `CreateRoute` / `UpdateRoute` 在 `configureRouteHTTPS` 阶段消除与 `validateRouteCertificateConfiguration` 对 Let's Encrypt 路由的重复域名校验与重复 `GatewayConfigByProject` 查库，并复用已加载的 `gateway` 供末尾 `enrichRouteView` 使用；
     - `loadSyncState` 移除重复的 `projectId == ""` 与 `ensureProjectMembership`（外层 `PreviewRouteSync` / `ConfirmRouteSync` 已通过 `projectForMember` 鉴权，并确保 `projectId == ""` 在入口校验）。
  3. **P0-3**：
     - `sync.go` 中 `prepareSyncRoute` 复用 `s.validateRoute(ctx, projectId, route, route.Id, true)`（HTTP 再校证书），删掉 15 行重复 TCP 校验分支；
     - `proto/orbit/v1/route/route.proto` 将 `RouteSyncConfirmResp` 未使用的 `string message = 1;` 改为 `reserved 1;` 并重跑 `task proto`。
  4. **P1-2**：
     - 优化 `sql/query/route/route.sql` 与 `internal/repository/impl/sqlc/route/repository.go`：让 4 个单表查询直接对齐 `routesqlc.Route`（检查 `sql/schema/mysql.sql` 的 `route` 表列集并通过 `task sqlc` 验证），将 22 参数 `routeCommon` 与 5 套行映射包装收拢为干净的 `routeFromModel(routesqlc.Route)`（`ListRoutesRow` / `RouteViewByIdRow` 按最小共享结构映射）。
  5. **P1-3**：
     - `tcp.go` 中 `componentPortConflict` 改用 `s.service.ListServicesByProject(ctx, projectId, "", status.ServiceStatusRunning, "", 1, 10000)` 一次获取所有运行中服务与 `ApplicationCode`，消除 `ListApplications` + 逐应用 `ListServicesByApplication` 嵌套循环，并同步更新单测 fake 与单测断言；
     - 收拢 `EnableRoute` / `DisableRoute` 重复逻辑为内部 helper（保持对外返回 `model.RouteView` 给 MCP 与测试，不增设多余双入口，也不破坏 HTTP 线协议）。
  - **必跑检查**（均在 `D:/SourceCodes/mywork/pomelo-orbit` 执行）：
    - `task sqlc`
    - `task proto`
    - `go test -count=1 ./internal/application/route/... ./internal/repository/impl/sqlc/route/... ./internal/api/http/handler/route/... ./internal/api/mcp/orbit/... ./internal/application/project_handover/... ./internal/infrastructure/database/...`
    - `./bin/golangci-lint run ./internal/repository/impl/sqlc/route/... ./internal/application/route/... ./internal/api/http/handler/route/...`
    - `go build ./cmd/... ./internal/... ./sql`
    - `git diff --check`

## Handoff and reception / 交接与接收

- **分配与授权**：总计划 `r1` / 分配编号 `T01-r1-20261216-1956` / 执行者 `后端开发`（`0SHXJ2A3R00VA`） / 频道任务 `0SJ0KKG3M02V1` / 授权依据 Conflua 频道 `0SHXCV9H8036B` `seq: 54`
- **工作区、基线和前置版本**：主目录 `D:/SourceCodes/mywork/pomelo-orbit`，分支 `refactor/route-entropy`，基线 `ead054c4`，无前置任务依赖
- **回报位置与渠道**：写回本文件「接收记录」与「Progress and submission / 进展与交付」，并通过 Conflua `message_publish` 在频道 `0SHXCV9H8036B` 定向汇报 `@产品`（`0SHXCXVQM00W5`）并引用派发消息
- **接收记录**：2026-12-16 19:57，执行者 `后端开发`（`0SHXJ2A3R00VA`），分配编号 `T01-r1-20261216-1956`，已确认工作目录为主目录 `D:/SourceCodes/mywork/pomelo-orbit`（分支 `refactor/route-entropy`，基线 `ead054c4`）并核对总意图、总计划 `r1` 与本任务文档，频道任务 `0SJ0KKG3M02V1` 已更新为 `in_progress`。

## Progress and submission / 进展与交付

- 进展与阻塞：已完成全部 P0-1 ~ P0-3、P1-2、P1-3 实现、代码生成与单测补齐，无未解决阻塞；频道任务 `0SJ0KKG3M02V1` 保持 `in_progress` 等待验收。
- 交付：
  - **P0-1**：修复 `internal/application/route/usecase/service.go` `ListTraefikRoutes` 拷贝 `routeport.TraefikRouter` 时遗漏 `Protocol` 与 `TLSConfig` 的缺陷（完整复制结构体并保留 `Entrypoints` 深拷贝），并在 `publication_test.go` `TestTraefikViewsCopyPortDataAndMapRequestFailures` 增加字段透传断言。
  - **P0-2**：删除纯别名 `resolveGatewayForRoute`；新增 `optionalGatewayConfig(ctx, projectId)`（仅忽略 `repository.ErrNotFound`，真实 DB 错误返回 `apperror.KindInternal`）并接入 `enrichRouteView` 与 `ListRoutes`；`configureRouteHTTPS` 合并 Let's Encrypt 分支并返回已加载的 `*model.GatewayConfig`，`CreateRoute` / `UpdateRoute` 移除随后的重复 `validateRouteCertificateConfiguration` 调用并向 `enrichRouteView` 复用 `gateway`（Let's Encrypt 路由创建/更新降至仅 1 次 `GatewayConfigByProject` 查询与 1 次公开域名校验）；`PreviewRouteSync` / `ConfirmRouteSync` 入口显式校验 `projectId == ""`，`loadSyncState` 去掉重复的 `projectId` 检查与 `ensureProjectMembership`。
  - **P0-3**：`sync.go` 中 `prepareSyncRoute` 统一复用 `s.validateRoute(ctx, projectId, route, route.Id, true)` 与 `s.validateRouteCertificateConfiguration(ctx, *route)`，删除 15 行重复 TCP 校验分支；`proto/orbit/v1/route/route.proto` 中 `RouteSyncConfirmResp` 将死字段 `string message = 1;` 替换为 `reserved 1;` 并重跑 `task proto` 刷新 `route.pb.go` 与 `web/src/gen/proto/orbit/v1/route/route.ts`。
  - **P1-2**：`sql/query/route/route.sql` 将 `ListRoutes` / `RouteViewById` 改为 `SELECT sqlc.embed(route), service.code AS service_code`，将 4 个单表查询改为 `SELECT *` 并重跑 `task sqlc`；`internal/repository/impl/sqlc/route/repository.go` 删除 22 参数 `routeCommon` 及 5 套行映射包装，收拢为 `routeFromModel(routesqlc.Route)` 与 `routeViewFromModel(routesqlc.Route, sql.NullString)`。
  - **P1-3**：`tcp.go` 中 `componentPortConflict` 改用 `s.service.ListServicesByProject(ctx, projectId, "", status.ServiceStatusRunning, "", page, 100)` 分页一次获取运行中服务与 `ApplicationCode`（消除 `ListApplications` + 逐应用 `ListServicesByApplication` 嵌套循环，并避免超过 100 个服务时被 `NormalizePage` 静默截断），同步简化 `serviceEndpointComponents` 参数并更新 `rule_fixture_test.go`；`service.go` 抽取 `setRouteEnabled` 收拢 `EnableRoute` / `DisableRoute` 重复逻辑（保持对外返回 `model.RouteView` 与既有 HTTP 线协议不变）。
  - **单测补齐**：在 `publication_test.go` 与 `rule_fixture_test.go` 新增覆盖 `A01`–`A04` 的单测：`TestRouteViewsIgnoreMissingGatewayButPropagateGatewayErrors`、`TestLetsEncryptRouteLoadsGatewayOnceAndSyncChecksMembershipOnce`、`TestPrepareSyncRouteValidatesTCPRouteThroughSharedValidateRoute`、`TestComponentPortConflictUsesListServicesByProject`。
- 版本和证据：
  - 工作区：`D:/SourceCodes/mywork/pomelo-orbit`（分支 `refactor/route-entropy`，基线 `ead054c4`，未执行 `git commit` / `git push`，未触碰 `pomelo-orbit-1216`、`sql/migration/*`、`sql/schema/*` 或非生成前端文件；保留 HTTP `/enable`、`/disable` 线协议与 `verifySyncRoute` 并发防护）。
  - 变更清单（T01 范围：12 个文件，+452 / -425，其中生产与生成代码显著净减）：
    - 契约与生成：`proto/orbit/v1/route/route.proto`、`sql/query/route/route.sql`、`internal/gen/proto/orbit/v1/route/route.pb.go`、`internal/gen/sqlc/route/querier.go`、`internal/gen/sqlc/route/route.sql.go`、`web/src/gen/proto/orbit/v1/route/route.ts`
    - 仓储层：`internal/repository/impl/sqlc/route/repository.go`
    - 应用层与测试：`internal/application/route/usecase/service.go`、`internal/application/route/usecase/sync.go`、`internal/application/route/usecase/tcp.go`、`internal/application/route/usecase/rule_fixture_test.go`、`internal/application/route/usecase/publication_test.go`
- 检查和验收（均在 `D:/SourceCodes/mywork/pomelo-orbit` 实跑通过）：
  - `task sqlc`：exit 0
  - `task proto`：exit 0
  - `go test -count=1 ./internal/application/route/... ./internal/repository/impl/sqlc/route/... ./internal/api/http/handler/route/... ./internal/api/mcp/orbit/... ./internal/application/project_handover/... ./internal/infrastructure/database/...`：全通过（`route/usecase` 2.189s、`sqlc/route` 0.641s、`handler/route` 0.337s、`mcp/orbit` 1.626s、`project_handover/dto` 0.518s、`project_handover/usecase` 0.508s、`database` 4.965s、`database/tx` 0.902s）
  - `go test -tags=unit -count=1 ./internal/application/route/...`：通过
  - `./bin/golangci-lint run ./internal/repository/impl/sqlc/route/... ./internal/application/route/... ./internal/api/http/handler/route/...`：`0 issues.`
  - `go build ./cmd/... ./internal/... ./sql`：exit 0
  - `git diff --check`：exit 0
  - 残余符号检索（`resolveGatewayForRoute|routeCommon|routeFromRow|routeFromAll|routeFromEnabled|routeFromById|routeFromByProjectAndDomain`）：0 命中
- 风险与未完成项：无未完成项；`ListServicesByProject` 在仓库层受 `NormalizePage` 单页上限 100 约束，已在 `componentPortConflict` 中按页遍历直至 `page*100 >= Total`，常态单次查询且无超百服务静默截断风险。
