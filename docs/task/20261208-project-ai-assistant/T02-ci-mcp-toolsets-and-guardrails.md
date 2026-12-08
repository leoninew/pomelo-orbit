# Task / 子任务 T02：ci-mcp-toolsets-and-guardrails

最后修改时间: 2026-12-08 09:35:00

## Review status / 审查状态

Accepted

## Parent and scope / 父任务与范围

- 总意图与权威总计划：`docs/intent/20261208-project-ai-assistant.md`、`docs/plan/20261208-project-ai-assistant.md`（`T02`，`rev-2`）。
- 交付与闭环目标：完成 `pipeline_run` 日志/等待应用用例、MCP CI 全域 Toolset（`ci_config` + `ci_run`）与 Dialogue CI+CD Prompt/护栏升级，使 stdio MCP 与现有 Web 对话均具备完整 CI+CD 能力，并**可独立审查、测试与提交**（对应验收 `A01`、`A02`、`A03`、`A05`）。
- 工作范围与直接依赖：
  - **直接前置**：`T01`（已审查验收并形成稳定提交基线）。
  - **可写范围**：
    - `internal/application/pipeline_run/dto/`、`internal/application/pipeline_run/usecase/stage_log.go`、`wait.go` 及单测
    - `internal/api/mcp/orbit/types.go`、`server.go`、`ci_config_tools.go`、`ci_run_tools.go`、`ci_mapper.go`、`ci_tools_test.go`
    - `internal/bootstrap/http.go`（向 `newOrbitMCPDependencies` 注入 `RepositoryService`、`CredentialService`、`ArtifactRegistryService`、`PipelineService`、`PipelineRunService`）
    - `internal/application/dialogue/usecase/service.go`、`execution.go` 及单测（升级 CI+CD System Prompt 与 `execution.go` 护栏，不改 HTTP/Proto 契约）
    - `docs/handbook/reference/mcp.md`（补充 CI Toolset 与无网关作用域说明）
  - **禁止修改**：不修改 `proto/*`、`sql/*`、`internal/api/http/*`、`web/*`（全栈契约与前端升级集中在 `T03` 闭环）。
- 技术方案与检查：
  1. **`pipeline_run` 应用层补齐**：
     - `StageLog(ctx, userId, projectId, runId, stageRunId string, offset int64, maxBytes int) (pipelinerundto.StageLog, error)`：校验 `offset >= 0`，`maxBytes` 默认 `65536`、上限 `262144`；复用 `loadPipelineRunForUser`、`runEnvironment`、`runtimeForRun`、`runtime.reader.OpenReader`，兼容本地与远端 SSH；文件尚未生成且未终态时返回空日志与原 `offset`。
     - `WaitPipelineRun(ctx, userId, projectId, runId string, timeout *time.Duration) (pipelinerundto.PipelineRunWaitResult, error)`：对齐 `WaitDeployment`（默认 `300s`，允许 `1..1800s`，响应 `ctx.Done()`）。
  2. **`ci_config` Toolset（项目成员级作用域，不依赖网关）**：
     - 仓库：`orbit_list_repositories`、`orbit_get_repository`、`orbit_create_repository`、`orbit_update_repository`、`orbit_delete_repository`。
     - 凭据（仅非敏感元数据）：`orbit_list_credentials`、`orbit_get_credential`（仅调 `ListCredentials`/`CredentialForUser`，绝不接解密/导出）。
     - 制品库：`orbit_list_artifact_registries`、`orbit_get_artifact_registry`、`orbit_create_artifact_registry`、`orbit_update_artifact_registry`、`orbit_delete_artifact_registry`。
     - 阶段模板：`orbit_list_pipeline_stages`、`orbit_get_pipeline_stage`、`orbit_create_pipeline_stage`、`orbit_update_pipeline_stage`、`orbit_delete_pipeline_stage`。
     - 流水线与快照：`orbit_list_pipelines`、`orbit_get_pipeline`、`orbit_create_pipeline`、`orbit_update_pipeline`、`orbit_delete_pipeline`、`orbit_instantiate_pipeline`、`orbit_import_pipeline_stage`、`orbit_update_pipeline_stage_node`、`orbit_delete_pipeline_stage_node`、`orbit_preview_pipeline_template_update`、`orbit_apply_pipeline_template_update`、`orbit_preview_pipeline_stage_template_update`、`orbit_apply_pipeline_stage_template_update`、`orbit_get_pipeline_snapshot`。
  3. **`ci_run` Toolset**：
     - 成员级查询：`orbit_list_pipeline_runs`、`orbit_get_pipeline_run`、`orbit_list_pipeline_run_artifacts`、`orbit_list_artifacts`、`orbit_get_artifact`。
     - 环境就绪级执行与观测：`orbit_trigger_pipeline`、`orbit_retry_pipeline_run`、`orbit_cancel_pipeline_run`、`orbit_wait_pipeline_run`、`orbit_pipeline_stage_log`（均不包 DB 写事务）；`orbit_delete_pipeline_run`（纯 DB 删除走 `addWriteTool`）。
  4. **Dialogue CI+CD Prompt 与护栏升级**：
     - 升级 System Prompt 覆盖 CI+CD，明确全局共享 CI 资源与项目资源区分、先查后改、CI→CD 显式交接边界；收敛与 MCP Instructions 重复内容。
     - 扩展 `execution.go`：保留既有 CD 护栏；新增 CI 护栏（单轮单流水线最多 1 次 `orbit_trigger_pipeline`/`orbit_retry_pipeline_run`，未等待则提示 `orbit_wait_pipeline_run`）。
  5. **闭环验证命令**：
     - 单测覆盖：`pipeline_run` `StageLog`/`WaitPipelineRun`（含超时/取消/未生成文件）、无网关项目执行 CI、`readOnly` 隐藏写工具、凭据无明文、Dialogue CI+CD 护栏；
     - 运行 `task check`、`go test -count=1 ./cmd/... ./internal/...`、`git diff --check`。

## Handoff and reception / 交接与接收

- 分配与授权：待 Plan (`rev-2`) 审查通过并由用户授权实施后登记（需等 T01 验收）。
- 工作区、基线和前置版本：`d:/sourcecodes/mywork/pomelo-orbit`。
- 回报位置与渠道：写入本文档「进展与交付」并在频道 `0SF9EFPP001B2` 定向回报主责 `架构（0SF9EJJER0009）`。
- 接收记录：待接收。

## Progress and submission / 进展与交付

- 进展与阻塞：待前置 T01 完成。
- 交付：待交付。
- 版本和证据：待补充。
- 检查和验收：待补充。
- 风险与未完成项：无。
