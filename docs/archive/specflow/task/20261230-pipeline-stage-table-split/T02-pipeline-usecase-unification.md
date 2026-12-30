# Task / 子任务 T02：pipeline-usecase-unification

最后修改时间: 2026-12-30 15:28:30

## Review status / 审查状态

Accepted

## Scope and plan / 范围与方案

- 总意图与总计划：`docs/intent/20261230-pipeline-stage-table-split.md`、`docs/plan/20261230-pipeline-stage-table-split.md`（Rev 1，父任务 `T7`，本任务 `T15`）
- 交付目标与验收：基于 `T01` 提供的 `pipeline_stage_template` 与 `pipeline_stage_node` 仓储契约，彻底统一 `pipeline/usecase` 与 `pipeline_run/usecase` 双轨实现（收口 `OBS-12`），保持外部 HTTP/MCP/Web 契约零破坏，覆盖 `A03`、`A04`。
- 可写范围与前置依赖：
  - 可写范围：`internal/application/pipeline/**`、`internal/application/pipeline_run/**`、必要的 `internal/api/handler/pipeline*` / `internal/api/mcp/orbit/*` / `internal/bootstrap/*` 内部 DTO/接口适配（不得改动外部路由路径、字段名、Proto 或 `web/**`）。
  - 前置依赖：`T01`（`T12`）。
- 实施步骤与检查入口：
  1. 梳理 `internal/application/pipeline/usecase/{stage_node*,stage_template.go,pipeline*,validation*,template_update.go,snapshot_create.go}` 中原 `reference` vs `application` 双轨路径，全部收敛为针对 `PipelineStageNode` 的单轨实现。
  2. 同步更新 `internal/application/pipeline_run/usecase/**` 与 `internal/api/**`、`internal/bootstrap/**` 的内部调用签名，确保外部 JSON/MCP/Proto 响应结构与错误语义 100% 等价。
  3. 同步更新相关单测与 fake store（不弱化或删除业务断言），并核查旧表名 `pipeline_stage_reference` 与过时双轨符号在 `internal/`（非历史迁移测试）中 0 残留。
  4. 检查命令：`./bin/golangci-lint run ./internal/...`、`go test -count=1 ./internal/application/pipeline/... ./internal/application/pipeline_run/... ./internal/api/... ./internal/bootstrap/...`。

## Delivery and evidence / 交付与验证证据

- 工作区与基线：`d:/sourcecodes/mywork/pomelo-orbit`，基于 `T01`（`T12`）合流成果（起始基线 `2d284011`）。
- 实际变更与偏差：
  - 彻底合并 `internal/application/pipeline/usecase/` 中原 `reference` vs `application` 双轨路径为基于 `PipelineStageTemplate` 与统一 `PipelineStageNode` 的单轨实现（完整收口 `OBS-12`，净删 ~300 行重复代码）：
    - `stage_node.go` / `stage_node_mutation.go`：`ImportPipelineStage`、`UpdatePipelineStageNode`、`DeletePipelineStageNode`、`stageNodeDeletionDependency`、`applyStageNodeUpdate`、`removeStageNode`、`clonePipelineStageNodes` 全部收敛为单一路径。
    - `stage_node_template.go` / `stage_node_view.go` / `stage_template.go`：统一 `loadStageNodeTarget`、`ApplyPipelineStageTemplateUpdate`、`pipelineStageNodes`、`stageNodeDetailWithTemplate`、`templateDifferences`、`mergeTemplateStageArtifacts`，移除所有死参及临时结构包装。
    - `validation.go` / `validation_artifacts.go` / `snapshot_create.go` / `template_update.go` / `pipeline*.go` / `archive_binding.go`：统一 `validateStoredPipelineConfiguration`、`validatePipelineConfigurationWithOptions`、`pipelineStageNodeDefinitions`、`SnapshotStore.PipelineStageNodes`、`GetOrCreatePipelineSnapshot`、`mergeApplicationStages` 与 `mergeApplicationVariables`。
  - 同步更新 `internal/application/pipeline/dto/pipeline.go`（`PipelineStageTemplateDetail.Stage`、`PipelineStageTemplateUpdatePreview.CurrentTemplate` 改为 `model.PipelineStageTemplate`，`PipelineStageNodeDetail` 显式携带派生 `NodeType`）、`internal/application/pipeline/rule/pipelinevariable/{declarations,runtime}.go`、`internal/application/variableview/variableview.go` 与 `internal/application/pipeline_run/usecase/{trigger,archive}.go`。
  - 同步适配 `internal/api/http/handler/pipeline/mapper.go` 与 `internal/api/mcp/orbit/ci_mapper.go`，严格保持所有外部 HTTP 路由、JSON 字段名、Proto 响应、MCP 工具输入/输出与错误码 100% 兼容。
  - 同步更新全部受影响单测、集成测试与 fake store（零删减/弱化断言），并在 `internal/application/pipeline/usecase/pipeline_test.go` 新增 `TestFrozenStageNodesRemainReadableAfterStageTemplateDeletion` 验证模板删除后模板/应用流水线冻结节点仍可读且预览正常返回 `Available=false`。
  - 偏差说明：无；无需补充 `T12` 仓储接口。
- 检查结果：
  - 静态零残留复扫：`rg -n "pipeline_stage_reference|PipelineStageReference|PipelineStageKind" sql/query internal/model internal/repository internal/application internal/api internal/bootstrap` 与 `rg -n "model\.PipelineStage\b" internal/application internal/api internal/bootstrap` 均为 **0 命中**。
  - `./bin/golangci-lint fmt ./internal/... ./cmd/... && ./bin/golangci-lint run ./internal/... ./cmd/...`：通过（`0 issues`）。
  - `go test -count=1 ./cmd/... ./internal/... ./sql`：全仓通过（含 `internal/test/e2e`）。
  - 新增冻结节点用例后复跑 `./bin/golangci-lint run ./internal/... ./cmd/...` 与 `go test -count=1 ./internal/application/pipeline/... ./internal/application/pipeline_run/... ./internal/application/variableview/... ./internal/api/... ./internal/bootstrap/...`：全部通过。
- 风险与阻塞：无；可立即进入 `T18` 独立验收。
