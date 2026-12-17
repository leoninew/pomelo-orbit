# Plan / 计划：route-entropy

最后修改时间: 2026-12-16 20:08:00

## Review status / 审查状态

Accepted

## Intent basis / 意图依据

- 意图文档：`docs/intent/20261216-route-entropy.md`（`Accepted`）
- 覆盖范围：`route` 领域熵减 P0-1 ~ P0-4、P1-1 ~ P1-3 及全部控制边界（对应验收标准 `A01`–`A07`）。

## Technical decisions / 技术设计与决策

1. **修复 `ListTraefikRoutes` 拷贝丢字段（P0-1）**
   - `internal/application/route/usecase/service.go:740-752` 直接复制结构体并深拷贝 `Entrypoints`（完整保留 `Protocol`、`TLSConfig` 等所有字段），在单测断言 `Protocol` 与 `TLSConfig` 透传。

2. **收口网关加载错误处理与消除重复鉴权/查库（P0-2）**
   - 删除纯别名 `resolveGatewayForRoute`，统一使用 `resolveGatewayForRender`（需要网关必存场景）与新增 `optionalGatewayConfig(ctx, projectId) (*model.GatewayConfig, error)`（仅将 `repository.ErrNotFound` 转为 `(nil, nil)`，真实 DB 错误包装上抛）。
   - `enrichRouteView(ctx, projectId, view)` 与 `ListRoutes` 改为使用 `optionalGatewayConfig` 并传播 DB 错误；`CreateRoute` / `UpdateRoute` 在 `configureRouteHTTPS` 阶段如已解析 `gateway` 则透传复用，且避免 `configureRouteHTTPS` 与 `validateRouteCertificateConfiguration` 对 Let's Encrypt 路由重复查网关与重复校域名。
   - `loadSyncState` 移除重复的 `projectId == ""` 与 `ensureProjectMembership`（由 `PreviewRouteSync` / `ConfirmRouteSync` 外层已通过 `projectForMember` 鉴权并校验）。

3. **统一同步校验并清理死 Proto 字段（P0-3）**
   - `sync.go` 中 `prepareSyncRoute` 统一复用 `s.validateRoute(ctx, projectId, route, route.Id, true)`（HTTP 分支再调 `validateRouteCertificateConfiguration`），删掉重复的 TCP 手写校验分支。
   - `proto/orbit/v1/route/route.proto` 中 `RouteSyncConfirmResp` 将未使用的 `string message = 1;` 改为 `reserved 1;` 并运行 `task proto` 刷新 Go/TS 生成产物。

4. **精简 `routerepo` 映射与 `componentPortConflict` 查询（P1-2 / P1-3）**
   - `sql/query/route/route.sql` 将 4 个单表查询对齐 `route` 表列（如 `SELECT *` 或匹配 `routesqlc.Route` 列集），重跑 `task sqlc` 让 SQLC 直接返回 `routesqlc.Route`；`internal/repository/impl/sqlc/route/repository.go` 收敛为单一 `routeFromModel(row routesqlc.Route)`，消除 22 参数 `routeCommon` 与 5 个重复行映射函数（`RouteView` 行查询复用同一结构体或最小辅助函数）。
   - `tcp.go` 中 `componentPortConflict` 改调 `s.service.ListServicesByProject(ctx, projectId, "", status.ServiceStatusRunning, "", 1, 10000)` 一次获取项目下所有运行中服务及其 `ApplicationCode`，移除 `ListApplications` + 逐应用 `ListServicesByApplication` 嵌套循环，并同步更新路由单测 fake。
   - 评估 `EnableRoute`/`DisableRoute`：保留对外 `Service.EnableRoute`/`DisableRoute` 返回 `model.RouteView` 给 MCP 与测试，不增设多余双入口，同时复核 `setRouteEnabled` 内部复用消除 `EnableRoute` 与 `DisableRoute` 的样板重复。

5. **前端反转依赖治理、无效请求清理与组件去重（P0-4 / P1-1）**
   - 将 `web/src/views/route/routeDomain.ts` 与 `routeDomain.test.ts` 迁入 `web/src/components/route/`，更新 `RouteFormDialog.vue` 与 `routeForm.ts` 直接引用，删除旧路径文件（不留兼容 re-export）。
   - `TraefikRoutePage.vue`：`handleSearch()` 仅更新 `appliedSearch.value = searchText.value`，不再重拉远端 Traefik API。
   - `RouteDetail.vue`：`handleFormSaved` 直接更新 `routeData.value = updated`，移除紧随其后的冗余 `await fetchRoute(false)`。
   - `RouteFormDialog.vue`：将双 `<RouteManagedTargetSelect>` 块合并为单一组件调用（`v-if="form.protocol === 'tcp' || !form.custom_target"`，按 `protocol` 透传 `listenPort`）。
   - 新增 `web/src/components/route/RouteCertificateSummaryCard.vue`（及轻量单测），替换 `RouteDetail.vue` 与 `RouteFormDialog.vue` 两处重复的证书摘要面板。
   - 新增路由项目就绪守卫组件/composable（如 `web/src/components/route/RouteProjectReadinessGate.vue` 或 `useRouteProjectReadiness.ts`），消除 `RoutePage.vue` 与 `TraefikRoutePage.vue` ~50 行重复的就绪检查与未初始化提示模板。

## Implementation steps / 实施步骤

1. **并行实施阶段（Batch 1）**：`T01`（后端）与 `T02`（前端）无共享写入文件，同步派发实施。
2. **跨端集成与全量验收阶段（Batch 2）**：`T01` 与 `T02` 交付后，主责执行 `T03`，逐文件核对真实 diff、独立复跑全量门禁并输出验证报告 `docs/verification/20261216-route-entropy.md`。

## Tasks and coordination / 子任务与协调

- 方案修订、权威协调根与主责：`r1` / `D:/SourceCodes/mywork/pomelo-orbit`（分支 `refactor/route-entropy`，基线 `ead054c4`）/ 主责 `产品`（`0SHXCXVQM00W5`）
- 阶段授权：Conflua 频道 `0SHXCV9H8036B` `seq: 54`（用户 `0SHXCVD7000CA` 明确授权 SpecFlow 记录、新开分支、派发实施与统筹验收）

| ID | 任务文档 | 直接前置任务与版本要求 | 预期交付与验收归属 |
| --- | --- | --- | --- |
| T01 | `docs/task/20261216-route-entropy/T01-backend-route-entropy.md` | 无（基于 `refactor/route-entropy` @ `ead054c4`） | P0-1 ~ P0-3、P1-2、P1-3 代码/契约/生成物与 Go 测试；对应 `A01`–`A04` |
| T02 | `docs/task/20261216-route-entropy/T02-frontend-route-entropy.md` | 无（基于 `refactor/route-entropy` @ `ead054c4`） | P0-4、P1-1 前端依赖方向修复、请求精简、组件去重与轻量单测；对应 `A05`–`A06` |
| T03 | `docs/task/20261216-route-entropy/T03-integration-review-verification.md` | `T01`（`accepted`）、`T02`（`accepted`） | 跨端真实 diff 核验、全量门禁与 `docs/verification/20261216-route-entropy.md`；对应 `A07` |

| ID | 频道任务 ID | 执行状态 | 执行者 | 分配编号 | 工作基线或交付位置 | 审查结论或阻塞 |
| --- | --- | --- | --- | --- | --- | --- |
| T01 | `0SJ0KKG3M02V1` | accepted | 后端开发（`0SHXJ2A3R00VA`） | `T01-r1-20261216-1956` | `D:/SourceCodes/mywork/pomelo-orbit` (`refactor/route-entropy` @ `ead054c4` + working tree) | 真实 diff 与全量 Go 门禁通过，已验收 |
| T02 | `0SJ0KKGTW02V6` | accepted | 前端开发（`0SHXMMQ1G02YJ`） | `T02-r1-20261216-1956` | `D:/SourceCodes/mywork/pomelo-orbit` (`refactor/route-entropy` @ `ead054c4` + working tree) | 真实 diff 与全量前端门禁通过，已验收 |
| T03 | `0SJ0KMERW02F8` | accepted | 产品（`0SHXCXVQM00W5`） | `T03-r1-20261216-2005` | `D:/SourceCodes/mywork/pomelo-orbit` (`refactor/route-entropy`) | 全量 `task check` / `go test -count=1 ./cmd/... ./internal/... ./sql` / 前端 70 files 289 tests 零警告 / `git diff --check` 全过，验证报告已落盘 |

- **集成顺序与责任**：`T01` 与 `T02` 严格隔离写范围（`T01` 独占 `proto/`、`sql/query/route/`、`internal/` 与 `web/src/gen/proto/orbit/v1/route/route.ts`；`T02` 独占 `web/src/components/route/` 与 `web/src/views/route/` 非生成文件）；合流后由主责统一在 `T03` 复跑跨端构建与全量门禁。
- **分配历史**：
  - `2026-12-16 19:56`：`T01`（`T01-r1-20261216-1956`）分配给 `后端开发`（`0SHXJ2A3R00VA`），频道任务 `0SJ0KKG3M02V1`，授权依据 `seq: 54`。
  - `2026-12-16 19:56`：`T02`（`T02-r1-20261216-1956`）分配给 `前端开发`（`0SHXMMQ1G02YJ`），频道任务 `0SJ0KKGTW02V6`，授权依据 `seq: 54`。

## Checks and review / 检查与审查记录

- **T01 / T02 / T03 全量门禁复跑结果（2026-12-16 20:07，`D:/SourceCodes/mywork/pomelo-orbit`）**：
  - `task check`：通过（`0 issues.`）
  - `go test -count=1 ./cmd/... ./internal/... ./sql`：全部通过
  - `cd web && corepack pnpm format && corepack pnpm lint:fix && corepack pnpm typecheck && corepack pnpm test --reporter=default --silent=false --no-color`：`Test Files 70 passed (70)`，`Tests 289 passed (289)`，零警告
  - `git diff --check`：通过（exit 0）
- **验证报告**：`docs/verification/20261216-route-entropy.md`（`Accepted`）
