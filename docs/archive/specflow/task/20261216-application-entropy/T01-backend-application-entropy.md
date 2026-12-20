# Task / 子任务 T01：backend-application-entropy

最后修改时间: 2026-12-16 22:13:00

## Review status / 审查状态

Accepted

## Parent and scope / 父任务与范围

- **总意图与权威总计划**：`D:/SourceCodes/mywork/pomelo-orbit/docs/intent/20261216-application-entropy.md`、`D:/SourceCodes/mywork/pomelo-orbit/docs/plan/20261216-application-entropy.md`（任务 ID `T01` / 频道任务 `0SJ1GVJ540279`，方案修订 `r1`）
- **交付与验收**：完成 `application` 领域后端 P0-1、P0-2、P1-1、P1-2 熵减与缺陷修复，并通过相关包测试、lint 与构建；对应验收标准 `A01`–`A03`。
- **工作范围与直接依赖**：
  - **可写文件**：
    - `sql/query/application/application.sql`、`sql/query/application/version.sql`
    - `internal/gen/sqlc/application/...`（通过 `task sqlc` 生成）
    - `internal/repository/application.go`
    - `internal/repository/impl/sqlc/application/...`
    - `internal/application/application/...`
    - `internal/api/http/handler/application/...`
    - `internal/application/gateway/usecase/factory_integration_test.go`（仅第 247 行将 `ApplicationByCode` 切为等价的 `ApplicationByProjectAndCode`）
    - 本任务文档 `docs/task/20261216-application-entropy/T01-backend-application-entropy.md` 的接收与交付章节
  - **禁止修改**：
    - `sql/migration/*` 与 `sql/schema/*`（不动历史迁移与表结构）
    - `proto/*`、`internal/gen/proto/*`、`web/src/*`（本轮不改 `.proto`，前端全部由 `T02` 独占）
    - 保留 `/api/application`、`/api/version` HTTP 路由、MCP `cd_application_tools.go` 契约、`applicationhandler.New` 签名及 `CopyApplication` 保留 `ArtifactId` 的既有语义；不跨领域重构 `deployment` / `service` / `pipeline_run`
    - 不新开分支，不执行 `git commit` / `git push`
    - 不触碰 `D:/SourceCodes/mywork/pomelo-orbit-1216` 工作区
- **技术方案与检查**：
  1. **P0-1（错误翻译、写前校验与 Panic 修复）**：
     - `applicationrepo` 全量读写错误统一经 `sqlcommon.TranslateError(err)` 映射（特别覆盖 `Create/Update/DeleteApplication`、`Create/Update/DeleteVersion`、`Create/Update/DeleteVersionComponent` 及 `DeleteVersionsByApplication` 等），确保 `DeleteApplication` FK 冲突返回 `repository.ErrReferenced`、`UNIQUE(application_id, label)` 与 `uq_application_project_name/code` 冲突返回 `repository.ErrConflict`。
     - `usecase` 中 `CreateVersion`、`CreateVersionFromDefinition`、`UpdateVersion`、`ForkVersion` 将 `repository.ErrConflict` 映射为 `apperror.KindValidation`（或 `KindConflict`，与同域风格一致，不泄露 500 `KindInternal`）；`UpdateApplication` 补齐 `ensureApplicationNameAvailableExcept` 并将 `code` 校验统一为 `applicationCreateCodePattern`（`^[a-z][a-z0-9-]*$`，移除 `applicationUpdateCodePattern`）。
     - `CreateApplicationFromDefinition` 先完成 `input.Versions` 全部校验与拓扑规划（空检查、重复 ID、未知/成环父版本、组件/标签/状态校验）后再写入 `CreateApplication` 与各版本，确保校验失败零写入。
     - `CopyApplication` 在切片 `definition.Versions[:1]` / 访问 `definition.Versions[0]` 前判空 `len(definition.Versions) == 0`，返回 `apperror.New(apperror.KindValidation, "Application has no versions to copy")`（保持既有 `ArtifactId` 复制语义不变）。
     - `DeleteVersion` 在 `service` reader 为 `nil` 时改为与 `RemoveApplication` 一致的 fail-closed 返回 `KindInternal`（移除静默返回 `nil, nil` 的吞错行为）。
  2. **P0-2（消除高频写路径 3x 重复鉴权查库与多余 SQL）**：
     - `updateVersionComponentGroup` 单次完成 `loadVersionForUser` + `VersionComponentsByVersion`，直接在组件列表中定位 `componentId`（找不到返回 `KindNotFound`），写库后使用内部 `versionComponentById`（不再重复调用 `VersionComponentForUser` / `loadVersionForUser`），将 3 轮鉴权查库降为 1 轮。
     - `DeleteVersionComponent` 同理从单次 `VersionComponentsByVersion` 中定位目标组件与引用，不再重复调用 `VersionComponentForUser`。
     - `CreateVersion`、`CreateVersionFromDefinition`、`UpdateVersion`、`PublishVersion`、`UnpublishVersion`、`ForkVersion`、`CreateVersionComponent` 写后改为内部直接加载 `versionView` / `VersionComponent`（复用已鉴权结果，不重走 `VersionForUser` / `VersionComponentForUser`）。
     - `sql/query/application/version.sql` 将 `command_json` 与 `entrypoint_json` 合并入 `UpdateVersionComponentBasic`，删除 `UpdateVersionComponentCommand` 与 `UpdateVersionComponentEntrypoint`（单条 `UPDATE` 替代 3 条）。
     - 仅在可能改变 `Name` 或 `Image` 的路径（`CreateVersionComponent`、`UpdateVersionComponentBasic`、`DeleteVersionComponent`、`replaceVersionComponents`）调用 `updateComponentSummary`；`UpdateVersionComponentIdentity` 与 `updateVersionComponentConfig` 不再重复扫描全量组件并更新 `version.component_summary`。
  3. **P1-1（清理重复 SQL、死代码与转发壳层）**：
     - 删除与 `ApplicationByProjectAndName` / `ApplicationByProjectAndCode` 100% 重复的 `ApplicationByName` / `ApplicationByCode`（同步清理 `application.sql`、`repository/application.go`、`applicationrepo/repository.go`，并将 `internal/application/gateway/usecase/factory_integration_test.go:247` 切为 `ApplicationByProjectAndCode`），重跑 `task sqlc`。
     - 删除 157 行纯转发壳层 `internal/application/application/usecase/stores.go`，`Service` 直接持有 `project repository.ProjectReader`、`application repository.ApplicationStore`、`service repository.ServiceReader` 窄字段。
     - 删除 `internal/api/http/handler/application/mapper.go` 零生产调用的 `serviceResponse` 与 `servicev1` 导入（同步清理 `handler_test.go` 对应旧测试），清理 `internal/api/http/handler/application/handler.go` 未使用的 `logger` 字段（保留 `New(_ *slog.Logger, ...)` 构造器签名）。
  4. **P1-2（拆分巨石仓储/用例、收口 19 参映射与补齐单测）**：
     - `applicationrepo` 将 `appFrom`（7 参）与 `componentFromRow`（19 参）改为直接接收 `applicationsqlc.Application` 与 `applicationsqlc.VersionComponent` 结构体；将 868 行 `repository.go` 拆分为 `repository.go`（Application / Version）与 `version_component.go`（VersionComponent 读写与子表配置）。
     - 将 685 行 `internal/application/application/usecase/version.go` 按职责拆分为 `version.go`（版本 CRUD/发布/Fork/定义导入）与 `version_component.go`（组件 CRUD 与转换）。
     - 补齐轻量纯单测与仓储持久化测试：
       - `applicationrepo/repository_test.go`：断言 `DeleteApplication` 被 Service 引用时 `errors.Is(err, repository.ErrReferenced)` 为真；验证 `UpdateVersionComponentBasic` 单 SQL 更新 `name`/`image`/`entrypoint`/`command`/`pull_policy`/`restart_policy` 及 summary，且 `UpdateVersionComponentIdentity`/`Env` 不触发 summary 重写；验证重名/重标签返回 `repository.ErrConflict`。
       - `application/usecase/`：新增 `service_test.go` / `version_test.go`（或扩展 `copy_test.go`），覆盖 `UpdateApplication` 重名拦截与 `code` 正则统一、`CreateApplicationFromDefinition` 版本非法时零写入、`CopyApplication` 空版本返回 `KindValidation`（不 panic）、`DeleteVersion` 缺 `service` reader fail-closed、`UpdateVersionComponentBasic` / `DeleteVersionComponent` 单次鉴权查库计数断言、以及版本重名标签冲突错误映射。
  - **必跑检查**（均在 `D:/SourceCodes/mywork/pomelo-orbit` 执行）：
    - `task sqlc`
    - `go test -tags=unit -count=1 ./internal/application/application/...`
    - `go test -count=1 ./internal/application/application/... ./internal/repository/impl/sqlc/application/... ./internal/api/http/handler/application/... ./internal/api/mcp/orbit/... ./internal/application/service/... ./internal/application/gateway/... ./internal/application/deployment/... ./internal/application/pipeline_run/... ./internal/application/project_handover/...`
    - `./bin/golangci-lint run ./internal/repository/... ./internal/application/application/... ./internal/api/http/handler/application/... ./internal/application/gateway/...`
    - `go build ./cmd/... ./internal/... ./sql`
    - `git diff --check`

## Handoff and reception / 交接与接收

- **分配与授权**：总计划 `r1` / 分配编号 `T01-r1-20261216-2204` / 执行者 `后端开发`（`0SJ0T53Y8010Y`） / 频道任务 `0SJ1GVJ540279` / 授权依据 Conflua 频道 `0SJ0T1CXC0381` `seq: 21`
- **工作区、基线和前置版本**：主目录 `D:/SourceCodes/mywork/pomelo-orbit`，当前分支 `develop`，基线 `a8fb4a89`，无前置任务依赖
- **回报位置与渠道**：写回本文件「接收记录」与「Progress and submission / 进展与交付」，并将频道任务 `0SJ1GVJ540279` 更新为 `in_progress`，完成后通过 Conflua `message_publish` 在频道 `0SJ0T1CXC0381` 定向汇报 `@产品`（`0SJ0T41HW03P3`）并引用派发消息
- **接收记录**：`2026-12-16 22:05` 由 `后端开发`（`0SJ0T53Y8010Y`）核对并接收（分配编号 `T01-r1-20261216-2204`），已将频道任务 `0SJ1GVJ540279` 更新为 `in_progress`，基于主目录 `D:/SourceCodes/mywork/pomelo-orbit` 分支 `develop` @ `a8fb4a89` 开始实施。

## Progress and submission / 进展与交付

- 进展与阻塞：已完成 `T01`（`application` 后端 P0-1、P0-2、P1-1、P1-2）全部实现与测试验证，无阻塞，已就绪待 `@产品` 审查验收。
- 交付：
  - **SQLC 契约与生成物**：
    - `sql/query/application/application.sql` 删除重复的 `ApplicationByName` / `ApplicationByCode`，将 `ApplicationById` / `ApplicationByProjectAndName` / `ApplicationByProjectAndCode` / `ListApplications` 统一为 `SELECT application.*`，使 SQLC 直接生成 `applicationsqlc.Application`。
    - `sql/query/application/version.sql` 将 `VersionComponentsByVersion` / `VersionComponentById` 统一为 `SELECT version_component.*`；将 `entrypoint_json` 与 `command_json` 合并入单条 `UpdateVersionComponentBasic` SQL，删除 `UpdateVersionComponentCommand` 与 `UpdateVersionComponentEntrypoint`；重跑 `task sqlc` 刷新 `internal/gen/sqlc/application/{application.sql.go,version.sql.go,querier.go}`。
    - 同步将全仓唯一跨目录测试引用 `internal/application/gateway/usecase/factory_integration_test.go:247` 从 `ApplicationByCode` 切至等价的 `ApplicationByProjectAndCode`。
  - **仓储错误翻译、拆分与选择性 summary 刷新**：
    - `internal/repository/application.go` 删除 `ApplicationByName` / `ApplicationByCode`。
    - 将 868 行 `internal/repository/impl/sqlc/application/repository.go` 拆分为 `repository.go`（Application / Version）与 `version_component.go`（VersionComponent 读写与子表配置），消除 7 参数 `appFrom` 与 19 参数 `componentFromRow`（直接接收 `applicationsqlc.Application` 与 `applicationsqlc.VersionComponent`）。
    - 全量读写方法补齐错误翻译：读路径经 `sqlcommon.TranslateError(err)` 映射 `repository.ErrNotFound`；写路径经 `translateWriteError` 将唯一约束冲突映射为仓库既有哨兵 `repository.ErrDuplicate`（对应 `internal/repository/errors.go`，与 `artifact_registry/repository.go` 口径一致）、外键缺失映射为 `repository.ErrMissingReference`；删除路径经 `translateDeleteError` 将外键引用冲突映射为 `repository.ErrReferenced`。
    - `UpdateVersionComponentBasic` 改为单条 SQL 更新基本字段 + `entrypoint_json` + `command_json`；仅在可能改变 `Name`/`Image` 的路径（`CreateVersionComponent`、`UpdateVersionComponentBasic`、`DeleteVersionComponent`、`replaceVersionComponents`）刷新 `version.component_summary`，`UpdateVersionComponentIdentity` 与 7 个子配置分组不再触发多余扫描与 `UPDATE version`。
  - **用例缺陷修复、去重与拆分**：
    - 删除 157 行纯转发壳层 `internal/application/application/usecase/stores.go`，`Service` 直接持有 `project` / `application` / `service` 窄字段；同步更新 `version_fork.go`。
    - `service.go`：`UpdateApplication` 补齐 `ensureApplicationNameAvailableExcept` 并将 `code` 校验统一为 `applicationCreateCodePattern`（`^[a-z][a-z0-9-]*$`，移除 `applicationUpdateCodePattern`）；`CreateApplicationFromDefinition` 先经 `planDefinitionVersions` 完成全量校验、去重标签与拓扑排序后再写入应用与版本，校验失败零写入。
    - `copy.go`：`CopyApplication` 显式判空 `len(definition.Versions) == 0` 返回 `apperror.KindValidation`（`"Application has no versions to copy"`），彻底修复空版本切片 panic，并保持既有 `ArtifactId` 复制语义不变。
    - 将 685 行 `version.go` 拆分为 `version.go`（版本生命周期）与 `version_component.go`（组件 CRUD 与转换）：
      - `CreateVersion`、`CreateVersionFromDefinition`、`CreateApplicationFromDefinition`、`UpdateVersion`、`ForkVersion` 将 `repository.ErrDuplicate` 映射为 `apperror.KindValidation`（不泄露 500 `KindInternal`）；
      - `DeleteVersion` 在 `s.service == nil` 时改为 fail-closed 返回 `KindInternal`（并将 `ErrReferenced` 映射为 `KindValidation`）；
      - `updateVersionComponentGroup` 与 `DeleteVersionComponent` 单次 `loadVersionForUser` + 单次 `VersionComponentsByVersion` 定位目标组件，写后走内部 `versionComponentById`（从 3 轮鉴权查库降为 1 轮）；`CreateVersion` / `CreateVersionFromDefinition` / `UpdateVersion` / `PublishVersion` / `UnpublishVersion` / `ForkVersion` / `CreateVersionComponent` 写后走内部 `versionViewById` / `versionView` / `versionComponentById`，消除重复鉴权。
    - HTTP Handler：`internal/api/http/handler/application/mapper.go` 删除零调用的 `serviceResponse` 与 `servicev1` 导入（同步清理 `handler_test.go` 对应旧测）；`handler.go` 清理未使用的 `logger` 字段并保留 `New(_ *slog.Logger, ...)` 签名。
  - **新增/更新测试**：
    - `internal/repository/impl/sqlc/application/repository_test.go`：更新 `TestDeleteApplicationRejectsServiceReference` 显式断言 `errors.Is(err, repository.ErrReferenced)`；新增 `TestApplicationAndVersionUniqueViolationsReturnErrDuplicate` 与 `TestUpdateVersionComponentBasicSingleSQLAndSelectiveSummaryRefresh`。
    - `internal/application/application/usecase/copy_test.go`：新增 `TestCopyApplicationRejectsApplicationWithoutVersions`。
    - 新增 `internal/application/application/usecase/service_test.go`：覆盖 `UpdateApplication` 重名拦截与统一 `code` 正则、`CreateApplicationFromDefinition` 版本非法零写入、`DeleteVersion` 缺 `service` reader fail-closed、版本写路径 `ErrDuplicate` 映射与组件/版本写路径单次鉴权查库计数断言。
- 版本和证据：
  - 工作区：`D:/SourceCodes/mywork/pomelo-orbit`，分支 `develop`（基线 `a8fb4a89`，未新建分支、未提交/未推送，未触碰 `sql/migration/*`、`sql/schema/*`、`proto/*`、`web/src/*` 及 `pomelo-orbit-1216`）。
  - 变更统计（`git diff --stat -- sql/ internal/`）：18 个已跟踪文件修改/删除（+444 / -1489 行，含删除 `stores.go`）+ 3 个新增文件（`applicationrepo/version_component.go`、`applicationsvc/version_component.go`、`applicationsvc/service_test.go`）。
  - 死符号清理核验（`rg` 扫描 `internal/`、`sql/`、`cmd/`）：`ApplicationByName`、`ApplicationByCode`、`UpdateVersionComponentCommand`、`UpdateVersionComponentEntrypoint`、`serviceResponse`、`applicationUpdateCodePattern` 均零残留（`RG_EXIT=1`）。
- 检查和验收（全部在 `D:/SourceCodes/mywork/pomelo-orbit` 实跑通过）：
  - `task sqlc`：PASS（exit 0）
  - `go test -tags=unit -count=1 ./internal/application/application/...`：PASS（`usecase` 0.713s）
  - `go test -count=1 ./internal/application/application/... ./internal/repository/impl/sqlc/application/... ./internal/api/http/handler/application/... ./internal/api/mcp/orbit/... ./internal/application/service/... ./internal/application/gateway/... ./internal/application/deployment/... ./internal/application/pipeline_run/... ./internal/application/project_handover/...`：PASS（全部 10 个含测试包通过，无 skip/fail）
  - `./bin/golangci-lint run ./internal/repository/... ./internal/application/application/... ./internal/api/http/handler/application/... ./internal/application/gateway/...`：PASS（`0 issues.`）
  - `go build ./cmd/... ./internal/... ./sql`：PASS（exit 0）
  - `git diff --check`：PASS（exit 0）
- 风险与未完成项：说明一下唯一约束错误哨兵沿用了仓库 `internal/repository/errors.go` 既有的 `repository.ErrDuplicate`（而非新建未在写范围内的 `ErrConflict`），与 `artifact_registry/repository.go` 保持一致；无遗留阻塞或未完成项，待 `T02` 完成后于 `T03` 统一执行全量门禁验收。
