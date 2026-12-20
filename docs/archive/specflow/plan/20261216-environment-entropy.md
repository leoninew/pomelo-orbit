# Plan / 计划：environment-entropy

最后修改时间: 2026-12-16 18:06:00

## Review status / 审查状态

Accepted

## Intent basis / 意图依据

- 意图文档：`docs/intent/20261216-environment-entropy.md`（`Accepted`）
- 覆盖范围：`environment` 领域熵减 P0-1 ~ P0-4、P1-1 ~ P1-3 及全部控制边界（对应验收标准 `A01`–`A07`）。

## Technical decisions / 技术设计与决策

1. **仓储契约与查询优化（P0-1 / P1-3）**
   - 在 `internal/repository/environment.go` 的 `EnvironmentStore` 接口直接加入 `EnvironmentAccessByTarget(ctx context.Context, projectId, targetType, localNodeId, host string, port int) (model.EnvironmentAccess, error)`；删除 `service.go` 私有接口 `environmentAccessTargetReader` 与 `view.go` 运行时类型断言。
   - 在 `sql/query/environment/environment.sql` 将 `UpdateEnvironmentNodeAccess` 改为 `:execrows` 并重跑 `task sqlc`；`Repository.SetEnvironmentNodeAccess` 先 `UpdateEnvironmentNodeAccess`，受影响行数为 `0` 时再 `InsertEnvironmentNodeAccess`，消除先 `SELECT` 后写。
   - 检查 `Repository.UpdateEnvironment` 的 `UpdatedAt` 处理：若 `UpdateEnvironmentForUser` 写入前显式赋值 `item.UpdatedAt = time.Now().UTC()` 且仓储按入参落库，则直接基于内存 `item` 构建 `viewWithTargetWarnings`，去掉多余的 `environmentForProject` 回查。

2. **CLI/终端访问路径去重（P0-2）**
   - `AccessService.AcquireTerminal` 复用 `s.target(...)` 已校验并解密得到的 `(p, target)`，直接调用 `s.terminal.acquire(actorId, p.Id, target, strings.TrimSpace(accessIdOrName) == "")`，彻底消除双倍成员校验、双倍 4 次 DB 查询与双倍 AES-GCM 私钥解密。
   - `AccessService.List` 在遍历项目循环前前置 `if nodeId == "" { return []environmentdto.ProjectSummary{}, nil }` 短路。
   - 抽取包内 `Service.activateAccess(ctx, env, access)` 供 `ActivateAccessForUser` 与 `AccessService.ActivateAccess` 共用，避免重复鉴权与重复查询环境/接入。

3. **死契约与纯别名清理（P0-3）**
   - 删除 `proto/orbit/v1/environment/environment.proto` 中的 `message EnvironmentAccessActivateReq {}`，运行 `task proto` 同步刷新 `internal/gen/proto/orbit/v1/environment/environment.pb.go` 与 `web/src/gen/proto/orbit/v1/environment/environment.ts`。
   - 移除无生产调用方的 `SaveTargetDefinitionForUser`，统一保留 `SaveTargetDefinitionForHandover`（同步更新 `configuration_integration_test.go`）；保存末尾改调 `s.configurationFromEnvironment(ctx, environment)` 避免重复成员鉴权与环境回查。

4. **Usecase 重复编排收拢（P0-4）**
   - `ssh_initialization.go`：抽取 `prepareSSHCommandView(ctx, environment, access)` 供 `PrepareSSHAccessForUser` 与 `PrepareSSHInitialization` 共用。
   - `service.go`：抽取 `applySSHTargetUpdate(access *model.EnvironmentAccess, input *environmentdto.SSHAccessInput)` 消除 `UpdateAccessForUser` 与 `upsertInitialization` 的 12 行重复；抽取 `validateLocalAccessBinding` / `claimLocalAccess` 收拢 4 处节点 ID、平台匹配与跨节点归属校验；`defaultAccessName` 改用 `strconv.Itoa`。
   - `probe.go`：合并 `localProbeDiagnostic` 与 `safeProbeDiagnostic` 为单一 `probeDiagnostic(err error, fallback string) string`，统一使用 `errors.As(err, &diagnosticError)`。

5. **后端测试治理（P1-2）**
   - 在 `internal/application/environment/usecase/` 抽取统一内存 fake（如 `environment_store_fake_test.go`），替换 5 套重复局部 stub，并在纯单测中覆盖 `TargetMayBeShared` 与 `AcquireTerminal`/`List` 短路行为。
   - 为 4 个 `*_integration_test.go`（`//go:build !unit`）抽取共用内存 SQLite 建库与项目初始化 helper（置于 `//go:build !unit` 辅助文件），保留真实 SQL/事务/外键/迁移边界测试。

6. **前端命令复用与表单模块拆分（P1-1）**
   - 新增 `web/src/components/environment/sshInitCommand.ts`（含 `sshInitCommand.test.ts`），封装 `buildSshKeyComment` + 平台分支（Windows/Linux）SSH 初始化命令拼装，`EnvironmentPage.vue` 与 `ProjectInitializationPage.vue` 直接复用。
   - 将 `environmentForm.ts` 中的节点激活/探测能力守卫拆出至 `web/src/components/environment/environmentAccessGuards.ts`（含 `environmentAccessGuards.test.ts`），调用方直接改引新模块（不保留兼容 re-export）。
   - `environmentForm.ts` 内部抽取共享 SSH 字段校验（`host`/`port`/`username`）与本机 SSH 预填 helper，精简重复代码并更新 `environmentForm.test.ts`。

## Implementation steps / 实施步骤

1. **并行实施阶段（Batch 1）**：`T01`（后端）与 `T02`（前端）无共享写入文件，同步派发执行。
2. **跨端集成与全量验收阶段（Batch 2）**：`T01` 与 `T02` 交付后，主责执行 `T03`，逐文件核对 diff、运行全量门禁并输出验证报告 `docs/verification/20261216-environment-entropy.md`。

## Tasks and coordination / 子任务与协调

- 方案修订、权威协调根与主责：`r1` / `D:/SourceCodes/mywork/pomelo-orbit`（分支 `refactor/environment-entropy`，基线 `ead054c4`）/ 主责 `产品`（`0SHXCXVQM00W5`）
- 阶段授权：Conflua 频道 `0SHXCV9H8036B` `seq: 41`（用户 `0SHXCVD7000CA` 授权 SpecFlow 留痕、新开分支、Lead 派发实施与验收）

| ID | 任务文档 | 直接前置任务与版本要求 | 预期交付与验收归属 |
| --- | --- | --- | --- |
| T01 | `docs/task/20261216-environment-entropy/T01-backend-environment-entropy.md` | 无（基于 `refactor/environment-entropy` @ `ead054c4`） | P0-1 ~ P0-4、P1-2、P1-3 代码/契约/生成物/测试更新；对应 `A01`–`A05` |
| T02 | `docs/task/20261216-environment-entropy/T02-frontend-environment-entropy.md` | 无（基于 `refactor/environment-entropy` @ `ead054c4`） | P1-1 SSH 命令共享模块、`environmentForm` 拆分与去重、轻量单测；对应 `A06` |
| T03 | `docs/task/20261216-environment-entropy/T03-integration-review-verification.md` | `T01`（`accepted`）、`T02`（`accepted`） | 跨端真实 diff 核验、全量质量门禁与 `docs/verification/20261216-environment-entropy.md`；对应 `A07` |

| ID | 频道任务 ID | 执行状态 | 执行者 | 分配编号 | 工作基线或交付位置 | 审查结论或阻塞 |
| --- | --- | --- | --- | --- | --- | --- |
| T01 | `0SHZQ0E3G02FA` | accepted | 后端开发（`0SHXJ2A3R00VA`） | `T01-r1-20261216-1752` | `D:/SourceCodes/mywork/pomelo-orbit` (`refactor/environment-entropy` @ `ead054c4` + working tree) | 真实 diff 与全量 Go 门禁通过，已验收 |
| T02 | `0SHZQ0EPG03M6` | accepted | 前端开发（`0SHXMMQ1G02YJ`） | `T02-r1-20261216-1752` | `D:/SourceCodes/mywork/pomelo-orbit` (`refactor/environment-entropy` @ `ead054c4` + working tree) | 真实 diff 与全量前端门禁通过，已验收 |
| T03 | `0SHZQ1HCW03SG` | accepted | 产品（`0SHXCXVQM00W5`） | `T03-r1-20261216-1803` | `D:/SourceCodes/mywork/pomelo-orbit` (`refactor/environment-entropy`) | 全量 `task check` / `go test -count=1 ./cmd/... ./internal/... ./sql` / 前端 70 files 290 tests 零警告 / `git diff --check` 全过，验证报告已落盘 |

- **集成顺序与责任**：`T01` 与 `T02` 严格隔离写范围（`T01` 独占 `proto/`、`sql/query/environment/`、`internal/` 与 `web/src/gen/proto/orbit/v1/environment/environment.ts`；`T02` 独占 `web/src/` 非生成文件）；合流后由主责统一在 `T03` 复跑跨端构建与全量门禁。
- **分配历史**：
  - `2026-12-16 17:52`：`T01`（`T01-r1-20261216-1752`）分配给 `后端开发`（`0SHXJ2A3R00VA`），频道任务 `0SHZQ0E3G02FA`，授权依据 `seq: 41`。
  - `2026-12-16 17:52`：`T02`（`T02-r1-20261216-1752`）分配给 `前端开发`（`0SHXMMQ1G02YJ`），频道任务 `0SHZQ0EPG03M6`，授权依据 `seq: 41`。

## Checks and review / 检查与审查记录

- **T01 / T02 / T03 全量门禁复跑结果（2026-12-16 18:05，`D:/SourceCodes/mywork/pomelo-orbit`）**：
  - `task check`：通过（`0 issues.`）
  - `go test -count=1 ./cmd/... ./internal/... ./sql`：全部通过
  - `cd web && corepack pnpm format && corepack pnpm lint:fix && corepack pnpm typecheck && corepack pnpm test --reporter=default --silent=false --no-color`：`Test Files 70 passed (70)`，`Tests 290 passed (290)`，零警告
  - `git diff --check`：通过（exit 0）
- **验证报告**：`docs/verification/20261216-environment-entropy.md`（`Accepted`）
