# Task / 子任务 T02：backend-consumers-switch

最后修改时间: 2026-12-23 16:57:00

## Review status / 审查状态

Accepted

## Scope and plan / 范围与方案

- 总意图与总计划：`docs/intent/20261223-dns-token-decoupling.md`、`docs/plan/20261223-dns-token-decoupling.md`（`rev1`），对应 Conflua 频道 `0S9AKJ92KZZFR` 任务 **`T11`**（父任务 `T7`）。
- 交付目标与验收：完成 Gateway、Deployment、Route、项目初始化、项目移交、Bootstrap 与 MCP/CLI 全部消费方切换为使用项目级 DNS 凭据，并补齐后端全量单测，覆盖 **`A02`、`A03`、`A04`（后端部分）**。
- 可写范围与前置依赖：
  - 直接前置依赖：`T01`（频道 `T10`）。
  - 可写文件边界：
    - `proto/orbit/v1/gateway/gateway.proto`、`internal/gen/proto/orbit/v1/gateway/*`、`web/src/gen/proto/orbit/v1/gateway/*`
    - `internal/application/gateway/{dto,port,usecase}/*`、`internal/api/http/handler/gateway/*`
    - `internal/application/deployment/{port,usecase}/*`
    - `internal/application/route/{port,usecase}/*`
    - `internal/application/project_initialization/{port,usecase}/*`
    - `internal/application/project_handover/{dto,usecase}/*`
    - `internal/api/mcp/orbit/*`、`internal/api/cli/{dns.go,dns_test.go}`
    - `internal/bootstrap/{stores.go,http.go,cli.go,app.go,*_test.go}`
- 实施步骤与检查入口：
  1. 更新 `proto/orbit/v1/gateway/gateway.proto` 移除 `GatewayUpdateReq.dns_api_token`（`reserved 10;`），保留只读 `GatewayResp.has_dns_api_token`，运行 `task proto`。
  2. 改造 `gateway` 用例与 Handler：注入 `DNSConfigReader`，启用 `dns`/`http-dns` 时校验项目已配置 DNS Token；切回 `http` 或未启用绝不清空项目 DNS Token；响应只读填充 `HasDNSApiToken`。
  3. 改造 `deployment`：`enrichGatewayPlan(plan, dnsApiToken)` 显式接收从 `project_dns_config` 实时读取的 Token 并注入 `CF_DNS_API_TOKEN`（保持 `options_json` 零泄露与 `effective_plan_hash` 一致性），同步更新 `command.go`、`runtime_query.go`、`deployment_execution.go` 与单测。
  4. 改造 `route`：注入 `DNSConfigReader`，`DNS01Available` 与路由 DNS-01 校验改为检查项目级 DNS Token。
  5. 改造 `project_initialization`：在 `CreateGateway` 选 `dns`/`http-dns` 时，同事务先将初始/默认 Token 加密写入 `project_dns_config`，再调用 `gateways.CreateGateway`。
  6. 改造 `project_handover`：移交包新增 `dns` 节（加密 Token + 已启用域名白名单），移除 `GatewayDefinition.EncryptedDNSApiToken`；导入同事务先恢复项目 DNS 凭据与白名单再创建网关与路由。
  7. 更新 MCP（`orbit_update_gateway` 移除 `dns_api_token`、`orbit_get_gateway` 保留只读 `has_dns_api_token`、更新 DNS 工具描述）与 CLI 文案，更新 `bootstrap` 装配；必跑 `go test -count=1 ./cmd/... ./internal/... ./sql` 与 `task check`。

## Delivery and evidence / 交付与验证证据

- 工作区与基线：`d:/sourcecodes/mywork/pomelo-orbit`，分支 `develop` @ `5e5c55e5`（未提交，与 `T01` 同工作区连续交付）。
- 实际变更与偏差：
  - `proto/orbit/v1/gateway/gateway.proto` 移除 `GatewayUpdateReq.dns_api_token`（`reserved 10;`），保留只读 `GatewayResp.has_dns_api_token = 30`，经 `task proto` 重新生成 Go/TS 类型。
  - `gateway`：注入 `DNSConfigReader`，启用 `dns`/`http-dns` 时校验项目 DNS Token，切回 `http`/空配置绝不清空项目 DNS Token，`gatewayView` 只读填充 `HasDNSApiToken`，Handler `mapper.go` 移除 `DNSApiToken`。
  - `deployment`：注入 `DNSConfigReader`（worker 经 `deploymentExecutionStore` 嵌入 `repository.DNSConfigStore`），`enrichGatewayPlan(plan, dnsApiToken)` 实时从 `project_dns_config` 读取并注入 `CF_DNS_API_TOKEN`，保持 `options_json` 零泄露与 `effective_plan_hash` 一致；同步改造 `command.go`、`runtime_query.go`、`deployment_execution.go` 及全部测试夹具。
  - `route`：注入 `DNSConfigReader`，`DNS01Available` 与路由 DNS-01 校验改为检查项目 DNS Token；同步更新单测与集成测试夹具（含 `definition_integration_test.go` 与 `service_integration_test.go`）。
  - `project_initialization`：保留快捷输入/默认 Token 体验，在 `CreateGateway` 选择 `dns`/`http-dns` 时同事务先将 Token 写入 `project_dns_config` 再创建网关。
  - `project_handover`：新增顶层 `dns` 节（`provider`、`api_token`/`encrypted_api_token`、`enabled_zones`），移除 `GatewayDefinition.EncryptedDNSApiToken`；导出加密、导入解密后先清理/恢复项目 DNS 凭据与白名单再创建网关与路由。
  - `bootstrap/{stores,deployment_runtime,worker,http,cli}.go` 完成全链路装配；`internal/api/mcp/orbit/{cd_ingress_tools,cd_mapper}.go` 移除 `orbit_update_gateway` 的 `dns_api_token` 参数与旧 `DNSApiToken` 结构体字段赋值，并更新 DNS 工具描述为项目级 Cloudflare DNS API Token；更新 `mcp/orbit`、`bootstrap/cli_test.go` 等测试。
  - 偏差说明：无需求偏差；`internal/api/cli/dns.go` 现有帮助文案未引用网关 Token，无需额外改动。
- 检查结果：
  - `go test -count=1 ./cmd/... ./internal/... ./sql`：全部通过（exit 0，含 `gateway/usecase`、`deployment/usecase`、`route/usecase`、`project_initialization/usecase`、`project_handover/usecase`、`api/mcp/orbit`、`bootstrap`）。
  - `task check`（含 `golangci-lint run`: 0 issues）与 `git diff --check`：通过。
- 风险与阻塞：无；`T11` 保持 `in_progress`，待 `@产品` 审查 diff 后置 `done`。
