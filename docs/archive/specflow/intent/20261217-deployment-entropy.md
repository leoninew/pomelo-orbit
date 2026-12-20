# Intent / 意图：deployment-entropy

最后修改时间: 2026-12-17 08:24:00

## Review status / 审查状态

Accepted

## Background and goals / 背景与目标

- 完成 `artifact`、`environment`、`route`、`gateway`、`service`、`application`、`pipeline` 七个领域的熵减收口后，本轮切入剩余体量最大、串联 `service`/`gateway`/`environment`/`application` 的核心执行域 **`deployment`**（后端 44 文件 / 5,689 行，前端 5 文件 / 922 行，共 6,611 行）。
- 基于真实源码逐文件审计，本轮聚焦修复后端执行前失败卡死 `waiting_to_run` 并吞错、跨项目存在性探测漏洞（先查库后鉴权）、`VerifyDeployment`/`RuntimeNetworkInspect` N+1 SSH/Docker/DB 放大与配置漂移误判、取消/超时竞争、`DeleteDeployment` 事务内先删盘与 FK 错误未翻译、`parseOptionalRunTime` 非 UTC 过滤错误、`restartApplication` 逻辑漂移、原始错误泄露与空指针边界，以及死代码/28 参行映射/双份仓储持有与单测缺口；同时修复前端 `DeploymentPage`/`DeploymentDetail` 异步竞态、冷加载误踢回与状态残留、`useDeploymentDirectory.reset()` 漏清 `platform`、`DeploymentResp.created_at` 死契约与 18 处硬编码中文，并抽离弹窗/纯逻辑、补齐轻量零警告单测。

## Scope / 范围

- **纳入本轮（P0 + P1）**：
  - **P0-1（后端：执行前失败不再卡死 `waiting_to_run` 并吞错）**：
    - `execution_control.go:55-87, 230-314`、`deployment.sql:109-118`、`service.sql:352-357`、`deploymentrepo/repository.go:102-123`：若 `loadDeploymentExecution` 或 `BeginDeployment` 在状态切 `running` 前失败（非取消、非 superseded），`finishDeployment` 需支持将仍处于 `waiting_to_run` 且为服务 `current_deployment_id` 的部署与服务同步落终态 `faulted`（同时正常成功落 `ran_to_completion` 仍严格要求 `running`），不再落入 `errDeploymentSkipped` 吞错并让 Worker 误 ACK。完整保留 takeover 与超时释放不变量。
  - **P0-2（后端：消除 3 处跨项目存在性探测漏洞）**：
    - `command.go:321-337`（`serviceForUser`）、`runtime_query.go:114-128`（`PreviewVersion`）、`runtime_tools.go:20-34`（`ResolveRuntimeTarget`）：全部先校验 `projectId` 非空与 `ensureProjectMembership`（及 `s.commandStore`/仓储非空），再按 `(projectId, id)` 查资源，杜绝非成员借 404/403 枚举他项目资源 ID。
  - **P0-3（后端：消除 `VerifyDeployment` / `RuntimeNetworkInspect` / `container_log_stream` N+1 与漂移误判）**：
    - `runtime_tools.go:121-182`、`verification.go:19-181`：`RuntimeNetworkInspect` 与 `VerifyDeployment`（含 60s 稳定窗）复用单次 `RuntimeSessions` SSH 会话，单次 `RuntimeComposePS` 后直接按容器 ID 执行 `inspect`（不再每容器重跑 `RuntimeComposePS`/`ResolveProjectTarget`/`ServiceDirExists`/2 次 DB）；`VerifyDeployment` 消除 4 次重复鉴权与查服务，并从 `deployment.OptionsJSON` 透传 `JoinTraefikNetwork` 至 `PreviewService`。
    - `container_log_stream.go`：消除首次打开与首轮 `Run` 的双查及 `ensureProjectMembership` 双次调用。
  - **P0-4（后端：取消竞态、删盘时序、时区过滤、分页溢出与 `restartApplication` 漂移）**：
    - `execution_control.go:95-113`：取消/超时后增加短时有界等待 body 退出再执行 `reconcileCanceledService`（保留超时释放测试的有界返回不变量）。
    - `service.go:117-132` 与 `internal/bootstrap/http.go:280-298`：参考 `/api/pipeline-run/:run_id` 将 `/api/deployment/:deployment_id` 纳入 `MutatingUnitOfWork` `skipPaths`，`DeleteDeployment` 改为先完成 DB 删除（翻译 FK 违例 `repository.ErrReferenced` → `KindConflict`/`KindValidation`）再清理磁盘日志文件（清理失败打 warn 或按约定处理，不出现 DB 失败却丢日志）。
    - `service.go:225-234`：`parseOptionalRunTime` 补 `.UTC()`，修复 SQLite 非 UTC 偏移过滤错误；`deploymentrepo/repository.go:153` 防止超大 `page` 导致 `int32` offset 溢出。
    - `command.go:54-163, 204-281`：抽取公共部署计划组装逻辑供 `deployService` 与 `restartApplication` 共用，`restartApplication` 补齐 `Version` `ErrNotFound`→404、`validateVersionComponent` 与 `selectGatewayVersionForDeployment`。
  - **P0-5（后端：错误翻译收口、nil 依赖守卫与网关组件定位）**：
    - 收口 `command.go:87`、`remote_target.go:13`、`container_log_stream.go:58,70,115`、`service.go:103,214`、`log_stream.go:19`、`verification.go:45`、`runtime_tools.go:259` 与 `deploymentrepo` 读写删错误翻译，避免原始 SQL 错误直出 MCP 或把 DB 错误吞为 404；日志读取仅基于 `service.Code` 定位服务，不因历史部署缺少 `WorkingDirectory`/`EnvironmentTargetRevision` 拒读日志。
    - 补齐 `s.commands`/`s.logStore`/`s.runtime`/`s.inspector`/`s.containerLogs`/`s.lifecycle`/`s.observer` nil 守卫；`compose_renderer.go:297` 改按 `model.GatewayComponentName()` 定位网关组件。
  - **P0-6（前端：全页异步竞态、冷加载保护与状态残留修复）**：
    - `DeploymentDetail.vue`：`loadDeployment`/`handleCancel`/`handleDelete` 补递增请求序号、`activeProjectId` 核对与 `onUnmounted` 守卫；冷加载无 `activeProjectId` 时不误踢回 `/deployments`；`handleCancel` 透出接口真实错误消息；`resetState` 清空 `cancelSubmitError`/`deleteSubmitError`；`startAutoRefresh` 绑定当次 `(projectId, deploymentId)` 且遇 403/404 停止轮询。
    - `DeploymentPage.vue`：`fetchDeployments`/`loadApps`/`handleDelete` 补递增序号与卸载守卫；修复 `watch(activeProjectId)` 首次 `null -> id` 水合误清 `?application_id=` 筛选，补 `route.query.application_id` 监听；冷加载无项目不误弹 toast；删除弹窗关闭时完整清理错误与待删状态。
    - `useDeploymentDirectory.ts:77-87`：`reset()` 补清 `platform: ''`。
  - **P0-7（前后端：`DeploymentResp.created_at` 死契约清理与详情页 i18n）**：
    - 移除 `proto/orbit/v1/deployment/deployment.proto` 中从未赋值的死字段 `string created_at = 16;` 并重跑 `task proto` 刷新 Go/TS 生成物。
    - `DeploymentDetail.vue` 移除始终为空的“创建时间”行，将 18 处硬编码中文全部切换至 i18n（补齐 `zh-CN.ts`/`en-US.ts` 缺失的 `deployment.*` key），补齐按钮 `type="button"`。
  - **P1-1（后端：死代码与冗余封装清理）**：
    - 删除零引用 `dto.RuntimeNetwork`、`countLogicalMounts`（含对应死测试）、`CommandStore.{ListServicesByApplication,UpdateServiceStatus}`、未使用的 `deploymenthandler.Handler.logger`（保留 `New` 签名）、重复常量 `gatewayNetworkKey`/`consumerPlatformNetworkKey` 及冗余透传小函数。
    - `deploymentrepo` 复用 `dbmodel.{NullTime,NullInt64,Int64Ptr}`，`deployment.sql` `DeploymentById`/`ListDeployments` 改 `SELECT d.*` 消除 28 参 `deploymentFrom`，`CancelSupersededDeployments` 避免 `2N+1` 查询。
    - 消除 `deploymentsvc.Service` 重复持有的独立仓储字段与 `commandStore` 双份引用，合并重复的 `ensureProjectMembership` / `ensureCommandProjectMembership`。
  - **P1-2（后端：测试补齐）**：
    - 扩展 `deploymentrepo/repository_test.go`（筛选、非 UTC `date_from/to`、分页、项目隔离、取消、清历史自外键、superseded）；新增 `handler/deployment/handler_test.go`；补齐 `usecase` 对 `service.go`/`execution_control.go`/`command.go`/`verification.go` 的单测。
  - **P1-3（前端：弹窗/纯逻辑抽离与轻量零警告单测）**：
    - 抽离 `DeploymentDetail.vue` 中的确认弹窗/纯格式化逻辑（如 `parseDeploymentPullPolicy`），`DeploymentDirectoryField.vue` 对齐 `AppInput` `@update:model-value`。
    - 补齐 `deploymentApi`、`DeploymentPage.vue`、`DeploymentDetail.vue`、`DeploymentPullPolicyField.vue` 与 `useDeploymentDirectory` 平台重置的轻量零警告单测。
- **明确不做（控制边界）**：
  - 严禁修改 `sql/migration/`、`sql/schema/`、`web/src/components/ui/`、无关业务域及 `D:/SourceCodes/mywork/pomelo-orbit-1216`。
  - 保留全部活契约：`deployment.proto` 的 `DeploymentCancelReq` 与 `Application{Deploy,Restart,Stop}TaskReq`（`handler/task` 活引用）；`ClearProjectDeploymentHistory`（`project_handover` 活引用）；`deploymentsvc.BuildEffectiveServicePlan`、`DeploymentStore.{HasActiveDeployment,LatestSuccessfulDeploymentPlanHash}`、`mcp/orbit` `DeploymentService` 接口、`worker` 执行入口签名及 `DeploymentDirectoryField`/`DeploymentPullPolicyField`/`useDeploymentDirectory` 外部契约。
  - 不加兼容层与别名兜底；不新开分支，未经授权不执行 `git commit` / `git push`，不启停开发服务器。

## Acceptance criteria / 验收标准

- A01：执行前（`waiting_to_run`）失败能将部署与服务同步落终态 `faulted` 且不吞错（保留 takeover/超时释放不变量）；取消/超时具备有界等待；`serviceForUser`/`PreviewVersion`/`ResolveRuntimeTarget` 全部先验 `projectId` 与成员权再查库；单测覆盖。
- A02：`VerifyDeployment` 与 `RuntimeNetworkInspect` 复用单次 `RuntimeSessions` 并消除容器级重复 `RuntimeComposePS`/鉴权放大，`VerifyDeployment` 透传 `OptionsJSON.JoinTraefikNetwork`；`container_log_stream` 消除首轮双查与双鉴权；单测断言覆盖。
- A03：`DeleteDeployment` 不在未提交事务内先删盘（跳过 HTTP UoW 并先 DB 删除+翻译 `ErrReferenced` 再清日志）；`parseOptionalRunTime` 补 `.UTC()`；`ListDeployments` 防超大 `page` offset 溢出；`restartApplication` 与 `deployService` 共用计划组装并补齐 404/校验/网关版本选择；收口原始错误泄露、nil 守卫与 `model.GatewayComponentName()`。
- A04：移除 `DeploymentResp.created_at`（重跑 `task proto`）、`dto.RuntimeNetwork`、`countLogicalMounts`、死接口方法、未使用 `logger` 与 28 参 `deploymentFrom`（`task sqlc` 刷新）；合并 `Service` 双份仓储与 `ensureProjectMembership`；补齐仓储、HTTP handler 与用例单测。
- A05：`DeploymentPage`/`DeploymentDetail` 异步加载与操作全部具备递增序号、`activeProjectId` 与 `onUnmounted` 守卫，修复冷加载误踢回/误弹 toast、首次水合误清 `?application_id=`、缺失 `route.query.application_id` 监听、`handleCancel` 吞错、`resetState` 漏清 error、自动刷新 403/404 死循环与 `useDeploymentDirectory.reset()` 漏清 `platform`。
- A06：`DeploymentDetail` 移除无效“创建时间”行、全部文案切换 i18n 并补齐按钮 `type="button"`，抽离弹窗/纯逻辑，`DeploymentDirectoryField` 对齐 `@update:model-value`，补齐轻量零警告单测且保持对外共享契约兼容。
- A07：主目录 `D:/SourceCodes/mywork/pomelo-orbit` 跨端合流后独立复跑 `task check`、`go test -count=1 ./cmd/... ./internal/... ./sql`、全量零警告前端单测与 `git diff --check` 全部通过。

## Workload and decomposition / 工作量与拆分

- 拆分为 `T01`（后端，含 `proto/orbit/v1/deployment/deployment.proto` 与 `task proto`/`task sqlc`）与 `T02`（前端，不触碰 `web/src/gen/*`），写范围完全隔离并行实施；由于 `T02` 移除 `deployment.created_at` 引用，无论 `T01` 何时刷新 `web/src/gen/proto/orbit/v1/deployment/deployment.ts`，前端类型检查均零冲突。合流后由主责执行 `T03` 审查与全量门禁验收。

## Questions and decisions / 未决问题与决定

- **范围与分支确认**：频道 `0SJ0T1CXC0381` `seq: 39` 输出 `deployment` P0 / P1 与控制边界清单；用户在 `seq: 40` 明确确认「采纳建议，不新开分支，记录任务 `$conflua:specflow`，派发工作，统筹验收」。
- **工作区与基线**：直接在主目录 `D:/SourceCodes/mywork/pomelo-orbit` 当前分支 `develop`（基线 `254d418f`）实施，不新开分支。

## Risks and review / 风险与审查记录

- **风险**：
  - `execution_control.go` 涉及异步取消、超时释放与服务 takeover 并发不变量，改动必须保证 `operation_takeover_test.go` 与 `execution_control_test.go` 全部通过且不引入无界等待；
  - `sql/query/service/service.sql` 仅允许微调 `UpdateServiceDeploymentResult` 以支持 `waiting_to_run` 失败落终态，严禁破坏 `service` 其他 SQL 契约；
  - `DeploymentDirectoryField`/`DeploymentPullPolicyField`/`useDeploymentDirectory` 被 `service`/`gateway` 复用，`T02` 必须保持其对外契约 100% 兼容。
- **授权来源**：Conflua 频道 `0SJ0T1CXC0381` `seq: 40`（用户 `0SJ0T1D1C03RM`）。
