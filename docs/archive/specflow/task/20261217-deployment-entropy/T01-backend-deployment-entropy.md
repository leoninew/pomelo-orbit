# Task / 任务：T01-backend-deployment-entropy

最后修改时间: 2026-12-17 08:37:35

## Review status / 审查状态

Accepted

## Task metadata / 任务元数据

- **任务 ID / 分配编号**：`T01` / `T01-r1-20261217-0824`
- **频道任务 ID**：`0SJ5YM86G03ZN`
- **执行者**：`后端开发`（`0SJ0T53Y8010Y`）
- **关联文档**：`docs/intent/20261217-deployment-entropy.md`、`docs/plan/20261217-deployment-entropy.md`
- **权威工作区与基线**：`D:/SourceCodes/mywork/pomelo-orbit`，分支 `develop`（基线 `254d418f`，**严禁新开分支，严禁 `git commit`/`push`**）

## Write scope / 允许写范围（严格隔离）

- `proto/orbit/v1/deployment/deployment.proto`（仅移除死字段 `string created_at = 16;`，随后运行 `task proto` 刷新 `internal/gen/proto/orbit/v1/deployment/*` 与 `web/src/gen/proto/orbit/v1/deployment/deployment.ts`）
- `sql/query/deployment/deployment.sql`
- `sql/query/service/service.sql`（**仅限** `UpdateServiceDeploymentResult` 配合 P0-1 支持 `waiting_to_run` 失败落终态，严禁修改其他 SQL）
- `internal/gen/sqlc/deployment/*`、`internal/gen/sqlc/service/*`（仅由 `task sqlc` 生成）
- `internal/repository/impl/sqlc/deployment/*`
- `internal/repository/impl/sqlc/service/*`（仅若 `UpdateServiceDeploymentResult` 参数同步所需）
- `internal/application/deployment/*`
- `internal/api/http/handler/deployment/*`
- `internal/bootstrap/http.go`（仅将 `"/api/deployment/:deployment_id"` 加入 `MutatingUnitOfWork` `skipPaths`，对齐 `"/api/pipeline-run/:run_id"`）
- 本任务文档 `docs/task/20261217-deployment-entropy/T01-backend-deployment-entropy.md`

**严禁触碰**：`sql/migration/*`、`sql/schema/*`、`web/src/` 非生成文件、`internal/api/mcp/orbit/*` 外部接口契约、`internal/application/{service,gateway,route,pipeline,pipeline_run,project_handover}/*`（如仅需同步被删接口方法的 test fake 则核对后再动，禁止破坏其他域业务逻辑）、`D:/SourceCodes/mywork/pomelo-orbit-1216`。

## Scope & requirements / 实施要求（对应 `A01`–`A04`）

1. **A01 — 执行状态机、取消有界等待与鉴权顺序（P0-1 / P0-2 / P0-4）**
   - `execution_control.go` + `deployment.sql` (`CompleteDeployment`) + `service.sql` (`UpdateServiceDeploymentResult`) + `deploymentrepo`：当 `loadDeploymentExecution` 或 `BeginDeployment` 在切 `running` 前失败（`executionErr != nil` 且非取消、非 superseded）时，允许对仍为 `waiting_to_run` 且 `service.current_deployment_id = deployment_id` 的记录落终态 `faulted`（正常成功 `ran_to_completion` 仍严格要求 `status = 'running'`），不再触发 `errDeploymentSkipped` 吞错；完整保留 `operation_takeover_test.go` 与 `execution_control_test.go` 不变量。
   - `execution_control.go:95-113`：在 `<-executionCtx.Done()` 后增加短时有界等待（如短 grace wait，不破坏超时释放测试）等待 body 收敛再 `reconcileCanceledService`。
   - `command.go` (`serviceForUser`)、`runtime_query.go` (`PreviewVersion`)、`runtime_tools.go` (`ResolveRuntimeTarget`)：统一先校验 `projectId` 非空与 `ensureProjectMembership`（及依赖非空），再查询 `Service`/`Version`，消除跨项目存在性探测。

2. **A02 — 消除 N+1 SSH/Docker/DB 放大与配置漂移误判（P0-3）**
   - `runtime_tools.go` (`inspectManagedContainer`/`RuntimeNetworkInspect`) 与 `verification.go` (`VerifyDeployment`/`runtimeInspections`/`observeRuntimeStability`)：
     - 开启单次 `RuntimeSessions` 会话复用（若 `s.runtime` 实现 `RuntimeSessions`）；
     - 单次 `RuntimeComposePS` + 已解析 `runtimeScope` 后，直接按容器 ID `inspect`，消除 N+1 `RuntimeComposePS`/`ResolveProjectTarget`/`ServiceDirExists`/DB 放大；
     - `VerifyDeployment` 消除 4 次重复鉴权/查服务，并从 `deployment.OptionsJSON` 读取 `JoinTraefikNetwork` 透传至 `PreviewService`。
   - `container_log_stream.go`：消除首次校验与首轮 `Run` 重复查容器，消除 `ensureProjectMembership` 双次调用。

3. **A03 — 删盘时序、时区过滤、分页溢出、`restartApplication` 对齐与错误边界（P0-4 / P0-5）**
   - `internal/bootstrap/http.go` 将 `"/api/deployment/:deployment_id"` 加入 `MutatingUnitOfWork` `skipPaths`；`service.go` (`DeleteDeployment`) 改为先删 DB（在 `deploymentrepo` 翻译 FK 违例为 `repository.ErrReferenced` 并映射 `KindConflict`/`KindValidation`）再删日志文件，避免 DB 失败导致日志丢失。
   - `service.go` (`parseOptionalRunTime`) 补 `.UTC()` 修复 SQLite 非 UTC 过滤；`deploymentrepo.ListDeployments` 防止超大 `page` 致 `int32` offset 溢出。
   - `command.go` 抽取公共部署计划组装供 `deployService` 与 `restartApplication` 共用，`restartApplication` 补齐 `Version` `ErrNotFound`→404、`validateVersionComponent` 与 `selectGatewayVersionForDeployment`。
   - 收口 `command.go:87`、`remote_target.go:13`、`container_log_stream.go:58,70,115`、`service.go:103,214`、`log_stream.go:19`、`verification.go:45`、`runtime_tools.go:259` 与 `deploymentrepo` 错误翻译；日志读取仅依赖 `service.Code` 定位服务，不因缺少 `WorkingDirectory`/`EnvironmentTargetRevision` 拒读；补齐 nil 依赖守卫；`compose_renderer.go:297` 改按 `model.GatewayComponentName()` 定位网关组件。

4. **A04 — 死契约/死代码清理、28 参映射消除、双份仓储合并与测试补齐（P0-7 / P1-1 / P1-2）**
   - `proto/orbit/v1/deployment/deployment.proto` 移除死字段 `string created_at = 16;`（保留 `DeploymentCancelReq` 与 `Application{Deploy,Restart,Stop}TaskReq`）并跑 `task proto`。
   - 删除 `dto.RuntimeNetwork`、`countLogicalMounts`（及仅测它的死测试）、`CommandStore.{ListServicesByApplication,UpdateServiceStatus}`、未使用的 `deploymenthandler.Handler.logger`（保留 `New` 签名）、重复常量 `gatewayNetworkKey`/`consumerPlatformNetworkKey` 及冗余透传小封装。
   - `deploymentrepo` 复用 `dbmodel.{NullTime,NullInt64,Int64Ptr}`；`deployment.sql` `DeploymentById`/`ListDeployments` 改 `SELECT d.*` 并跑 `task sqlc`，消除 28 参 `deploymentFrom`；`CancelSupersededDeployments` 避免 `2N+1` 查询。
   - 合并 `deploymentsvc.Service` 重复持有的独立仓储字段与 `commandStore` 双份引用，合并重复 `ensureProjectMembership` / `ensureCommandProjectMembership`；保持 `mcp/orbit` `DeploymentService` 接口、`BuildEffectiveServicePlan`、`ClearProjectDeploymentHistory` 与 `worker` 执行入口完全兼容。
   - 补齐 `deploymentrepo/repository_test.go`（筛选/非 UTC 时间/分页/项目隔离/取消/清历史自外键/superseded）、新增 `handler/deployment/handler_test.go`，补齐 `usecase` 对 `service.go`/`execution_control.go`/`command.go`/`verification.go` 单测。

## Mandatory checks / 必跑验证

1. `task sqlc`
2. `task proto`
3. `go test -tags=unit -count=1 ./internal/application/deployment/...`
4. `go test -count=1 ./internal/application/deployment/... ./internal/repository/impl/sqlc/deployment/... ./internal/repository/impl/sqlc/service/... ./internal/api/http/handler/deployment/... ./internal/api/http/handler/task/... ./internal/api/mcp/orbit/... ./internal/application/service/... ./internal/application/gateway/... ./internal/application/project_handover/... ./internal/queue/worker/handler/deployment/...`
5. `./bin/golangci-lint run ./internal/repository/... ./internal/application/deployment/... ./internal/api/http/handler/deployment/... ./internal/bootstrap/...`
6. `go build ./cmd/... ./internal/... ./sql`
7. `git diff --check`

## Delivery report / 交付记录（执行者完成后回填）

- 接收记录：`2026-12-17 08:25` 由 `后端开发`（`0SJ0T53Y8010Y`）核对并接收（分配编号 `T01-r1-20261217-0824` / 频道任务 `0SJ5YM86G03ZN`），基于主目录 `D:/SourceCodes/mywork/pomelo-orbit` 分支 `develop` @ `254d418f` 开始实施。
- 交付内容（对应 `A01`–`A04`）：
  1. **A01（执行状态机、取消有界等待与鉴权顺序）**：
     - 更新 `sql/query/deployment/deployment.sql`（`CompleteDeployment`）、`sql/query/service/service.sql`（仅 `UpdateServiceDeploymentResult`）及 `deploymentrepo` / `servicerepo`，在执行前（`waiting_to_run`）失败且为当前部署时允许同步落终态 `faulted` 并返回真实错误（正常成功 `ran_to_completion`/`running` 仍严格要求 `running`），完整保留 takeover 与超时释放不变量。
     - `execution_control.go` 在 `<-executionCtx.Done()` 后增加短时有界等待（`min(cancelTimeout/4, 250ms)`）让 body 尽量收敛后再执行 `reconcileCanceledService`。
     - `command.go`（`serviceForUser`）、`runtime_query.go`（`PreviewVersion`）、`runtime_tools.go`（`ResolveRuntimeTarget`）统一先校验 `projectId` 非空与 `ensureProjectMembership`，再查询 `Service`/`Version`。
  2. **A02（消除 N+1 运行态放大与配置漂移误判）**：
     - `runtime_tools.go`（`inspectManagedContainer`/`RuntimeNetworkInspect`）与 `verification.go`（`VerifyDeployment`/`runtimeInspectionsInScope`/`observeRuntimeStabilityInScope`）开启单次 `RuntimeSessions` 会话复用，单次 `RuntimeComposePS` + 已解析 `runtimeScope` 后直接按容器 ID `InspectContainer`，消除 N+1 放大；`VerifyDeployment` 消除重复鉴权/查服务，并从 `deployment.OptionsJSON` 透传 `JoinTraefikNetwork` 至 `previewServiceLoaded`。
     - `container_log_stream.go` 复用 `Open` 阶段首次容器探测结果消除首轮双查，并消除 `Run`/`check` 双重 `ensureProjectMembership`。
  3. **A03（删盘时序、时区过滤、分页溢出、`restartApplication` 对齐与错误边界）**：
     - `internal/bootstrap/http.go` 将 `"/api/deployment/:deployment_id"` 加入 `MutatingUnitOfWork` `skipPaths`；`service.go`（`DeleteDeployment`）改先删 DB（`deploymentrepo` 翻译 FK 违例为 `repository.ErrReferenced` 并映射为 `KindConflict`）再清日志文件。
     - `service.go`（`parseOptionalRunTime`）补 `.UTC()`；`deploymentrepo.ListDeployments` 防止超大 `page` 致 `int32` offset 溢出。
     - `command.go` 抽取公共 `prepareDeploymentPlan` 供 `deployService` 与 `restartApplication` 共用，对齐 `Version` 404、`validateVersionComponent` 与 `selectGatewayVersionForDeployment`。
     - 收口 `command.go`、`remote_target.go`、`container_log_stream.go`、`service.go`、`log_stream.go`、`verification.go`、`runtime_tools.go` 与 `deploymentrepo` 错误翻译；`deploymentLogService` 仅按 `service.Code` 定位日志，不依赖 `WorkingDirectory`/`EnvironmentTargetRevision`；补齐 nil 依赖守卫；`compose_renderer.go` 改按 `model.GatewayComponentName()` 定位网关组件。
  4. **A04（死契约/死代码清理、28 参映射消除、双份仓储合并与测试补齐）**：
     - `proto/orbit/v1/deployment/deployment.proto` 移除死字段 `string created_at = 16;`（保留 `DeploymentCancelReq` 与 `Application{Deploy,Restart,Stop}TaskReq`）并运行 `task proto` 刷新 Go/TS 生成物。
     - 删除 `dto.RuntimeNetwork`、`countLogicalMounts`（含对应死测试）、`CommandStore.{ListServicesByApplication,UpdateServiceStatus}`、`deploymenthandler.Handler.logger`（保留 `New` 签名）、重复常量 `gatewayNetworkKey`/`consumerPlatformNetworkKey`（合并为 `traefikNetworkKey`）、冗余 `previewJoinTraefikNetwork` 及 `usecase/stores.go`；合并 `Service` 双份仓储字段与 `ensure*ProjectMembership`。
     - `deploymentrepo` 复用 `dbmodel.{NullTime,NullInt64,Int64Ptr}`；`deployment.sql` `DeploymentById`/`ListDeployments` 改 `SELECT d.*` 并跑 `task sqlc` 消除 28 参 `deploymentFrom`；`CancelSupersededDeployments` 改为 `SupersededDeployments` 返回 `(id, started_at)` 消除 `2N+1` 查询。
     - 扩展 `deploymentrepo/repository_test.go`、新增 `handler/deployment/handler_test.go`、补齐 `usecase`（`service_test.go`、`execution_control_test.go`、`deployment_deletion_test.go`、`verification_test.go`、`runtime_tools_test.go`、`container_log_stream_test.go`）单测。
- 实跑验证结果（全部在 `D:/SourceCodes/mywork/pomelo-orbit` `develop` @ `254d418f` 执行，未新开分支，未 `commit`/`push`）：
  1. `task sqlc` → PASS
  2. `task proto` → PASS
  3. `go test -tags=unit -count=1 ./internal/application/deployment/...` → PASS（`usecase` 0.936s）
  4. `go test -count=1 ./internal/application/deployment/... ./internal/repository/impl/sqlc/deployment/... ./internal/repository/impl/sqlc/service/... ./internal/api/http/handler/deployment/... ./internal/api/http/handler/task/... ./internal/api/mcp/orbit/... ./internal/application/service/... ./internal/application/gateway/... ./internal/application/project_handover/... ./internal/queue/worker/handler/deployment/...` → 全部 PASS（`deployment/usecase` 1.513s、`deploymentrepo` 1.067s、`servicerepo` 1.366s、`handler/deployment` 0.261s、`handler/task` 0.334s、`mcp/orbit` 1.847s、`service/usecase` 0.783s、`gateway/usecase` 1.120s、`project_handover` 0.444s/0.427s、`worker/handler/deployment` 0.397s）
  5. `./bin/golangci-lint run ./internal/repository/... ./internal/application/deployment/... ./internal/api/http/handler/deployment/... ./internal/bootstrap/...` → `0 issues.`
  6. `go build ./cmd/... ./internal/... ./sql` → PASS
  7. `git diff --check` → PASS（0 问题）；全局 `rg` 复核所有已删死符号在 `deployment` 域内均为 0 残留。
- 风险与未完成项：无阻塞与遗留项，保持频道任务 `0SJ5YM86G03ZN` 为 `in_progress` 等待 `T03` 审查验收。
