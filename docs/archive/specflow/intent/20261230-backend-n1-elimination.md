# Intent / 意图：20261230-backend-n1-elimination

最后修改时间: 2026-12-30 15:24:00

## Review status / 审查状态

Accepted

## Background and goals / 背景与目标

- 代码审计已核实后端 4 处高频列表/视图/权限校验路径存在循环查库 N+1 热点：
  1. `pipelinesvc.ListPipelines`（`internal/application/pipeline/usecase/pipeline.go`）：每页对每条流水线在循环内调用 `pipelineDetail`，触发阶段节点、来源阶段模板、归档制品仓库、代码仓库与最新快照的多维 N×K 次查询（单页 20 条可产生数十至上百次 SQL 往返）。
  2. `environmentsvc.AccessService.List`（`internal/application/environment/usecase/access.go`）：按项目逐个执行 `EnvironmentByProject` → `EnvironmentNodeAccess` → `EnvironmentAccess` 三层循环查询（3×N 次查库）。
  3. `environmentsvc.viewWithTargetWarnings`（`internal/application/environment/usecase/view.go`）：对每条接入记录在循环内调用 `EnvironmentAccessByTarget` 检测共享本机节点或共享 SSH `(host, port)` 冲突。
  4. `usersvc` 角色校验（`internal/application/user/usecase/service.go:205`）：在 `for _, roleId` 循环中逐个调用 `s.roles.RoleById` 验证角色存在性。
- 目标：在 Wave S2 统一 `pipeline_stage_node` / `pipeline_stage_template` 表之后，通过批量 `IN` / `JOIN` 查询与内存映射组装，将上述 4 处热点全部收敛为 `O(1)` 次数据库查询，并用轻量端口调用计数单测永久锁死回归。

## Scope / 范围

- 纳入范围：
  - 新增必要的 SQL 批量查询（`sql/query/{pipeline,repository,environment,role}/**`）并执行 `task sqlc` 生成强类型查询代码。
  - 在对应仓储接口与 sqlc 实现中补齐批量查询方法（空切片输入短路返回空结果，不执行非法 `IN ()` SQL）。
  - 重构上述 4 处用例实现为批量读取 + 内存组装，保持返回结果、排序、空集合处理、错误码与业务语义 100% 等价。
  - 为全部 4 处分别编写/补充轻量端口调用计数单测（断言在多条输入数据下关键读端口调用次数均为常量 `O(1)`）。
- 明确不纳入：
  - 不新增数据库迁移，不修改 `sql/schema/mysql.sql` 或历史迁移。
  - 不修改任何对外 HTTP / MCP / Proto 契约或前端 `web/**` 代码。
  - 不包含 `Home.vue` 6 接口首页聚合（未纳入本次 4 波范围）。

## Acceptance criteria / 验收标准

- A01：`pipelinesvc.ListPipelines` 对单页多条流水线（含多阶段、多模板引用、多归档仓库、多代码仓库与快照）执行批量查询后内存组装，端口调用计数单测断言阶段/模板/归档仓库/代码仓库/快照各维度批量查询均为 `≤1` 次，返回 DTO 与改造前 100% 等价。
- A02：`environmentsvc.AccessService.List` 改为单条 SQL `JOIN` 批量查询（对多项目输入仓储调用 `=1` 次），返回结构与既有筛选/排序规则 100% 等价。
- A03：`environmentsvc.viewWithTargetWarnings` 改为按本地 `node_id` 集合与 SSH `(host, port)` 集合批量查询共享目标，端口调用计数单测断言查库次数为常量 `O(1)`，告警生成逻辑 100% 等价。
- A04：`usersvc` 角色存在性校验改为调用 `RolesByIds` 批量查询（调用 `=1` 次），去重与缺失角色报错语义 100% 等价。
- A05：所有新增批量 SQL 均妥善处理空切片边界（零 `IN ()` 语法错误）并在 SQLite 仓储单测覆盖多值、重复值、部分命中与空输入场景；零 Schema/迁移改动，零对外契约改动。
- A06：全量质量门禁 `task check`、`task test`、`go test -count=1 ./cmd/... ./internal/... ./sql` 与 `git diff --check` 全部通过。

## Workload and decomposition / 工作量与拆分

- 4 处热点天然按领域包边界隔离，拆为 3 个子任务：`T01`（`pipelinesvc.ListPipelines` 批量化）、`T02`（`environmentsvc` 2 处 + `usersvc` 1 处批量化，与 `T01` 包级完全隔离可并行）、`T03`（独立 diff 审查与全量只读门禁，依赖 `T01` 与 `T02`）。

## Questions and decisions / 未决问题与决定

- 已决：Wave S3 排在 Wave S2 之后执行，使 `ListPipelines` 直接基于单一 `pipeline_stage_node` 与 `pipeline_stage_template` 表编写批量查询，避免先在旧双表上写完又在 S2 重写。
- 已决：使用 `sqlc.slice(...)` 或显式动态占位符辅助（依项目既有 `ArtifactRegistriesByIds` 等 sqlc 惯例）实现批量 `IN` 查询，确保 SQLite / MySQL / PostgreSQL 三库方言与 `sqlc_parameter_test.go` 100% 兼容。

## Risks and review / 风险与审查记录

- 风险：`sqlc.slice` 在空切片时会生成非法 SQL 或不兼容特定方言；缓解：所有批量仓储方法在入口处显式判断 `len(ids) == 0` 直接返回空切片/空 map，并遵守项目既有 `sqlc_parameter_test.go` 约束。
- 风险：`ListPipelines` 批量组装若忽略部分关联缺失（如已删模板、无快照流水线、无归档仓库）可能与原逐条行为产生细微偏差；缓解：复用既有单条装配纯函数逻辑，并在单测覆盖缺失关联边界。
- 用户授权来源：Conflua 频道 `0SM6GTQ4G0A1R` 消息 `messageSeq: 104`（人类成员 `用户 0SM6GTQPM0B47` 接受 4 波规划并要求建立意图与任务拆解）。
