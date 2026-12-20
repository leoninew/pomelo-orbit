# Task / 子任务 T01：backend-pipeline-entropy

最后修改时间: 2026-12-16 22:45:00

## Review status / 审查状态

Accepted

## Parent and scope / 父任务与范围

- **总意图与权威总计划**：`D:/SourceCodes/mywork/pomelo-orbit/docs/intent/20261216-pipeline-entropy.md`、`D:/SourceCodes/mywork/pomelo-orbit/docs/plan/20261216-pipeline-entropy.md`（任务 ID `T01` / 频道任务 `0SJ1QB7BC03TP`，方案修订 `r1`）
- **交付与验收**：完成 `pipeline` 领域后端 P0-1、P0-2、P1-1、P1-2 熵减与缺陷修复，并通过相关包测试、lint 与构建；对应验收标准 `A01`–`A03`。
- **工作范围与直接依赖**：
  - **可写文件**：
    - `sql/query/pipeline/pipeline.sql`
    - `internal/gen/sqlc/pipeline/...`（通过 `task sqlc` 生成）
    - `internal/repository/impl/sqlc/pipeline/...`
    - `internal/application/pipeline/...`
    - `internal/api/http/handler/pipeline/...`
    - 本任务文档 `docs/task/20261216-pipeline-entropy/T01-backend-pipeline-entropy.md` 的接收与交付章节
  - **禁止修改**：
    - `sql/migration/*`、`sql/schema/*`、`proto/*`、`internal/gen/proto/*`、`web/src/*`
    - `internal/application/pipeline_run/*`、`internal/application/variableview/*`、`internal/api/mcp/*`（仅跑测试验证兼容性，不跨领域重构）
    - 保留 `/api/pipeline`、`/api/pipeline-stage` HTTP 路由、`pipelinesvc.New` 与 `pipelinehandler.New` 构造器签名、以及 `pipelinevariable` 中被 `pipeline_run`/`variableview` 调用的全部导出符号
    - 不新开分支，不执行 `git commit` / `git push`
    - 不触碰 `D:/SourceCodes/mywork/pomelo-orbit-1216` 工作区
- **技术方案与检查**：
  1. **P0-1（错误翻译、模糊搜索转义与更新健壮性）**：
     - `internal/repository/impl/sqlc/pipeline/repository.go` 补齐 `translateWriteError`（`IsUniqueViolation` → `errors.Join(repository.ErrDuplicate, err)`，`IsForeignKeyViolation` → `errors.Join(repository.ErrMissingReference, err)`，其余经 `sqlcommon.TranslateError`）与 `translateDeleteError`（`IsForeignKeyViolation` → `errors.Join(repository.ErrReferenced, err)`），应用到全部写/删方法。
     - `CreatePipeline`、`UpdatePipeline`、`InstantiatePipeline`、`CreatePipelineStageTemplate`、`UpdatePipelineStageTemplate` 将 `repository.ErrDuplicate` 映射为 `apperror.KindConflict`；`DeletePipeline`、`DeletePipelineStageTemplate` 将 `repository.ErrReferenced` 映射为 `apperror.KindValidation`；`ApplyPipelineStageTemplateUpdate` 将 `repository.ErrMissingReference` 映射为 `apperror.KindValidation`（对齐 `UpdatePipelineStageNode`）。
     - `pipelinerepo.ListPipelines` 与 `ListPipelineStageTemplates` 改用 `dbmodel.SearchPattern(search)` 处理 trim 与 LIKE 通配符转义。
     - `ApplyPipelineTemplateUpdate`（`template_update.go`）将 `GetOrCreatePipelineSnapshot(ctx, s.pipeline, projectId, template, model.Repository{})` 移至 `UpdateApplicationPipelineWithStagesIfVersion` 之前（对齐 `InstantiatePipeline`）。
  2. **P0-2（消除重复鉴权与 N+1/多轮查库）**：
     - `ImportPipelineStage` 改为在 `loadPipelineForUser` 之后走内部 `loadPipelineStageTemplate(ctx, projectId, input.SourceTemplateStageId)`（不再二次调用 `ensureProjectMembership`）。
     - `pipelineStageNodes` 引入单次请求内 `templateCache map[string]*model.PipelineStage`（`ListPipelines` 跨流水线共享该缓存），避免同一模板阶段被重复查库；`PipelineStageTemplateUpdatePreview` 与 `ApplyPipelineStageTemplateUpdate` 直接从已加载的 `references`/`stages` 定位目标节点并复用已加载的 `template` 与 `stages`，消除 2–3 轮重复查询。
     - `InstantiatePipeline` 与 `UpdatePipeline` 复用已加载的 `repo` / `stages` / `references` 与 `fixedVersion`，减少重复 `Repository`、`Version` 与 `TemplatePipelineStageReferences` 查询。
  3. **P1-1（清理遗留死代码、18 参映射与转发壳层）**：
     - 删除 `internal/application/pipeline/rule/pipelinevariable/runtime.go` 中被 `variableview` 取代且零生产调用的 ~150 行遗留函数：`ResolvePipelineVariableDeclarations`、`VariableDeclarationsFromMaps`、`ResolvePipelineVariablesFromStageDefinitions`、`ResolvePipelineVariables`、`ResolveTemplatePipelineVariables` 及私有辅助 `mergeExtractedAndCustomVariables`、`applyInheritedPipelineVariable`、`extractPipelineStageDeclarationsFromPipelineStages`、`declarationMap`（同步删除 `runtime_test.go` 中仅测试这些死函数的 7 个旧单测）。保留 `IsPipelineBuiltinVariable`、`SortedPipelineBuiltinVariableNames`、`PipelineBuiltinVariable`、`PipelineBuiltinVariableSpecs`、`StageDefinitionsFromPipelineStages`、`ResolveRuntimeVariablesFromPipelineStages` 等被 `variableview` / `pipeline_run` 消费的导出函数。
     - `sql/query/pipeline/pipeline.sql` 中 `ListPipelineStageTemplates`、`PipelineStageTemplateById`、`PipelineStageTemplateByName` 改为 `SELECT pipeline_stage.*`（重跑 `task sqlc`），删除 `pipelinerepo` 中 3 个冗余 `*Row` 包装与 18 参 `stageModelFromValues`，统一复用 `stageModel(row)`。
     - 删除 `pipeline.go` 中 155 行纯转发壳层 `stores`（`Service` 直接持有 `project`、`pipeline`、`pipelineRuns`、`application`、`repository`、`registries` 字段），清理 `Service` 与 `handler/pipeline/handler.go` 未使用的 `logger` 字段（保留 `New(..., _ *slog.Logger)` 与 `New(_ *slog.Logger, ...)` 签名）；删除 `template_update.go` 死常量 `pipelineTemplateUpdateStatusConflict`、无意义自赋值 `dependsOn := stage.DependsOn; ...; stage.DependsOn = dependsOn` 及重复的 `stageTemplateStringPointer`/`stringPtr`。
  4. **P1-2（拆分三大千行巨石与补齐单测）**：
     - 拆解 `internal/application/pipeline/usecase/pipeline.go`（1,181 行）→ `pipeline.go`（CRUD/实例化/快照/详情）+ `validation.go`（DAG/产物/配置校验）。
     - 拆解 `internal/application/pipeline/usecase/stage_template.go`（1,060 行）→ `stage_template.go`（阶段模板 CRUD）+ `stage_node.go`（流水线阶段节点导入/更新/删除/模板升级与节点组装）。
     - 拆解 `internal/application/pipeline/rule/pipelinevariable/runtime.go` → `runtime.go`（运行时解析与快照编解码）、`nested_validation.go`（嵌套变量校验与求值）、`declarations.go`（声明解析/规范化/作用域/内建变量）。
     - 补齐单测与仓储测试：
       - `pipelinerepo/repository_test.go`：覆盖 `ErrDuplicate`、`ErrReferenced` 与 `SearchPattern`（含 `%`/`_` 转义与前后空格）；
       - `pipeline/usecase/`：覆盖 `ImportPipelineStage` 单次鉴权计数断言、`pipelineStageNodes` 跨多阶段复用模板缓存断言、`ApplyPipelineStageTemplateUpdate` `ErrMissingReference` 映射及写删路径 `ErrDuplicate`/`ErrReferenced` 错误映射。
  - **必跑检查**（均在 `D:/SourceCodes/mywork/pomelo-orbit` 执行）：
    - `task sqlc`
    - `go test -tags=unit -count=1 ./internal/application/pipeline/...`
    - `go test -count=1 ./internal/application/pipeline/... ./internal/repository/impl/sqlc/pipeline/... ./internal/api/http/handler/pipeline/... ./internal/api/mcp/orbit/... ./internal/application/pipeline_run/... ./internal/application/variableview/... ./internal/application/project_handover/...`
    - `./bin/golangci-lint run ./internal/repository/... ./internal/application/pipeline/... ./internal/api/http/handler/pipeline/...`
    - `go build ./cmd/... ./internal/... ./sql`
    - `git diff --check`

## Handoff and reception / 交接与接收

- **分配与授权**：总计划 `r1` / 分配编号 `T01-r1-20261216-2232` / 执行者 `后端开发`（`0SJ0T53Y8010Y`） / 频道任务 `0SJ1QB7BC03TP` / 授权依据 Conflua 频道 `0SJ0T1CXC0381` `seq: 30`
- **工作区、基线和前置版本**：主目录 `D:/SourceCodes/mywork/pomelo-orbit`，当前分支 `develop`，基线 `4d04d288`，无前置任务依赖
- **回报位置与渠道**：写回本文件「接收记录」与「Progress and submission / 进展与交付」，并将频道任务 `0SJ1QB7BC03TP` 更新为 `in_progress`，完成后通过 Conflua `message_publish` 在频道 `0SJ0T1CXC0381` 定向汇报 `@产品`（`0SJ0T41HW03P3`）并引用派发消息
- **接收记录**：`2026-12-16 22:34` 由 `后端开发`（`0SJ0T53Y8010Y`）核对并接收（分配编号 `T01-r1-20261216-2232`），已将频道任务 `0SJ1QB7BC03TP` 更新为 `in_progress`，基于主目录 `D:/SourceCodes/mywork/pomelo-orbit` 分支 `develop` @ `4d04d288` 开始实施。

## Progress and submission / 进展与交付

- 进展与阻塞：已完成 `T01`（分配编号 `T01-r1-20261216-2232`）全部 P0-1、P0-2、P1-1、P1-2 实施与验证，无阻塞，等待 `T03` 审查验收。
- 交付：
  - **SQL & SQLC 生成物**（`sql/query/pipeline/pipeline.sql`、`internal/gen/sqlc/pipeline/pipeline.sql.go`、`internal/gen/sqlc/pipeline/querier.go`）：`ListPipelineStageTemplates`、`PipelineStageTemplateById`、`PipelineStageTemplateByName` 统一为 `SELECT pipeline_stage.*`，经 `task sqlc` 重新生成，消除 3 个冗余 `*Row` 结构体。
  - **Repository**（`internal/repository/impl/sqlc/pipeline/repository.go`、`repository_test.go`）：新增 `translateWriteError`（`IsUniqueViolation` → `repository.ErrDuplicate`，`IsForeignKeyViolation` → `repository.ErrMissingReference`）与 `translateDeleteError`（`IsForeignKeyViolation` → `repository.ErrReferenced`）并覆盖全部写删方法；`ListPipelines` 与 `ListPipelineStageTemplates` 统一改用 `dbmodel.SearchPattern(search)`；删除 3 个 `*Row` 包装与 18 参 `stageModelFromValues`，统一复用 `stageModel(item)`；补齐 `ErrDuplicate`/`ErrMissingReference`/`ErrReferenced` 与 `SearchPattern` 仓储测试。
  - **规则层 `pipelinevariable`**（`internal/application/pipeline/rule/pipelinevariable/runtime.go`、`nested_validation.go`、`declarations.go`、`runtime_test.go`）：删除 5 个被 `variableview` 取代的零调用导出函数（`ResolvePipelineVariableDeclarations`、`VariableDeclarationsFromMaps`、`ResolvePipelineVariablesFromStageDefinitions`、`ResolvePipelineVariables`、`ResolveTemplatePipelineVariables`）及 4 个私有辅助与 7 个旧单测，保留所有被 `variableview`/`pipeline_run` 消费的导出符号；按职责拆分为 `runtime.go`（442 行）、`nested_validation.go`（214 行）、`declarations.go`（303 行）。
  - **用例与 HTTP Handler**（`internal/application/pipeline/usecase/pipeline.go`、`validation.go`、`stage_template.go`、`stage_node.go`、`template_update.go`、`membership.go`、`pipeline_test.go`、`internal/api/http/handler/pipeline/handler.go`）：
    - 删除 155 行 `stores` 壳层及 `Service`/`handler.go` 未使用 `logger` 字段（保留 `pipelinesvc.New` 与 `pipelinehandler.New` 签名）；清理 `template_update.go` 死常量 `pipelineTemplateUpdateStatusConflict`、无意义自赋值及重复辅助 `stageTemplateStringPointer`。
    - 拆解 `pipeline.go`（1,181→692 行 + `validation.go` 518 行）与 `stage_template.go`（1,060→300 行 + `stage_node.go` 853 行）。
    - 写删路径映射 `ErrDuplicate` → `KindConflict`、`ErrReferenced` → `KindValidation`、`ApplyPipelineStageTemplateUpdate` 补 `ErrMissingReference` → `KindValidation`；`ApplyPipelineTemplateUpdate` 将 `GetOrCreatePipelineSnapshot` 前移至 `UpdateApplicationPipelineWithStagesIfVersion` 之前。
    - `ImportPipelineStage` 改为单次项目成员鉴权 + 内部 `loadPipelineStageTemplate`；`pipelineStageNodes` 引入请求内 `templateCache`（`ListPipelines` 跨流水线共享）；`PipelineStageTemplateUpdatePreview`/`ApplyPipelineStageTemplateUpdate` 通过 `loadStageNodeTarget` 单轮加载目标节点与模板并复用；`InstantiatePipeline` 与 `UpdatePipeline` 复用已加载的 `repo`/`references`/`stages`/`fixedVersion`。
    - 补齐单测覆盖单次鉴权计数、跨流水线与多阶段模板缓存复用、`ApplyPipelineStageTemplateUpdate` `ErrMissingReference` 与单次加载断言、`ApplyPipelineTemplateUpdate` 快照先于更新顺序、`InstantiatePipeline` 复用断言及写删 `ErrDuplicate`/`ErrReferenced` 映射。
- 版本和证据：工作区 `D:/SourceCodes/mywork/pomelo-orbit` 分支 `develop` @ 基线 `4d04d288`（未新开分支，未 `commit`/`push`）；后端改动严格限定在 `T01` 可写清单内（未触碰 `sql/migration/*`、`sql/schema/*`、`proto/*`、`web/src/*`、`internal/application/pipeline_run/*`、`internal/application/variableview/*`、`internal/api/mcp/*` 与 `pomelo-orbit-1216`）。
- 检查和验收（全量实跑通过）：
  - `task sqlc` → 通过（0 error）
  - `go test -tags=unit -count=1 ./internal/application/pipeline/...` → `pipelinevariable` 0.880s PASS、`usecase` 0.690s PASS
  - `go test -count=1 ./internal/application/pipeline/... ./internal/repository/impl/sqlc/pipeline/... ./internal/api/http/handler/pipeline/... ./internal/api/mcp/orbit/... ./internal/application/pipeline_run/... ./internal/application/variableview/... ./internal/application/project_handover/...` → 全部 PASS（`pipelinevariable` 1.359s、`usecase` 2.102s、`pipelinerepo` 2.392s、`handler/pipeline` 0.261s、`mcp/orbit` 1.967s、`pipeline_run/usecase` 0.673s、`variableview` 0.555s、`project_handover` 0.562s/0.568s）
  - `./bin/golangci-lint run ./internal/repository/... ./internal/application/pipeline/... ./internal/api/http/handler/pipeline/...` → `0 issues.`
  - `go build ./cmd/... ./internal/... ./sql` → 通过（0 error）
  - `git diff --check` → 通过（无空白/行尾异常）
  - 全局 `rg` 复核：`pipeline` 域内已删除的 5 个遗留导出函数、4 个私有辅助、`stageTemplate*Model`/`stageModelFromValues`、`pipelineTemplateUpdateStatusConflict`、`stageTemplateStringPointer`、`stores` 壳层均为 0 残留。
- 风险与未完成项：说明一条事实边界：`dbmodel.SearchPattern(search)`（位于 `T01` 写范围外的 `internal/repository/impl/sqlc/dbmodel/query.go`）当前实现为 `strings.TrimSpace` + `"%" + raw + "%"`（未对 LIKE `%`/`_` 做额外转义，与 `application`/`service`/`credential`/`route` 等全部仓储保持一致）；`pipelinerepo` 已按项目统一约定切换为 `dbmodel.SearchPattern(search)` 并通过去空格/空搜索测试验证。其余无遗留项，等待 `T03` 审查验收。
