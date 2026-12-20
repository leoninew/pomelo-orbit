# Plan / 计划：project-entropy

最后修改时间: 2026-12-17 10:47:00

## Review status / 审查状态

Accepted

## Intent basis / 意图依据

- 意图文档：`docs/intent/20261217-project-entropy.md`（`Accepted`）
- 覆盖范围：`project` 家族域 P0-1 ~ P0-8、P1-1 ~ P1-2 及全部控制边界（对应验收标准 `A01`–`A06`）。

## Technical decisions / 技术设计与决策

1. **初始化守卫与敏感信息脱敏（P0-1 / P0-4）**
   - `project_initialization/usecase/service.go`：`PrepareSSHEnvironment` 校验 `StatusReady` 返回 `KindConflict`；`CreateGateway` 对 `StatusReady` 返回 `KindConflict` 并删冗余 `LoadForUser`；`StatusReady` 时返回空 `Defaults` 不下发明文 `DNSApiToken`。
   - `internal/api/http/middleware/logging.go`：`privateKeyJSONField` 增加 `dns_api_token` 与 `cert_key` 脱敏。

2. **项目成员保护、仓储事务与错误翻译（P0-2）**
   - `project/usecase/service.go`：`RemoveMember` 禁止移除项目最后一名成员；统一 `utf8.RuneCountInString(name)` 与参数 `TrimSpace`；`Update` 映射 `ErrNotFound`→404。
   - `projectrepo/repository.go`：`CreateProject` 与 `AddProjectMember` 经 `tx.RunInTx` 执行并处理唯一冲突（`ErrDuplicate`/幂等）。`sql/query/project/project.sql` `UpdateProject` 仅更新 `name, updated_at` 并跑 `task sqlc`。

3. **`project_handover` 鉴权先于解密、事务边界与拆分（P0-3 / P1-1）**
   - `ImportDocument` 先校验包结构与成员鉴权（`ImportModeReplace`），再执行凭据解密；注入 `TransactionRunner` 包裹 `Import` 写操作；`remapServiceDefinition` 克隆 `Components`；消除重复 `LoadForUser` 与 `sourceDefinitionIds`；`handover.go` 正确处理 `*http.MaxBytesError` 及路由/`mode` 一致性校验。
   - 清理死 `model.ProjectMember`、未用 `project_initialization.Handler.logger` 及冗余辅助，按职责拆分 559 行 `project_handover/usecase/service.go`，补齐 `projectrepo`、`handler/project`、`handler/project_initialization` 与 3 个 usecase 测试。

4. **前端 Store、三页竞态修复、巨石页拆解与轻量单测（P0-5 ~ P0-8 / P1-2）**
   - `useProjectStore`：`selectFallbackProject` 不清空 `projects.value`，`fetchProjects` 加请求序号；`useProjectInitializationStore` 消除并发 `loading` 与 `clear()` 回写竞态；`AppUserMenu` 登出与 `ProjectPage` 删除/replace 清理初始化缓存。
   - `ProjectDetail` 监听 `props.id`、解耦 `userApi.list` 403、补错误态与竞态守卫；`ProjectInitializationPage` 统一路由 `projectId` 真源、补冷加载项目名、全异步加序号/卸载守卫、`resetWorkspace` 清全错、`probeEnvironment` 尊重 step-1 校验、操作中锁表单；`ProjectPage` 补异常捕获、Busy 弹窗、参数与文件校验修复。
   - 抽离共享 `ProjectFormDialog`/`ProjectLifecycleDialogs`/`projectForm.ts`、`ProjectHandoverImportDialog`、`ProjectMembersCard` 与初始化步骤组件，清理死 i18n 键并补齐全部轻量零警告单测。

## Implementation steps / 实施步骤

1. **并行实施阶段（Batch 1）**：`T01`（后端）与 `T02`（前端）写范围 100% 正交并行派发。
2. **跨端审查与全量验证阶段（Batch 2）**：`T01`、`T02` 交付后，主责执行 `T03`，审查真实 diff、核对死符号与控制边界、独立复跑全量门禁并落盘 `docs/verification/20261217-project-entropy.md`，全绿后按 `seq: 58` 授权直接提交（不推送）并推进下一领域。

## Tasks and coordination / 子任务与协调

- 方案修订、权威协调根与主责：`r1` / `D:/SourceCodes/mywork/pomelo-orbit`（当前分支 `develop`，基线 `238b5ae7`，按要求不新开分支）/ 主责 `产品`（`0SJ0T41HW03P3`）
- 阶段授权：Conflua 频道 `0SJ0T1CXC0381` `seq: 58`（用户 `0SJ0T1D1C03RM`）

| ID | 任务文档 | 直接前置任务与版本要求 | 预期交付与验收归属 |
| --- | --- | --- | --- |
| T01 | `docs/task/20261217-project-entropy/T01-backend-project-entropy.md` | 无（基于 `develop` @ `238b5ae7`） | 后端 P0-1~P0-4、P1-1 代码/SQLC 与测试；对应 `A01`–`A03` |
| T02 | `docs/task/20261217-project-entropy/T02-frontend-project-entropy.md` | 无（基于 `develop` @ `238b5ae7`） | 前端 P0-5~P0-8、P1-2 修复、拆解与轻量零警告单测；对应 `A04`–`A05` |
| T03 | `docs/task/20261217-project-entropy/T03-integration-review-verification.md` | `T01`（`accepted`）、`T02`（`accepted`） | 跨端真实 diff 核验、全量门禁与 `docs/verification/20261217-project-entropy.md`；对应 `A06` |

| ID | 频道任务 ID | 执行状态 | 执行者 | 分配编号 | 工作基线或交付位置 | 审查结论或阻塞 |
| --- | --- | --- | --- | --- | --- | --- |
| T01 | `0SJ6T8QFG027M` | accepted | 后端开发（`0SJ0T53Y8010Y`） | `T01-r1-20261217-1025` | `D:/SourceCodes/mywork/pomelo-orbit` (`develop` @ `238b5ae7`) | 已逐文件审查真实 diff 并独立跑通全量 Go 测试（40s 全绿），已置 `done` |
| T02 | `0SJ6T8R1G00RH` | accepted | 前端开发（`0SJ0T6H5401DJ`） | `T02-r1-20261217-1025` | `D:/SourceCodes/mywork/pomelo-orbit` (`develop` @ `238b5ae7`) | 已逐文件审查真实 diff 与 8 组单测，验收通过并置 `done` |
| T03 | `0SJ6T9HFW01ZQ` | accepted | 产品（`0SJ0T41HW03P3`） | `T03-r1-20261217-1025` | `D:/SourceCodes/mywork/pomelo-orbit` (`develop` @ `238b5ae7`) | 全量质量门禁与跨端核验全部通过，已落盘验证文档并置 `done` |

- **分配历史**：
  - `2026-12-17 10:25`：`T01`（`T01-r1-20261217-1025`）分配给 `后端开发`（`0SJ0T53Y8010Y`），频道任务 `0SJ6T8QFG027M`，授权依据 `seq: 58`。
  - `2026-12-17 10:25`：`T02`（`T02-r1-20261217-1025`）分配给 `前端开发`（`0SJ0T6H5401DJ`），频道任务 `0SJ6T8R1G00RH`，授权依据 `seq: 58`。
  - `2026-12-17 10:25`：`T03`（`T03-r1-20261217-1025`）创建为 `todo`，归属主责 `产品`（`0SJ0T41HW03P3`），频道任务 `0SJ6T9HFW01ZQ`。

## Checks and review / 检查与审查记录

- **验证文档**：`docs/verification/20261217-project-entropy.md`（`Accepted`）
- **跨端真实 diff 核验**：既有跟踪文件 `29 files changed, 1633 insertions(+), 2137 deletions(-)` + 新增 6 个后端文件 + 13 个前端文件 + SpecFlow 文档；残余死符号检索 0 残留；严格遵守全部控制边界。
- **全量门禁实跑结果（2026-12-17，均在 `D:/SourceCodes/mywork/pomelo-orbit`）**：
  - `task check`：通过（1m51s，`golangci-lint`: `0 issues.`，`vue-tsc`/`eslint`/`prettier` 全绿）
  - `go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`：通过（40s，全部有测包 `ok`）
  - `cd web && corepack pnpm test --reporter=default --silent=false --no-color`：通过（`110 files / 384 tests passed`，0 warnings，13.08s）
  - `git diff --check`：通过（exit 0）
