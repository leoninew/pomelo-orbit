# Verification / 验证：project-entropy

最后修改时间: 2026-12-17 10:47:00

## Review status / 审查状态

Accepted

## Scope and integration / 范围与集成

- **权威工作区与基线**：`D:/SourceCodes/mywork/pomelo-orbit`，当前分支 `develop`（基线 `238b5ae7`，按用户要求不新开分支）。
- **范围与控制边界核对**：
  - 既有跟踪文件差异 `29 files changed, 1633 insertions(+), 2137 deletions(-)`（净减 504 行）+ 新增 6 个后端拆分/测试文件（`handler/project/handler_test.go`、`project_handover/usecase/{crypto,export,import,validate}.go`、`projectrepo/repository_test.go`）+ 新增 13 个前端文件（`projectForm.ts` + 6 个拆分组件 + 6 份新单测）+ SpecFlow 文档。
  - `sql/migration/`、`sql/schema/`、`proto/`、`web/src/gen/`、`web/src/components/ui/`、`web/src/router/`、`web/src/views/{environment,service,gateway,home}/` 及 `D:/SourceCodes/mywork/pomelo-orbit-1216` 零变更；保留全部活契约（`repository.ProjectReader`/`ProjectStore`、`mcp/orbit` `ProjectService`、`usersvc` `RemoveUserFromAllProjects`、`handover` v3 格式、`/api/project-initialization/probe` 跳过 UoW、`useProjectStore`/`useProjectInitializationStore`/`projectEnvironmentApi`/`projectInitializationApi`/`SshInitializationCommandDialog` 对外契约）。
  - 残余死符号检索（`model.ProjectMember`、`normalizeProjectDefinition`、`ErrInvalidProjectFields`、`project.noMembers`、`environmentNote`/`probeNote`/`gatewayNote`）：**0 残留**。
- **子任务审查与集成**：
  - `T01`（`0SJ6T8QFG027M` / `T01-r1-20261217-1025`，`后端开发`）：逐文件核对 `project`、`project_handover`、`project_initialization`、`projectrepo`、`middleware/logging.go`、`bootstrap/http.go` 及新增测试真实 diff，验收通过并置 `done`。
  - `T02`（`0SJ6T8R1G00RH` / `T02-r1-20261217-1025`，`前端开发`）：逐文件核对 `stores/project*.ts`、`AppUserMenu.vue`、`api/project/project.ts`、`SshInitializationCommandDialog.vue`、`ProjectPage`/`ProjectDetail`/`ProjectInitializationPage` 及 6 个拆分组件与 8 组单测，验收通过并置 `done`。
  - `T03`（`0SJ6T9HFW01ZQ` / `T03-r1-20261217-1025`，主责 `产品`）：跨端合流后独立复跑全量质量门禁全部通过，已置 `done`。

## Acceptance results / 验收结果

| 验收 ID | 结果 | 证据或未满足原因 |
| --- | --- | --- |
| A01 | 通过 | `PrepareSSHEnvironment` 与 `CreateGateway` 对 `StatusReady` 统一返回 `KindConflict` 且去除 `CreateGateway` 冗余 `LoadForUser`；`StatusReady` 时不再下发 `Defaults.DNSApiToken`；`middleware/logging.go` 脱敏 `dns_api_token`/`cert_key`；单测覆盖。 |
| A02 | 通过 | `RemoveMember` 禁止移除项目最后一名成员；`CreateProject`/`AddProjectMember` 走 `tx.RunInTx` 并映射唯一冲突（`ErrDuplicate`→`KindConflict`/成员幂等）；`Update` 映射 `ErrNotFound`→404；项目名校验改 `utf8.RuneCountInString` 并对齐 `TrimSpace`；`UpdateProject` SQL 收敛为 `name, updated_at`（`task sqlc`）；新增 `projectrepo/repository_test.go` 与扩展 `project/usecase/service_test.go`。 |
| A03 | 通过 | `ImportDocument` 先校验模式/包结构与成员鉴权再解密凭据；`handoversvc.Import` 接入 `TransactionRunner`；`remapServiceDefinition` 克隆 `Components` 切片、`remapRouteDefinition` 归一化空 `ServiceId`、复用 `packageIdMaps`；`handover.go` 去重 `LoadForUser`、识别 `*http.MaxBytesError` 返 413 并校验路由/`mode` 一致性；清理死符号并拆分 `project_handover/usecase/service.go`；新增 `handler/project/handler_test.go` 与扩展 `initialization_test.go`/`project_handover/service_test.go`。 |
| A04 | 通过 | `useProjectStore.selectFallbackProject` 不再清空 `projects.value` 且 `fetchProjects` 加序号守卫；`useProjectInitializationStore` 按 `inflightCount` 管 `loading` 并加版本守卫，`AppUserMenu` 登出与 `ProjectPage` 删除/replace 清理缓存；`ProjectDetail` 监听 `props.id`、解耦 `userApi.list` 403、补错误态与受控 Busy 弹窗。 |
| A05 | 通过 | `ProjectInitializationPage` 统一路由 `projectId` 真源、冷加载补拉项目名、5 处异步加序号/卸载守卫、`resetWorkspace` 清全错、`probeEnvironment` 校验 `saveEnvironment` 返回值、操作中锁表单与步进器；`ProjectPage` 补 `fetchProjects` 捕获、`returnTo` 修复与 Busy 弹窗；三大巨石页拆解出 6 个组件并补齐 8 组单测，全量前端 110 files / 384 tests 零警告通过。 |
| A06 | 通过 | 主目录 `D:/SourceCodes/mywork/pomelo-orbit` 独立复跑 `task check`、`go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`、全量前端单测与 `git diff --check` 全部通过。 |

## Check results / 检查结果

| 命令或检查 | 实际结果或未运行原因 |
| --- | --- |
| `task check`（`D:/SourceCodes/mywork/pomelo-orbit`） | 通过（1m51s，`vue-tsc --noEmit`、`eslint src --cache`、`prettier --check`、`golangci-lint`：`0 issues.`） |
| `go test -p 4 -count=1 ./cmd/... ./internal/... ./sql` | 通过（40s，全部有测包 `ok`，含 `handler/project` 0.171s、`handler/project_initialization` 0.208s、`middleware` 0.223s、`projectrepo` 0.651s、`project`/`project_handover`/`project_initialization` usecase、`forwardprocess` 0.948s、`database` 4.628s、`e2e` 1.331s 等） |
| `cd web && corepack pnpm test --reporter=default --silent=false --no-color` | 通过（`Test Files 110 passed (110)`，`Tests 384 passed (384)`，零警告，13.08s） |
| `git diff --check` | 通过（exit 0） |
| 残余死符号检索 | 通过（`project` 域 0 残留） |

## Risks and conclusion / 风险与结论

- **结论**：`project-entropy`（`T01`–`T03`）全部验收项 `A01`–`A06` 均已满足，全量质量门禁全绿，按 `seq: 58` 授权直接提交至 `develop`（不推送）。
- **提交信息**：
  ```text
  refactor(project): harden initialization/handover/member invariants, fix store/view races, and split monoliths

  - Guard PrepareSSHEnvironment and CreateGateway against ready projects, omit DNSApiToken defaults when ready, and mask dns_api_token/cert_key in HTTP request logs
  - Prevent removing the last project member, wrap CreateProject/AddProjectMember in tx.RunInTx with duplicate handling, map Update ErrNotFound, and align rune-count validation
  - Validate and authorize ImportDocument before decrypting credentials, wrap handover Import in TransactionRunner, clone remapped service components, handle 413 MaxBytesError and route/mode mismatches, split project_handover/usecase, and add repo/handler/usecase tests
  - Preserve deprecated projects in useProjectStore fallback, add version/inflight guards to projectInitialization store with logout/mutation cache cleanup, watch props.id and decouple userApi.list in ProjectDetail, and harden ProjectInitializationPage/ProjectPage async races and busy dialogs
  - Decompose ProjectInitializationPage, ProjectPage, and ProjectDetail into shared dialogs and step components, clean dead i18n keys, and add lightweight unit tests
  ```
