# Plan / 计划：deployment-entropy

最后修改时间: 2026-12-17 08:41:00

## Review status / 审查状态

Accepted

## Intent basis / 意图依据

- 意图文档：`docs/intent/20261217-deployment-entropy.md`（`Accepted`）
- 覆盖范围：`deployment` 领域 P0-1 ~ P0-7、P1-1 ~ P1-3 及全部控制边界（对应验收标准 `A01`–`A07`）。

## Technical decisions / 技术设计与决策

1. **执行状态机、取消有界等待与鉴权顺序（P0-1 / P0-2 / P0-4）**
   - `sql/query/deployment/deployment.sql`（`CompleteDeployment`）与 `sql/query/service/service.sql`（`UpdateServiceDeploymentResult`）支持在 `executionErr != nil` 且当前部署仍处于 `waiting_to_run`（且仍为 `service.current_deployment_id`）时落终态 `faulted`；正常成功（`ran_to_completion`）仍严格要求 `status = 'running'`。
   - `execution_control.go` 在 `executionCtx.Done()` 后增加短时有界等待（如有限 grace timer，不突破 `finishDeploymentBounded` 与超时测试约束）让 body 尽量收敛后再执行 `reconcileCanceledService`。
   - `serviceForUser`、`PreviewVersion`、`ResolveRuntimeTarget` 统一先校验 `projectId` 非空与 `ensureProjectMembership`，再查询资源。

2. **N+1 运行态放大与配置漂移修复（P0-3）**
   - `RuntimeNetworkInspect` 与 `VerifyDeployment` 开启单次 `RuntimeSessions` SSH 会话（若可用），单次 `RuntimeComposePS` 后直接复用已解析的 `runtimeScope` 与容器列表执行 `inspect`，消除 N+1 `docker compose ps`/`ServiceDirExists`/`ResolveProjectTarget`/DB 放大。
   - `VerifyDeployment` 复用首次加载的 `deployment`/`app`/`service`/`target`，消除 4 次重复鉴权，并从 `deployment.OptionsJSON` 读取并透传 `JoinTraefikNetwork` 至 `PreviewService`。
   - `container_log_stream.go` 消除首次校验与首轮 `Run` 重复查容器及双重 `ensureProjectMembership`。

3. **删盘时序、时区过滤、重启对齐与错误边界收口（P0-4 / P0-5）**
   - `internal/bootstrap/http.go` 将 `/api/deployment/:deployment_id` 加入 `MutatingUnitOfWork` `skipPaths`（与 `/api/pipeline-run/:run_id` 对齐）；`DeleteDeployment` 先完成 DB 删除（在 `deploymentrepo` 翻译 FK 违例为 `repository.ErrReferenced` 并映射为 `KindConflict`/`KindValidation`）再清理日志文件，避免 DB 失败导致日志丢失。
   - `parseOptionalRunTime` 补 `.UTC()`；`ListDeployments` 防止超大 `page` 致 `int32` offset 溢出。
   - 抽取公共部署计划组装函数供 `deployService` 与 `restartApplication` 共用，对齐 `Version` 404、`validateVersionComponent` 与 `selectGatewayVersionForDeployment`。
   - 收口 `deploymentrepo` 与 `usecase` 中未翻译/泄露原始 SQL 错误的位置；补齐 nil 依赖守卫；`compose_renderer.go:297` 按 `model.GatewayComponentName()` 定位网关组件。

4. **死契约/死代码清理、SQLC 行映射与后端测试补齐（P0-7 / P1-1 / P1-2）**
   - 删除 `proto/orbit/v1/deployment/deployment.proto` 中死字段 `string created_at = 16;` 并执行 `task proto`。
   - 删除 `dto.RuntimeNetwork`、`countLogicalMounts`、`CommandStore.{ListServicesByApplication,UpdateServiceStatus}`、未使用 `deploymenthandler.Handler.logger`（保留 `New` 签名）及重复常量；`deployment.sql` `DeploymentById`/`ListDeployments` 改 `SELECT d.*` 并执行 `task sqlc`，消除 28 参 `deploymentFrom`；`CancelSupersededDeployments` 消除 `2N+1` 查询；合并 `Service` 双份仓储字段与重复 `ensure*ProjectMembership`。
   - 补齐 `deploymentrepo`、`handler/deployment`、`usecase` 单测。

5. **前端竞态、冷加载、平台重置、i18n 与组件/单测补齐（P0-6 / P0-7 / P1-3）**
   - `DeploymentDetail.vue` 与 `DeploymentPage.vue` 全量补齐递增请求序号、`activeProjectId` 核对与 `onUnmounted` 守卫，修复冷加载无项目误踢回/误弹 toast、首次 `null -> id` 误清 `?application_id=`、缺失 `route.query.application_id` 监听、`handleCancel` 吞错、`resetState` 漏清 submitError 及自动刷新 403/404 死循环。
   - `useDeploymentDirectory.ts` `reset()` 补清 `platform: ''`。
   - `DeploymentDetail.vue` 移除无效“创建时间”行，18 处硬编码中文切至 i18n（补 `zh-CN.ts`/`en-US.ts` 缺失 `deployment.*` key），补按钮 `type="button"`，抽离弹窗与纯解析工具；`DeploymentDirectoryField.vue` 对齐 `@update:model-value`；补齐 5 组轻量零警告单测。

## Implementation steps / 实施步骤

1. **并行实施阶段（Batch 1）**：`T01`（后端，含 `.proto` + `task proto` + `task sqlc`）与 `T02`（前端，不触碰 `web/src/gen/*`）按隔离写范围同步派发执行。
2. **跨端审查与全量验证阶段（Batch 2）**：`T01` 与 `T02` 交付后，主责执行 `T03`，逐文件审查真实 diff、核对控制边界与残余符号、独立复跑全量门禁并落盘 `docs/verification/20261217-deployment-entropy.md`。

## Tasks and coordination / 子任务与协调

- 方案修订、权威协调根与主责：`r1` / `D:/SourceCodes/mywork/pomelo-orbit`（当前分支 `develop`，基线 `254d418f`，按要求不新开分支）/ 主责 `产品`（`0SJ0T41HW03P3`）
- 阶段授权：Conflua 频道 `0SJ0T1CXC0381` `seq: 40`（用户 `0SJ0T1D1C03RM`）

| ID | 任务文档 | 直接前置任务与版本要求 | 预期交付与验收归属 |
| --- | --- | --- | --- |
| T01 | `docs/task/20261217-deployment-entropy/T01-backend-deployment-entropy.md` | 无（基于 `develop` @ `254d418f`） | 后端 P0-1~P0-5、P0-7（proto）与 P1-1/P1-2 代码/生成物与 Go 测试；对应 `A01`–`A04` |
| T02 | `docs/task/20261217-deployment-entropy/T02-frontend-deployment-entropy.md` | 无（基于 `develop` @ `254d418f`） | 前端 P0-6/P0-7、P1-3 修复、抽离、i18n 与轻量零警告单测；对应 `A05`–`A06` |
| T03 | `docs/task/20261217-deployment-entropy/T03-integration-review-verification.md` | `T01`（`accepted`）、`T02`（`accepted`） | 跨端真实 diff 核验、全量门禁与 `docs/verification/20261217-deployment-entropy.md`；对应 `A07` |

| ID | 频道任务 ID | 执行状态 | 执行者 | 分配编号 | 工作基线或交付位置 | 审查结论或阻塞 |
| --- | --- | --- | --- | --- | --- | --- |
| T01 | `0SJ5YM86G03ZN` | accepted | 后端开发（`0SJ0T53Y8010Y`） | `T01-r1-20261217-0824` | `D:/SourceCodes/mywork/pomelo-orbit` (`develop` @ `254d418f`) | 已逐文件审查真实 diff 并独立跑通全量 Go 测试（32s 全绿），已置 `done` |
| T02 | `0SJ5YM8R002XJ` | accepted | 前端开发（`0SJ0T6H5401DJ`） | `T02-r1-20261217-0824` | `D:/SourceCodes/mywork/pomelo-orbit` (`develop` @ `254d418f`) | 已逐文件审查真实 diff 与新增轻量单测，验收通过并置 `done` |
| T03 | `0SJ5YN238009V` | accepted | 产品（`0SJ0T41HW03P3`） | `T03-r1-20261217-0824` | `D:/SourceCodes/mywork/pomelo-orbit` (`develop` @ `254d418f`) | 全量质量门禁与跨端核验全部通过，已落盘验证文档并置 `done` |

- **集成顺序与责任**：`T01` 独占 `proto/orbit/v1/deployment/`、`sql/query/deployment/`、`sql/query/service/service.sql`（仅 `UpdateServiceDeploymentResult`）、`internal/` 与 `task proto`/`task sqlc` 生成物（含 `web/src/gen/proto/orbit/v1/deployment/`）；`T02` 独占 `web/src/api/deployment/`、`web/src/components/deployment/`、`web/src/views/deployment/`、`web/src/composables/useDeploymentDirectory*` 与 `web/src/i18n/locales/{zh-CN,en-US}.ts`（仅 `deployment.*` 键），严禁修改 `web/src/gen/*`。
- **分配历史**：
  - `2026-12-17 08:24`：`T01`（`T01-r1-20261217-0824`）分配给 `后端开发`（`0SJ0T53Y8010Y`），频道任务 `0SJ5YM86G03ZN`，授权依据 `seq: 40`。
  - `2026-12-17 08:24`：`T02`（`T02-r1-20261217-0824`）分配给 `前端开发`（`0SJ0T6H5401DJ`），频道任务 `0SJ5YM8R002XJ`，授权依据 `seq: 40`。
  - `2026-12-17 08:24`：`T03`（`T03-r1-20261217-0824`）创建为 `todo`，归属主责 `产品`（`0SJ0T41HW03P3`），频道任务 `0SJ5YN238009V`。

## Checks and review / 检查与审查记录

- **验证文档**：`docs/verification/20261217-deployment-entropy.md`（`Accepted`）
- **跨端真实 diff 核验**：既有跟踪文件 `47 files changed, 1726 insertions(+), 861 deletions(-)` + 新增 2 个后端测试文件 + 6 个前端文件 + SpecFlow 文档；残余死符号检索在 `deployment` 域 0 残留；严格遵守全部控制边界。
- **全量门禁实跑结果（2026-12-17，均在 `D:/SourceCodes/mywork/pomelo-orbit`）**：
  - `task check`：通过（1m33s，`golangci-lint`: `0 issues.`，`vue-tsc`/`eslint`/`prettier` 全绿）
  - `go test -count=1 ./cmd/... ./internal/... ./sql`：通过（32s，全部有测包 `ok`）
  - `cd web && corepack pnpm test --reporter=default --silent=false --no-color`：通过（`102 files / 357 tests passed`，0 warnings，13.32s）
  - `git diff --check`：通过（exit 0）
