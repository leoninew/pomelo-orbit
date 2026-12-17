# Verification / 验证：environment-entropy

最后修改时间: 2026-12-16 18:06:00

## Review status / 审查状态

Accepted

## Scope and integration / 范围与集成

- **权威工作区与基线**：`D:/SourceCodes/mywork/pomelo-orbit`，分支 `refactor/environment-entropy`，基线 `develop` @ `ead054c4`。
- **范围与控制边界核对**：
  - 全量既有文件差异 `35 files changed, 513 insertions(+), 1035 deletions(-)` + 新增 6 个共享/测试辅助模块（后端 `environment_store_fake_test.go`、`integration_support_test.go`；前端 `sshInitCommand.ts`/`.test.ts`、`environmentAccessGuards.ts`/`.test.ts`）+ SpecFlow 记录文档。
  - `sql/migration/`、`sql/schema/` 零变更；对外 HTTP/MCP/CLI 行为语义不变；保留 `TargetResolver` 与 `Service.resolveConnectionTarget` 安全边界分离；未合并 `EnvironmentTargetFields.vue` 与 `EnvironmentAccessDialog.vue` 模板；未触碰 `D:/SourceCodes/mywork/pomelo-orbit-1216`。
  - 已淘汰符号全仓检索（`EnvironmentAccessActivateReq|SaveTargetDefinitionForUser|environmentAccessTargetReader|localProbeDiagnostic|safeProbeDiagnostic`）：`0 matches`。
- **子任务审查与集成**：
  - `T01`（`0SHZQ0E3G02FA` / `T01-r1-20261216-1752`，`后端开发`）：逐文件核对 Proto/SQLC/Repository/Usecase/测试真实 diff 与 MySQL DSN `ClientFoundRows=true`（`database.go:166`），已验收。
  - `T02`（`0SHZQ0EPG03M6` / `T02-r1-20261216-1752`，`前端开发`）：逐文件核对共享模块与调用方 import 更新，确认无兼容 re-export 且未触碰 `web/src/gen/`，独立复跑 `src/components/environment/` 单测（7 files / 19 tests 零警告），已验收。
  - `T03`（`0SHZQ1HCW03SG`，主责 `产品`）：跨端合流后独立复跑全量质量门禁全部通过。

## Acceptance results / 验收结果

| 验收 ID | 结果 | 证据或未满足原因 |
| --- | --- | --- |
| A01 | 通过 | `internal/repository/environment.go` 已显式声明 `EnvironmentAccessByTarget`；`service.go` 与 `view.go` 移除 `environmentAccessTargetReader` 与运行时类型断言；`view_test.go` 纯单测覆盖 `TargetMayBeShared`。 |
| A02 | 通过 | `access.go`：`AcquireTerminal` 复用 `s.target(...)` 直接调用 `s.terminal.acquire(...)`；`List` 在遍历前对 `nodeId == ""` 短路返回；`ActivateAccess` 复用 `Service.activateAccess`；`access_test.go` 单测断言调用次数与短路行为。 |
| A03 | 通过 | `environment.proto` 及生成物 `environment.pb.go`、`environment.ts` 不再包含 `EnvironmentAccessActivateReq`；`configuration.go` 删除 `SaveTargetDefinitionForUser` 并统一为 `SaveTargetDefinitionForHandover`，末尾直接调用 `configurationFromEnvironment`。 |
| A04 | 通过 | `ssh_initialization.go` 抽取 `prepareSSHCommandView`；`service.go` 抽取 `applySSHTargetUpdate`、`requireCurrentNodeId`、`validateLocalNodePlatform`、`claimLocalAccess` 并将 `defaultAccessName` 改为 `strconv.Itoa`；`probe.go` 统一 `probeDiagnostic(err, fallback)` 使用 `errors.As`。 |
| A05 | 通过 | `sql/query/environment/environment.sql` 将 `UpdateEnvironmentNodeAccess` 改为 `:execrows`，`repository.go` 改为先更新后插入并在 `repository_test.go` 补充幂等验证；`UpdateEnvironmentForUser` 显式赋值 `UpdatedAt` 省去多余回查；5 套局部 fake 归一至 `environment_store_fake_test.go`，4 个集成测试共用 `integration_support_test.go`。 |
| A06 | 通过 | 新增 `sshInitCommand.ts`/`.test.ts` 与 `environmentAccessGuards.ts`/`.test.ts`，`EnvironmentPage.vue` 与 `ProjectInitializationPage.vue` 复用命令构建，`environmentForm.ts` 去重 SSH 校验、本机预填与错误样板，无兼容 re-export，前端 70 files / 290 tests 零警告通过。 |
| A07 | 通过 | 主目录 `D:/SourceCodes/mywork/pomelo-orbit` 全量 `task check`、`go test -count=1 ./cmd/... ./internal/... ./sql`、前端 `format`/`lint:fix`/`typecheck`/`test` 与 `git diff --check` 全部通过。 |

## Check results / 检查结果

| 命令或检查 | 实际结果或未运行原因 |
| --- | --- |
| `task check`（`D:/SourceCodes/mywork/pomelo-orbit`） | 通过（`vue-tsc --noEmit`、`eslint src --cache`、`prettier --check`、`golangci-lint config verify`、`golangci-lint fmt --diff`、`golangci-lint run ./cmd/... ./internal/... ./sql`：`0 issues.`） |
| `go test -count=1 ./cmd/... ./internal/... ./sql` | 通过（全部有测包 `ok`，含 `environment/usecase`、`sqlc/environment`、`handler/environment`、`project_handover`、`mcp/orbit`、`cli`、`database` 等） |
| `cd web && corepack pnpm format && corepack pnpm lint:fix && corepack pnpm typecheck` | 通过（exit 0，`All matched files use Prettier code style!`） |
| `cd web && corepack pnpm test --reporter=default --silent=false --no-color` | 通过（`Test Files 70 passed (70)`，`Tests 290 passed (290)`，零警告，4.84s） |
| `git diff --check` | 通过（exit 0） |
| 真实 MySQL / PostgreSQL 实例运行 `SetEnvironmentNodeAccess` | 未运行（本机无对应实例；已静态核对 SQL 语法三库通用，且 `internal/infrastructure/database/database.go:166` 强制启用 `cfg.ClientFoundRows = true` 并由 `database_test.go` 守护） |

## Risks and conclusion / 风险与结论

- **结论**：`environment-entropy`（`T01`–`T03`）全部验收项 `A01`–`A07` 均已满足，代码库净减冗余且全量质量门禁通过，具备提交与合并条件。
- **未执行动作**：按约定未执行 `git commit` / `git push` / 合并，等待用户确认提交策略。
- **建议提交信息**：
  ```text
  refactor(environment): tighten contracts and deduplicate domain logic

  - Expose EnvironmentAccessByTarget on EnvironmentStore and drop runtime type assertion
  - Deduplicate terminal target resolution, SSH setup, probe diagnostics, and local access guards
  - Remove unused EnvironmentAccessActivateReq proto and SaveTargetDefinitionForUser alias
  - Consolidate backend test fakes and split frontend SSH command and access guard helpers
  ```
