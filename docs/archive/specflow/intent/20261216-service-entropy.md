# Intent / 意图：service-entropy

最后修改时间: 2026-12-16 21:10:00

## Review status / 审查状态

Accepted

## Background and goals / 背景与目标

- 完成 `artifact`、`environment`、`route`、`gateway` 四个领域的熵减收口后，本轮切入 CD 应用交付主线的核心枢纽 **`service`** 领域。
- 基于真实源码摸底，本轮旨在消除后端双倍 DB 鉴权与校验、重复计划哈希计算、`SelectServiceDeploymentVersion` 无谓富化、`CopyService` 冲突校验滞后、大面积零引用死代码/死契约及 17 参数行映射；同时修复前端三大服务页面的异步加载竞态与路由/项目切换漏响应缺陷，去重跨页复制的 Deploy/Stop 弹窗，拆解 3 个 840–1168 行巨石页面并补齐轻量单测。

## Scope / 范围

- **纳入本轮（P0 + P1）**：
  - **P0-1（后端）**：消除 `CreateService` → `CreateServiceFromDefinition` 双倍 DB 鉴权/校验（6 次重复查询）；`serviceView` 直接复用 `deploymentsvc.BuildEffectiveServicePlan` 返回的 `hash`，去除二次 `EffectiveServicePlanHash` 重算；抽取内部写核心 `updateServiceVersion`，使 `SelectServiceDeploymentVersion` 不再触发无谓 `serviceView` 富化与额外回查。
  - **P0-2（后端）**：修复 `CopyService.Copy` 校验顺序，将目标项目 `ServiceByProjectAndCode` 冲突检查前移到 `CopyApplication` 之前，实现 fail-fast 并消除无外层事务调用时的孤立应用残留风险。
  - **P0-3（后端）**：清除全仓零生产调用的废弃契约与死代码：删除 `proto/orbit/v1/service/service.proto` 中零引用的空消息 `ServiceRestartReq`（重跑 `task proto`）；删除 SQL/Repository 中全仓 0 调用的 `UpsertService` + `UpdateService` SQL、`UpdateServiceAfterDeploy` 与 `UpdateServiceComponentSource` SQL（重跑 `task sqlc`）；删除 `service/usecase` 中 0 调用的 `PrimaryServiceByApplication` 及已废弃的 `AlignComponentMappingsToVersion` / `alignServiceComponents`（同步清理维持它的旧单测）。
  - **P0-4（前端）**：修复 `ServicePage.vue`、`ServiceDetail.vue` 与 `ServiceComponentDetail.vue` 的异步加载竞态与切项目/路由参数漏响应缺陷（`ServicePage` `fetchServices` 引入请求序号防护与切项目弹窗重置；`ServiceDetail` `load()` 与 `copyTargetProjectId` 目录加载引入请求序号防护并响应 `activeProjectId` 变化；`ServiceComponentDetail` 将 `serviceId`/`componentId` 改为响应式 `computed`、引入加载竞态防护，且 `save()` 直接消费 `updateComponent` 返回值避免冗余双接口重拉）。
  - **P0-5（前端）**：消除 `ServicePage.vue` 与 `ServiceDetail.vue` 高度重复的 Deploy 弹窗与 Stop 弹窗（约 260 行重复模板与逻辑），提取为共享组件 `web/src/components/service/ServiceDeployDialog.vue` 与 `web/src/components/service/ServiceStopDialog.vue`。
  - **P1-1（后端）**：`sql/query/service/service.sql` 中 `ListServicesByProject` 与 `ServiceListItemById` 改用 `sqlc.embed`，消除 `servicerepo` 17 参数 `serviceListFrom`；`servicerepo` 所有读写路径统一经 `sqlcommon.TranslateError(err)` 映射错误。
  - **P1-2（后端）**：将 784 行 `service/usecase/service.go` 按职责拆分为 `service.go`、`overlay.go`、`definition.go`；去除冗余 `type serviceStore interface{ repository.ServiceStore }` 壳层，清理 `handler/service/handler.go` 未使用的 `logger` 字段（保留 `New(_ *slog.Logger, ...)` 全站签名约定）；补齐关键纯单测与仓储 `sqlc.embed` 测试。
  - **P1-3（前端）**：拆解三大巨石页（`ServicePage.vue` 抽离 `ServiceCreateDialog.vue`；`ServiceDetail.vue` 抽离 `ServiceCopyDialog.vue`、`ServiceBasicEditDialog.vue`、`ServiceComposePreviewDrawer.vue`；`ServiceComponentDetail.vue` 抽离纯逻辑 `serviceComponentOverlay.ts` 与 `ServiceComponentEndpointDialog.vue`），并按 `best-practices:frontend-unit-testing` 补齐轻量单测（零警告）。
- **明确不做（控制边界）**：
  - 严禁修改 `sql/migration/`（`000001`–`000068`）及 `sql/schema/`。
  - 保留 `/api/service` 全部既有 HTTP 路由与 `ServiceResp` / `ServiceComponentDetailResp` / `ServiceComponentOverlayUpdateReq` / `ServiceDeployReq` / `ServiceCopyReq` 既有字段编号与语义；仅删除零引用空消息 `ServiceRestartReq`。
  - 保留 `UpdateServiceStatus`（避免跨领域触碰 `deployment` 与 `route` 集成测试）；保留 MCP `cd_service_tools.go` 工具名与输出键结构；保留与 `compose_renderer.go` 一致的 `RuntimeContainerName` 口径；不扩展重构 `deployment` 或 `application`。
  - 不触碰 `web/src/components/ui/`，不做全站 `reka-ui` 封装或全站 i18n 大改造；不触碰 `D:/SourceCodes/mywork/pomelo-orbit-1216`；不新开分支，未经授权不执行 `git commit` / `git push`。

## Acceptance criteria / 验收标准

- A01：`CreateService` 不重复调用 `Application`/`Version`/`ServiceByProjectAndCode`；`serviceView` 直接复用 `BuildEffectiveServicePlan` 返回的 `hash`；`SelectServiceDeploymentVersion` 不触发 `serviceView` 富化；单测覆盖断言调用次数。
- A02：`CopyService.Copy` 在调用 `CopyApplication` 之前即检查目标项目 `ServiceByProjectAndCode` 冲突（冲突时 `CopyApplication` 调用次数为 0，单测覆盖）。
- A03：全仓零残留 `ServiceRestartReq`、`UpsertService`、`UpdateServiceAfterDeploy`、`UpdateServiceComponentSource`、`PrimaryServiceByApplication`、`AlignComponentMappingsToVersion`；Proto 与 SQLC 生成产物同步刷新。
- A04：`sql/query/service/service.sql` 与 `servicerepo` 消除 17 参数 `serviceListFrom` 并统一 `sqlcommon.TranslateError`；`service/usecase` 按职责拆分为 `service.go`/`overlay.go`/`definition.go`，`handler/service/handler.go` 清理未使用 `logger` 字段；仓储与用例测试全通过。
- A05：`ServicePage.vue`、`ServiceDetail.vue`、`ServiceComponentDetail.vue` 均具备异步请求序号竞态防护与路由/项目切换响应；`ServiceComponentDetail.vue` 保存后直接消费返回组件不再重拉双接口；共享 `ServiceDeployDialog.vue` 与 `ServiceStopDialog.vue` 在 `web/src/components/service/` 被两页复用。
- A06：三大巨石页完成弹窗/抽屉/纯 overlay 逻辑拆解，补齐共享 Deploy/Stop 弹窗、`serviceComponentOverlay.ts` 及 `ServicePage.vue`/`ServiceDetail.vue` 轻量单测，全量前端单测零警告通过。
- A07：主目录 `D:/SourceCodes/mywork/pomelo-orbit` 全量门禁 `task check`、`go test -count=1 ./cmd/... ./internal/... ./sql`、前端 `format` / `lint:fix` / `typecheck` / `test` 与 `git diff --check` 全部通过。

## Workload and decomposition / 工作量与拆分

- 后端（Proto/SQLC/Repository/Usecase/Handler 与 Go 测试）与前端（`web/src/components/service/`、`web/src/views/service/` 与轻量单测）写范围正交，拆分为 `T01`（后端）与 `T02`（前端）并行执行，完成后由主责执行 `T03` 跨端真实 diff 审查与全量门禁验收。

## Questions and decisions / 未决问题与决定

- **范围与分支确认**：频道 `0SJ0T1CXC0381` `seq: 11` 给出 `service` P0 + P1 与控制边界清单；用户在 `seq: 12` 明确确认「采纳建议，不新开分支，记录任务 `$conflua:specflow`，派发工作，统筹验收」。
- **目标分支与基线**：直接在主目录 `D:/SourceCodes/mywork/pomelo-orbit` 当前分支 `develop`（基线 `2c3165ad`）实施，不新开分支。

## Risks and review / 风险与审查记录

- **风险**：
  - `T01` 删除 `ServiceRestartReq` 后运行 `task proto` 会刷新 `web/src/gen/proto/orbit/v1/service/service.ts`，`T02` 严禁触碰 `web/src/gen/*` 以避免并行冲突；
  - `sqlc.embed` 在 `service.sql` 中使用别名表（`FROM service s`）时需以 `task sqlc` 生成结果为准验证字段名；
  - `ServiceComponentDetail.vue` 改为消费 `updateComponent` 返回值后，需确保 `detail.value.service_component` 与草稿状态（含 `savedEnvironmentRows`）同步刷新，不破坏已有挂载/环境变量/资源/端点编辑行为。
- **授权来源**：Conflua 频道 `0SJ0T1CXC0381` `seq: 12`（用户 `0SJ0T1D1C03RM`）。
