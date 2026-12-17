# Verification / 验证：application-entropy

最后修改时间: 2026-12-16 22:22:00

## Review status / 审查状态

Accepted

## Scope and integration / 范围与集成

- **权威工作区与基线**：`D:/SourceCodes/mywork/pomelo-orbit`，当前分支 `develop`（基线 `a8fb4a89`，按用户要求不新开分支）。
- **范围与控制边界核对（仅计入 `application-entropy` 变更集）**：
  - 既有文件差异 `27 files changed, 1914 insertions(+), 5644 deletions(-)`（净减 3,730 行）+ 新增 3 个后端文件（`internal/application/application/usecase/{version_component.go,service_test.go}`、`internal/repository/impl/sqlc/application/version_component.go`）+ 新增 21 个前端文件（6 套跨页共享弹窗/抽屉 + 8 个组件配置 Section + 7 个轻量单测文件）+ SpecFlow 记录文档。
  - `sql/migration/`、`sql/schema/`、`proto/`、`web/src/gen/`、`web/src/api/`、`web/src/router/`、`web/src/components/ui/`、`web/src/components/application/`、`web/src/views/service/`、`web/src/views/deployment/` 在本轮 `T01`/`T02` 范围内零变更；唯一跨目录改动为 `internal/application/gateway/usecase/factory_integration_test.go:247`（因删除重复 `ApplicationByCode` 切到等价的 `ApplicationByProjectAndCode`）；完整保留 `/versions` 遗留页并修复其竞态；未触碰 `D:/SourceCodes/mywork/pomelo-orbit-1216`。
  - **工作区并发变更提示**：审查 `git status` 时观测到同目录存在非本轮任务的并发未提交改动（`pipeline-cancel-workspace-safety` 与 `000069_git_clone_lock_cleanup` 迁移相关文件）；本轮严禁触碰、回滚或混入暂存，提交时仅精确暂存 `application-entropy` 路径。
  - 残余符号与硬编码中文全仓检索（后端 `ApplicationByName|ApplicationByCode|UpdateVersionComponentCommand|UpdateVersionComponentEntrypoint|serviceResponse|applicationUpdateCodePattern`；前端 `componentEnvRequestFromForm|\bisNew\b|recordDialogGroup|来源版本|编辑组件|编辑 Healthcheck|编辑 Resources`）：`0 matches`。
- **子任务审查与集成**：
  - `T01`（`0SJ1GVJ540279` / `T01-r1-20261216-2204`，`后端开发`）：逐文件核对 SQL/SQLC/Repository/Usecase/Handler 及新增/更新单测真实 diff，确认全量错误翻译（复用仓库既有哨兵 `repository.ErrDuplicate`/`ErrReferenced`/`ErrMissingReference`）、先校后写、零版本防 panic、单轮鉴权与单 SQL 更新实现准确，已验收并置 `done`。
  - `T02`（`0SJ1GVJTM03VR` / `T02-r1-20261216-2204`，`前端开发`）：逐文件核对 5 个页面与新建共享弹窗/抽屉及 8 个 Section 组件真实 diff，确认响应式路由/项目监听、竞态防护、缺陷修复、页面瘦身（`VersionComponentDetail` 2,763→489 行、`VersionDetail` 934→504 行、`ApplicationDetail` 1,321→959 行、`ApplicationPage` 451→392 行）及 9 份 application 轻量单测零警告通过，已验收并置 `done`。
  - `T03`（`0SJ1H3GZC011Q` / `T03-r1-20261216-2220`，主责 `产品`）：跨端合流后独立复跑全量质量门禁全部通过，已置 `done`。

## Acceptance results / 验收结果

| 验收 ID | 结果 | 证据或未满足原因 |
| --- | --- | --- |
| A01 | 通过 | `internal/repository/impl/sqlc/application/{repository.go,version_component.go}` 全量读写经 `sqlcommon.TranslateError` / `translateWriteError` / `translateDeleteError` 映射错误（`TestDeleteApplicationRejectsServiceReference` 断言 `ErrReferenced`，`TestApplicationAndVersionUniqueViolationsReturnErrDuplicate` 覆盖应用与版本唯一冲突）；`UpdateApplication` 补 `ensureApplicationNameAvailableExcept` 并统一 `code` 正则；`CreateApplicationFromDefinition` 先经 `planDefinitionVersions` 全量校验与拓扑规划再落库（`TestCreateApplicationFromDefinitionValidatesVersionsBeforeWriting` 6 组用例断言 0 写入）；`CopyApplication` 判空 `len(definition.Versions) == 0` 返回 `KindValidation`（`TestCopyApplicationRejectsApplicationWithoutVersions`）；`DeleteVersion` 缺 `service` reader 时 fail-closed（`TestDeleteVersionFailsClosedWithoutServiceReader`）；版本写路径 `ErrDuplicate` 映射为 `KindValidation`（`TestVersionWritePathsMapDuplicateLabelToValidation`）。 |
| A02 | 通过 | `updateVersionComponentGroup`、`DeleteVersionComponent` 与版本写路径均收敛为单次鉴权加载 + 内部视图读取（`TestVersionAndComponentWritesAuthenticateOnce` 精确断言 `Project`/`IsProjectMember`/`Version` 仅调用 1 次）；`sql/query/application/version.sql` 将 `entrypoint_json`/`command_json` 合入单条 `UpdateVersionComponentBasic` 并删除 2 条冗余 UPDATE；`TestUpdateVersionComponentBasicSingleSQLAndSelectiveSummaryRefresh` 验证 `UpdateVersionComponentIdentity`/`Env` 不触发 `component_summary` 重写。 |
| A03 | 通过 | 全仓零残留 `ApplicationByName`、`ApplicationByCode`、`UpdateVersionComponentCommand`、`UpdateVersionComponentEntrypoint`、`serviceResponse` 与 `usecase/stores.go`；`task sqlc` 刷新生成物且通过 `SELECT application.*` / `SELECT version_component.*` 消除 7 参 `appFrom` 与 19 参 `componentFromRow`；`applicationrepo` 拆分为 `repository.go`（325 行）+ `version_component.go`（544 行）；`usecase/version.go` 拆分为 `version.go`（407 行）+ `version_component.go`（360 行）；`handler/application/handler.go` 移除未使用 `logger` 字段并保留 `New` 签名。 |
| A04 | 通过 | `ApplicationDetail.vue`、`VersionDetail.vue`、`VersionComponentDetail.vue` 路由参数与 prop 改为响应式 `computed` 并监听 `[param, activeProjectId]` 同步关闭弹窗/抽屉；5 个页面及 `VersionPreviewDrawer.vue` 均具递增请求序号、`activeProjectId` 核对与 `onUnmounted` 失效守卫；修复 `ApplicationDetail` `loadVersions` 递归双拉与 `loadVersionDetails` 切项目早退卡死 `'loading'`；`VersionsPage.vue` 补齐防卸载后 `router.replace('/versions')` 拉回（`VersionsPage.test.ts` / `ApplicationPage.test.ts` / `ApplicationDetail.test.ts` / `VersionDetail.test.ts` / `VersionComponentDetail.test.ts` 覆盖）。 |
| A05 | 通过 | `VersionDetail.vue` 将 `basicSubmitError` 移回 `VersionFormDialog.vue` 并补空白校验与 `trim`，移除 `VersionComponentsCard` 错误绑定的 `@search="fetchVersion"`，Fork 按钮补 `:disabled="operating"`，组件弹窗统一含 `entrypoint`，错误回退改 `/applications`；`VersionComponentDetail.vue` 及子组件修复 `pull_policy` `:invalid`、Identity 内联显错、Resources `submitError`、`componentFormErrorMessage` `'devices'` 分支、Healthcheck 清空开关、删除后关弹窗与校验漂移并清除全部硬编码中文；修正 `ApplicationPage` kind badge tone 与 `ApplicationFormFields` `model-value`；消除 4 处保存后多余重拉；删除不可达 `isNew` 与 `componentForm.ts` 死代码。 |
| A06 | 通过 | 抽离 6 套跨页共享弹窗/抽屉（`ApplicationEditDialog` / `VersionFormDialog` / `VersionForkDialog` / `VersionPreviewDrawer` / `ComponentBasicDialog` / `ComponentIdentityDialog`）与 8 个组件配置 Section（消灭巨型多态 `recordDialogGroup`），`VersionComponentDetail.vue` 2,763→489 行（-82%）、`VersionDetail.vue` 934→504 行（-46%）、`ApplicationDetail.vue` 1,321→959 行（-27%）；`application` 域 9 份单测（35 tests）与全量 87 files / 328 tests 均零警告通过。 |
| A07 | 通过 | 主目录 `D:/SourceCodes/mywork/pomelo-orbit` 独立复跑 `task check`、`go test -count=1 ./cmd/... ./internal/... ./sql`、全量前端单测与范围 `git diff --check` 全部通过。 |

## Check results / 检查结果

| 命令或检查 | 实际结果或未运行原因 |
| --- | --- |
| `task check`（`D:/SourceCodes/mywork/pomelo-orbit`） | 通过（58s，`vue-tsc --noEmit`、`eslint src --cache`、`prettier --check`、`golangci-lint config verify`、`golangci-lint fmt --diff`、`golangci-lint run ./cmd/... ./internal/... ./sql`：`0 issues.`） |
| `go test -count=1 ./cmd/... ./internal/... ./sql` | 通过（27s，全部有测包 `ok`，含 `application/usecase` 1.393s、`sqlc/application` 1.978s、`handler/application` 1.098s、`gateway/usecase` 2.879s、`service/usecase`、`mcp/orbit` 5.007s、`database` 8.072s 等） |
| `cd web && corepack pnpm test --reporter=default --silent=false --no-color` | 通过（`Test Files 87 passed (87)`，`Tests 328 passed (328)`，零警告，3.28s） |
| `git diff --check`（`application-entropy` 全部路径） | 通过（exit 0） |
| 残余符号与硬编码中文全仓检索 | 通过（`0 matches`） |

## Risks and conclusion / 风险与结论

- **结论**：`application-entropy`（`T01`–`T03`）全部验收项 `A01`–`A07` 均已满足，全量质量门禁全绿，代码结构与测试覆盖大幅收敛，具备提交条件。
- **未执行动作与并发工作区提醒**：按要求未新开分支，未执行 `git commit` / `git push`；注意同工作区存在非本轮的并发未提交改动（`pipeline-cancel-workspace-safety` / `000069_git_clone_lock_cleanup`），后续若确认提交本轮成果须按精确路径暂存，不混入无关文件。
- **建议提交信息**：
  ```text
  refactor(application): fix error translation, auth/query bloat, route races, and split monolith views

  - Translate write/delete errors in applicationrepo, enforce UpdateApplication name/code checks, validate definition versions before writes, guard empty-version CopyApplication, and fail-closed DeleteVersion
  - Eliminate 3x redundant auth/version queries in component writes, merge UpdateVersionComponentBasic into one SQL statement, and skip unnecessary component_summary refreshes
  - Remove duplicate ApplicationByName/Code queries, stores.go forwarding wrapper, and dead handler serviceResponse; split applicationrepo and version usecase with unit/repo tests
  - Fix non-reactive route params, async load races, misplaced basicSubmitError, broken component search, and redundant refetches across application views
  - Remove unreachable isNew branch, extract 6 shared dialogs/drawers and 8 component config sections, and add lightweight unit tests
  ```
