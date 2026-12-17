# Plan / 计划：gateway-entropy

最后修改时间: 2026-12-16 21:04:00

## Review status / 审查状态

Accepted

## Intent basis / 意图依据

- 意图文档：`docs/intent/20261216-gateway-entropy.md`（`Accepted`）
- 覆盖范围：`gateway` 领域 P0-1 ~ P0-6、P1-1 ~ P1-3 及全部控制边界（对应验收标准 `A01`–`A07`）。

## Technical decisions / 技术设计与决策

1. **修复分页截断、消除重复 N+1 扫描并复用 endpoint 合并规则（P0-1 / P0-3）**
   - `listActiveGatewayExposures` 按页循环调用 `s.application.ListApplications(ctx, projectId, page, 100, "", status.ApplicationKindStandard)` 直至覆盖 `apps.Total`（或当前页为空），避免超过 100 个应用时被 `NormalizePage` 静默截断。
   - `buildGatewayEffectivePlan`（重命名为更清晰的内部辅助）直接调用 `model.MergeServiceComponentEndpoints(declaration, overlay)`，移除手写重复的 overlay 合并逻辑与无用的中间 `string` 返回值。
   - 拆分内部加载方法 `gatewayViewForUser(ctx, userId, projectId, applicationId, includeExposures bool)`（以及不拉 exposures 的内部列表/读取路径）：`UpdateGateway` 写前读取、`GatewayDefinitionForUser`、`RemoveGateway` 与 `ProvisionGateway` 显式传 `includeExposures=false`；对外 `GatewayForUser`、`ListGateways` 及 `CreateGateway`/`UpdateGateway` 最终返回仍按既有契约输出 `Exposures`。

2. **修复 `UpdateGateway` 先写后校与 `CreateGateway` 事务边界（P0-2 / P0-3）**
   - `UpdateGateway` 先完成 `Name`（含重名校验）与全部 `GatewayConfig` 字段规范化/校验，全部通过后再执行 `UpdateApplication`（若 `appDirty`）与 `UpsertGatewayConfig`。
   - `CreateGateway` 在开启 `s.transaction.RunInTransaction` 前完成：入参校验 → 名称/代码唯一性检查 → `EnvironmentByProject` 存在性与未绑定检查 → 读取 `s.staticConfigPath` 并渲染 4 份初始版本；随后在短事务中仅执行纯 DB 写入与条件 `BindGatewayApplication`（继续防御并发重复绑定），严守 `CreateGateway` 既有错误优先级与 0 脏写契约。

3. **清除死代码、废弃契约与收口 `Service` 端口装配（P0-4）**
   - 删除 `validateGatewayVersionBindings` 不可达的重复判重分支（L892-894）、`deployment.go` 死函数 `hasGatewayEndpoint`（测试改断言 `plan.JoinsTraefikNetwork()`）、`validImagePullPolicy` 死校验、`dto.GatewayCreateInput.ProjectId` 未使用字段，以及 `Service.DeleteGateway` 纯转发别名（HTTP handler 直调 `h.service.RemoveGateway`）。
   - `proto/orbit/v1/gateway/gateway.proto` 删除零引用 `GatewayCreateReq` 消息，运行 `task proto` 刷新 `gateway.pb.go` 与 `web/src/gen/proto/orbit/v1/gateway/gateway.ts`。
   - `sql/query/gateway/gateway.sql`、`internal/repository/gateway.go`、`internal/repository/impl/sqlc/gateway/repository.go` 与 `internal/application/gateway/port/port.go` 删除零调用的 `ListGatewayApplications`；`GatewayRuntimeServiceCode` 移除未消费的 `deployment_directory` 与 `directory_target_revision` 两列；`UpdateGatewayConfig` 改为 `:execrows`，运行 `task sqlc`。
   - `gateway/port/port.go` 修复贴错位置的注释、将 `ServiceReader` 正名为 `ServiceStore`、定义 `ApplicationDefinitionPort` 与 `ServiceDefinitionPort`（或精简的窄定义接口）替代具体类型 `applicationsvc.Service` / `servicesvc.Service`；`Service` 消除重复持有的两份 `servicesvc.Service`（统一用单一 `serviceCommands` / 注入接口，核对 `internal/bootstrap/http.go` 装配保持简洁）。

4. **统一配置校验链、拆分千行 `service.go`、收口仓储与补齐单测（P1-1 / P1-2）**
   - 将 `CreateGateway`、`UpdateGateway` 与 `normalizeGatewayConfig` 三处重复校验统一收拢至 `normalizeGatewayConfig`。
   - 按职责将 `internal/application/gateway/usecase/service.go` 拆分为 `service.go`（核心 CRUD、视图与环境绑定守卫）、`config.go`（字段规范化与校验）、`definition.go`（Handover 定义导入/导出/删除与版本绑定校验）、`exposure.go`（活跃暴露项分页聚合与构建）。
   - `gatewayrepo.UpsertGatewayConfig` 改为先 `UpdateGatewayConfig`（`:execrows`），影响行数为 0 时再 `InsertGatewayConfig`，所有写路径统一使用 `sqlcommon.TranslateError(err)`；`gatewayFrom` 统一设置 `NetworkName: model.GatewayNetworkName()`。
   - 保留 `gatewayhandler.New(logger, service, authenticator)` 签名符合全站路由约定；补齐 `internal/repository/impl/sqlc/gateway/repository_test.go`、`internal/api/http/handler/gateway/mapper_test.go` 及 `internal/application/gateway/usecase/` 关键纯单测。

5. **前端下沉共享模块、修复竞态、拆解千行巨石页与补齐单测（P0-5 / P0-6 / P1-3）**
   - 将 `web/src/views/gateway/gatewayConfigForm.ts` 与 `.test.ts` 迁入 `web/src/components/gateway/` 并删除旧路径（不留兼容 re-export）；删除零调用 `gatewayUpdateRequestFromForm`；导出共享的 `NO_ACME_PROFILE_VALUE`、`GATEWAY_ENTRYPOINT_OPTIONS`、`GATEWAY_TLS_MODE_OPTIONS`、`buildGatewayAcmeProfileOptions`、`normalizeGatewayAcmeProfile`、`acmeProfileLabelKey`（或等价纯 helper）。
   - 更新 `web/src/views/project/ProjectInitializationPage.vue` 引用 `@/components/gateway/gatewayConfigForm` 并清理重复选项常量（不动其余初始化向导逻辑）。
   - `web/src/views/gateway/GatewayDetail.vue` 增加 `loadRequestSeq` 切项目异步竞态防护；移除本地重复的 `usesDNSProfile` 与强转；提取 `web/src/components/gateway/GatewayConfigEditDialogs.vue`（收拢 4 套配置编辑弹窗的共享校验/提交与状态样板）及 `web/src/components/gateway/GatewayOperationDialogs.vue`（收拢 Deploy / Stop 弹窗），使 `GatewayDetail.vue` 回归轻量页面容器。
   - 补齐 `GatewayDetail.vue` 与新拆组件的轻量单测（遵循 `best-practices:frontend-unit-testing`，全量零警告）。

## Implementation steps / 实施步骤

1. **并行实施阶段（Batch 1）**：`T01`（后端）与 `T02`（前端）写范围完全正交，同步派发实施。
2. **跨端集成与全量验收阶段（Batch 2）**：`T01` 与 `T02` 交付后，主责执行 `T03`，逐文件核对真实 diff、独立复跑全量门禁并落盘 `docs/verification/20261216-gateway-entropy.md`。

## Tasks and coordination / 子任务与协调

- 方案修订、权威协调根与主责：`r1` / `D:/SourceCodes/mywork/pomelo-orbit`（当前分支 `develop`，基线 `262fe13a`，按要求不新开分支）/ 主责 `产品`（`0SJ0T41HW03P3`）
- 阶段授权：Conflua 频道 `0SJ0T1CXC0381` `seq: 3`（用户 `0SJ0T1D1C03RM` 明确授权采纳 P0 + P1、不新开分支、SpecFlow 记录任务、派发并统筹验收）

| ID | 任务文档 | 直接前置任务与版本要求 | 预期交付与验收归属 |
| --- | --- | --- | --- |
| T01 | `docs/task/20261216-gateway-entropy/T01-backend-gateway-entropy.md` | 无（基于 `develop` @ `262fe13a`） | 后端 P0-1 ~ P0-4、P1-1、P1-2 代码/契约/生成物与 Go 测试；对应 `A01`–`A04` |
| T02 | `docs/task/20261216-gateway-entropy/T02-frontend-gateway-entropy.md` | 无（基于 `develop` @ `262fe13a`） | 前端 P0-5、P0-6、P1-3 依赖治理、竞态修复、巨石拆解与轻量单测；对应 `A05`–`A06` |
| T03 | `docs/task/20261216-gateway-entropy/T03-integration-review-verification.md` | `T01`（`accepted`）、`T02`（`accepted`） | 跨端真实 diff 核验、全量门禁与 `docs/verification/20261216-gateway-entropy.md`；对应 `A07` |

| ID | 频道任务 ID | 执行状态 | 执行者 | 分配编号 | 工作基线或交付位置 | 审查结论或阻塞 |
| --- | --- | --- | --- | --- | --- | --- |
| T01 | `0SJ0ZSBAW01AA` | accepted | 后端开发（`0SJ0T53Y8010Y`） | `T01-r1-20261216-2049` | `D:/SourceCodes/mywork/pomelo-orbit` (`develop` @ `262fe13a` + working tree) | 真实 diff 与全量 Go 门禁通过，已验收 |
| T02 | `0SJ0ZSBV402KF` | accepted | 前端开发（`0SJ0T6H5401DJ`） | `T02-r1-20261216-2049` | `D:/SourceCodes/mywork/pomelo-orbit` (`develop` @ `262fe13a` + working tree) | 真实 diff 与全量前端门禁通过，已验收 |
| T03 | `0SJ0ZT870029V` | accepted | 产品（`0SJ0T41HW03P3`） | `T03-r1-20261216-2100` | `D:/SourceCodes/mywork/pomelo-orbit` (`develop` @ `262fe13a` + working tree) | 全量 `task check` / `go test -count=1 ./cmd/... ./internal/... ./sql` / 前端 75 files 302 tests 零警告 / `git diff --check` 全过，验证报告已落盘 |

- **集成顺序与责任**：`T01` 与 `T02` 严格隔离写范围（`T01` 独占 `proto/`、`sql/query/gateway/`、`internal/` 与 `web/src/gen/proto/orbit/v1/gateway/gateway.ts`；`T02` 独占 `web/src/components/gateway/`、`web/src/views/gateway/` 与 `web/src/views/project/ProjectInitializationPage.vue`）；合流后由主责在 `T03` 统一执行全量门禁与验证落盘。
- **分配历史**：
  - `2026-12-16 20:49`：`T01`（`T01-r1-20261216-2049`）分配给 `后端开发`（`0SJ0T53Y8010Y`），频道任务 `0SJ0ZSBAW01AA`，授权依据 `seq: 3`。
  - `2026-12-16 20:49`：`T02`（`T02-r1-20261216-2049`）分配给 `前端开发`（`0SJ0T6H5401DJ`），频道任务 `0SJ0ZSBV402KF`，授权依据 `seq: 3`。

## Checks and review / 检查与审查记录

- **T01 / T02 / T03 全量门禁复跑结果（2026-12-16 21:03，`D:/SourceCodes/mywork/pomelo-orbit`）**：
  - `task check`：通过（`0 issues.`、`All matched files use Prettier code style!`）
  - `go test -count=1 ./cmd/... ./internal/... ./sql`：全部通过（18s）
  - `cd web && corepack pnpm format && corepack pnpm lint:fix && corepack pnpm typecheck && corepack pnpm test --reporter=default --silent=false --no-color`：`Test Files 75 passed (75)`，`Tests 302 passed (302)`，零警告
  - `git diff --check`：通过（exit 0）
- **验证报告**：`docs/verification/20261216-gateway-entropy.md`（`Accepted`）
