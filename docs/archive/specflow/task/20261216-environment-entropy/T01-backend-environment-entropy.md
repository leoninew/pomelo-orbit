# Task / 子任务 T01：backend-environment-entropy

最后修改时间: 2026-12-16 18:02:00

## Review status / 审查状态

Accepted

## Parent and scope / 父任务与范围

- **总意图与权威总计划**：`D:/SourceCodes/mywork/pomelo-orbit/docs/intent/20261216-environment-entropy.md`、`D:/SourceCodes/mywork/pomelo-orbit/docs/plan/20261216-environment-entropy.md`（任务 ID `T01` / 频道任务 `0SHZQ0E3G02FA`，方案修订 `r1`）
- **交付与验收**：完成 `environment` 领域后端 P0-1 ~ P0-4、P1-2、P1-3 熵减并通过相关包测试与静态检查；对应意图验收标准 `A01`–`A05`。
- **工作范围与直接依赖**：
  - **可写文件**：
    - `proto/orbit/v1/environment/environment.proto`
    - `sql/query/environment/environment.sql`
    - `internal/gen/sqlc/environment/...`、`internal/gen/proto/orbit/v1/environment/environment.pb.go`、`web/src/gen/proto/orbit/v1/environment/environment.ts`（通过 `task sqlc` / `task proto` 生成）
    - `internal/repository/environment.go`、`internal/repository/impl/sqlc/environment/...`
    - `internal/application/environment/usecase/...`
    - 本任务文档 `docs/task/20261216-environment-entropy/T01-backend-environment-entropy.md` 的接收与交付章节
  - **禁止修改**：
    - `sql/migration/*` 与 `sql/schema/*`（不动历史迁移与表结构）
    - `web/src/` 下除 `web/src/gen/proto/orbit/v1/environment/environment.ts` 外的任何前端文件（由 `T02` 独占）
    - 不执行 `git commit` / `git push`
    - 不合并 `TargetResolver` 与 `Service.resolveConnectionTarget`（安全边界不同）
    - 不触碰 `D:/SourceCodes/mywork/pomelo-orbit-1216` 工作区
- **技术方案与检查**：
  1. **P0-1**：`EnvironmentStore` 新增 `EnvironmentAccessByTarget(...)`，删除 `service.go` 私有接口 `environmentAccessTargetReader` 与 `view.go` 类型断言。
  2. **P0-2**：`AccessService.AcquireTerminal` 直接复用 `s.target(...)` 的 `target` 调用 `s.terminal.acquire(...)`；`AccessService.List` 循环前对 `nodeId == ""` 短路返回空切片；抽取 `Service.activateAccess(ctx, env, access)` 消除 `AccessService.ActivateAccess` 重复鉴权与重复查库。
  3. **P0-3**：删除 `EnvironmentAccessActivateReq` 并重跑 `task proto`；删除无生产调用方的 `SaveTargetDefinitionForUser`（统一为 `SaveTargetDefinitionForHandover` 并同步测试），保存末尾直接调 `s.configurationFromEnvironment(ctx, environment)` 避免重复成员鉴权与环境回查。
  4. **P0-4**：
     - `ssh_initialization.go` 抽取 `prepareSSHCommandView` 消除两个 `PrepareSSH*` 入口 20 行复制；
     - `service.go` 抽取 `applySSHTargetUpdate` 消除 `UpdateAccessForUser`/`upsertInitialization` 12 行 SSH 字段合并复制；
     - 收拢 4 处本地接入 `nodeId` / 平台一致性 / 节点归属校验 helper，保持错误种类与既有业务语义一致；
     - `probe.go` 合并 `localProbeDiagnostic` 与 `safeProbeDiagnostic` 为统一 `probeDiagnostic(err, fallback)`（均用 `errors.As`）；
     - `defaultAccessName` 改用 `strconv.Itoa` 替换 `string(rune('0'+index))`。
  5. **P1-2**：在 `internal/application/environment/usecase/` 抽取统一内存 fake（实现含 `EnvironmentAccessByTarget`）替换 5 套重复局部 stub，并在单测补充 `TargetMayBeShared` 及 `AccessService` 单次解析/空 `nodeId` 短路测试；为 4 个 `*_integration_test.go`（`//go:build !unit`）抽取共用内存 SQLite 建库与项目初始化 helper。
  6. **P1-3**：`sql/query/environment/environment.sql` 将 `UpdateEnvironmentNodeAccess` 改为 `:execrows` 并重跑 `task sqlc`，`Repository.SetEnvironmentNodeAccess` 改用先 `Update`（0 行再 `Insert`）；检查 `UpdateEnvironmentForUser` 更新后是否可显式赋值 `item.UpdatedAt = time.Now().UTC()` 消除多余 `environmentForProject` 回查（核对仓储层 `UpdateEnvironment` 行为后再精简）。
  - **必跑检查**（均在 `D:/SourceCodes/mywork/pomelo-orbit` 执行）：
    - `task sqlc`
    - `task proto`
    - `go test -count=1 ./internal/application/environment/... ./internal/repository/impl/sqlc/environment/... ./internal/api/http/handler/environment/... ./internal/application/project_handover/... ./internal/api/mcp/orbit/... ./internal/api/cli/...`
    - `./bin/golangci-lint run ./internal/repository/impl/sqlc/environment/... ./internal/application/environment/... ./internal/api/http/handler/environment/...`
    - `go build ./cmd/... ./internal/... ./sql`
    - `git diff --check`

## Handoff and reception / 交接与接收

- **分配与授权**：总计划 `r1` / 分配编号 `T01-r1-20261216-1752` / 执行者 `后端开发`（`0SHXJ2A3R00VA`） / 频道任务 `0SHZQ0E3G02FA` / 授权依据 Conflua 频道 `0SHXCV9H8036B` `seq: 41`
- **工作区、基线和前置版本**：主目录 `D:/SourceCodes/mywork/pomelo-orbit`，分支 `refactor/environment-entropy`，基线 `ead054c4`，无前置任务依赖
- **回报位置与渠道**：写回本文件「接收记录」与「Progress and submission / 进展与交付」，并通过 Conflua `message_publish` 在频道 `0SHXCV9H8036B` 定向汇报 `@产品`（`0SHXCXVQM00W5`）并引用派发消息
- **接收记录**：2026-12-16 17:52，执行者 `后端开发`（`0SHXJ2A3R00VA`），分配编号 `T01-r1-20261216-1752`，已确认工作目录为主目录 `D:/SourceCodes/mywork/pomelo-orbit`（分支 `refactor/environment-entropy`，基线 `ead054c4`）并核对总意图、总计划 `r1` 与本任务文档，频道任务 `0SHZQ0E3G02FA` 已更新为 `in_progress`。

## Progress and submission / 进展与交付

- 进展与阻塞：已完成全部 P0-1 ~ P0-4、P1-2、P1-3 实现、代码生成与测试重构，无未解决阻塞；频道任务 `0SHZQ0E3G02FA` 保持 `in_progress` 等待验收。
- 交付：
  - **P0-1**：`internal/repository/environment.go` 的 `EnvironmentStore` 新增 `EnvironmentAccessByTarget(...)`；移除 `internal/application/environment/usecase/service.go` 私有接口 `environmentAccessTargetReader` 与 `view.go` 运行时类型断言，直接调用仓储接口。
  - **P0-2**：`internal/application/environment/usecase/access.go` 中 `AccessService.AcquireTerminal` 复用 `s.target(...)` 结果直接调用 `s.terminal.acquire(...)`（消除重复成员鉴权与重复解析/解密）；`AccessService.List` 在遍历项目前对 `nodeId == ""` 短路返回空切片；抽取 `Service.activateAccess(ctx, env, access)` 供 `ActivateAccessForUser` 与 `AccessService.ActivateAccess` 共享。
  - **P0-3**：删除 `proto/orbit/v1/environment/environment.proto` 未使用的 `EnvironmentAccessActivateReq` 并通过 `task proto` 重新生成 `environment.pb.go` 与 `environment.ts`；删除无生产调用方的 `SaveTargetDefinitionForUser` 别名（统一使用 `SaveTargetDefinitionForHandover` 并同步集成测试），保存末尾直接调用 `s.configurationFromEnvironment(ctx, environment)` 消除重复成员鉴权与环境回查。
  - **P0-4**：`ssh_initialization.go` 抽取 `prepareSSHCommandView` 复用两个 `PrepareSSH*` 入口；`service.go` 抽取 `applySSHTargetUpdate` 与本地接入校验/认领 helper（`requireCurrentNodeId`、`validateLocalNodePlatform`、`claimLocalAccess`，保留激活路径 `KindValidation` 与绑定/初始化路径 `KindConflict` 语义）；`probe.go` 合并 `localProbeDiagnostic` 与 `safeProbeDiagnostic` 为统一 `probeDiagnostic(err, fallback)`（使用 `errors.As`）；`defaultAccessName` 改用 `strconv.Itoa`。
  - **P1-2**：新增统一内存 fake `environment_store_fake_test.go`（实现完整 `repository.EnvironmentStore`，含 `EnvironmentAccessByTarget` 与调用计数）替换 5 套局部 stub，在 `access_test.go` / `probe_test.go` / `initialization_save_test.go` / `view_test.go` 补齐 `TargetMayBeShared`、`AccessService` 单次解析与空 `nodeId` 短路、包装错误诊断和 `defaultAccessName` 超过 9 的纯单测；新增 `integration_support_test.go`（`//go:build !unit`）为 4 个 `*_integration_test.go` 抽取共用内存 SQLite 建库与环境服务构造 helper。
  - **P1-3**：`sql/query/environment/environment.sql` 将 `UpdateEnvironmentNodeAccess` 改为 `:execrows` 并重跑 `task sqlc`，`internal/repository/impl/sqlc/environment/repository.go` 的 `SetEnvironmentNodeAccess` 改为先 `Update`（0 行再 `Insert`），并在 `repository_test.go` 增加同时间戳幂等重写断言；`Repository.UpdateEnvironment` 支持使用非零 `environment.UpdatedAt`，`Service.UpdateEnvironmentForUser` 显式设置 `item.UpdatedAt = time.Now().UTC()` 并省去更新后的冗余 `environmentForProject` 回查。
- 版本和证据：
  - 工作区：`D:/SourceCodes/mywork/pomelo-orbit`（分支 `refactor/environment-entropy`，基线 `ead054c4`，未执行 `git commit` / `git push`，未触碰 `pomelo-orbit-1216`、`sql/migration/*`、`sql/schema/*` 或非生成前端文件）。
  - 变更统计（T01 边界内）：修改 29 个文件（+346 / -736），新增 2 个测试辅助文件（`environment_store_fake_test.go` 302 行、`integration_support_test.go` 78 行）：
    - 契约与生成：`proto/orbit/v1/environment/environment.proto`、`sql/query/environment/environment.sql`、`internal/gen/proto/orbit/v1/environment/environment.pb.go`、`internal/gen/sqlc/environment/environment.sql.go`、`internal/gen/sqlc/environment/querier.go`、`web/src/gen/proto/orbit/v1/environment/environment.ts`
    - 仓储层：`internal/repository/environment.go`、`internal/repository/impl/sqlc/environment/repository.go`、`internal/repository/impl/sqlc/environment/repository_test.go`
    - 应用层实现：`internal/application/environment/usecase/{access,configuration,probe,service,ssh_initialization,view}.go`
    - 应用层测试：`internal/application/environment/usecase/{access,command,forward,host_identity_policy,initialization_save,probe,target,terminal,view,environment_credential_fake}_test.go`、`internal/application/environment/usecase/{configuration,credential_lifecycle,service,target_warning}_integration_test.go`、新增 `internal/application/environment/usecase/{environment_store_fake,integration_support}_test.go`
- 检查和验收（均在 `D:/SourceCodes/mywork/pomelo-orbit` 实跑通过）：
  - `task sqlc`：exit 0
  - `task proto`：exit 0
  - `go test -count=1 ./internal/application/environment/... ./internal/repository/impl/sqlc/environment/... ./internal/api/http/handler/environment/... ./internal/application/project_handover/... ./internal/api/mcp/orbit/... ./internal/api/cli/...`：全通过（`environment/usecase` 2.319s、`sqlc/environment` 0.616s、`handler/environment` 0.307s、`project_handover/dto` 0.556s、`project_handover/usecase` 0.510s、`mcp/orbit` 1.979s、`cli` 1.520s）
  - `go test -tags=unit -count=1 ./internal/application/environment/...`：通过（`environment/usecase` 0.744s）
  - `./bin/golangci-lint run ./internal/repository/impl/sqlc/environment/... ./internal/application/environment/... ./internal/api/http/handler/environment/...`：`0 issues.`
  - `go build ./cmd/... ./internal/... ./sql`：exit 0
  - `git diff --check`（含全量及 T01 路径范围）：exit 0
  - 残余符号检索（`EnvironmentAccessActivateReq|SaveTargetDefinitionForUser|environmentAccessTargetReader|localProbeDiagnostic|safeProbeDiagnostic`）：0 命中
- 风险与未完成项：无未完成项；MySQL `UpdateEnvironmentNodeAccess` 的 `:execrows` 依赖 DSN 中既有的 `clientFoundRows=true`（已核对 `database_test.go` 保持开启），已保留 `TargetResolver` 与 `Service.resolveConnectionTarget` 分离边界。
