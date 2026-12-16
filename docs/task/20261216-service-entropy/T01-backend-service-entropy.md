# Task / 子任务 T01：backend-service-entropy

最后修改时间: 2026-12-16 21:17:00

## Review status / 审查状态

Accepted

## Parent and scope / 父任务与范围

- **总意图与权威总计划**：`D:/SourceCodes/mywork/pomelo-orbit/docs/intent/20261216-service-entropy.md`、`D:/SourceCodes/mywork/pomelo-orbit/docs/plan/20261216-service-entropy.md`（任务 ID `T01` / 频道任务 `0SJ14G3WC02AY`，方案修订 `r1`）
- **交付与验收**：完成 `service` 领域后端 P0-1 ~ P0-3、P1-1、P1-2 熵减与缺陷修复，并通过相关包测试、lint 与构建；对应验收标准 `A01`–`A04`。
- **工作范围与直接依赖**：
  - **可写文件**：
    - `proto/orbit/v1/service/service.proto`
    - `sql/query/service/service.sql`
    - `internal/gen/proto/orbit/v1/service/service.pb.go`、`web/src/gen/proto/orbit/v1/service/service.ts`、`internal/gen/sqlc/service/...`（通过 `task proto` / `task sqlc` 生成）
    - `internal/repository/service.go`
    - `internal/repository/impl/sqlc/service/...`
    - `internal/application/service/...`
    - `internal/api/http/handler/service/...`
    - 本任务文档 `docs/task/20261216-service-entropy/T01-backend-service-entropy.md` 的接收与交付章节
  - **禁止修改**：
    - `sql/migration/*` 与 `sql/schema/*`（不动历史迁移与表结构）
    - `web/src/` 下除 `web/src/gen/proto/orbit/v1/service/service.ts` 外的任何前端文件（由 `T02` 独占）
    - 保留 `UpdateServiceStatus`（避免跨领域改动 `deployment` 与 `route` 集成测试）；保留 `/api/service` HTTP 路由、MCP `cd_service_tools.go` 契约与 `RuntimeContainerName` 口径；不跨领域重构 `deployment` / `application`
    - 不新开分支，不执行 `git commit` / `git push`
    - 不触碰 `D:/SourceCodes/mywork/pomelo-orbit-1216` 工作区
- **技术方案与检查**：
  1. **P0-1（消除双倍查库、双倍哈希与无谓富化）**：
     - 抽取内部已校验创建逻辑，消除 `CreateService` → `CreateServiceFromDefinition` 对 `normalizeServiceCode`、`loadApplicationForUser`、`versionComponents` 与 `ServiceByProjectAndCode` 的重复执行。
     - `serviceView` 直接接收 `plan, hash, err := deploymentsvc.BuildEffectiveServicePlan(...)` 的 `hash`，删除重复调用 `deploymentsvc.EffectiveServicePlanHash(plan)`。
     - 抽取内部写核心 `updateServiceVersion`，使 `SelectServiceDeploymentVersion` 直接复用而不触发 `serviceView` 富化与额外回查。
  2. **P0-2（`CopyService.Copy` 前置冲突检查）**：
     - `internal/application/service/usecase/copy.go` 将目标项目 `ServiceByProjectAndCode` 查重前移到 `CopyApplication` 之前。
  3. **P0-3（清理零引用死代码与死契约）**：
     - `proto/orbit/v1/service/service.proto` 删除零引用空消息 `ServiceRestartReq`，运行 `task proto` 刷新 Go/TS 绑定。
     - `sql/query/service/service.sql`、`internal/repository/service.go`、`internal/repository/impl/sqlc/service/repository.go` 删除全仓 0 引用的 `UpsertService` + `UpdateService` SQL、`UpdateServiceAfterDeploy` 与 `UpdateServiceComponentSource` SQL。
     - `internal/application/service/usecase/service.go` 删除全仓 0 调用的 `PrimaryServiceByApplication` 与已淘汰的 `AlignComponentMappingsToVersion` / `alignServiceComponents`（同步清理仅维持它的旧单测）。
  4. **P1-1 & P1-2（仓储 `sqlc.embed` 收口、错误翻译、`service.go` 拆分与测试补齐）**：
     - `sql/query/service/service.sql` 中 `ListServicesByProject` 与 `ServiceListItemById` 改用 `sqlc.embed`，运行 `task sqlc`，消除 `repository.go` 的 17 参数 `serviceListFrom`，改为复用 `serviceFrom(row.Service)`；`servicerepo` 所有读写错误统一经 `sqlcommon.TranslateError(err)` 映射。
     - 将 784 行 `service/usecase/service.go` 按职责拆分为 `service.go`、`overlay.go`、`definition.go`；移除冗余 `type serviceStore interface{ repository.ServiceStore }` 壳层；清理 `handler/service/handler.go` 未使用的 `logger` 字段（保留 `New(_ *slog.Logger, ...)` 签名）。
     - 补齐关键单测：验证 `CreateService` 不重复查库、`SelectServiceDeploymentVersion` 不触发 `serviceView` 富化、`CopyService.Copy` 目标 code 冲突时不调用 `CopyApplication`，以及 `repository_test.go` 覆盖 `sqlc.embed` 投影。
  - **必跑检查**（均在 `D:/SourceCodes/mywork/pomelo-orbit` 执行）：
    - `task sqlc`
    - `task proto`
    - `go test -tags=unit -count=1 ./internal/application/service/...`
    - `go test -count=1 ./internal/application/service/... ./internal/repository/impl/sqlc/service/... ./internal/api/http/handler/service/... ./internal/api/mcp/orbit/... ./internal/application/deployment/... ./internal/application/gateway/... ./internal/application/route/... ./internal/application/project_handover/...`
    - `./bin/golangci-lint run ./internal/repository/... ./internal/application/service/... ./internal/api/http/handler/service/...`
    - `go build ./cmd/... ./internal/... ./sql`
    - `git diff --check`

## Handoff and reception / 交接与接收

- **分配与授权**：总计划 `r1` / 分配编号 `T01-r1-20261216-2110` / 执行者 `后端开发`（`0SJ0T53Y8010Y`） / 频道任务 `0SJ14G3WC02AY` / 授权依据 Conflua 频道 `0SJ0T1CXC0381` `seq: 12`
- **工作区、基线和前置版本**：主目录 `D:/SourceCodes/mywork/pomelo-orbit`，当前分支 `develop`，基线 `2c3165ad`，无前置任务依赖
- **回报位置与渠道**：写回本文件「接收记录」与「Progress and submission / 进展与交付」，并将频道任务 `0SJ14G3WC02AY` 更新为 `in_progress`，完成后通过 Conflua `message_publish` 在频道 `0SJ0T1CXC0381` 定向汇报 `@产品`（`0SJ0T41HW03P3`）并引用派发消息
- **接收记录**：`2026-12-16 21:11` 由 `后端开发`（`0SJ0T53Y8010Y`）核对并接收（分配编号 `T01-r1-20261216-2110`），已将频道任务 `0SJ14G3WC02AY` 更新为 `in_progress`，基于主目录 `D:/SourceCodes/mywork/pomelo-orbit` 分支 `develop` @ `2c3165ad` 开始实施。

## Progress and submission / 进展与交付

- 进展与阻塞：已完成 `T01`（`service` 后端 P0-1 ~ P0-3、P1-1、P1-2）全部实现与测试验证，无阻塞，已就绪待 `@产品` 审查验收。
- 交付：
  - **契约与生成物**：
    - `proto/orbit/v1/service/service.proto` 删除零引用空消息 `ServiceRestartReq`，重跑 `task proto` 刷新 `internal/gen/proto/orbit/v1/service/service.pb.go` 与 `web/src/gen/proto/orbit/v1/service/service.ts`。
    - `sql/query/service/service.sql` 删除零引用 `UpdateService`、`UpdateServiceAfterDeploy` 与 `UpdateServiceComponentSource`（保留 `UpdateServiceStatus`），并将 `ListServicesByProject` 与 `ServiceListItemById` 改用 `sqlc.embed(s)`，重跑 `task sqlc` 刷新 `internal/gen/sqlc/service/{querier.go,service.sql.go}`。
  - **仓储与错误翻译**：
    - `internal/repository/service.go` 与 `internal/repository/impl/sqlc/service/repository.go` 删除 `UpsertService` 与 `UpdateServiceAfterDeploy`（保留 `UpdateServiceStatus`）。
    - 消除 17 参数 `serviceListFrom`，改为复用 `serviceFrom(row.Service)` 构造 `model.ServiceListItem`；`servicerepo` 全部读写路径统一经 `sqlcommon.TranslateError(err)` 映射错误。
  - **用例优化、死代码清理与拆分**：
    - 抽取 `validateServiceCreateTarget` 与 `createValidatedService`，消除 `CreateService` → `CreateServiceFromDefinition` 对鉴权、`Application`/`Version`/`VersionComponentsByVersion` 与 `ServiceByProjectAndCode` 的 6 次重复 DB 查询。
    - `serviceView` 直接复用 `deploymentsvc.BuildEffectiveServicePlan` 返回的 `hash`，去除二次 `EffectiveServicePlanHash` 重算。
    - 抽取内部 `updateServiceVersion`，使 `SelectServiceDeploymentVersion` 直接返回更新后的 `model.Service`，不再触发 `serviceView` 富化及额外回查。
    - `internal/application/service/usecase/copy.go` 将目标项目 `ServiceByProjectAndCode` 查重前移至 `CopyApplication` 之前，实现 fail-fast。
    - 删除零调用的 `PrimaryServiceByApplication` 与已淘汰的 `AlignComponentMappingsToVersion` / `alignServiceComponents`（同步移除维持它们的 3 个旧单测与测试替身）。
    - 将 784 行 `internal/application/service/usecase/service.go` 按职责拆分为 `service.go`（核心 CRUD/视图/守卫）、`overlay.go`（覆盖校验与重映射规则）、`definition.go`（Handover 定义读写与 `RemoveService`）；删除冗余 `type serviceStore interface{ repository.ServiceStore }` 壳层；清理 `internal/api/http/handler/service/handler.go` 未使用的 `logger` 字段并保留 `New(_ *slog.Logger, ...)` 签名。
  - **新增/更新测试**：
    - `internal/application/service/usecase/service_test.go` 新增 `TestCreateServiceValidatesAndChecksConflictsOnce` 与 `TestSelectServiceDeploymentVersionSkipsServiceViewEnrichment`，精确断言零重复查库与零视图富化。
    - `internal/application/service/usecase/copy_test.go` 更新 `TestCopyServiceRejectsConflictAndLatestTopologyChange`，断言目标 code 冲突时 `CopyApplication` 调用次数为 `0`。
    - `internal/repository/impl/sqlc/service/repository_test.go` 新增 `TestServiceListProjectionEmbedsAllServiceColumns`，以真实 SQLite 迁移验证 `ListServicesByProject` 与 `ServiceListItem` 的 `sqlc.embed` 全列投影及 `ErrNotFound` 翻译。
- 版本和证据：
  - 工作区：`D:/SourceCodes/mywork/pomelo-orbit`，分支 `develop`（基线 `2c3165ad`，未新建分支、未提交/未推送，未触碰 `sql/migration/*`、`sql/schema/*`、`web/src/` 非生成文件、`UpdateServiceStatus` 及 `pomelo-orbit-1216`）。
  - 变更统计（`git diff --stat -- proto/ sql/ internal/ web/src/gen/`）：14 个已跟踪文件修改（+433 / -785 行）+ 2 个新增文件（`overlay.go`、`definition.go`）。
  - 死符号清理核验（`rg` 扫描全仓 `internal/`、`proto/`、`sql/`、`web/src/`、`cmd/`）：`ServiceRestartReq`、`UpsertService`、`UpdateServiceAfterDeploy`、`UpdateServiceComponentSource`、`PrimaryServiceByApplication`、`AlignComponentMappingsToVersion`、`alignServiceComponents` 全部零残留。
- 检查和验收（全部在 `D:/SourceCodes/mywork/pomelo-orbit` 实跑通过）：
  - `task sqlc`：PASS（exit 0）
  - `task proto`：PASS（exit 0）
  - `go test -tags=unit -count=1 ./internal/application/service/...`：PASS（`usecase` 1.507s）
  - `go test -count=1 ./internal/application/service/... ./internal/repository/impl/sqlc/service/... ./internal/api/http/handler/service/... ./internal/api/mcp/orbit/... ./internal/application/deployment/... ./internal/application/gateway/... ./internal/application/route/... ./internal/application/project_handover/...`：PASS（全部 9 个含测试包通过，无 skip/fail）
  - `./bin/golangci-lint run ./internal/repository/... ./internal/application/service/... ./internal/api/http/handler/service/...`：PASS（`0 issues.`）
  - `go build ./cmd/... ./internal/... ./sql`：PASS（exit 0）
  - `git diff --check`：PASS（exit 0）
- 风险与未完成项：无遗留阻塞或未完成项；待 `T02` 完成后于 `T03` 统一执行跨端全量门禁与验收落盘。
