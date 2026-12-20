# Verification / 验证：deployment-entropy

最后修改时间: 2026-12-17 08:41:00

## Review status / 审查状态

Accepted

## Scope and integration / 范围与集成

- **权威工作区与基线**：`D:/SourceCodes/mywork/pomelo-orbit`，当前分支 `develop`（基线 `254d418f`，按用户要求不新开分支）。
- **范围与控制边界核对**：
  - 既有跟踪文件差异 `47 files changed, 1726 insertions(+), 861 deletions(-)`（含 `usecase/stores.go` 删除）+ 新增 2 个后端测试文件（`internal/api/http/handler/deployment/handler_test.go`、`internal/application/deployment/usecase/service_test.go`）+ 新增 6 个前端文件（`deploymentDetail.ts`、`DeploymentActionDialogs.vue` + 4 个新单测文件）+ SpecFlow 文档。
  - `sql/migration/`、`sql/schema/`、`web/src/components/ui/`、`web/src/router/`、`web/src/views/{service,gateway,home}/` 及 `D:/SourceCodes/mywork/pomelo-orbit-1216` 零变更；`sql/query/service/service.sql` 仅调整 `UpdateServiceDeploymentResult`；`internal/bootstrap/http.go` 仅向 `MutatingUnitOfWork` `skipPaths` 增加 `"/api/deployment/:deployment_id"`；保留全部活契约（`DeploymentCancelReq`、`Application{Deploy,Restart,Stop}TaskReq`、`ClearProjectDeploymentHistory`、`BuildEffectiveServicePlan`、`DeploymentStore.{HasActiveDeployment,LatestSuccessfulDeploymentPlanHash}`、`mcp/orbit` `DeploymentService` 接口、`worker` 执行入口与共享组件对外 props/emits）。
  - 残余死符号全仓检索（`RuntimeNetwork`、`countLogicalMounts`、`gatewayNetworkKey`、`consumerPlatformNetworkKey`、`ensureCommandProjectMembership`、`deployment.created_at`、`DeploymentResp.CreatedAt`）：`deployment` 域 **0 残留**。
- **子任务审查与集成**：
  - `T01`（`0SJ5YM86G03ZN` / `T01-r1-20261217-0824`，`后端开发`）：逐文件核对 Proto/SQL/SQLC/Repository/Usecase/Handler/Bootstrap 与单测真实 diff，确认执行前失败落终态 `faulted`、取消有界等待、先鉴权后查库、单次 SSH 会话与容器 inspect 去 N+1、`DeleteDeployment` 先删 DB 后清日志、UTC 过滤、重启计划对齐、死代码与 28 参映射消除及测试补齐，已验收并置 `done`。
  - `T02`（`0SJ5YM8R002XJ` / `T02-r1-20261217-0824`，`前端开发`）：逐文件核对 `DeploymentPage.vue`、`DeploymentDetail.vue`、`DeploymentDirectoryField.vue`、`useDeploymentDirectory.ts`、i18n 与新建模块/弹窗/单测，确认异步竞态与卸载守卫、冷加载保护、首次水合保留 `?application_id=`、平台重置、移除无效 `created_at` 与 18 处硬编码中文 i18n 及轻量零警告单测，已验收并置 `done`。
  - `T03`（`0SJ5YN238009V` / `T03-r1-20261217-0824`，主责 `产品`）：跨端合流后独立复跑全量质量门禁全部通过，已置 `done`。

## Acceptance results / 验收结果

| 验收 ID | 结果 | 证据或未满足原因 |
| --- | --- | --- |
| A01 | 通过 | `deployment.sql` (`CompleteDeployment`) 与 `service.sql` (`UpdateServiceDeploymentResult`) + 仓储支持执行前（`waiting_to_run`）失败且为当前部署时同步落终态 `faulted`（正常成功仍严格要求 `running`），保留 takeover 与超时释放不变量；`execution_control.go` 取消/超时增加短时有界等待；`serviceForUser`/`PreviewVersion`/`ResolveRuntimeTarget` 先验 `projectId` 与成员权再查库；`execution_control_test.go` 与 `service_test.go` 覆盖。 |
| A02 | 通过 | `RuntimeNetworkInspect`、`inspectManagedContainer` 与 `VerifyDeployment`（含稳定窗）复用单次 `RuntimeSessions` 会话与单次 `RuntimeComposePS`/已解析 `runtimeScope` 后直接按容器 ID `InspectContainer`；`VerifyDeployment` 消除重复鉴权并透传 `OptionsJSON.JoinTraefikNetwork` 至 `previewServiceLoaded`；`container_log_stream.go` 消除首轮双查与双鉴权；`runtime_tools_test.go`/`verification_test.go`/`container_log_stream_test.go` 覆盖。 |
| A03 | 通过 | `internal/bootstrap/http.go` 将 `"/api/deployment/:deployment_id"` 纳入 `MutatingUnitOfWork` `skipPaths`，`DeleteDeployment` 改先删 DB（`deploymentrepo` 翻译 FK 违例为 `repository.ErrReferenced` 并映射 `KindConflict`）再清日志文件；`parseOptionalRunTime` 补 `.UTC()`；`ListDeployments` 防超大 `page` offset 溢出；抽取 `prepareDeploymentPlan` 对齐 `deployService` 与 `restartApplication`；收口原始错误泄露、日志仅依赖 `service.Code`、补齐 nil 依赖守卫、`compose_renderer.go` 改按 `model.GatewayComponentName()` 定位网关组件。 |
| A04 | 通过 | 移除 `DeploymentResp.created_at`（重跑 `task proto`）、`dto.RuntimeNetwork`、`countLogicalMounts`、`CommandStore.{ListServicesByApplication,UpdateServiceStatus}`、`deploymenthandler.Handler.logger`、重复常量与 `usecase/stores.go`；`deployment.sql` 改 `SELECT d.*`（重跑 `task sqlc`）消除 28 参 `deploymentFrom`，`CancelSupersededDeployments` 消除 `2N+1`；合并 `Service` 双份仓储与 `ensure*ProjectMembership`；补齐 `deploymentrepo/repository_test.go`、`handler/deployment/handler_test.go` 与 `usecase/service_test.go`。 |
| A05 | 通过 | `DeploymentDetail.vue` 与 `DeploymentPage.vue` 异步加载/操作全部具备递增请求序号、`activeProjectId` 核对与 `onUnmounted` 守卫；修复冷加载误踢回与误弹 toast、首次 `null -> id` 水合误清 `?application_id=`、缺失 `route.query.application_id` 监听、`handleCancel` 吞错、`resetState` 漏清 error、`startAutoRefresh` 401/403/404 死循环及 `useDeploymentDirectory.reset()` 漏清 `platform`；`DeploymentDetail.test.ts`/`DeploymentPage.test.ts`/`useDeploymentDirectory.test.ts` 覆盖。 |
| A06 | 通过 | `DeploymentDetail.vue` 移除无效 `created_at`“创建时间”行，18 处硬编码中文全切至 `zh-CN`/`en-US` i18n，所有按钮补 `type="button"`；抽离 `deploymentDetail.ts` 与 `DeploymentActionDialogs.vue`；`DeploymentDirectoryField.vue` 对齐 `AppInput` `@update:model-value`；新增 `deployment.test.ts`、`DeploymentPullPolicyField.test.ts`、`DeploymentPage.test.ts`、`DeploymentDetail.test.ts`，全量前端 102 files / 357 tests 零警告通过。 |
| A07 | 通过 | 主目录 `D:/SourceCodes/mywork/pomelo-orbit` 独立复跑 `task check`、`go test -count=1 ./cmd/... ./internal/... ./sql`、全量前端单测与 `git diff --check` 全部通过。 |

## Check results / 检查结果

| 命令或检查 | 实际结果或未运行原因 |
| --- | --- |
| `task check`（`D:/SourceCodes/mywork/pomelo-orbit`） | 通过（1m33s，`vue-tsc --noEmit`、`eslint src --cache`、`prettier --check`、`golangci-lint config verify`、`golangci-lint fmt --diff`、`golangci-lint run ./cmd/... ./internal/... ./sql`：`0 issues.`） |
| `go test -count=1 ./cmd/... ./internal/... ./sql` | 通过（32s，全部有测包 `ok`，含 `deployment/usecase` 4.074s、`deploymentrepo` 1.523s、`servicerepo` 1.466s、`handler/deployment` 0.346s、`handler/task` 0.348s、`mcp/orbit` 7.153s、`worker/handler/deployment` 0.643s、`database` 8.125s、`e2e` 1.634s 等） |
| `cd web && corepack pnpm test --reporter=default --silent=false --no-color` | 通过（`Test Files 102 passed (102)`，`Tests 357 passed (357)`，零警告，13.32s） |
| `git diff --check` | 通过（exit 0） |
| 残余死符号检索 | 通过（`deployment` 域 0 残留） |

## Risks and conclusion / 风险与结论

- **结论**：`deployment-entropy`（`T01`–`T03`）全部验收项 `A01`–`A07` 均已满足，全量质量门禁全绿，具备提交条件。
- **未执行动作**：按要求未新开分支，未执行 `git commit` / `git push`，等待用户确认后续提交操作。
- **建议提交信息**：
  ```text
  refactor(deployment): harden execution lifecycle, auth order, runtime verification, and frontend races

  - Fault waiting_to_run deployments on pre-begin failure without swallowing errors, add bounded cancel grace wait, and enforce project membership before resource lookups
  - Reuse single RuntimeSessions and Compose PS scope across VerifyDeployment and RuntimeNetworkInspect, pass persisted JoinTraefikNetwork, and deduplicate container log stream probes
  - Skip HTTP UoW on DELETE /api/deployment/:deployment_id to delete DB before log cleanup with FK error translation, normalize UTC date filters, guard pagination offset, and unify deploy/restart plan preparation
  - Remove dead created_at proto field, RuntimeNetwork, countLogicalMounts, 28-param deploymentFrom, duplicate stores/loggers, and add repo/handler/usecase tests
  - Guard DeploymentPage/DeploymentDetail async races, cold loads, auto-refresh terminal errors, and useDeploymentDirectory platform reset; localize DeploymentDetail, extract action dialogs/helpers, and add lightweight unit tests
  ```
