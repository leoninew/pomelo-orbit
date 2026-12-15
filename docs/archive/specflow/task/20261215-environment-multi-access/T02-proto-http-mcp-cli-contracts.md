# Task / 子任务 T02：proto-http-mcp-cli-contracts

最后修改时间: 2026-12-15 16:37:00

## Review status / 审查状态

Accepted

## Parent and scope / 父任务与范围

- 总意图与权威总计划：`docs/intent/20261215-environment-multi-access.md`、`docs/plan/20261215-environment-multi-access.md`（`T02`，`rev-1`）。
- 交付与验收：完成 Environment / ProjectInitialization Proto 更新与 Go/TS 生成、HTTP 单数路由与 Handler、MCP `core` 工具集、CLI `env` 与 `env access` 命令、`internal/bootstrap` 组合根装配，并完成全部后端测试与 `task check` 门禁；覆盖 `A01`–`A04` 与 `A07` 后端部分。
- 工作范围与直接依赖：
  - **直接前置任务**：`T01`（已审查接受，核心域、SQLC 与迁移就绪）。
  - **可写文件**：
    - `proto/orbit/v1/environment/environment.proto`、`proto/orbit/v1/project_initialization/project_initialization.proto`
    - `internal/gen/proto/**`、`web/src/gen/proto/**`（由 `task proto` 生成）
    - `internal/api/http/routes/environment.go`、`internal/api/http/handler/environment/**`、`internal/api/http/handler/project_initialization/**`
    - `internal/api/mcp/orbit/**`
    - `internal/api/cli/**`
    - `internal/bootstrap/**`、`cmd/server/**`
    - `internal/**` 单元测试、集成测试与协议测试适配
  - **禁止修改**：`web/src/` 非生成源码（交由 `T03`）、`scripts/**`、`.agents/skills/**`、`docs/handbook/**`（交由 `T04`）。
- 技术方案与检查：
  1. **Proto 与代码生成**：在 `environment.proto` 中将 `EnvironmentResp` 更新为本体字段（`platform`、`workspace_root`、`target_revision`、`gateway_application_id`）+ `current_node_id`、`local_display`、`active_access_id`、`repeated EnvironmentAccessResp accesses`；定义 `EnvironmentAccessCreateReq`、`EnvironmentAccessUpdateReq`、`EnvironmentAccessActivateReq`、`EnvironmentAccessSSHCommandResp`；同步更新 `project_initialization.proto`；运行 `task proto` 生成 Go 与 TypeScript 类型。
  2. **HTTP 适配**：在 `routes/environment.go` 注册单数路由 `GET/PUT /api/environment`、`POST /api/environment/access`、`PUT/DELETE /api/environment/access/:access_id`、`POST /api/environment/access/:access_id/activate`、`POST /api/environment/access/:access_id/ssh-command`、`POST /api/environment/access/:access_id/probe`、终端路由，完成 handler/mapper 与 `project_initialization` handler 适配。
  3. **MCP `core` 工具集**：更新 `orbit_get_current_project`（`environment_ready` 反映“环境已建且当前节点已启用接入”）、`orbit_get_project_environment`、`orbit_update_project_environment`、`orbit_probe_project_environment`（可选 `access_id`），新增 `orbit_create_environment_access`、`orbit_update_environment_access`、`orbit_delete_environment_access`、`orbit_activate_environment_access`（遵循 `addWriteTool` / `addExternalWriteTool` 事务与 `ReadOnly` 过滤边界），同步 `orbitInstructions` 提示与 `cd_mapper.go` 脱敏输出（绝不输出私钥）。
  4. **CLI 与 Bootstrap 装配**：在 `internal/api/cli/command.go` 更新 `cli env list`（返回当前节点启用的 SSH 项目，JSON 带 `node_id`、`access_id`、`access_name`），为 `cli env exec` / `ssh` / `forward start` 增加可选 `--access <id|name>`（默认使用当前节点启用的 SSH 接入），并新增 `cli env access list --project CODE [--json]` 与 `cli env access activate --project CODE --access <id|name>`。在 `internal/bootstrap`（`app.go`/`http.go`/`worker.go`/`cli.go`/`pipeline_workspace.go`/`environment_display.go`）统一解析并注入 `currentNodeId`（容器无显式配置时记录 `WARN`）、将 `/api/environment/access/:access_id/probe` 纳入 `MutatingUnitOfWork` 排除列表、更新 `pipeline_workspace` 走当前节点启用接入判定。
  5. **后端全量测试与门禁**：按 `.agents/skills/backend-architecture-governance/SKILL.md` 边界适配并补强单测、迁移/持久化测试及 HTTP/MCP/CLI 契约测试（覆盖多节点隔离、未绑定 `local` 认领、禁止他机启用/探测 `local`、`background_task` 节点认领、历史 `pipeline_run` 跨接入读日志、MCP 事务与只读过滤、CLI `--access` 与 `access activate`）。
  6. **检查入口**：`task proto`、`task check`、`go test -tags=unit -count=1 ./internal/application/... ./internal/model/... ./internal/common/... ./internal/queue/...`、`go test -count=1 ./cmd/... ./internal/... ./sql`。
  7. **风险**：确保 `web/src/gen/proto/` 产物由 `task proto` 干净生成并提交到工作区，为 `T03` 提供稳定类型基线。

## Handoff and reception / 交接与接收

- 分配与授权：登记于 `docs/plan/20261215-environment-multi-access.md` 与频道任务 `T2`（`0SHMCRZKM03R9`），分配编号 `A-T02-1`，执行者 `后端开发（0SHMEMYDR012P）`，授权依据 Conflua 频道 `0SHM41RT800EW` `messageSeq: 11`。
- 工作区、基线和前置版本：`d:/sourcecodes/mywork/pomelo-orbit`，前置 `T01`（`A-T01-1`）已在当前共享工作区审查验收（基线 `db8957a6` + `T01` 产物）。
- 回报位置与渠道：执行者在本任务文档 `Progress and submission` 写入接收、进展与证据，并在 Conflua 频道 `0SHM41RT800EW` 定向回报主责 `架构（0SHM44VBC0333）`。
- 接收记录：2026-12-15 16:23 由 `后端开发（0SHMEMYDR012P）` 接收分配 `A-T02-1`（前置 `T01` 已验收，频道任务 `T2` 已设为 `in_progress`），开始实施。

## Progress and submission / 进展与交付

- 进展与阻塞：实施与自验完成，提交主责验收（当前无阻塞）。
- 交付：
  1. **Proto 与代码生成**：更新 `proto/orbit/v1/environment/environment.proto`（`EnvironmentResp` 拆为本体 + `current_node_id`/`local_display`/`active_access_id`/`repeated EnvironmentAccessResp accesses`，新增 `EnvironmentLocalDisplayResp`、`EnvironmentSSHAccessResp`/`Req`、`EnvironmentAccessResp`、`EnvironmentAccessCreateReq`、`EnvironmentAccessUpdateReq`、`EnvironmentAccessActivateReq`、`EnvironmentAccessSSHCommandResp`）与 `proto/orbit/v1/project_initialization/project_initialization.proto`（`ProjectInitializationDefaults.local_node_id`、`ProjectInitializationStatusResp.environment` 复用 `EnvironmentResp`、`ProjectInitializationEnvironmentReq` 适配 `platform`/`workspace_root`/`access_name`/`ssh`）；运行 `task proto` 同步生成 `internal/gen/proto/**` 与 `web/src/gen/proto/**`。
  2. **HTTP 单数路由与 Handler**：更新 `internal/api/http/routes/environment.go`、`internal/api/http/handler/environment/{environment,environment_test,terminal_test}.go`、`internal/api/http/terminal/session.go`、`internal/api/http/handler/project_initialization/{initialization,initialization_test}.go`，落地 `GET/PUT /api/environment`、`POST /api/environment/access`、`PUT/DELETE /api/environment/access/:access_id`、`POST /api/environment/access/:access_id/activate`、`POST /api/environment/access/:access_id/ssh-command`、`POST /api/environment/access/:access_id/probe` 与终端路由。
  3. **MCP `core` 工具集**：更新 `internal/api/mcp/orbit/{types,scope,core_tools,cd_mapper,server}.go` 及全部测试（`scope_support_test,registry_test,project_scope_test,server_test,schema_test`）：`orbit_get_current_project` 的 `environment_ready` 严格反映当前节点已启用接入并输出 `current_node_id`/`active_access_id`；`orbit_get_project_environment`、`orbit_update_project_environment`、`orbit_probe_project_environment`（可选 `access_id`，`addExternalWriteTool` 事务外执行）及新增 `orbit_create_environment_access`、`orbit_update_environment_access`、`orbit_delete_environment_access`、`orbit_activate_environment_access`（`addWriteTool` 事务内执行、`ReadOnly` 严格过滤，脱敏不暴露私钥），同步 `orbitInstructions`。
  4. **CLI 命令**：更新 `internal/api/cli/{command,terminal,command_test}.go`：`cli env list` 输出当前节点启用接入为 SSH 的项目（JSON 含 `node_id`/`access_id`/`access_name`），`cli env exec`/`ssh`/`forward start` 增加可选 `--access <id|name>`，新增 `cli env access list --project CODE [--json]` 与 `cli env access activate --project CODE --access <id|name> [--json]`。
  5. **Bootstrap 组合根与 `cmd/server` / E2E**：更新 `internal/bootstrap/{app,http,worker,cli,pipeline_workspace,environment_display,http_transaction_test,environment_display_test}.go`、`cmd/server/main_test.go`、`internal/test/e2e/windows_ssh_e2e_test.go`：集中解析有效 `nodeId`（`cfg.Orbit.NodeId` 优先，缺省回退规范化 `os.Hostname()`，容器内未显式配置输出 `WARN`）并注入 `LocalDisplay`、`EnvironmentService`、`TargetResolver`、`TaskService`、`Worker`、`pipeline_workspace`；将 `/api/environment/access/:access_id/probe` 纳入 `MutatingUnitOfWork` 排除列表并补齐事务边界单测。
- 版本和证据：
  - 严格限定在 T02 可写范围，未触碰 `web/src/` 非生成源码（仅 `task proto` 生成 `web/src/gen/proto/**`）、`scripts/**`、`.agents/skills/**`、`docs/handbook/**`；工作区中原有 11 个无关暂存文件保持不动。
- 检查和验收：
  - `task proto`：PASS（exit 0，Go 与 TS 生成物干净更新）。
  - Go 静态检查（`task check` 的 Go 全部子项：`./bin/golangci-lint config verify`、`./bin/golangci-lint fmt --diff ./cmd/... ./internal/... ./sql`、`./bin/golangci-lint run ./cmd/... ./internal/... ./sql`）：PASS（`0 issues.`）。
  - `task check`（含 `web` 阶段）：在首步 `cd web && corepack pnpm typecheck` 因 `web/src/` 非生成前端源码尚未随新 TS Proto 改造而失败（属预期，交由 `T03` 适配后整条 `task check` 转绿）。
  - `go test -tags=unit -count=1 ./internal/application/... ./internal/model/... ./internal/common/... ./internal/queue/...`：PASS（全部通过）。
  - `go test -count=1 ./cmd/... ./internal/... ./sql`（含 `dialogue` 集成测试、HTTP/MCP/CLI 协议测试、Bootstrap、三库迁移/持久化测试与 E2E 编译）：PASS（全部通过，exit 0）。
  - `git diff --check`：PASS（exit 0）。
- 风险与未完成项（交接给 T03 / T04）：
  - `web/src/gen/proto/orbit/v1/environment/environment.ts` 与 `web/src/gen/proto/orbit/v1/project_initialization/project_initialization.ts` 已就绪，`T03` 可直接基于新类型改造前端 API、表单、环境页、初始化向导及单测，完成后全仓 `task check` 即可通过。
  - `T04` 可直接基于已定型的表结构、HTTP/MCP/CLI 契约与 `orbit.node_id` 规范同步脚本、项目 Skill 与活文档。
