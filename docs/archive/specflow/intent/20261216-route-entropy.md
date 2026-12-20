# Intent / 意图：route-entropy

最后修改时间: 2026-12-16 19:56:00

## Review status / 审查状态

Accepted

## Background and goals / 背景与目标

- `route`（路由与网关同步）领域刚完成统一 HTTPS 配置与单路由同步改造（`20261213-custom-route-config-and-sync`），横跨 Proto、SQLC、Repository、Usecase、HTTP、MCP 与前端页面/组件。
- 本轮单点聚焦 `route` 领域开展架构与代码熵减，修复 `ListTraefikRoutes` 冗余拷贝导致的字段静默丢失缺陷，消除静默吞错、重复查库/重复鉴权、重复校验、死 Proto 字段、前端组件对视图的反向依赖与无意义重复请求，提升契约一致性与可维护性。

## Scope / 范围

- **纳入本轮（P0 + P1）**：
  - **P0-1**：修复 `Service.ListTraefikRoutes` 拷贝 `[]routeport.TraefikRouter` 时遗漏 `Protocol` 与 `TLSConfig` 的缺陷，补单测断言字段完整透传。
  - **P0-2**：删除纯别名 `resolveGatewayForRoute`；将 `enrichRouteView` / `ListRoutes` 的网关查询改为仅忽略 `repository.ErrNotFound`（真实 DB 错误上抛）；消除 `CreateRoute` / `UpdateRoute` 对 Let's Encrypt 路由的 2~3 次重复 `GatewayConfigByProject` 与域名校验；移除 `loadSyncState` 与外层 `PreviewRouteSync` / `ConfirmRouteSync` 重复的成员鉴权。
  - **P0-3**：`prepareSyncRoute` 复用 `validateRoute` 消除 15 行重复 TCP 校验与规则漂移；清理零使用死字段 `RouteSyncConfirmResp.message`（`reserved 1` 并重跑 `task proto`）。
  - **P0-4**：将 `web/src/views/route/routeDomain.ts`（及测试）迁入 `web/src/components/route/` 消除组件对视图的反向依赖（无兼容 re-export）；`TraefikRoutePage.vue` 本地搜索不再触发远端 Traefik API 重拉；`RouteDetail.vue` 保存后直接消费 `PUT` 返回的 `RouteResp`，去掉多余二次 `GET`。
  - **P1-1**：合并 `RouteFormDialog.vue` 重复的双 `<RouteManagedTargetSelect>` 块；抽取共享 `RouteCertificateSummaryCard.vue` 供 `RouteDetail.vue` 与 `RouteFormDialog.vue` 复用；抽取 `RoutePage.vue` 与 `TraefikRoutePage.vue` 共用的项目就绪守卫逻辑/模板。
  - **P1-2**：精简 `sql/query/route/route.sql` 与 `internal/repository/impl/sqlc/route/repository.go`，收敛 22 参数 `routeCommon` 与 5 个重复行映射包装。
  - **P1-3**：优化 `componentPortConflict` 改用 `ServiceReader.ListServicesByProject` 一次获取运行中服务，消除 `ListApplications` + 逐应用 `ListServicesByApplication` 嵌套循环；同时评估精简 `EnableRoute`/`DisableRoute` HTTP 路径冗余富化（不破坏既有 HTTP/MCP 契约）。
- **明确不做（控制边界）**：
  - 不修改数据库表结构与已执行迁移 `000001`–`000068`。
  - 不破坏既有 HTTP `POST /enable`、`/disable` 线协议形态（MCP 继续返回完整 `RouteView`）。
  - 不删除 `verifySyncRoute` 的发布前二次读库并发防护校验。
  - 不跨领域重构 `deployment`，不在本轮全局封装 `AppSwitch` / `AppToolbar` 替换全站 `reka-ui` 原语。

## Acceptance criteria / 验收标准

- A01：`Service.ListTraefikRoutes` 完整保留 `Protocol`、`TLSConfig` 及 `Entrypoints` 拷贝，单测覆盖字段透传。
- A02：全仓不存在 `resolveGatewayForRoute` 别名；`ListRoutes` / `RouteForUser` / `CreateRoute` / `UpdateRoute` / `EnableRoute` / `DisableRoute` 在网关查询出现真实 DB 错误时返回内部错误（仅忽略 `ErrNotFound`）；Let's Encrypt 创建/更新与同步预览/确认不再重复执行无意义鉴权或重复查网关配置。
- A03：`prepareSyncRoute` 复用 `validateRoute` 无重复 TCP 校验分支；`proto/orbit/v1/route/route.proto` 中 `RouteSyncConfirmResp` 不再包含活跃 `message` 字段（标为 `reserved 1;`）且 Go/TS 生成产物同步更新。
- A04：`sql/query/route/route.sql` 与 `routerepo` 消除 22 参数 `routeCommon` 及重复行映射样板；`componentPortConflict` 改用 `ListServicesByProject` 减少按应用嵌套查库，仓储与用例测试全通过。
- A05：前端 `routeDomain.ts`/`.test.ts` 已迁至 `web/src/components/route/` 且无反向导入与兼容 re-export；`TraefikRoutePage.vue` 搜索仅本地过滤不重拉 API；`RouteDetail.vue` 保存后不重复发 `GET /api/route/:id`。
- A06：`RouteFormDialog.vue` 合并为单一 `<RouteManagedTargetSelect>` 块；新增共享 `RouteCertificateSummaryCard.vue` 供 `RouteDetail.vue` 与 `RouteFormDialog.vue` 复用；`RoutePage.vue` 与 `TraefikRoutePage.vue` 复用项目就绪检查，前端单测全绿零警告。
- A07：全量门禁 `task check`、`go test -count=1 ./cmd/... ./internal/... ./sql`、前端 `format` / `lint:fix` / `typecheck` / `test` 及 `git diff --check` 全部通过。

## Workload and decomposition / 工作量与拆分

- 后端（Proto/SQLC/Repository/Usecase/Handler/Go 测试）与前端（`web/src/` 非生成组件、页面与单测）写范围完全正交，拆为 `T01`（后端）与 `T02`（前端）并行执行，完成后由主责执行 `T03` 跨端集成审查与全量门禁验收。

## Questions and decisions / 未决问题与决定

- **范围与控制边界确认**：频道 `0SHXCV9H8036B` `seq: 53` 给出 P0（4 项）、P1（3 项）及 4 条控制边界；用户在 `seq: 54` 明确确认「已经提交；采纳建议，记录任务，派发工作，统筹验收」。
- **目标分支与基线**：基于主目录 `D:/SourceCodes/mywork/pomelo-orbit` 的 `develop`（`ead054c4`）新开独立分支 `refactor/route-entropy`，与已提交的 `refactor/environment-entropy`（`e07b8ba3`）隔离。

## Risks and review / 风险与审查记录

- **风险**：
  - `T01` 删除 `RouteSyncConfirmResp.message` 后需运行 `task proto` 刷新 `web/src/gen/proto/orbit/v1/route/route.ts`，`T02` 严禁触碰 `web/src/gen/` 以避免并行冲突；
  - `componentPortConflict` 改用 `ListServicesByProject` 时需同步更新 `internal/application/route/usecase/` 下的相关测试 fake；
  - `RoutePage.vue` 与 `TraefikRoutePage.vue` 抽共用项目就绪检查时需保持切项目竞态防护（`projectStore.activeProjectId !== projectId`）与路由跳转参数一致。
- **授权来源**：Conflua 频道 `0SHXCV9H8036B` `seq: 54`（用户 `0SHXCVD7000CA` 授权 SpecFlow 留痕、新开分支、Lead 派发实施与统筹验收）。
