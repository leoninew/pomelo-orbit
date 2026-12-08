# Task / 子任务 T01：mcp-core-governance-and-cd-gaps

最后修改时间: 2026-12-08 09:35:00

## Review status / 审查状态

Accepted

## Parent and scope / 父任务与范围

- 总意图与权威总计划：`docs/intent/20261208-project-ai-assistant.md`、`docs/plan/20261208-project-ai-assistant.md`（`T01`，`rev-2`）。
- 交付与闭环目标：完成 MCP Core 架构治理与 CD 既有域缺口全量补齐，并适配现有 stdio 与 Web 对话，使本阶段**可独立审查、测试并提交**（对应验收 `A01`、`A02`、`A03`、`A05`）。
- 工作范围与直接依赖：
  - **直接前置**：无。
  - **可写范围**：
    - 新建 `internal/api/mcp/orbit/` 与 `internal/infrastructure/mcp/orbit/`
    - 删除 `internal/api/mcp/delivery/` 与 `internal/infrastructure/mcp/delivery/`
    - `internal/bootstrap/app.go`、`internal/bootstrap/http.go`（MCP 装配切换，注入 `ServiceCopyService`、`ServiceStatusCheck`）
    - `internal/application/dialogue/port/port.go` 与 `internal/application/dialogue/usecase/`（仅做适配新 `MCPClientFactory.Connect` 签名与新工具前缀的最小同步，确保现有 Web 对话完全可用）
    - `docs/handbook/reference/mcp.md`（同步治理后的工具契约与三级作用域说明）
  - **禁止修改**：不修改 `internal/application/pipeline_run/*`、`proto/*`、`sql/*`、`web/*`。
- 技术方案与检查：
  1. **Core 骨架、Toolset 与作用域治理**：
     - 拆清 `server.go`、`registry.go`（`Toolset` 枚举：`core`/`ci_config`/`ci_run`/`cd_config`/`cd_deploy`/`cd_ingress`；`SessionOptions{Toolsets, ReadOnly}`；`addReadTool`/`addWriteTool`/`addExternalWriteTool`）、`scope.go`、`types.go`。
     - `scope.go` 三级前提解耦：`currentProjectId`（项目成员级）、`requireReadyEnvironment`（环境就绪级）、`requireReadyGateway`（网关就绪级）；`orbit_select_project` 仅校验项目存在与成员身份，返回项目与环境/网关就绪摘要。
  2. **清理历史契约债**：
     - 移除 `writeResult` 伪 HTTP `request_summary` 与固定 `steps`；
     - 清理 `mapper.go` 重复赋值（如 `environmentOutput`）并拆出 `cd_mapper.go`；
     - 解除对 `applicationv1` / `servicev1` Proto 入参的依赖，改为原生 MCP Go input struct；
     - 统一 `orbit_*` 前缀（`runtime_*` → `orbit_runtime_*`、`verify_deployment` → `orbit_verify_deployment`）；
     - 收敛 `cd_component_tools.go`：移除与 `orbit_update_version_component_advanced` 重叠的 `resources` / `tmpfs` / `ulimits` 三个先读再写补丁工具。
  3. **补齐 CD 全部缺口工具**：
     - 应用与版本（`cd_application_tools.go`）：`orbit_update_application`、`orbit_preview_version`、`orbit_fork_version`、`orbit_unpublish_version`、`orbit_delete_version_component`。
     - 服务（`cd_service_tools.go`）：`orbit_list_services`（项目级）、`orbit_get_service`、`orbit_delete_service`、`orbit_copy_service`、`orbit_preview_service_status_check`、`orbit_confirm_service_status_check`。
     - 部署（`cd_deployment_tools.go`）：`orbit_list_deployments`、`orbit_cancel_deployment`。
     - 入口与路由（`cd_ingress_tools.go`）：`orbit_delete_route`、`orbit_upload_route_cert`、`orbit_enable_route_letsencrypt`、`orbit_enable_route_mkcert`、`orbit_disable_route_https`、`orbit_list_traefik_routes`、`orbit_get_traefik_route_config`。
  4. **闭环验证命令**：
     - 迁移并补齐 MCP 协议/事务/作用域/只读过滤/Toolset 裁剪单测，确认全仓无 `internal/api/mcp/delivery` 或 `internal/infrastructure/mcp/delivery` 残留引用；
     - 运行 `task check`、`go test -count=1 ./cmd/... ./internal/...`、`git diff --check`。

## Handoff and reception / 交接与接收

- 分配与授权：分配编号 `A-T01-01`，执行者 `开发（0SF9RXEKR00GE）`，授权依据 `0SF9EFPP001B2` `messageSeq: 11`/`12`，频道 Task `#2`（`0SF9MQ4N8021V`）。
- 工作区、基线和前置版本：`d:/sourcecodes/mywork/pomelo-orbit`，分支 `develop`，基线 `8574cfc9`（注意工作区存在他人未提交改动 `scripts/merge_orbit_databases.md` 与 `scripts/merge_orbit_databases.py`，严禁修改或清理）。
- 回报位置与渠道：写入本文档「进展与交付」并在频道 `0SF9EFPP001B2` 定向回报主责 `架构（0SF9EJJER0009）`。
- 接收记录：2026-12-08 开发已核对分配 `A-T01-01`、消息 `#13` 与 `develop@8574cfc9`，频道 Task `#2` 已转为 `in_progress`。

## Progress and submission / 进展与交付

- T01.5 接收记录：开发已按独立审查消息 `#26` 和指派消息 `#27` 接收频道 Task `#22`，开始整改证书校验、Schema、作用域与读写契约。

- 开发交付完成，提交独立测试与架构审查。交付位置为 `develop@8574cfc9` 工作树。
- `internal/api/mcp/orbit/` 与 `internal/infrastructure/mcp/orbit/` 替换旧包。默认会话注册 84 个工具（原 67 个，移除 3 个重复补丁工具，新增 20 个 CD 工具）。stdio 与 Web 对话使用同一注册器，按工具集和只读选项裁剪。
- 已更新 `internal/bootstrap/{app,http}.go`、Dialogue 端口与用例、MCP 手册，以及消息 `#18` 指定的技能参考。源码、手册和技能参考中的旧路径已清零；历史文档和本轮规划保留迁移记录。
- 内存协议测试验证 PAT、项目切换、环境/网关分级、注册过滤、跨项目复制与写结果。SQLite 集成测试验证组件集合的提交与回滚。
- `task check` 最终通过，Go lint 为 `0 issues`。首次检查发现的 3 处 ST1005 错误文案已修正。`go test -count=1 ./cmd/... ./internal/...` 通过，95 个包报告 `ok`。`git diff --check` 通过。
- 独立测试（`测试（0SF9RXFV401GX）`，`#11`）补强 7 个测试文件（覆盖 Toolset 裁剪/空切片/只读过滤、三级作用域、20 个新增 CD 工具与事务边界、`go test -race -count=10 -run TestActorAuthenticator` 通过），并发现有环境无网关项目下 `orbit_preview_service` / `orbit_deploy` 缺少 `join_traefik_network` 透传缺口。
- 主责验收（`架构（0SF9EJJER0009）`，`#14`）：审阅全部真实 diff，直接补齐 `orbit_preview_service`（`cd_service_tools.go`）与 `orbit_deploy`（`cd_deployment_tools.go`）的可选 `join_traefik_network` 透传及无网关显式 `false` 单测（`cd_contract_test.go`），独立复跑 `task check`（0 issues）、`go test -count=1 ./cmd/... ./internal/...`（95 包 ok）、`git diff --check` 全绿。**T01 验收通过，待用户审查与提交（闭环 1）。**

### T01.5 审查整改交付

- Task `#22` 完成消息 `#26` 的 4 项 P1 和 P2 整改。手动证书配对校验由 HTTP 和 MCP 共用的路由用例执行，证书不匹配的单测验证写入次数为零。协议测试覆盖证书透传、事务和响应保密。
- 工具输入通过 JSON 标签声明必填和可选字段。`tools/list` 协议测试核对顶层及嵌套对象的 `required`，并检查全部工具的字段描述。11 个服务查询、配置、预览与复制工具采用成员级作用域，服务状态预览和确认使用环境级作用域。
- 已补齐路由 ACME 能力、环境共享提示和版本组件制品名称。空应用更新及未知 Toolset 均返回明确错误，预留 CI Toolset 可创建空目录。部署写结果使用 `resource_ids.deployment_id` 和 `deployment.command_text`，等待读结果返回状态与超时标志。
- `task check` 通过，Go lint 为 `0 issues`。`go test -count=1 ./internal/api/mcp/orbit ./internal/application/route/usecase` 及带 `unit` 标签的证书不配对单测通过。`go test -count=1 ./cmd/... ./internal/...` 首轮仅 `forwardprocess` 的 `TestManagedForwardProcessLifecycleAndConcurrentStart` 在 Windows 文件重命名时报 `Access is denied`，该用例单独复跑通过，同一全量命令再次运行后 95 个包报告 `ok`。`git diff --check` 通过。
