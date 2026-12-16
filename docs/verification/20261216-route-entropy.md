# Verification / 验证：route-entropy

最后修改时间: 2026-12-16 20:08:00

## Review status / 审查状态

Accepted

## Scope and integration / 范围与集成

- **权威工作区与基线**：`D:/SourceCodes/mywork/pomelo-orbit`，分支 `refactor/route-entropy`，基线 `develop` @ `ead054c4`。
- **范围与控制边界核对**：
  - 全量既有文件差异 `19 files changed, 818 insertions(+), 1036 deletions(-)` + 新增 `web/src/components/route/` 下 6 个文件（迁入 `routeDomain.ts`/`.test.ts` + 新增 `RouteCertificateSummaryCard.vue`/`.test.ts` 与 `RouteProjectReadinessGate.vue`/`.test.ts`）+ SpecFlow 记录文档。
  - `sql/migration/`、`sql/schema/`、`web/src/components/ui/`、`internal/application/deployment/` 零变更；保留 HTTP `POST /enable`、`/disable` 线协议与 `verifySyncRoute` 发布前并发防护；未触碰 `D:/SourceCodes/mywork/pomelo-orbit-1216`。
  - 已淘汰符号与反向导入全仓检索（`resolveGatewayForRoute|routeCommon|routeFromRow|routeFromAll|routeFromEnabled|routeFromById|routeFromByProjectAndDomain` 及 `views/route/routeDomain`）：`0 matches`。
- **子任务审查与集成**：
  - `T01`（`0SJ0KKG3M02V1` / `T01-r1-20261216-1956`，`后端开发`）：逐文件核对 Proto/SQLC/Repository/Usecase/单测真实 diff，确认 `ListTraefikRoutes` 缺陷修复、`sqlc.embed(route)` 映射收口与 `componentPortConflict` 分页规避 `NormalizePage` 单页 100 上限，已验收。
  - `T02`（`0SJ0KKGTW02V6` / `T02-r1-20261216-1956`，`前端开发`）：逐文件核对反转依赖清零、两处无效请求移除、`RouteCertificateSummaryCard` 与 `RouteProjectReadinessGate` 竞态防护及 9 files / 22 tests 路由前端单测，已验收。
  - `T03`（`0SJ0KMERW02F8`，主责 `产品`）：跨端合流后独立复跑全量质量门禁全部通过。

## Acceptance results / 验收结果

| 验收 ID | 结果 | 证据或未满足原因 |
| --- | --- | --- |
| A01 | 通过 | `internal/application/route/usecase/service.go` `ListTraefikRoutes` 完整复制 `routeport.TraefikRouter`（含 `Protocol`、`TLSConfig` 及 `Entrypoints` 深拷贝）；`publication_test.go` `TestTraefikViewsCopyPortDataAndMapRequestFailures` 断言透传。 |
| A02 | 通过 | 删除 `resolveGatewayForRoute` 别名；新增 `optionalGatewayConfig` 仅忽略 `repository.ErrNotFound`、真实 DB 错误返回 `KindInternal`；`CreateRoute`/`UpdateRoute` 合并并复用 `gateway` 与 Let's Encrypt 校验；`loadSyncState` 移除重复成员鉴权；单测 `TestRouteViewsIgnoreMissingGatewayButPropagateGatewayErrors` 与 `TestLetsEncryptRouteLoadsGatewayOnceAndSyncChecksMembershipOnce` 验证通过。 |
| A03 | 通过 | `sync.go` `prepareSyncRoute` 复用 `validateRoute` 与 `validateRouteCertificateConfiguration` 并由 `TestPrepareSyncRouteValidatesTCPRouteThroughSharedValidateRoute` 覆盖；`route.proto` 将 `RouteSyncConfirmResp.message` 替换为 `reserved 1;` 并同步刷新 Go/TS 生成产物。 |
| A04 | 通过 | `sql/query/route/route.sql` 使用 `sqlc.embed(route)` 与 `SELECT *`，`routerepo` 收敛为 `routeFromModel`/`routeViewFromModel`；`tcp.go` `componentPortConflict` 改用 `ListServicesByProject` 分页查询并由 `TestComponentPortConflictUsesListServicesByProject` 验证；`EnableRoute`/`DisableRoute` 收拢至 `setRouteEnabled`。 |
| A05 | 通过 | `routeDomain.ts`/`.test.ts` 已迁至 `web/src/components/route/` 且旧路径删除（反向导入 0 matches）；`TraefikRoutePage.vue` `handleSearch()` 仅更新本地筛选；`RouteDetail.vue` `handleFormSaved` 直接消费返回 `RouteResp`。 |
| A06 | 通过 | `RouteFormDialog.vue` 合并为单一 `<RouteManagedTargetSelect>` 块；新增 `RouteCertificateSummaryCard.vue`/`.test.ts` 与 `RouteProjectReadinessGate.vue`/`.test.ts` 消除双处重复模板与逻辑；全量前端单测 70 files / 289 tests 零警告通过。 |
| A07 | 通过 | 主目录 `D:/SourceCodes/mywork/pomelo-orbit` 全量 `task check`、`go test -count=1 ./cmd/... ./internal/... ./sql`、前端 `format`/`lint:fix`/`typecheck`/`test` 与 `git diff --check` 全部通过。 |

## Check results / 检查结果

| 命令或检查 | 实际结果或未运行原因 |
| --- | --- |
| `task check`（`D:/SourceCodes/mywork/pomelo-orbit`） | 通过（`vue-tsc --noEmit`、`eslint src --cache`、`prettier --check`、`golangci-lint config verify`、`golangci-lint fmt --diff`、`golangci-lint run ./cmd/... ./internal/... ./sql`：`0 issues.`） |
| `go test -count=1 ./cmd/... ./internal/... ./sql` | 通过（全部有测包 `ok`，含 `route/usecase`、`sqlc/route`、`handler/route`、`mcp/orbit`、`project_handover`、`database` 等） |
| `cd web && corepack pnpm format && corepack pnpm lint:fix && corepack pnpm typecheck` | 通过（exit 0，`All matched files use Prettier code style!`） |
| `cd web && corepack pnpm test --reporter=default --silent=false --no-color` | 通过（`Test Files 70 passed (70)`，`Tests 289 passed (289)`，零警告，4.68s） |
| `git diff --check` | 通过（exit 0） |

## Risks and conclusion / 风险与结论

- **结论**：`route-entropy`（`T01`–`T03`）全部验收项 `A01`–`A07` 均已通过，缺陷已修复、冗余已收拢且全量质量门禁全绿，具备提交条件。
- **未执行动作**：按约定未执行 `git commit` / `git push` / 合并，等待用户确认提交策略。
- **建议提交信息**：
  ```text
  refactor(route): fix Traefik router fields and deduplicate ingress logic

  - Preserve Protocol and TLSConfig in ListTraefikRoutes and propagate gateway DB errors
  - Deduplicate route HTTPS/TCP validation, sync auth checks, SQLC row mappers, and port conflict lookup
  - Reserve unused RouteSyncConfirmResp.message field and regenerate Proto bindings
  - Fix frontend component-to-view reverse import, remove redundant fetches, and share route UI cards and readiness gate
  ```
