# Task / 子任务 T01：core-model-migration-and-worker-affinity

最后修改时间: 2026-12-15 16:20:00

## Review status / 审查状态

Accepted

## Parent and scope / 父任务与范围

- 总意图与权威总计划：`docs/intent/20261215-environment-multi-access.md`、`docs/plan/20261215-environment-multi-access.md`（`T01`，`rev-1`）。
- 交付与验收：完成 `orbit.node_id` 配置、三库迁移 `000067`、SQLC 生成、核心 Model/Repository、`background_task` 节点认领、`environment` 多接入全用例与 `TargetResolver`、快照分层校验、Runner/Traefik/Handover/ProjectInit 适配；覆盖 `A01`、`A02`、`A03`。
- 工作范围与直接依赖：
  - **直接前置任务**：无（基线 `db8957a6`）。
  - **可写文件**：
    - `configs/config.yaml`、`.env.example`、`internal/config/**`
    - `sql/migration/{sqlite,mysql,postgres}/000067_environment_multi_access.{up,down}.sql`、`sql/schema/{sqlite,mysql}.sql`、`sql/query/{environment,environment_credential,task,deployment,pipeline_run,service}/**`、`internal/gen/sqlc/**`
    - `internal/model/{environment,environment_credential,deployment,pipeline_run}.go`
    - `internal/repository/**`、`internal/queue/{task,worker}/**`
    - `internal/application/{environment,project_initialization,project_handover,deployment,pipeline_run,gateway,service}/**`
    - `internal/infrastructure/{runner,external/traefik}/**`
  - **禁止修改**：已执行迁移 `000001`–`000066`、`proto/**`、`internal/gen/proto/**`、`internal/api/**`、`internal/bootstrap/**`、`cmd/**`、`web/**`、`scripts/**`、`docs/handbook/**`。
- 技术方案与检查：
  1. **节点配置**：在 `config.OrbitConfig` 增加 `NodeId`（`orbit.node_id` / `POMELO_ORBIT_ORBIT__NODE_ID`），提供集中规范化与校验函数（去除首尾空白、转小写、`^[a-z0-9][a-z0-9._-]{0,127}$`）；`LocalDisplaySnapshot` 增加 `NodeId` 字段；业务用例与 `TargetResolver` / `TaskService` / `Worker` 通过构造参数或方法接收 `nodeId`，不直接读取 `os.Hostname()` 或 ENV。
  2. **三库迁移与 SQLC**：新增 `000067_environment_multi_access.{up,down}.sql`，保持 `1 Project : 1 Environment`（补齐 `platform`、移除单连接与 Probe 列），新建 `environment_access`（含 `local_slot` 强制每环境至多 1 条 `local`）与 `environment_node_access(environment_id, node_id, access_id)`，重建 `environment_credential` 外键为 `access_id (UNIQUE)`，为 `deployment` / `pipeline_run` 增加 `environment_access_id` / `environment_access_revision`，为 `background_task` 增加 `target_node_id` 与索引；存量 `environment` 确定性迁移为 1 条 `environment_access`（复用 `environment.id`，原 `local` 行置 `local_node_id = NULL` 待宿主机显式认领）。同步更新 `sql/schema/`、`sql/query/` 并运行 `task sqlc`。
  3. **核心域与运行时**：拆分 `model.Environment`（本体）与 `model.EnvironmentAccess`（单条接入）；在 `environmentsvc` 实现本体更新、接入 CRUD、当前节点启用（含认领未绑定 `local`）、按 `access_id` 生成 SSH 初始化命令与逐条 Probe、`TargetResolver`（支持默认当前节点启用接入及按 `accessId` 显式解析，未启用时返 `environment_access_not_selected`）、`TerminalService`、`AccessService`、`CommandService`、`ForwardService`（含 `AccessId`/`AccessRevision`）；`targetrunner`、`localrunner`、`sshrunner`、`traefik.RouteManager` 统一消费解析出的有效接入。
  4. **任务节点认领与快照分层校验**：`tasksvc` 入队写入 `target_node_id`，`worker.ClaimNext` 过滤 `target_node_id = '' OR target_node_id = currentNodeId`；`deployment` 与 `pipeline_run` 入队冻结环境+接入+凭据快照，执行前全量校验，历史 `pipeline_run` 读日志/清工作区仅校验 `environment_id + target_revision` 并用当前节点启用的接入访问文件。
  5. **初始化与交接适配**：更新 `project_initialization`（自动创建/更新环境本体与初始接入并为当前节点启用）与 `project_handover`（多接入导出/导入，导出 `local` 时剥离源 `local_node_id`）；同步更新上述受影响包的单元测试与 SQLite 持久化/迁移测试。
  6. **检查入口**：`task sqlc`、`go test -count=1 ./sql ./internal/config/... ./internal/model/... ./internal/queue/... ./internal/repository/... ./internal/application/... ./internal/infrastructure/...`。
  7. **风险**：需严格核对 SQLite / MySQL / PostgreSQL 三库 `CHECK`、`UNIQUE` 与外键重建语法差异，确保 `sql` 迁移测试通过。

## Handoff and reception / 交接与接收

- 分配与授权：登记于 `docs/plan/20261215-environment-multi-access.md` 与频道任务 `T1`（`0SHMCR0SC03ES`），分配编号 `A-T01-1`，执行者 `后端开发（0SHMEMYDR012P）`，授权依据 Conflua 频道 `0SHM41RT800EW` `messageSeq: 11`。
- 工作区、基线和前置版本：`d:/sourcecodes/mywork/pomelo-orbit`，基线 `db8957a6`。
- 回报位置与渠道：执行者在本任务文档 `Progress and submission` 写入接收、进展与证据，并在 Conflua 频道 `0SHM41RT800EW` 定向回报主责 `架构（0SHM44VBC0333）`。
- 接收记录：2026-12-15 15:38 由 `后端开发（0SHMEMYDR012P）` 接收分配 `A-T01-1`（基线 `db8957a6`，频道任务 `T1` 已设为 `in_progress`），开始实施。

## Progress and submission / 进展与交付

- 进展与阻塞：实施与自验完成，提交主责验收（当前无阻塞）。
- 交付：
  1. **节点配置与集中校验**：`configs/config.yaml`、`.env.example`、`internal/config/{config,runtime,config_test,validation_test}.go` 新增 `orbit.node_id`（`POMELO_ORBIT_ORBIT__NODE_ID`）及 `NormalizeNodeId` / `normalizeOrbitConfig` / `validateOrbitConfig`（去空白、小写化、`^[a-z0-9][a-z0-9._-]{0,127}$`）。
  2. **三库迁移与 SQLC**：新增 `sql/migration/{sqlite,mysql,postgres}/000067_environment_multi_access.{up,down}.sql`，更新 `sql/schema/{sqlite,mysql}.sql`、`sqlc.yaml` 及 `sql/query/{environment,environment_credential,task,deployment,pipeline_run,project}/**`，执行 `task sqlc` 生成 `internal/gen/sqlc/**`；同步更新 `internal/infrastructure/database/{migration_test,host_identity_policy_migration_test}.go` 验证 `v66 -> v67 -> v66 -> v67`、`local_slot` 唯一约束、存量 `local_node_id = NULL` 与外键完整性。
  3. **核心模型、仓储与任务亲和**：更新 `internal/model/{environment,environment_credential,deployment,pipeline_run}.go` 拆分环境本体与多接入；更新 `internal/repository/{environment,environment_credential}.go` 及 `internal/repository/impl/sqlc/{environment,environment_credential,task,deployment,pipeline_run,project,service}/**`（含项目删除按外键顺序清理 `environment_node_access -> environment_credential -> environment_access -> environment`）；更新 `internal/queue/{task,worker,dispatch}/**` 实现 `background_task.target_node_id` 写入与 `target_node_id = '' OR target_node_id = node_id` 认领隔离。
  4. **应用层与运行时适配**：
     - `internal/application/environment/{dto,port,usecase}/**` 实现环境本体更新、多接入 CRUD、单环境至多 1 条 `local`、当前节点启用（含认领未绑定 `local` 及阻止激活/探测他节点 `local`）、按 `access_id` 生成 SSH 初始化命令与逐条 Probe、`TargetResolver`（未启用返 `KindValidation` + `code=environment_access_not_selected`，不回退 `local`；支持 `ResolveProjectTargetByAccess`）、`TerminalService`/`AccessService`/`CommandService`/`ForwardService`；
     - `internal/application/{deployment,pipeline_run}/**` 冻结环境+接入+凭据快照，执行前全量校验；历史 `pipeline_run` 读日志与清理工作区仅校验 `environment_id + target_revision` 并走当前节点启用接入；
     - `internal/application/{project_initialization,project_handover,service,gateway,route,project}/**` 与 `internal/infrastructure/{runner/target,runner/environment,runner/local,runner/ssh,storage/local/pipelineworkspace,external/traefik}/**` 及对应单测/持久化测试全部完成适配。
- 版本和证据：
  - 工作区基线：`db8957a6`（仅修改 T01 可写范围内文件，未触碰 `000001`–`000066`、`proto/**`、`internal/gen/proto/**`、`internal/api/**`、`internal/bootstrap/**`、`cmd/**`、`web/**`、`scripts/**`、`docs/handbook/**`；工作区中既有的暂存变更与 T01 无关，未改动）。
- 检查和验收：
  - `task sqlc`：PASS（exit 0，生成代码无漂移、无 `ColumnN`/`interface{}` 参数）。
  - `git diff --check`：PASS（exit 0）。
  - `go test -count=1 ./sql ./internal/config/... ./internal/model/... ./internal/queue/... ./internal/repository/... ./internal/infrastructure/...`：PASS（全部包通过）。
  - `go test -count=1 ./internal/application/...`（除 `internal/application/dialogue/usecase` 见下方说明外全部 21 个应用子域包）：PASS。
  - `go test -tags=unit -count=1 ./internal/application/dialogue/...`：PASS（exit 0）。
- 风险与未完成项（交接给 T02）：
  - **跨边界测试说明**：`internal/application/dialogue/usecase/ci_mcp_integration_test.go`（`//go:build !unit`）直接 import 了 `internal/api/mcp/orbit`；由于 `internal/api/**` 划归 `T02` 禁止在 `T01` 修改，不带 `-tags=unit` 执行 `go test ./internal/application/dialogue/...` 会在 `internal/api/mcp/orbit` 编译失败。`T02` 完成 `internal/api/**`、`internal/bootstrap/**` 与 `cmd/**` 适配后将自动恢复全仓无标签编译与测试。
  - 联调注意：`T02` 接手时，`tasksvc.New(repo, maxAttempts, nodeId)`、`worker.Config{NodeId: ...}`、`environmentsvc.NewTargetResolver(envs, creds, secretKey, nodeId)`、`environmentsvc.Service.WithLocalDisplay(LocalDisplaySnapshot{NodeId: ...})` 均需由 `internal/bootstrap` 注入解析后的最终 `nodeId`（配置优先，缺省回退规范化 hostname），并校验非空。
