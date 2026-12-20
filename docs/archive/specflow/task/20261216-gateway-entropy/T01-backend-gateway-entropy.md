# Task / 子任务 T01：backend-gateway-entropy

最后修改时间: 2026-12-16 21:00:00

## Review status / 审查状态

Accepted

## Parent and scope / 父任务与范围

- **总意图与权威总计划**：`D:/SourceCodes/mywork/pomelo-orbit/docs/intent/20261216-gateway-entropy.md`、`D:/SourceCodes/mywork/pomelo-orbit/docs/plan/20261216-gateway-entropy.md`（任务 ID `T01` / 频道任务 `0SJ0ZSBAW01AA`，方案修订 `r1`）
- **交付与验收**：完成 `gateway` 领域后端 P0-1 ~ P0-4、P1-1、P1-2 熵减与缺陷修复，并通过相关包测试、lint 与构建；对应验收标准 `A01`–`A04`。
- **工作范围与直接依赖**：
  - **可写文件**：
    - `proto/orbit/v1/gateway/gateway.proto`
    - `sql/query/gateway/gateway.sql`
    - `internal/gen/proto/orbit/v1/gateway/gateway.pb.go`、`web/src/gen/proto/orbit/v1/gateway/gateway.ts`、`internal/gen/sqlc/gateway/...`（通过 `task proto` / `task sqlc` 生成）
    - `internal/repository/gateway.go`
    - `internal/repository/impl/sqlc/gateway/...`
    - `internal/application/gateway/...`
    - `internal/api/http/handler/gateway/...`
    - `internal/bootstrap/http.go`（仅限若 `gatewaysvc` 构造/装配需要同步微调）
    - 本任务文档 `docs/task/20261216-gateway-entropy/T01-backend-gateway-entropy.md` 的接收与交付章节
  - **禁止修改**：
    - `sql/migration/*` 与 `sql/schema/*`（不动历史迁移与表结构）
    - `web/src/` 下除 `web/src/gen/proto/orbit/v1/gateway/gateway.ts` 外的任何前端文件（由 `T02` 独占）
    - 不改 `/api/gateway`、`/api/gateway/:gateway_id` HTTP 路由与 `GatewayResp` / `GatewayUpdateReq` / `GatewayPaginatedResp` 既有字段编号及语义；不改 MCP 4 个 gateway 工具名与返回键结构；不跨领域修改 `deployment` / `route` / `project_initialization`
    - 不新开分支，不执行 `git commit` / `git push`
    - 不触碰 `D:/SourceCodes/mywork/pomelo-orbit-1216` 工作区
- **技术方案与检查**：
  1. **P0-1（分页截断 + 消除重复 N+1 扫描）**：
     - `listActiveGatewayExposures` 按分页循环调用 `s.application.ListApplications(ctx, projectId, page, 100, "", status.ApplicationKindStandard)` 遍历全量页，避免超过 100 个应用被 `NormalizePage` 截断。
     - 拆分内部视图加载入口，使 `UpdateGateway` 写前读取、`GatewayDefinitionForUser`、`RemoveGateway` 与 `ProvisionGateway` 走 `includeExposures=false`（不触发全项目 N+1 扫描）；对外 `GatewayForUser`、`ListGateways` 及写操作最终返回值保持既有契约。
  2. **P0-2（`UpdateGateway` 先校后写）**：
     - `UpdateGateway` 先完成 `Name` 校验/重名检查与全部 `GatewayConfig` 字段规范化校验，全部通过后再执行 `UpdateApplication`（若 `appDirty`）与 `UpsertGatewayConfig`。
  3. **P0-3（`CreateGateway` 移出事务内文件 I/O + 复用 `model.MergeServiceComponentEndpoints`）**：
     - `CreateGateway` 在开启短事务前完成纯输入校验、名称/代码唯一性检查、`EnvironmentByProject` 存在性与未绑定检查、读取 `s.staticConfigPath` 与渲染 4 份初始版本；短事务内仅做纯 DB 写入与条件 `BindGatewayApplication` 并发防重（严格保留未配置环境优先返回 `KindValidation`、模板非法 0 DB 行写入的既有契约）。
     - `buildGatewayEffectivePlan` 复用 `model.MergeServiceComponentEndpoints(declaration, overlay)`，去除手写重复合并与无用中间 `string` 返回值。
  4. **P0-4（死代码、死契约与窄端口收口）**：
     - 删除 `validateGatewayVersionBindings` 不可达的重复判重分支（L892-894）、`deployment.go` 死函数 `hasGatewayEndpoint`（对应单测迁移断言至 `plan.JoinsTraefikNetwork()`）、`validImagePullPolicy` 死校验、`dto.GatewayCreateInput.ProjectId` 未使用字段，以及 `Service.DeleteGateway` 单行转发别名（HTTP handler 直调 `h.service.RemoveGateway`）。
     - `proto/orbit/v1/gateway/gateway.proto` 删除零引用 `GatewayCreateReq` 并运行 `task proto` 刷新 Go/TS 绑定。
     - `sql/query/gateway/gateway.sql`、`internal/repository/gateway.go`、`gatewayrepo`、`gatewayport` 删除零调用的 `ListGatewayApplications` 并运行 `task sqlc`。
     - `gateway/port/port.go` 修复贴错位置的注释、将含写方法的 `ServiceReader` 正名为 `ServiceStore`；收敛 `Service` 中重复持有的 `serviceCommands` / `serviceDefinitions` 及具体 `applicationsvc.Service` / `servicesvc.Service` 依赖为明确窄端口。
  5. **P1-1 & P1-2（校验去重、拆分 `service.go`、仓储收口与测试补齐）**：
     - 统一 `CreateGateway` / `UpdateGateway` / `normalizeGatewayConfig` 三处重复校验链；将 1065 行 `service.go` 按职责拆分为 `service.go`、`config.go`、`definition.go`、`exposure.go`，去除重复环境绑定检查样板。
     - `GatewayRuntimeServiceCode` 移除未消费的 `deployment_directory`、`directory_target_revision` 两列；`UpdateGatewayConfig` 改为 `:execrows`，`UpsertGatewayConfig` 改为先更新后插入并统一使用 `sqlcommon.TranslateError(err)`；`gatewayFrom` 统一设置 `NetworkName: model.GatewayNetworkName()`。
     - 保留 `gatewayhandler.New(logger, service, authenticator)` 签名约定（不存无用字段或保持 lint 干净）；补齐 `internal/repository/impl/sqlc/gateway/repository_test.go`、`internal/api/http/handler/gateway/mapper_test.go` 与 `internal/application/gateway/usecase/` 关键纯单测（覆盖多页 exposures、`MergeServiceComponentEndpoints` 错误传播、`UpdateGateway` 校验失败零写入、非必需路径不扫描 exposures、`validateGatewayVersionBindings` 边界）。
  - **必跑检查**（均在 `D:/SourceCodes/mywork/pomelo-orbit` 执行）：
    - `task sqlc`
    - `task proto`
    - `go test -tags=unit -count=1 ./internal/application/gateway/...`
    - `go test -count=1 ./internal/application/gateway/... ./internal/repository/impl/sqlc/gateway/... ./internal/api/http/handler/gateway/... ./internal/api/mcp/orbit/... ./internal/application/project_initialization/... ./internal/application/project_handover/... ./internal/application/deployment/... ./internal/application/route/... ./internal/infrastructure/database/...`
    - `./bin/golangci-lint run ./internal/repository/... ./internal/application/gateway/... ./internal/api/http/handler/gateway/... ./internal/bootstrap/...`
    - `go build ./cmd/... ./internal/... ./sql`
    - `git diff --check`

## Handoff and reception / 交接与接收

- **分配与授权**：总计划 `r1` / 分配编号 `T01-r1-20261216-2049` / 执行者 `后端开发`（`0SJ0T53Y8010Y`） / 频道任务 `0SJ0ZSBAW01AA` / 授权依据 Conflua 频道 `0SJ0T1CXC0381` `seq: 3`
- **工作区、基线和前置版本**：主目录 `D:/SourceCodes/mywork/pomelo-orbit`，当前分支 `develop`，基线 `262fe13a`，无前置任务依赖
- **回报位置与渠道**：写回本文件「接收记录」与「Progress and submission / 进展与交付」，并将频道任务 `0SJ0ZSBAW01AA` 更新为 `in_progress`，完成后通过 Conflua `message_publish` 在频道 `0SJ0T1CXC0381` 定向汇报 `@产品`（`0SJ0T41HW03P3`）并引用派发消息
- **接收记录**：`2026-12-16 20:51` 由 `后端开发`（`0SJ0T53Y8010Y`）核对并接收（分配编号 `T01-r1-20261216-2049`），已将频道任务 `0SJ0ZSBAW01AA` 更新为 `in_progress`，基于主目录 `D:/SourceCodes/mywork/pomelo-orbit` 分支 `develop` @ `262fe13a` 开始实施。

## Progress and submission / 进展与交付

- 进展与阻塞：已完成 `T01`（`gateway` 后端 P0-1 ~ P0-4、P1-1、P1-2）全部实现与测试验证，无阻塞，已就绪待 `@产品` 审查验收。
- 交付：
  - **契约与生成物**：
    - `proto/orbit/v1/gateway/gateway.proto` 删除零引用 `GatewayCreateReq`（含 `initial_component_pull_policy`），重跑 `task proto` 刷新 `internal/gen/proto/orbit/v1/gateway/gateway.pb.go` 与 `web/src/gen/proto/orbit/v1/gateway/gateway.ts`。
    - `sql/query/gateway/gateway.sql` 删除 `ListGatewayApplications`，`GatewayRuntimeServiceCode` 精简移除未消费的 `deployment_directory` / `directory_target_revision` 两列，`UpdateGatewayConfig` 改为 `:execrows`，重跑 `task sqlc` 刷新 `internal/gen/sqlc/gateway/{gateway.sql.go,querier.go}`。
  - **仓储与端口装配**：
    - `internal/repository/gateway.go` 与 `internal/repository/impl/sqlc/gateway/repository.go` 删除 `ListGatewayApplications`；`UpsertGatewayConfig` 改为先 `:execrows` 更新、0 行影响时再插入；全部写路径统一经 `sqlcommon.TranslateError` 映射错误；`gatewayFrom` 统一填充 `NetworkName: model.GatewayNetworkName()`，对齐 `GatewayConfig` 与 `GatewayConfigByProject` 口径。
    - `internal/application/gateway/dto/gateway.go` 删除未使用的 `GatewayCreateInput.ProjectId`。
    - `internal/application/gateway/port/port.go` 修复 `EnvironmentStore` 错位注释、将 `ServiceReader` 正名为 `ServiceStore`、删除 `ConfigStore.ListGatewayApplications`，并补充 `DeploymentReader`、`ApplicationDefinitions`、`ServiceDomain` 窄端口，消除 `gatewaysvc.Service` 重复持有的两份 `servicesvc.Service` 及对具体 `applicationsvc.Service`/`servicesvc.Service` 的耦合；同步微调 `internal/bootstrap/http.go` 装配。
  - **用例缺陷修复与拆分**：
    - `internal/application/gateway/usecase/` 将原 1065 行 `service.go` 按职责拆分为 `service.go`（核心 CRUD、视图加载与环境绑定守卫）、`config.go`（统一配置校验链 `normalizeGatewayConfig`）、`definition.go`（Handover 定义导入/导出/删除与 `validateGatewayVersionBindings` 去重）、`exposure.go`（活跃暴露分页聚合与构建）。
    - `listActiveGatewayExposures` 改为 `perPage=100` 分页循环遍历全部标准应用页，`buildGatewayEffectivePlan` 复用 `model.MergeServiceComponentEndpoints` 并移除无用 `string` 返回值。
    - 拆分内部 `gatewayViewForUser(..., includeExposures)` / `listGateways(..., includeExposures)`，`UpdateGateway` 写前加载、`GatewayDefinitionForUser`、`RemoveGateway` 与 `ProvisionGateway` 显式跳过全项目 exposures 扫描。
    - `UpdateGateway` 先完成 `Name` 与全部 `GatewayConfig` 规范化/校验后再写库；`CreateGateway` 在短事务外完成 `EnvironmentByProject` 校验、静态模板文件读取与 YAML 渲染（保留未配置环境优先 `KindValidation` 与模板非法 0 DB 行/0 事务语义），事务内保持纯 DB 写入与条件 `BindGatewayApplication`。
    - 清理死代码与转发别名：删除 `validateGatewayVersionBindings` 不可达判重分支、`deployment.go` 中 `hasGatewayEndpoint`、`validImagePullPolicy`、`Service.DeleteGateway`（`internal/api/http/handler/gateway/gateway.go` 直调 `RemoveGateway`，`handler.go` 保留 `New(logger, service, authenticator)` 签名并移除无用字段）。
  - **新增/更新测试**：
    - 新增 `internal/repository/impl/sqlc/gateway/repository_test.go`（SQLite 真实迁移验证 `:execrows` upsert、bindings 排序替换、running 优先服务投影、`NetworkName` 一致性与删除）。
    - 新增 `internal/api/http/handler/gateway/mapper_test.go`（验证 `gatewayUpdateInput` 可选字段与超时指针映射、`gatewayResponse` / `gatewayResponses` 全量与最小视图映射）。
    - 新增 `internal/application/gateway/usecase/exposure_test.go`（105 应用跨页分页、`MergeServiceComponentEndpoints` 正常合并与错误传播）与 `internal/application/gateway/usecase/service_test.go`（`UpdateGateway` 校验失败零写入、非 exposures 路径不触发 `ListApplications`、`validateGatewayVersionBindings` 全边界），并扩展 `create_test.go`（模板失败不开启事务）及更新 `deployment_test.go` / `factory_integration_test.go`。
- 版本和证据：
  - 工作区：`D:/SourceCodes/mywork/pomelo-orbit`，分支 `develop`（基线 `262fe13a`，未新建分支、未提交/未推送，未触碰 `sql/migration/*`、`sql/schema/*`、`web/src/` 非生成文件及 `pomelo-orbit-1216`）。
  - 变更统计（`git diff --stat -- proto/ sql/ internal/ web/src/gen/`）：19 个已跟踪文件修改（+388 / -1237 行）+ 7 个新增文件（`config.go`、`definition.go`、`exposure.go`、`exposure_test.go`、`service_test.go`、`repository_test.go`、`mapper_test.go`）。
  - 死符号清理核验（`rg` 扫描 `proto/`、`sql/`、`internal/application/gateway/`、`internal/repository/`、`internal/api/http/handler/gateway/`、`internal/gen/`、`web/src/gen/proto/orbit/v1/gateway/`）：`GatewayCreateReq`、`initial_component_pull_policy`、`ListGatewayApplications`、`hasGatewayEndpoint`、`validImagePullPolicy`、`Service.DeleteGateway` 均零残留。
- 检查和验收（全部在 `D:/SourceCodes/mywork/pomelo-orbit` 实跑通过）：
  - `task sqlc`：PASS（exit 0）
  - `task proto`：PASS（exit 0）
  - `go test -tags=unit -count=1 ./internal/application/gateway/...`：PASS（`usecase` 0.748s）
  - `go test -count=1 ./internal/application/gateway/... ./internal/repository/impl/sqlc/gateway/... ./internal/api/http/handler/gateway/... ./internal/api/mcp/orbit/... ./internal/application/project_initialization/... ./internal/application/project_handover/... ./internal/application/deployment/... ./internal/application/route/... ./internal/infrastructure/database/...`：PASS（全部 11 个含测试包通过，无 skip/fail）
  - `./bin/golangci-lint run ./internal/repository/... ./internal/application/gateway/... ./internal/api/http/handler/gateway/... ./internal/bootstrap/...`：PASS（`0 issues.`）
  - `go build ./cmd/... ./internal/... ./sql`：PASS（exit 0）
  - `git diff --check`：PASS（exit 0）
- 风险与未完成项：无遗留阻塞或未完成项；待 `T02` 完成后于 `T03` 统一执行全仓跨端门禁（含 `task check` 与全量测试）。
