# Plan / 计划：20261230-backend-n1-elimination

最后修改时间: 2026-12-30 15:28:30

## Review status / 审查状态

Accepted

## Intent basis / 意图依据

- 意图文档：`docs/intent/20261230-backend-n1-elimination.md`（状态 `Accepted`）
- 验收编号：`A01`、`A02`、`A03`、`A04`、`A05`、`A06`
- 前置依赖：Wave S2（`T7` / `20261230-pipeline-stage-table-split`）

## Technical decisions / 技术设计与决策

1. **三库方言兼容的批量查询约定**：
   - 先复核项目既有 `IN` 批量查询实现（如 `ArtifactRegistriesByIds` 与 `sqlc_parameter_test.go`），保持一致的参数占位符与 `sqlc.slice` / 仓储拼装风格。
   - 所有批量仓储入口均执行「去重 + 空切片短路」：输入为空直接返回空 map/切片，不触库。
2. **4 处热点批量化设计**：
   - **热点 1 — `pipelinesvc.ListPipelines`**：
     - 收集当前页 `pipelineIds` 后批量读取：① `PipelineStageNodesByPipelineIds`（基于 Wave S2 统一 `pipeline_stage_node` 表）、② `PipelineStageTemplatesByIds`（按阶段节点收集去重 `source_template_stage_id`）、③ `PipelineStageRegistriesByPipelineIds`（及复用 `ArtifactRegistriesByIds`）、④ `RepositoriesByIds`（按 `repository_id` 去重）、⑤ `LatestPipelineSnapshotsByPipelineIds`（按 `pipeline_id` 取最新快照）。
     - 在内存中按 `pipeline_id` 索引组装列表项，与单条 `pipelineDetail` 共享同一套无 I/O 装配辅助函数，杜绝逻辑分叉。
   - **热点 2 — `environmentsvc.AccessService.List`**：
     - 在 `sql/query/environment/environment.sql` 新增单条 `JOIN` 查询，按 `(node_id, project_ids...)` 一次关联 `environment`、`environment_node_access` 与 `environment_access` 返回活跃 SSH 接入记录，替代原 3×N 循环。
   - **热点 3 — `environmentsvc.viewWithTargetWarnings`**：
     - 从待展示环境的接入列表提取去重后的本地 `local_node_id` 集合与 SSH `(ssh_host, ssh_port)` 集合，通过单次（或按类型至多 2 次）批量查询检索其他活跃项目冲突环境，替代逐条 `EnvironmentAccessByTarget` 循环。
   - **热点 4 — `usersvc` 角色校验（`internal/application/user/usecase/service.go:205`）**：
     - 在 `sql/query/role/role.sql`、`internal/repository/role.go` 与 `internal/repository/impl/sqlc/role/` 新增 `RolesByIds(ctx, ids)`；`usersvc` 去重 `roleIds` 后一次调用 `RolesByIds`，校验返回集合覆盖全部目标 ID，缺失时保持原有错误类型与错误文案。
3. **测试锁定策略**：
   - 仓储层补充 SQLite 单测验证多值、重复 ID、部分缺失与空切片边界；
   - 用例层为 4 处分别编写/补充轻量 fake store 调用计数测试（如 N=5 条记录断言批量读方法调用 `== 1`、逐条读方法调用 `== 0`）。

## Implementation steps / 实施步骤

1. **T01（`pipelinesvc.ListPipelines` 批量化）**：新增 pipeline/repository 批量查询与 sqlc 生成，改造 `ListPipelines` 内存组装，补齐仓储单测与端口调用计数单测。
2. **T02（`environmentsvc` + `usersvc` 批量化，可与 T01 并行）**：新增 environment/role 批量查询与 sqlc 生成，改造 `AccessService.List`、`viewWithTargetWarnings` 与 `usersvc` 角色校验，补齐仓储单测与端口调用计数单测。
3. **T03（独立验收，依赖 T01 与 T02）**：审查真实 diff、`O(1)` 计数测试、空切片与三库方言兼容性，运行全量只读门禁，产出 `docs/verification/20261230-backend-n1-elimination.md`。

## Tasks and dependencies / 任务拆解与依赖

- 方案修订与授权依据：Rev 1，工作目录 `d:/sourcecodes/mywork/pomelo-orbit`，Conflua 频道 `0SM6GTQ4G0A1R` 父任务 `T10`（`0SPEVJN0W092C`，前置依赖 Wave S2 `T7`），意图授权消息 `messageSeq: 104`（已由用户 messageSeq: 106 批准实施、验收与逐波提交）。

| ID | 频道任务 | 任务文档 | 直接前置依赖 | 预期交付与验收归属 |
| --- | --- | --- | --- | --- |
| T01 | T16 | `docs/task/20261230-backend-n1-elimination/T01-pipeline-list-n1-batching.md` | Wave S2 (`T7`) | `pipelinesvc.ListPipelines` 批量查询与 `O(1)` 计数单测（`A01`, `A05`） |
| T02 | T17 | `docs/task/20261230-backend-n1-elimination/T02-environment-and-user-n1-batching.md` | 无（与 T01 包级隔离） | `environmentsvc` ×2 与 `usersvc` ×1 批量查询及 `O(1)` 单测（`A02`, `A03`, `A04`, `A05`） |
| T03 | T19 | `docs/task/20261230-backend-n1-elimination/T03-verification.md` | T01 (`T16`), T02 (`T17`) | 独立 diff 审查、全量只读门禁与验证报告（`A01`–`A06`） |

- 集成顺序与责任：待 Wave S2 验收提交后，`T01` 与 `T02` 涉及完全不重叠的 SQL/仓储/用例包，可顺序或并行实施；均完成后由 `验收` 执行 `T03`。

## Checks and review / 检查与审查记录

- 必跑检查入口：
  - `task sqlc`
  - `task check`
  - `task test`
  - `go test -count=1 ./cmd/... ./internal/... ./sql`
  - `git diff --check`
- 审查状态：待用户确认计划后置为 `Accepted` 并排入执行序列。
