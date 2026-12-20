# Plan / 计划：application-entropy

最后修改时间: 2026-12-16 22:22:00

## Review status / 审查状态

Accepted

## Intent basis / 意图依据

- 意图文档：`docs/intent/20261216-application-entropy.md`（`Accepted`）
- 覆盖范围：`application` 领域 P0-1 ~ P0-4、P1-1 ~ P1-3 及全部控制边界（对应验收标准 `A01`–`A07`）。

## Technical decisions / 技术设计与决策

1. **错误翻译、写前校验与 Panic 修复（P0-1）**
   - `applicationrepo` 全量读写方法统一经 `sqlcommon.TranslateError(err)` 映射，确保 FK 冲突返回 `repository.ErrReferenced`、唯一约束冲突返回 `repository.ErrConflict`。
   - `CreateVersion`、`CreateVersionFromDefinition`、`UpdateVersion`、`ForkVersion` 将 `repository.ErrConflict` 映射为业务校验/冲突错误而非 500；`UpdateApplication` 补齐 `ensureApplicationNameAvailableExcept` 并统一 `code` 校验正则为 `^[a-z][a-z0-9-]*$`。
   - `CreateApplicationFromDefinition` 先全量校验并拓扑排序 `input.Versions` 后再落库；`CopyApplication` 判空 `len(definition.Versions) == 0` 返回 `KindValidation`；`DeleteVersion` 在 `service` reader 缺失时 fail-closed。

2. **消除高频写路径 3x 重复鉴权查库与多余 SQL（P0-2）**
   - `updateVersionComponentGroup` 与 `DeleteVersionComponent` 单次鉴权后从 `VersionComponentsByVersion` 直接定位组件，写后走内部读取不再重调 `VersionComponentForUser`；版本写接口写后走内部 `versionView` 不再重调 `VersionForUser`。
   - `sql/query/application/version.sql` 将 `command_json` 与 `entrypoint_json` 合并入 `UpdateVersionComponentBasic`，删除 `UpdateVersionComponentCommand` 与 `UpdateVersionComponentEntrypoint`。
   - 仅在可能改变 `Name` 或 `Image` 的路径更新 `component_summary`，消除 `UpdateVersionComponentIdentity` 与 7 个子配置分组的多余全量扫描与 `UPDATE version`。

3. **清理重复查询、死代码、转发壳层并拆解后端巨石文件（P1-1 / P1-2）**
   - 删除重复的 `ApplicationByName` / `ApplicationByCode`（同步将 `internal/application/gateway/usecase/factory_integration_test.go:247` 切至 `ApplicationByProjectAndCode`，重跑 `task sqlc`）。
   - 删除 157 行转发壳层 `usecase/stores.go`；删除零生产调用的 `handler/application/mapper.go` `serviceResponse`（及对应旧测与 `servicev1` 导入），清理 `handler.go` 未使用的 `logger` 字段（保留 `New` 签名）。
   - `applicationrepo` 消除 7 参 `appFrom` 与 19 参 `componentFromRow`（直传 sqlc 结构体）并拆分为 `repository.go` / `version_component.go`；`usecase/version.go` 拆分为 `version.go` / `version_component.go`；补齐轻量纯单测与持久化测试。

4. **前端响应式路由/项目切换、竞态修复、交互修复与三大巨石页拆解（P0-3 / P0-4 / P1-3）**
   - `ApplicationPage`、`ApplicationDetail`、`VersionDetail`、`VersionComponentDetail`、`VersionsPage` 全量引入响应式 `computed` 路由/项目监听、递增请求序号与 `onUnmounted` 失效防护；修复 `loadVersions` 递归双拉、`loadVersionDetails` 卡死 `'loading'` 与 `VersionsPage` 卸载后 `router.replace` 越界。
   - 修复 `VersionDetail` 中 `basicSubmitError` 错位、本地搜索误触重拉、Fork 缺 disabled、组件弹窗缺 `entrypoint` 与 `saveBasic` 空白校验；修复 `VersionComponentDetail` 校验与表单错误回显及硬编码中文；消除 4 处保存后多余重拉。
   - 删除不可达 `isNew` 分支与 `componentForm.ts` 死代码；提取 6 个跨页共享弹窗/抽屉；将 2,763 行 `VersionComponentDetail.vue` 拆为页面编排 + 8 个分组 Section；同步瘦身 `ApplicationDetail.vue` 与 `VersionDetail.vue` 并补齐零警告轻量单测。

## Implementation steps / 实施步骤

1. **并行实施阶段（Batch 1）**：`T01`（后端）与 `T02`（前端）写范围 100% 正交（本轮不改 `.proto`，不触碰 `web/src/gen/`），同步派发实施。
2. **跨端集成与全量验收阶段（Batch 2）**：`T01` 与 `T02` 交付后，主责执行 `T03`，逐文件核对真实 diff、独立复跑全量门禁并落盘 `docs/verification/20261216-application-entropy.md`。

## Tasks and coordination / 子任务与协调

- 方案修订、权威协调根与主责：`r1` / `D:/SourceCodes/mywork/pomelo-orbit`（当前分支 `develop`，基线 `a8fb4a89`，按要求不新开分支）/ 主责 `产品`（`0SJ0T41HW03P3`）
- 阶段授权：Conflua 频道 `0SJ0T1CXC0381` `seq: 21`（用户 `0SJ0T1D1C03RM` 明确授权采纳 P0 + P1、不新开分支、SpecFlow 记录任务、派发并统筹验收）

| ID | 任务文档 | 直接前置任务与版本要求 | 预期交付与验收归属 |
| --- | --- | --- | --- |
| T01 | `docs/task/20261216-application-entropy/T01-backend-application-entropy.md` | 无（基于 `develop` @ `a8fb4a89`） | 后端 P0-1/P0-2、P1-1/P1-2 代码/SQLC 生成物与 Go 测试；对应 `A01`–`A03` |
| T02 | `docs/task/20261216-application-entropy/T02-frontend-application-entropy.md` | 无（基于 `develop` @ `a8fb4a89`） | 前端 P0-3/P0-4、P1-3 竞态与交互修复、共享弹窗、巨石页拆解与轻量单测；对应 `A04`–`A06` |
| T03 | `docs/task/20261216-application-entropy/T03-integration-review-verification.md` | `T01`（`accepted`）、`T02`（`accepted`） | 跨端真实 diff 核验、全量门禁与 `docs/verification/20261216-application-entropy.md`；对应 `A07` |

| ID | 频道任务 ID | 执行状态 | 执行者 | 分配编号 | 工作基线或交付位置 | 审查结论或阻塞 |
| --- | --- | --- | --- | --- | --- | --- |
| T01 | `0SJ1GVJ540279` | accepted | 后端开发（`0SJ0T53Y8010Y`） | `T01-r1-20261216-2204` | `D:/SourceCodes/mywork/pomelo-orbit` (`develop` @ `a8fb4a89`) | 已逐文件审查真实 diff 并独立复跑全量 Go 测试通过，已置 `done` |
| T02 | `0SJ1GVJTM03VR` | accepted | 前端开发（`0SJ0T6H5401DJ`） | `T02-r1-20261216-2204` | `D:/SourceCodes/mywork/pomelo-orbit` (`develop` @ `a8fb4a89`) | 已逐文件审查真实 diff 与 7 份新增轻量单测，验收通过并置 `done` |
| T03 | `0SJ1H3GZC011Q` | accepted | 产品（`0SJ0T41HW03P3`） | `T03-r1-20261216-2220` | `D:/SourceCodes/mywork/pomelo-orbit` (`develop` @ `a8fb4a89`) | 全量质量门禁与跨端核验全部通过，已落盘验证文档并置 `done` |

- **集成顺序与责任**：`T01` 与 `T02` 写范围完全隔离（`T01` 独占 `sql/query/application/`、`internal/`；`T02` 独占 `web/src/views/application/` 与 `web/src/components/application/`）；合流后由主责在 `T03` 统一执行全量门禁与验证落盘。
- **分配历史**：
  - `2026-12-16 22:05`：`T01`（`T01-r1-20261216-2204`）分配给 `后端开发`（`0SJ0T53Y8010Y`），频道任务 `0SJ1GVJ540279`，授权依据 `seq: 21`。
  - `2026-12-16 22:05`：`T02`（`T02-r1-20261216-2204`）分配给 `前端开发`（`0SJ0T6H5401DJ`），频道任务 `0SJ1GVJTM03VR`，授权依据 `seq: 21`。
  - `2026-12-16 22:20`：`T03`（`T03-r1-20261216-2220`）由主责 `产品`（`0SJ0T41HW03P3`）执行跨端审查与全量验证，频道任务 `0SJ1H3GZC011Q`。

## Checks and review / 检查与审查记录

- **验证文档**：`docs/verification/20261216-application-entropy.md`（`Accepted`）
- **跨端真实 diff 核验**：`application-entropy` 既有文件 `27 files changed, 1914 insertions(+), 5644 deletions(-)` + 新增 3 个后端文件 + 21 个前端文件 + SpecFlow 文档；残余符号与硬编码中文检索 `0 matches`；严格遵守所有控制边界（注：同工作区另有非本轮的并发改动 `pipeline-cancel-workspace-safety` / `000069`，未触碰）。
- **全量门禁实跑结果（2026-12-16，均在 `D:/SourceCodes/mywork/pomelo-orbit`）**：
  - `task check`：通过（58s，`golangci-lint`: `0 issues.`，`vue-tsc`/`eslint`/`prettier` 全绿）
  - `go test -count=1 ./cmd/... ./internal/... ./sql`：通过（27s，全部有测包 `ok`）
  - `cd web && corepack pnpm test --reporter=default --silent=false --no-color`：通过（`87 files / 328 tests passed`，0 warnings，3.28s）
  - `git diff --check`（`application-entropy` 路径）：通过（exit 0）
