# Intent / 意图：application-entropy

最后修改时间: 2026-12-16 22:04:00

## Review status / 审查状态

Accepted

## Background and goals / 背景与目标

- 完成 `artifact`、`environment`、`route`、`gateway`、`service` 五个领域的熵减收口后，本轮切入 `service` 与 `gateway` 的直接上游基础域 **`application`**（后端 15 文件 / 3,661 行 / 7 测；前端 13 文件 / 6,884 行 / 仅 2 测；合计 10,545 行）。
- 基于真实源码摸底，本轮旨在消除后端仓储写路径缺失 `sqlcommon.TranslateError` 导致的 500 泄露、`UpdateApplication` 漏检名称冲突、`CreateApplicationFromDefinition` 校验前落库、`CopyApplication` 空版本 panic、`DeleteVersion` 缺依赖静默放行、单次组件更新 3 轮重复鉴权查库与多余 SQL/summary 更新、重复查询与 157 行转发壳层及 868/685 行巨石文件；同时修复前端三大详情页非响应式路由参数导致的原位导航失效、全页异步竞态、错误提示错位与本地搜索被重拉打断等真实缺陷，清理不可达死分支，抽离 6 套跨页重复弹窗/抽屉，拆解 2,763 / 1,321 / 934 行三大巨石页并补齐轻量零警告单测。

## Scope / 范围

- **纳入本轮（P0 + P1）**：
  - **P0-1（后端：错误翻译、写前校验与 Panic 修复）**：
    - `applicationrepo` 全量读写方法统一经 `sqlcommon.TranslateError(err)` 映射错误，使 `RemoveApplication` 的 `errors.Is(err, repository.ErrReferenced)` 真正生效，并在 `CreateVersion` / `CreateVersionFromDefinition` / `UpdateVersion` / `ForkVersion` 中将 `repository.ErrConflict`（`UNIQUE(application_id, label)`）映射为 `KindValidation` / `KindConflict` 而非 500 `KindInternal`。
    - `UpdateApplication` 补齐 `ensureApplicationNameAvailableExcept`（防止触发 `uq_application_project_name` 返 500），并统一 `code` 校验正则为 `^[a-z][a-z0-9-]*$`。
    - `CreateApplicationFromDefinition` 改为先完成 `input.Versions` 全量校验与拓扑规划后再写入 `application` 与版本，校验失败零写入。
    - `CopyApplication` 显式校验 `len(definition.Versions) == 0` 返回 `KindValidation`，修复源应用无版本时的切片越界 panic。
    - `DeleteVersion` 在 `service` reader 未注入时改为 fail-closed 返回 `KindInternal`（与 `RemoveApplication` 一致），杜绝静默跳过服务引用检查。
  - **P0-2（后端：消除高频写路径 3x 重复查库与多余 SQL）**：
    - 消除 `updateVersionComponentGroup`（全部 9 个组件更新端点）中 3 轮重复 `Project()` + `IsProjectMember()` + `Version()` 及重复加载组件；同步消除 `DeleteVersionComponent` 及 `Create/Update/Publish/Unpublish/ForkVersion`、`CreateVersionComponent` 写后重调 `VersionForUser`/`VersionComponentForUser` 的重复鉴权查库。
    - `applicationrepo.UpdateVersionComponentBasic` 将同表 3 条串行 `UPDATE`（basic / command / entrypoint）合并为单条 `UpdateVersionComponentBasic` SQL，删除 `UpdateVersionComponentCommand` 与 `UpdateVersionComponentEntrypoint`。
    - 仅在会变更 `Name` 或 `Image` 的写入路径（`CreateVersionComponent`、`UpdateVersionComponentBasic`、`DeleteVersionComponent`、`replaceVersionComponents`）更新 `component_summary`，消除 `UpdateVersionComponentIdentity` 与 7 个子配置分组每次额外触发的全表读取 + `UPDATE version`。
  - **P0-3（前端：修复详情页非响应式路由参数与全页异步竞态）**：
    - `VersionDetail.vue`、`VersionComponentDetail.vue`、`ApplicationDetail.vue` 均将 `route.params.*`（及 prop）改为响应式 `computed`，监听 `[routeParam, activeProjectId]` 并在切换时重置并关闭打开中的弹窗/抽屉，同时为所有异步加载路径引入递增请求序号与 `onUnmounted` 失效防护。
    - `ApplicationPage.vue` 补齐 `watch(() => projectStore.activeProjectId)`、请求序号防护与切项目关闭弹窗；`ApplicationDetail.vue` 修复 `loadVersions` 页码回退递归触发双次 `loadVersionDetails` 及 `loadVersionDetails` 切项目早退致 `'loading'` 永久卡死；`VersionsPage.vue` 补齐请求序号、`activeProjectId` 核对与 `onUnmounted` 守卫（防切走后被 `router.replace` 拉回 `/versions`）；Compose 预览抽屉补齐请求序号防护。
  - **P0-4（前端：修复真实交互/校验缺陷与保存后多余重拉）**：
    - `VersionDetail.vue` 将错放在 Compose Preview 抽屉的 `basicSubmitError` 移回 Edit Basic 弹窗，修正 `saveBasic` 允许纯空白 `label` 及未 `trim` 提交；移除 `VersionComponentsCard` 错误绑定的 `@search="fetchVersion"`（保留本地过滤，不触发整页卸载与双请求）；Fork 按钮补 `:disabled="operating"`；组件创建/编辑弹窗补齐 `entrypoint` 字段。
    - `VersionComponentDetail.vue` 修复 `pull_policy` 缺失 `:invalid`、Identity 弹窗不展示错误、Resources 弹窗 `resourcesFormError` 未赋值、`messageFor` 漏 `'devices'` 分支导致文案回落、以及校验与 `componentForm.ts` 之间 `trim` / `Number.isSafeInteger` 漂移；清理硬编码中文标题改用已有 i18n key；修正 `ApplicationPage.vue` kind badge tone 及 `ApplicationFormFields.vue` 硬编码 `model-value="standard"`。
    - `ApplicationDetail`（编辑应用 / 编辑版本 / 发布 / 取消发布）与 `VersionDetail.createComponent` 直接消费接口返回体更新本地状态，消除 4 处保存后多余重拉。
  - **P1-1（后端：清理重复 SQL、死代码与冗余壳层）**：
    - 删除与 `ApplicationByProjectAndName` / `ApplicationByProjectAndCode` 100% 重复的 `ApplicationByName` / `ApplicationByCode`（同步将全仓唯一测试调用 `internal/application/gateway/usecase/factory_integration_test.go:247` 切至 `ApplicationByProjectAndCode`，重跑 `task sqlc`）。
    - 删除 157 行纯转发壳层 `internal/application/application/usecase/stores.go`，`Service` 直接持有 `project` / `application` / `service` 窄字段。
    - 删除 `handler/application/mapper.go` 零生产调用的 `serviceResponse`（及 `handler_test.go` 对应旧测与 `servicev1` 导入），清理 `handler/application/handler.go` 未使用的 `logger` 字段（保留 `New(_ *slog.Logger, ...)` 签名）。
  - **P1-2（后端：拆分巨石仓储/用例、消除 19 参数映射与补齐单测）**：
    - `applicationrepo` 将 `appFrom`（7 参）与 `componentFromRow`（19 参）改为直接接收 `applicationsqlc.Application` / `applicationsqlc.VersionComponent` 结构体；868 行 `repository.go` 拆为 `repository.go`（Application / Version）与 `version_component.go`。
    - 685 行 `usecase/version.go` 拆为 `version.go`（版本生命周期）与 `version_component.go`（组件 CRUD 与转换）。
    - 补齐轻量单测与仓储测试，覆盖重名/重标签冲突映射、`DeleteApplication` 返回 `ErrReferenced`、`CreateApplicationFromDefinition` 失败零写入、`CopyApplication` 零版本守卫与组件更新单次鉴权查库计数断言。
  - **P1-3（前端：清理死分支、抽离跨页弹窗、拆解三大巨石页与补齐单测）**：
    - 删除 `VersionComponentDetail.vue` 全仓 0 入口的不可达 `isNew` 分支（~150 行）及 `componentForm.ts` 零调用的 `componentEnvRequestFromForm` / `'command'` 错误字面量；统一选项常量与字段校验至 `componentForm.ts`（删除 ~185 行重复校验）。
    - 在 `web/src/views/application/components/` 提取 6 套跨页共享弹窗/抽屉：`ApplicationEditDialog.vue`、`VersionFormDialog.vue`、`VersionForkDialog.vue`、`VersionPreviewDrawer.vue`、`ComponentBasicDialog.vue`、`ComponentIdentityDialog.vue`。
    - 将 2,763 行 `VersionComponentDetail.vue` 拆为页面编排（~350 行）+ 8 个按配置分组的 Section 组件（`ComponentHealthcheckSection` / `ComponentDependenciesSection` / `ComponentEndpointsSection` / `ComponentMountsSection` / `ComponentTmpfsSection` / `ComponentResourcesSection` / `ComponentDevicesSection` / `ComponentUlimitsSection`，消除多态 `recordDialogGroup` 巨型弹窗）；同步瘦身 `ApplicationDetail.vue`（1,321→~400 行）与 `VersionDetail.vue`（934→~260 行）。
    - 按 `best-practices:frontend-unit-testing` 扩展 `componentForm.test.ts`，新增 `versionTree.test.ts`、`ApplicationPage.test.ts`、`ApplicationDetail.test.ts`、`VersionDetail.test.ts`、`VersionComponentDetail.test.ts` 等轻量零警告单测。
- **明确不做（控制边界）**：
  - 严禁修改 `sql/migration/`（`000001`–`000068`）及 `sql/schema/`。
  - 保留全部 `/api/application`、`/api/version` HTTP 路由、MCP application 工具、`application.proto` / `version.proto` 被 `deployment` 消费的消息（本轮不动 `.proto`）、`web/src/api/application/application.ts` 既有导出、`applicationhandler.New` 构造器签名以及 `CopyApplication` 保留 `ArtifactId` 的既有语义。
  - 保留遗留 `/versions` 路由与 `VersionsPage.vue`（仅修复其异步竞态与 `router.replace` 越界跳转）。
  - 唯一跨目录改动为 `internal/application/gateway/usecase/factory_integration_test.go:247`（因删除重复 `ApplicationByCode` 切到等价的 `ApplicationByProjectAndCode`）；不触碰 `web/src/gen/*`、`web/src/components/ui/*`、`web/src/views/service/*`、`web/src/views/deployment/*`、`web/src/router/*` 及 `D:/SourceCodes/mywork/pomelo-orbit-1216`。
  - 不加兼容层与别名兜底；不新开分支，未经授权不执行 `git commit` / `git push`，不启停开发服务器。

## Acceptance criteria / 验收标准

- A01：`applicationrepo` 全部读写路径经 `sqlcommon.TranslateError(err)` 映射错误（`DeleteApplication` FK 冲突返回 `ErrReferenced`，版本重名标签冲突映射为 `KindValidation`/`KindConflict`）；`UpdateApplication` 拦截同项目重名并统一 `code` 正则；`CreateApplicationFromDefinition` 在版本校验失败时零写入；`CopyApplication` 在源应用无版本时返回 `KindValidation` 而非 panic；`DeleteVersion` 在 `service` reader 缺失时 fail-closed；单测与仓储测试全覆盖。
- A02：`updateVersionComponentGroup`、`DeleteVersionComponent` 及版本写路径均消除重复鉴权查库（单测断言 `Project`/`IsProjectMember`/`Version` 仅调用 1 次）；`UpdateVersionComponentBasic` 合并为单条 SQL；非 `Name`/`Image` 更新路径不再额外触发 `updateComponentSummary`。
- A03：全仓零残留 `ApplicationByName`、`ApplicationByCode`、`UpdateVersionComponentCommand`、`UpdateVersionComponentEntrypoint`、`serviceResponse` 与 `usecase/stores.go`；`task sqlc` 生成产物同步刷新；`applicationrepo` 消除 7 参 `appFrom` 与 19 参 `componentFromRow` 并拆为 `repository.go` / `version_component.go`；`usecase/version.go` 拆为 `version.go` / `version_component.go`；`handler.go` 清理未使用 `logger` 字段。
- A04：`ApplicationPage`、`ApplicationDetail`、`VersionDetail`、`VersionComponentDetail`、`VersionsPage` 均具备响应式路由/项目参数监听、递增请求序号竞态防护与 `onUnmounted` 失效守卫（切项目/切路由同步关闭弹窗与抽屉，`loadVersionDetails` 不再卡死 `'loading'`，`VersionsPage` 卸载后不再 `router.replace`）。
- A05：修复 `VersionDetail` 中 `basicSubmitError` 错位、本地组件搜索误触发全页重拉、Fork 按钮缺 disabled、组件弹窗缺 `entrypoint` 与 `saveBasic` 空白校验；修复 `VersionComponentDetail` 校验与表单错误回显缺陷；消除 4 处保存后多余重拉；清理不可达 `isNew` 分支与 `componentForm.ts` 死代码。
- A06：抽离 6 套跨页共享弹窗/抽屉，拆解 `VersionComponentDetail`（8 个分组 Section）、`ApplicationDetail`、`VersionDetail` 三大巨石页；扩展 `componentForm.test.ts` 并补齐 `versionTree` 及各核心页面轻量单测，全量前端单测零警告通过。
- A07：主目录 `D:/SourceCodes/mywork/pomelo-orbit` 全量门禁 `task check`、`go test -count=1 ./cmd/... ./internal/... ./sql`、前端 `format` / `lint:fix` / `typecheck` / `test` 与 `git diff --check` 全部通过。

## Workload and decomposition / 工作量与拆分

- 后端（SQLC/Repository/Usecase/Handler 与 Go 测试）与前端（`web/src/views/application/` 与轻量单测）写范围 100% 正交（本轮不改 `.proto`，互不触碰 `web/src/gen/`），拆分为 `T01`（后端）与 `T02`（前端）并行执行，完成后由主责执行 `T03` 跨端真实 diff 审查与全量门禁验收。

## Questions and decisions / 未决问题与决定

- **范围与分支确认**：频道 `0SJ0T1CXC0381` `seq: 20` 给出 `application` P0 + P1 与控制边界清单；用户在 `seq: 21` 明确确认「采纳建议，不新开分支，记录任务 `$conflua:specflow`，派发工作，统筹验收」。
- **目标分支与基线**：直接在主目录 `D:/SourceCodes/mywork/pomelo-orbit` 当前分支 `develop`（基线 `a8fb4a89`）实施，不新开分支；保留 `/versions` 遗留页并仅修竞态与越界跳转。

## Risks and review / 风险与审查记录

- **风险**：
  - `VersionComponentDetail.vue`（2,763 行）拆分幅度大，拆分 8 个分组 Section 时必须完整保留全部表单控件 `id`、`aria-invalid`、`aria-describedby`、`role="alert"`、受控文件抽屉编辑、权限/挂载/设备/Healthcheck 校验与已有 i18n 行为，避免功能回退；
  - `applicationrepo` 为写路径补齐 `sqlcommon.TranslateError(err)` 后，需核对 `RemoveApplication` 与 `DeleteVersion` 及 `Create/Update/ForkVersion` 在 SQLite/MySQL/Postgres 下的错误映射语义一致；
  - 删除 `ApplicationByCode` 后需同步更新 `internal/application/gateway/usecase/factory_integration_test.go:247` 并跑通 `gateway` 集成测试。
- **授权来源**：Conflua 频道 `0SJ0T1CXC0381` `seq: 21`（用户 `0SJ0T1D1C03RM`）。
