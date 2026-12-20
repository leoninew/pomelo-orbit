# Task T01: `mcp` 后端熵减与安全加固

- **状态**: Accepted
- **负责人**: `@后端开发` (`0SJ0T53Y8010Y`)
- **Conflua 任务 ID**: `0SJ8RJZMR0218`
- **分配编号**: `T01-r1-20261217-1457`
- **计划参考**: [20261217-mcp-ui-entropy.md](../../plan/20261217-mcp-ui-entropy.md)

## 写文件范围（严格边界，禁止触碰 `web/`、`sql/`、`proto/`）
- `internal/api/mcp/orbit/**`
- `internal/infrastructure/mcp/orbit/{client.go,client_test.go}`
- 本任务文档回填：`docs/task/20261217-mcp-ui-entropy/T01-backend-mcp-entropy.md`

## 明确禁止修改
- `web/`、`sql/`、`proto/`、`internal/bootstrap/`、`internal/application/`、`docs/intent/`、`docs/plan/`、`docs/verification/`
- 不要新开 git 分支，不要 `git commit` 或 `git push`
- 保持 6 个 toolset、`ReadOnly` 隔离、`orbit_select_project` 为 `addReadTool`、`requireReadyEnvironment` 仅检环境存在、`ActorAuthenticator` 仅在 `tools/call` 运行且钉住会话身份、扁平 JSON Schema 与 `infrastructure/mcp/orbit` 不反向依赖 `api/mcp/orbit`

## 实施清单（A01–A03）
1. **A01 — 4 项 P0 加固**：
   - `cd_mapper.go` & `cd_runtime_tools.go`：`deploymentOutput` 脱敏 `options_json`（解析 `deploymentdto.DeployOptionsJSON` 清空 `GatewayConfig.DNSApiToken` 后重序列化，解析失败不透出原文）；`orbit_verify_deployment`（`detail=true`）将 `evidence["deployment"]` 映射为脱敏 `deploymentOutput`，并脱敏 `evidence` 中的 `CF_DNS_API_TOKEN`。
   - `registry.go`：`registerTool` 外层（`addWriteTool` 事务之外）加 `defer recover()` 记录工具名与堆栈并返回 `toolError(apperror.New(apperror.KindInternal, "Internal server error."))`。
   - `cd_service_tools.go` & `scope.go`：`orbit_copy_service` 开头校验 `c.isScopeFixed()`，若固定则返回 `apperror.NewWithCode(apperror.KindForbidden, codeProjectScopeFixed, "Project scope cannot be changed for this MCP connection")`。
   - `ci_config_tools.go`：将 `orbit_create_repository` 与 `orbit_update_repository` 从 `addWriteTool` 切至 `addExternalWriteTool`（保留 `orbit_delete_repository` 为 `addWriteTool`）。
2. **A02 — 溢出、并发、分页、客户端与契约收口**：
   - `cd_deployment_tools.go`：`orbit_wait_deployment` 的 `TimeoutSeconds` 改 `*int32` 并注明 `1..1800`（默认 300）。
   - `server.go` & `scope.go` & tools：`NewServer` trim 固定 `deps.ActorUserId`，新增线程安全 `c.actorUserId()` 统一读取。
   - `cd_application_tools.go`：`orbit_list_applications` 补可选 `page`/`per_page`/`search` 并返回 `page`/`per_page`/`total`；消除 `(*initial)["id"].(string)` 非安全类型断言。
   - `infrastructure/mcp/orbit/client.go`：`Connect` 校 `server == nil`；`CallTool` 将空/空白/`"null"` 规范化为 `map[string]any{}` 并校 `result == nil`；`Close()` 补 nil 守卫；`ListTools` 沿 `NextCursor` 分页读全工具。
   - `cd_mapper.go` / `cd_ingress_tools.go` / `types.go`：`gatewayOutput` 补充 `rest_ready_timeout_seconds`、`acme_profile`、`acme_email`、`has_dns_api_token`（严禁返回原始 `dns_api_token`）；`orbit_update_route` 补空更新校验；`types.go` 补 `ServiceCopyService`/`ServiceStatusCheck` 编译期断言；清 `cd_mapper.go` 冗余 `int(...)` 强转。
3. **A03 — 单测补齐**：
   - 补齐 `deploymentOutput`/`orbit_verify_deployment` 脱敏、`registerTool` panic 恢复（含 `addWriteTool` 回滚）、`orbit_copy_service` `ScopeFixed` 拒绝、`orbit_create/update_repository` 非事务、`orbit_wait_deployment` & `cd_runtime_tools`、`orbit_list_applications` 分页、`orbit_update_route` 空更新、`gatewayOutput` 回读与 `infrastructure/mcp/orbit/client_test.go`。

## 必跑自验命令
1. `go test -count=1 ./internal/api/mcp/orbit/... ./internal/infrastructure/mcp/orbit/... ./internal/application/dialogue/...`
2. `./bin/golangci-lint run ./internal/api/mcp/orbit/... ./internal/infrastructure/mcp/orbit/...`
3. `go build ./cmd/... ./internal/... ./sql`
4. `git diff --check`

## 交付回填区
### 接收记录
- 接收时间：2026-12-17
- 承接人：`@后端开发` (`0SJ0T53Y8010Y`)
- 分配编号：`T01-r1-20261217-1457` / 频道任务 `0SJ8RJZMR0218`
- 核对基线：`D:/SourceCodes/mywork/pomelo-orbit`，分支 `develop` @ `81765735`（不新开分支，不提交/推送）
- 计划状态：已将频道任务置为 `in_progress`，按 `A01`–`A03` 实施并跑全 4 项必跑自验命令。

### 交付记录与实跑证据
- **交付时间**：2026-12-17
- **改动清单**：
  - **A01 — 4 项 P0 安全/崩溃/越权/事务边界加固**：
    - `internal/api/mcp/orbit/cd_mapper.go`：`deploymentOutput` 经 `sanitizeDeploymentOptionsJSON` 解析 `deploymentdto.DeployOptionsJSON`，清空 `GatewayConfig.DNSApiToken` 后重序列化，解析失败返回空字符串不透出原文。
    - `internal/api/mcp/orbit/cd_runtime_tools.go`：`orbit_verify_deployment`（`detail=true`）经 `sanitizeVerificationEvidence` 将 `evidence["deployment"]`（值或指针）转为脱敏 `deploymentOutput`，并对 `evidence` 中基础标量直接放行、其余具名结构体/类型化切片通过 `json.Marshal`→`json.Unmarshal` 后递归脱敏 `CF_DNS_API_TOKEN`/`dns_api_token`/`DNSApiToken` 及 `{key, value}` 键值项（保留 `detail=false` 摘要结构）。
    - `internal/api/mcp/orbit/registry.go`：`registerTool` 外层（位于 `addWriteTool` 事务之外确保先回滚）新增 `defer recover()`，经 `slog.Default().Error` 记录工具名、panic 值与堆栈，对外返回 `toolError(apperror.New(apperror.KindInternal, "Internal server error."))`。
    - `internal/api/mcp/orbit/scope.go` & `cd_service_tools.go`：新增 `c.isScopeFixed()`，在 `orbit_copy_service` 开头拦截固定域调用并返回 `apperror.NewWithCode(apperror.KindForbidden, codeProjectScopeFixed, "Project scope cannot be changed for this MCP connection")`。
    - `internal/api/mcp/orbit/ci_config_tools.go`：将 `orbit_create_repository`、`orbit_update_repository` 从 `addWriteTool` 切至 `addExternalWriteTool`（保留 `orbit_delete_repository` 为 `addWriteTool`）。
  - **A02 — 溢出、并发同步、分页、客户端防御与契约收口**：
    - `internal/api/mcp/orbit/cd_deployment_tools.go`：`orbit_wait_deployment` `TimeoutSeconds` 改为 `*int32` 并在描述中注明 `1 to 1800`（默认 300）。
    - `internal/api/mcp/orbit/server.go`、`scope.go` 及全部 tool 文件：`NewServer` trim 固定 `deps.ActorUserId`，新增线程安全 `c.actorUserId()` 替换全部直接读取 `c.deps.ActorUserId`。
    - `internal/api/mcp/orbit/cd_application_tools.go`：`orbit_list_applications` 补齐可选 `page`/`per_page`/`search` 并返回 `page`/`per_page`/`total`；`orbit_create_application` 消除 `(*initial)["id"].(string)` 非安全类型断言。
    - `internal/infrastructure/mcp/orbit/client.go`：`Connect` 校 `server == nil`；`CallTool` 规范化空/空白/`"null"` 参数为 `{}` 并校 `result == nil`；`Close()` 补 nil 守卫；`ListTools` 沿 `NextCursor` 分页读全全部工具。
    - `internal/api/mcp/orbit/cd_mapper.go`、`cd_ingress_tools.go`、`types.go`：`gatewayOutput` 补充安全回读字段 `rest_ready_timeout_seconds`/`acme_profile`/`acme_email`/`has_dns_api_token`（不返回原始 `dns_api_token`）并清理两处冗余 `int(...)` 强转；`orbit_update_route` 补空更新校验；`types.go` 补 `ServiceCopyService` / `ServiceStatusCheck` 编译期断言。
  - **A03 — 单测补齐**：
    - 新增 `internal/api/mcp/orbit/cd_runtime_tools_test.go`（`deploymentOutput` 与 `orbit_verify_deployment` 脱敏、`cd_runtime_tools` 全工具与 `cd_deployment_tools`/`orbit_wait_deployment` 契约）。
    - 扩展 `transaction_test.go`（读写工具 panic 恢复与事务回滚）、`cd_service_tools_test.go`（`ScopeFixed` 拦截 `orbit_copy_service`）、`ci_config_tools_test.go`（`create/update_repository` 非事务、`delete_repository` 事务）、`cd_contract_test.go`（`orbit_list_applications` 分页与 `orbit_create_application` 初始版本）、`cd_ingress_contract_test.go`（`orbit_update_route` 空更新拒绝）、`project_scope_test.go`（`gatewayOutput` 安全回读）与 `internal/infrastructure/mcp/orbit/client_test.go`（nil server/Close、空/`null` 参数、`isError=true`、`NextCursor` 分页）。
- **必跑自验实跑结果**：
  1. `go test -count=1 ./internal/api/mcp/orbit/... ./internal/infrastructure/mcp/orbit/... ./internal/application/dialogue/...`：exit 0（3/3 测试包全绿）。
  2. `./bin/golangci-lint run ./internal/api/mcp/orbit/... ./internal/infrastructure/mcp/orbit/...`：exit 0，`0 issues.`。
  3. `go build ./cmd/... ./internal/... ./sql`：exit 0。
  4. `git diff --check` & `gofmt -l`：exit 0，无格式或空白告警。
- **任务状态**：频道任务 `0SJ8RJZMR0218` 保持 `in_progress`，已向 `@产品` 定向回报等待验收。
