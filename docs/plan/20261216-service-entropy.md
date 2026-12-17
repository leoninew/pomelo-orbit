# Plan / 计划：service-entropy

最后修改时间: 2026-12-16 21:24:00

## Review status / 审查状态

Accepted

## Intent basis / 意图依据

- 意图文档：`docs/intent/20261216-service-entropy.md`（`Accepted`）
- 覆盖范围：`service` 领域 P0-1 ~ P0-5、P1-1 ~ P1-3 及全部控制边界（对应验收标准 `A01`–`A07`）。

## Technical decisions / 技术设计与决策

1. **消除重复查询、重复哈希与无谓富化（P0-1）**
   - 抽取内部辅助 `createValidatedService(ctx, projectId, app, version, code, input, components, env)`，供 `CreateService`（仅校验一次后直接写入）与 `CreateServiceFromDefinition` 共用，消除 `CreateService` 的 6 次重复 DB 查库。
   - `serviceView` 将 `plan, _, err := deploymentsvc.BuildEffectiveServicePlan(...)` 改为 `plan, hash, err := ...`，直接复用 `hash` 并删除二次 `EffectiveServicePlanHash(plan)` 调用。
   - 抽取内部写核心 `updateServiceVersion(ctx, userId, projectId, serviceId, versionId) (model.Service, error)`，`UpdateServiceBasic` 调用后再组装 `serviceView`，`SelectServiceDeploymentVersion` 直接返回 `model.Service`，消除无谓的 8+ 次富化查询与额外回查。

2. **前置 `CopyService.Copy` 冲突校验（P0-2）**
   - `internal/application/service/usecase/copy.go` 将 `s.service.service.ServiceByProjectAndCode(ctx, targetProjectId, definition.Service.Code)` 检查前移至 `s.application.CopyApplication(...)` 之前（`EnvironmentForUser` 已完成目标项目成员鉴权），并在 `copy_test.go` 补充断言冲突时 `CopyApplication` 零调用。

3. **清理废弃契约与死代码（P0-3）**
   - `proto/orbit/v1/service/service.proto` 删除零引用空消息 `ServiceRestartReq`，运行 `task proto` 刷新 `service.pb.go` 与 `web/src/gen/proto/orbit/v1/service/service.ts`。
   - `sql/query/service/service.sql`、`internal/repository/service.go`、`internal/repository/impl/sqlc/service/repository.go` 删除零引用的 `UpsertService` + `UpdateService` SQL、`UpdateServiceAfterDeploy` 与 `UpdateServiceComponentSource` SQL（保留跨领域测试仍在使用的 `UpdateServiceStatus`）。
   - `internal/application/service/usecase/service.go` 删除零调用的 `PrimaryServiceByApplication` 与已淘汰的 `AlignComponentMappingsToVersion` / `alignServiceComponents`（同步删除仅维持它的旧单测 `TestAlignComponentMappingsToVersionRewritesBoundServices`）。

4. **收口 `servicerepo` 17 参数映射、拆分 `service.go` 与补齐测试（P1-1 / P1-2）**
   - `sql/query/service/service.sql` 将 `ListServicesByProject` 与 `ServiceListItemById` 改用 `sqlc.embed`（以 `task sqlc` 实际验证），消除 `repository.go` 17 参数 `serviceListFrom`，改为复用 `serviceFrom(row.Service)`；`servicerepo` 全部读写错误统一经 `sqlcommon.TranslateError(err)` 映射。
   - 将 784 行 `internal/application/service/usecase/service.go` 拆分为 `service.go`（核心 CRUD/视图/守卫）、`overlay.go`（`normalizeOverlay`、`remapServiceComponents`、`overlayCommand` 等覆盖规则）、`definition.go`（`ServiceDefinitionForUser`、`CreateServiceFromDefinition`、`RemoveService`）；去除冗余 `type serviceStore interface{ repository.ServiceStore }` 壳层，清理 `handler/service/handler.go` 未使用的 `logger` 字段（保留 `New(_ *slog.Logger, ...)` 签名）。
   - 补齐 `service/usecase` 与 `servicerepo` 关键纯单测与持久化投影测试。

5. **前端竞态修复、共享 Deploy/Stop 弹窗、三大巨石页拆解与单测补齐（P0-4 / P0-5 / P1-3）**
   - 在 `web/src/components/service/` 新增共享组件 `ServiceDeployDialog.vue` 与 `ServiceStopDialog.vue`（收拢两页 260 行重复模板与逻辑，内聚版本加载、目录校验、`ensureProjectExecutionReady`、切项目自动关闭与请求序号防护）。
   - `ServicePage.vue`（841 行）：为 `fetchServices` 与 `handleCreateApplicationChange` 补充请求序号防护（含 `catch` 过期忽略与 `onUnmounted` 失效保护），切项目关闭打开中的弹窗；抽离 `web/src/views/service/components/ServiceCreateDialog.vue` 并复用共享 Deploy/Stop 弹窗。
   - `ServiceDetail.vue`（913 行）：`load()` 补充请求序号防护并同时监听 `[serviceId, () => projectStore.activeProjectId]`；抽离 `web/src/views/service/components/ServiceCopyDialog.vue`（含目标项目目录加载竞态防护）、`ServiceBasicEditDialog.vue`、`ServiceComposePreviewDrawer.vue` 并复用共享 Deploy/Stop 弹窗。
   - `ServiceComponentDetail.vue`（1168 行）：将 `serviceId` / `componentId` 改为响应式 `computed`，监听 `[serviceId, componentId, () => projectStore.activeProjectId]` 并引入加载序号防护；`save()` 直接消费 `updateComponent` 返回的 `ServiceComponentResp` 刷新 `detail` 与草稿状态（不再重拉双接口）；抽离纯逻辑 `web/src/views/service/serviceComponentOverlay.ts`（含单测）与 `web/src/views/service/components/ServiceComponentEndpointDialog.vue`。
   - 补齐 `ServiceDeployDialog.test.ts`、`ServiceStopDialog.test.ts`、`serviceComponentOverlay.test.ts`、`ServicePage.test.ts`、`ServiceDetail.test.ts` 轻量前端单测（零警告）。

## Implementation steps / 实施步骤

1. **并行实施阶段（Batch 1）**：`T01`（后端）与 `T02`（前端）写范围正交，同步派发实施。
2. **跨端集成与全量验收阶段（Batch 2）**：`T01` 与 `T02` 交付后，主责执行 `T03`，逐文件核对真实 diff、独立复跑全量门禁并落盘 `docs/verification/20261216-service-entropy.md`。

## Tasks and coordination / 子任务与协调

- 方案修订、权威协调根与主责：`r1` / `D:/SourceCodes/mywork/pomelo-orbit`（当前分支 `develop`，基线 `2c3165ad`，按要求不新开分支）/ 主责 `产品`（`0SJ0T41HW03P3`）
- 阶段授权：Conflua 频道 `0SJ0T1CXC0381` `seq: 12`（用户 `0SJ0T1D1C03RM` 明确授权采纳 P0 + P1、不新开分支、SpecFlow 记录任务、派发并统筹验收）

| ID | 任务文档 | 直接前置任务与版本要求 | 预期交付与验收归属 |
| --- | --- | --- | --- |
| T01 | `docs/task/20261216-service-entropy/T01-backend-service-entropy.md` | 无（基于 `develop` @ `2c3165ad`） | 后端 P0-1 ~ P0-3、P1-1、P1-2 代码/契约/生成物与 Go 测试；对应 `A01`–`A04` |
| T02 | `docs/task/20261216-service-entropy/T02-frontend-service-entropy.md` | 无（基于 `develop` @ `2c3165ad`） | 前端 P0-4、P0-5、P1-3 竞态修复、共享弹窗、巨石页拆解与轻量单测；对应 `A05`–`A06` |
| T03 | `docs/task/20261216-service-entropy/T03-integration-review-verification.md` | `T01`（`accepted`）、`T02`（`accepted`） | 跨端真实 diff 核验、全量门禁与 `docs/verification/20261216-service-entropy.md`；对应 `A07` |

| ID | 频道任务 ID | 执行状态 | 执行者 | 分配编号 | 工作基线或交付位置 | 审查结论或阻塞 |
| --- | --- | --- | --- | --- | --- | --- |
| T01 | `0SJ14G3WC02AY` | accepted | 后端开发（`0SJ0T53Y8010Y`） | `T01-r1-20261216-2110` | `D:/SourceCodes/mywork/pomelo-orbit` (`develop` @ `2c3165ad`) | 已逐文件审查真实 diff 与全部单测，验收通过（频道任务已置 `done`） |
| T02 | `0SJ14G4G002AJ` | accepted | 前端开发（`0SJ0T6H5401DJ`） | `T02-r1-20261216-2110` | `D:/SourceCodes/mywork/pomelo-orbit` (`develop` @ `2c3165ad`) | 已逐文件审查真实 diff 与 5 份新增轻量单测，验收通过（频道任务已置 `done`） |
| T03 | `0SJ14H2VW02M0` | accepted | 产品（`0SJ0T41HW03P3`） | `T03-r1-20261216-2120` | `D:/SourceCodes/mywork/pomelo-orbit` (`develop` @ `2c3165ad`) | 全量质量门禁与跨端核验全部通过，已落盘验证文档并置 `done` |

- **集成顺序与责任**：`T01` 与 `T02` 严格隔离写范围（`T01` 独占 `proto/`、`sql/query/service/`、`internal/` 与 `web/src/gen/proto/orbit/v1/service/service.ts`；`T02` 独占 `web/src/components/service/` 与 `web/src/views/service/`）；合流后由主责在 `T03` 统一执行全量门禁与验证落盘。
- **分配历史**：
  - `2026-12-16 21:10`：`T01`（`T01-r1-20261216-2110`）分配给 `后端开发`（`0SJ0T53Y8010Y`），频道任务 `0SJ14G3WC02AY`，授权依据 `seq: 12`。
  - `2026-12-16 21:10`：`T02`（`T02-r1-20261216-2110`）分配给 `前端开发`（`0SJ0T6H5401DJ`），频道任务 `0SJ14G4G002AJ`，授权依据 `seq: 12`。
  - `2026-12-16 21:20`：`T03`（`T03-r1-20261216-2120`）由主责 `产品`（`0SJ0T41HW03P3`）接手执行全量审查与验证，频道任务 `0SJ14H2VW02M0`。

## Checks and review / 检查与审查记录

- **验证文档**：`docs/verification/20261216-service-entropy.md`（`Accepted`）
- **跨端真实 diff 核验**：17 个修改文件（`922 insertions(+), 2379 deletions(-)`）+ 2 个新增后端文件 + 13 个新增前端文件 + SpecFlow 文档；残余符号检索 `0 matches`；严格遵守所有控制边界。
- **全量门禁实跑结果（2026-12-16，均在 `D:/SourceCodes/mywork/pomelo-orbit`）**：
  - `task check`：通过（58s，`golangci-lint`: `0 issues.`）
  - `go test -count=1 ./cmd/... ./internal/... ./sql`：通过（15s，全部有测包 `ok`）
  - `cd web && corepack pnpm format && corepack pnpm lint:fix && corepack pnpm typecheck`：通过（0 errors, 0 warnings）
  - `cd web && corepack pnpm test --reporter=default --silent=false --no-color`：通过（`80 files / 313 tests passed`，0 warnings，2.81s）
  - `git diff --check`：通过（exit 0）
