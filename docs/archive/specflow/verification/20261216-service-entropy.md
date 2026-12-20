# Verification / 验证：service-entropy

最后修改时间: 2026-12-16 21:24:00

## Review status / 审查状态

Accepted

## Scope and integration / 范围与集成

- **权威工作区与基线**：`D:/SourceCodes/mywork/pomelo-orbit`，当前分支 `develop`（基线 `2c3165ad`，按用户要求不新开分支）。
- **范围与控制边界核对**：
  - 全量既有文件差异 `17 files changed, 922 insertions(+), 2379 deletions(-)` + 新增 2 个后端文件（`internal/application/service/usecase/{definition.go,overlay.go}`）+ 新增 13 个前端文件（`web/src/components/service/{ServiceDeployDialog.vue,ServiceDeployDialog.test.ts,ServiceStopDialog.vue,ServiceStopDialog.test.ts}`、`web/src/views/service/components/{ServiceCreateDialog.vue,ServiceCopyDialog.vue,ServiceBasicEditDialog.vue,ServiceComposePreviewDrawer.vue,ServiceComponentEndpointDialog.vue}`、`web/src/views/service/{serviceComponentOverlay.ts,serviceComponentOverlay.test.ts,ServicePage.test.ts,ServiceDetail.test.ts}`）+ SpecFlow 记录文档。
  - `sql/migration/`、`sql/schema/`、`web/src/components/ui/`、`internal/application/deployment/`、`internal/application/gateway/`、`internal/application/route/` 零变更；保留 `/api/service` HTTP 路由、MCP service 工具、跨领域复用的 `UpdateServiceStatus` 与 `servicehandler.New(_ *slog.Logger, ...)` 构造器签名；未触碰 `D:/SourceCodes/mywork/pomelo-orbit-1216`。
  - 残余符号全仓检索（`ServiceRestartReq|UpsertService|UpdateServiceAfterDeploy|UpdateServiceComponentSource|PrimaryServiceByApplication|AlignComponentMappingsToVersion|alignServiceComponents`）：`0 matches`。
- **子任务审查与集成**：
  - `T01`（`0SJ14G3WC02AY` / `T01-r1-20261216-2110`，`后端开发`）：逐文件核对 Proto/SQLC/Repository/Usecase/Handler 及新增/更新单测真实 diff，确认重复查库/重算/富化消除、`CopyService.Copy` 前置冲突校验、`sqlc.embed(s)` 全列投影、错误统一翻译与 `service.go` 拆分实现准确，已验收并置 `done`。
  - `T02`（`0SJ14G4G002AJ` / `T02-r1-20261216-2110`，`前端开发`）：逐文件核对共享 Deploy/Stop 弹窗、三页异步竞态与路由/项目切换防护、`ServiceComponentDetail` 单接口保存复用、三大巨石页拆解（`ServicePage` 841→434 行、`ServiceDetail` 913→465 行、`ServiceComponentDetail` 1168→918 行）及 5 份轻量单测，确认未触碰 `web/src/gen/` 与 `web/src/components/ui/`，已验收并置 `done`。
  - `T03`（`0SJ14H2VW02M0` / `T03-r1-20261216-2120`，主责 `产品`）：跨端合流后独立复跑全量质量门禁全部通过，已置 `done`。

## Acceptance results / 验收结果

| 验收 ID | 结果 | 证据或未满足原因 |
| --- | --- | --- |
| A01 | 通过 | `internal/application/service/usecase/service.go` 抽取 `validateServiceCreateTarget` 与 `createValidatedService` 供 `CreateService` / `CreateServiceFromDefinition` 共用，消除 `CreateService` 6 次重复查库（`TestCreateServiceValidatesAndChecksConflictsOnce` 断言各仅调用 1 次）；`serviceView` 直接复用 `deploymentsvc.BuildEffectiveServicePlan` 返回的 `hash`；抽取 `updateServiceVersion` 供 `UpdateServiceBasic` 与 `SelectServiceDeploymentVersion` 共用，`TestSelectServiceDeploymentVersionSkipsServiceViewEnrichment` 验证不再触发 `serviceView` 富化与额外回查。 |
| A02 | 通过 | `internal/application/service/usecase/copy.go` 将目标项目 `ServiceByProjectAndCode` 冲突校验前移至 `CopyApplication` 之前；`copy_test.go` `TestCopyServiceRejectsConflictAndLatestTopologyChange` 验证目标 `code` 冲突时 `CopyApplication` 调用次数为 `0`。 |
| A03 | 通过 | 删除零引用 `ServiceRestartReq`（刷新 `service.pb.go` 与 `web/src/gen/proto/orbit/v1/service/service.ts`）、`UpsertService` + `UpdateService` SQL、`UpdateServiceAfterDeploy`、`UpdateServiceComponentSource` SQL（刷新 `service.sql.go` 与 `querier.go`）、`PrimaryServiceByApplication` 与 `AlignComponentMappingsToVersion` / `alignServiceComponents`（同步清理旧单测）；完整保留 `UpdateServiceStatus`；全仓检索 0 残留。 |
| A04 | 通过 | `sql/query/service/service.sql` `ListServicesByProject` 与 `ServiceListItemById` 改用 `sqlc.embed(s)`，消除 `repository.go` 17 参数 `serviceListFrom` 并复用 `serviceFrom(row.Service)`，全部读写错误经 `sqlcommon.TranslateError(err)` 映射（`TestServiceListProjectionEmbedsAllServiceColumns` 覆盖全列投影与 `ErrNotFound`）；原 784 行 `service.go` 拆分为 `service.go`（455 行）、`overlay.go`（199 行）、`definition.go`（75 行），删除冗余 `serviceStore` 壳层并清理 `handler/service/handler.go` 未使用 `logger` 字段。 |
| A05 | 通过 | `ServicePage.vue`、`ServiceDetail.vue`、`ServiceComponentDetail.vue` 及对应弹窗全部补齐递增请求序号（`loadRequestSeq` / `openRequestSeq` / `versionRequestSeq` / `directoryRequestSeq`）与 `onUnmounted` 失效防护；`ServiceDetail` 与 `ServiceComponentDetail` 转为响应式路由/项目监听并同步关闭弹窗/抽屉；`ServiceComponentDetail.save()` 直接消费 `updateComponent` 返回的 `ServiceComponentResp` 刷新视图与草稿，不再重拉双接口；共享 `ServiceDeployDialog.vue` 与 `ServiceStopDialog.vue` 收拢两页约 260 行重复模板与状态逻辑。 |
| A06 | 通过 | 抽离 `ServiceCreateDialog.vue`、`ServiceCopyDialog.vue`、`ServiceBasicEditDialog.vue`、`ServiceComposePreviewDrawer.vue`、`ServiceComponentEndpointDialog.vue` 与纯逻辑模块 `serviceComponentOverlay.ts`；新增 5 个前端轻量单测文件（`ServiceDeployDialog.test.ts`、`ServiceStopDialog.test.ts`、`serviceComponentOverlay.test.ts`、`ServicePage.test.ts`、`ServiceDetail.test.ts`），service 域 9 files / 24 tests 与全量 80 files / 313 tests 均零警告通过。 |
| A07 | 通过 | 主目录 `D:/SourceCodes/mywork/pomelo-orbit` 独立复跑 `task check`、`go test -count=1 ./cmd/... ./internal/... ./sql`、前端 `format`/`lint:fix`/`typecheck`/`test` 及 `git diff --check` 全部通过。 |

## Check results / 检查结果

| 命令或检查 | 实际结果或未运行原因 |
| --- | --- |
| `task check`（`D:/SourceCodes/mywork/pomelo-orbit`） | 通过（58s，`vue-tsc --noEmit`、`eslint src --cache`、`prettier --check`、`golangci-lint config verify`、`golangci-lint fmt --diff`、`golangci-lint run ./cmd/... ./internal/... ./sql`：`0 issues.`） |
| `go test -count=1 ./cmd/... ./internal/... ./sql` | 通过（15s，全部有测包 `ok`，含 `service/usecase` 1.085s、`sqlc/service` 1.256s、`handler/service` 1.071s、`mcp/orbit` 2.030s、`deployment/usecase` 1.612s、`database` 5.569s 等） |
| `cd web && corepack pnpm format && corepack pnpm lint:fix && corepack pnpm typecheck` | 通过（exit 0，`All matched files use Prettier code style!`） |
| `cd web && corepack pnpm test --reporter=default --silent=false --no-color` | 通过（`Test Files 80 passed (80)`，`Tests 313 passed (313)`，零警告，2.81s） |
| `git diff --check` | 通过（exit 0） |
| 残余符号全仓检索 | 通过（`0 matches`） |

## Risks and conclusion / 风险与结论

- **结论**：`service-entropy`（`T01`–`T03`）全部验收项 `A01`–`A07` 均已满足，全量质量门禁全绿，代码体量净减且结构显著收敛，具备提交条件。
- **未执行动作**：按要求未新开分支，未执行 `git commit` / `git push`，等待用户确认后续提交操作。
- **建议提交信息**：
  ```text
  refactor(service): deduplicate usecase queries, remove dead contracts, and split frontend views

  - Deduplicate CreateService validation/conflict checks, reuse effective plan hash in serviceView, and skip view enrichment in SelectServiceDeploymentVersion
  - Check target project service code conflict before copying application in CopyService.Copy
  - Remove unused ServiceRestartReq proto, UpsertService/UpdateService/UpdateServiceAfterDeploy/UpdateServiceComponentSource queries, and dead service usecase methods
  - Embed service columns in list queries, normalize sqlcommon.TranslateError in servicerepo, and split service usecase into cohesive files
  - Guard async load/route/project races, extract shared ServiceDeployDialog/ServiceStopDialog and view subcomponents, and add unit tests
  ```
