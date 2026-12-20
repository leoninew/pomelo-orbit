# Plan / 计划：pipeline-entropy

最后修改时间: 2026-12-16 22:48:00

## Review status / 审查状态

Accepted

## Intent basis / 意图依据

- 意图文档：`docs/intent/20261216-pipeline-entropy.md`（`Accepted`）
- 覆盖范围：`pipeline` 领域 P0-1 ~ P0-4、P1-1 ~ P1-3 及全部控制边界（对应验收标准 `A01`–`A07`）。

## Technical decisions / 技术设计与决策

1. **错误翻译、模糊搜索转义与更新健壮性（P0-1）**
   - `pipelinerepo` 补齐 `translateWriteError` / `translateDeleteError` 映射 `repository.ErrDuplicate`、`repository.ErrMissingReference` 与 `repository.ErrReferenced`；用例写删路径统一映射为 `KindConflict`/`KindValidation` 而非 500。
   - `ListPipelines` / `ListPipelineStageTemplates` 改用 `dbmodel.SearchPattern(search)` 处理 trim 与 `%`/`_` 转义。
   - `ApplyPipelineStageTemplateUpdate` 补 `ErrMissingReference` 映射；`ApplyPipelineTemplateUpdate` 将 `GetOrCreatePipelineSnapshot` 前移至 `UpdateApplicationPipelineWithStagesIfVersion` 之前。

2. **消除重复鉴权与 N+1/多轮查库（P0-2）**
   - `ImportPipelineStage` 改为单次项目成员鉴权 + 内部读取阶段模板；`pipelineStageNodes` 引入单次请求内 `templateCache`（`ListPipelines` 跨流水线共享），消除重复阶段模板查询。
   - `PipelineStageTemplateUpdatePreview`、`ApplyPipelineStageTemplateUpdate`、`InstantiatePipeline` 与 `UpdatePipeline` 复用已加载的 `references`/`stages`/`template`/`repo`/`fixedVersion`，消除多轮重复查库。

3. **清理历史死代码、18 参映射与转发壳层，拆分三大千行巨石（P1-1 / P1-2）**
   - 删除 `pipelinevariable/runtime.go` 被 `variableview` 取代的 5 个零调用遗留导出函数及私有辅助与 7 个旧单测；`pipeline.sql` 3 条模板查询改 `SELECT pipeline_stage.*`（重跑 `task sqlc`）消除 18 参 `stageModelFromValues`；删除 155 行 `stores` 壳层、`Service`/`handler.go` 未使用 `logger` 字段与 `template_update.go` 死常量/重复辅助。
   - 拆解 `usecase/pipeline.go` → `pipeline.go` + `validation.go`、`usecase/stage_template.go` → `stage_template.go` + `stage_node.go`、`pipelinevariable/runtime.go` → `runtime.go` + `nested_validation.go` + `declarations.go`；补齐仓储与用例单测。

4. **前端异步竞态、首次挂载空白、卸载泄露、交互/校验修复与三大巨石页拆解（P0-3 / P0-4 / P1-3）**
   - 5 个页面及弹窗异步加载补递增请求序号、`activeProjectId` 核对与 `onUnmounted` 守卫；修复 `PipelinePage` `null -> id` 首次空白、详情页缺 `activeProjectId` 监听、切路由未关全弹窗、`updateOutdatedStages` 切路由越界及 `StageDAGView` 卸载定时器/rAF 泄露。
   - 修复 `canBindApplication` 漏检 `docker_image`、`openInfoDialog` 抛错、`sort_order` 校验、字段/提交错误分离、产物重名校验、复用弹窗 fork strategy 枚举裸显与切换误报、操作态 `:disabled` 与删末页回退；消除 4 处多余重拉并懒加载 stage templates。
   - 清理 `StageNode`/`StageDAGView`/`PipelineDetail` 死代码，提取共享 `PipelineEditDialog`，拆解 `PipelineDetail` / `PipelinePage` / `PipelineStageDetail` 三大巨石页并补齐轻量零警告单测。

## Implementation steps / 实施步骤

1. **并行实施阶段（Batch 1）**：`T01`（后端）与 `T02`（前端）写范围 100% 正交（本轮不改 `.proto`，不触碰 `web/src/gen/`），同步派发实施。
2. **跨端集成与全量验收阶段（Batch 2）**：`T01` 与 `T02` 交付后，主责执行 `T03`，逐文件核对真实 diff、独立复跑全量门禁并落盘 `docs/verification/20261216-pipeline-entropy.md`。

## Tasks and coordination / 子任务与协调

- 方案修订、权威协调根与主责：`r1` / `D:/SourceCodes/mywork/pomelo-orbit`（当前分支 `develop`，基线 `4d04d288`，按要求不新开分支）/ 主责 `产品`（`0SJ0T41HW03P3`）
- 阶段授权：Conflua 频道 `0SJ0T1CXC0381` `seq: 30`（用户 `0SJ0T1D1C03RM` 明确授权采纳 P0 + P1、不新开分支、SpecFlow 记录任务、派发并统筹验收）

| ID | 任务文档 | 直接前置任务与版本要求 | 预期交付与验收归属 |
| --- | --- | --- | --- |
| T01 | `docs/task/20261216-pipeline-entropy/T01-backend-pipeline-entropy.md` | 无（基于 `develop` @ `4d04d288`） | 后端 P0-1/P0-2、P1-1/P1-2 代码/SQLC 生成物与 Go 测试；对应 `A01`–`A03` |
| T02 | `docs/task/20261216-pipeline-entropy/T02-frontend-pipeline-entropy.md` | 无（基于 `develop` @ `4d04d288`） | 前端 P0-3/P0-4、P1-3 竞态与交互修复、共享弹窗、巨石页拆解与轻量单测；对应 `A04`–`A06` |
| T03 | `docs/task/20261216-pipeline-entropy/T03-integration-review-verification.md` | `T01`（`accepted`）、`T02`（`accepted`） | 跨端真实 diff 核验、全量门禁与 `docs/verification/20261216-pipeline-entropy.md`；对应 `A07` |

| ID | 频道任务 ID | 执行状态 | 执行者 | 分配编号 | 工作基线或交付位置 | 审查结论或阻塞 |
| --- | --- | --- | --- | --- | --- | --- |
| T01 | `0SJ1QB7BC03TP` | accepted | 后端开发（`0SJ0T53Y8010Y`） | `T01-r1-20261216-2232` | `D:/SourceCodes/mywork/pomelo-orbit` (`develop` @ `4d04d288`) | 已逐文件审查真实 diff 并独立跑通全量 Go 测试（23s 全绿），已置 `done` |
| T02 | `0SJ1QB82002MX` | accepted | 前端开发（`0SJ0T6H5401DJ`） | `T02-r1-20261216-2232` | `D:/SourceCodes/mywork/pomelo-orbit` (`develop` @ `4d04d288`) | 已逐文件审查真实 diff 与 11 份新增轻量单测，验收通过并置 `done` |
| T03 | `0SJ1QJ78402A8` | accepted | 产品（`0SJ0T41HW03P3`） | `T03-r1-20261216-2246` | `D:/SourceCodes/mywork/pomelo-orbit` (`develop` @ `4d04d288`) | 全量质量门禁与跨端核验全部通过，已落盘验证文档并置 `done` |

- **集成顺序与责任**：`T01` 与 `T02` 写范围完全隔离（`T01` 独占 `sql/query/pipeline/`、`internal/`；`T02` 独占 `web/src/views/pipeline/`、`web/src/components/pipeline/` 与 `web/src/api/pipeline/*.test.ts`）；合流后由主责在 `T03` 统一执行全量门禁与验证落盘。
- **分配历史**：
  - `2026-12-16 22:33`：`T01`（`T01-r1-20261216-2232`）分配给 `后端开发`（`0SJ0T53Y8010Y`），频道任务 `0SJ1QB7BC03TP`，授权依据 `seq: 30`。
  - `2026-12-16 22:33`：`T02`（`T02-r1-20261216-2232`）分配给 `前端开发`（`0SJ0T6H5401DJ`），频道任务 `0SJ1QB82002MX`，授权依据 `seq: 30`。
  - `2026-12-16 22:46`：`T03`（`T03-r1-20261216-2246`）由主责 `产品`（`0SJ0T41HW03P3`）执行跨端审查与全量验证，频道任务 `0SJ1QJ78402A8`。

## Checks and review / 检查与审查记录

- **验证文档**：`docs/verification/20261216-pipeline-entropy.md`（`Accepted`）
- **跨端真实 diff 核验**：既有文件 `21 files changed, 1849 insertions(+), 4461 deletions(-)` + 新增 4 个后端文件 + 20 个前端文件 + SpecFlow 文档；残余符号检索 `0 matches`；严格遵守所有控制边界。
- **全量门禁实跑结果（2026-12-16，均在 `D:/SourceCodes/mywork/pomelo-orbit`）**：
  - `task check`：通过（1m49s，`golangci-lint`: `0 issues.`，`vue-tsc`/`eslint`/`prettier` 全绿）
  - `go test -count=1 ./cmd/... ./internal/... ./sql`：通过（23s，全部有测包 `ok`）
  - `cd web && corepack pnpm test --reporter=default --silent=false --no-color`：通过（`98 files / 348 tests passed`，0 warnings，7.93s）
  - `git diff --check`：通过（exit 0）
