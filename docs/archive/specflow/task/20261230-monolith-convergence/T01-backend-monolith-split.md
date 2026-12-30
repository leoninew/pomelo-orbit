# Task / 子任务 T01：backend-monolith-split

最后修改时间: 2026-12-30 15:28:30

## Review status / 审查状态

Accepted

## Scope and plan / 范围与方案

- 总意图与总计划：`docs/intent/20261230-monolith-convergence.md`、`docs/plan/20261230-monolith-convergence.md`（Rev 1，父任务 `T13`，本任务 `T20`）
- 交付目标与验收：严格按 Phase 1 纯结构拆解铁律，将后端剩余 6 个 `>500` 行生产 Go 文件全部拆至 `≤350` 行，全仓无 `>500` 行生产 Go 文件，零业务逻辑与测试文件修改，覆盖 `A01`。
- 可写范围与前置依赖：
  - 可写范围：仅限以下 5 个包目录内非测试 `.go` 文件：
    - `internal/api/mcp/orbit/`（`http.go` 577 行、`cd_ingress_tools.go` 520 行）
    - `internal/application/service/usecase/`（`service.go` 559 行）
    - `internal/repository/impl/sqlc/environment/`（`repository.go` 549 行）
    - `internal/application/application/usecase/`（`version_component.go` 546 行）
    - `internal/api/cli/`（`dns.go` 539 行）
    严禁改动任何 `*_test.go`、`sql/**`、`proto/**`、`web/**` 或包外生产文件。
  - 前置依赖：Wave S3（`T10`）完成并合入基线。
- 实施步骤与检查入口：
  1. 核对 5 个目标文件在 Wave S3 后的实际行数，按自然职责边界拆分至同包新文件（每文件 `≤350` 行），确保全部导出与非导出顶层声明逐字等价。
  2. 记录拆解前后精确文件清单与行数对比，若有发现的代码异味仅记入观察项，不在本任务顺手修改。
  3. 检查命令：`./bin/golangci-lint fmt ./internal/api/mcp/orbit/... ./internal/application/service/usecase/... ./internal/application/application/usecase/... ./internal/api/cli/... && ./bin/golangci-lint run ./internal/api/mcp/orbit/... ./internal/application/service/usecase/... ./internal/application/application/usecase/... ./internal/api/cli/... && go test -count=1 ./internal/api/mcp/orbit/... ./internal/application/service/usecase/... ./internal/application/application/usecase/... ./internal/api/cli/...`。

## Delivery and evidence / 交付与验证证据

- 工作区与基线：`d:/sourcecodes/mywork/pomelo-orbit`，基线 `develop` 分支 `d4229804`。
- 实际变更与偏差（全部同包纯结构拆分，零业务逻辑/文案/签名/测试文件改动，拆分后全部文件 `≤350` 行）：
  1. `internal/api/mcp/orbit/http.go`（577 行）→
     - `internal/api/mcp/orbit/http.go`（210 行：Streamable HTTP 处理器装配与 PAT 鉴权）
     - `internal/api/mcp/orbit/http_origin_guard.go`（213 行：Host/Origin 校验与地址规范化）
     - `internal/api/mcp/orbit/http_keepalive.go`（168 行：SSE keepalive ResponseWriter）
  2. `internal/api/mcp/orbit/cd_ingress_tools.go`（520 行）→
     - `internal/api/mcp/orbit/cd_ingress_tools.go`（274 行：Route MCP 工具注册与输出辅助）
     - `internal/api/mcp/orbit/cd_gateway_tools.go`（79 行：Gateway MCP 工具注册）
     - `internal/api/mcp/orbit/cd_dns_tools.go`（181 行：DNS MCP 工具注册与输出辅助）
  3. `internal/application/service/usecase/service.go`（559 行）→
     - `internal/application/service/usecase/service.go`（330 行：Service 生命周期与 CRUD 用例）
     - `internal/application/service/usecase/service_view.go`（241 行：视图组装、规范化与只读加载辅助）
  4. `internal/repository/impl/sqlc/environment/repository.go`（549 行）→
     - `internal/repository/impl/sqlc/environment/repository.go`（268 行：Environment / NodeAccess 持久化与行映射辅助）
     - `internal/repository/impl/sqlc/environment/access.go`（295 行：EnvironmentAccess 查询、批量查询与探活/主机指纹写入）
  5. `internal/application/application/usecase/version_component.go`（546 行）→
     - `internal/application/application/usecase/version_component.go`（303 行：VersionComponent CRUD 与分组更新）
     - `internal/application/application/usecase/version_component_binding.go`（255 行：制品/仓库镜像绑定解析与克隆辅助）
  6. `internal/api/cli/dns.go`（539 行）→
     - `internal/api/cli/dns.go`（255 行：`dns` 根命令及 `config` / `domains` / `zones` 子命令）
     - `internal/api/cli/dns_records.go`（294 行：`records` 子命令与 DNS CLI 格式化/打开辅助）
  - 偏差：无。
- Phase 2 观察项（本轮原样保留，未改动）：
  - `internal/api/mcp/orbit/cd_dns_tools.go`：`orbit_list_dns_records` 拆分 `input.Type` 时未过滤空段（例如 `"A,,CNAME"` 会向 `ListRecords` 传入空字符串），与 `internal/api/cli/dns_records.go` 中 `parseRecordTypes` 行为略有差异；
  - `internal/application/application/usecase/version_component.go`：`UpdateVersionComponentBasic` 与 `updateVersionComponentGroup` 存在相似的加载/索引/改名重绑依赖/校验骨架；`componentHealthcheckFromInput` 恒返回 `nil` error；
  - `internal/repository/impl/sqlc/environment/access.go`：`RecordAccessProbe` 与 `RecordAccessHostKey` 直接包装原始数据库错误，未经过 `sqlcommon.TranslateError`。
- 检查结果：
  - `./bin/golangci-lint fmt ./internal/api/mcp/orbit/... ./internal/application/service/usecase/... ./internal/repository/impl/sqlc/environment/... ./internal/application/application/usecase/... ./internal/api/cli/... && ./bin/golangci-lint run ...`：通过（`0 issues.`）；
  - `go test -count=1 ./internal/api/mcp/orbit/... ./internal/application/service/usecase/... ./internal/repository/impl/sqlc/environment/... ./internal/application/application/usecase/... ./internal/api/cli/...`：全部 5 包通过（`orbit 2.903s`、`service/usecase 1.152s`、`sqlc/environment 1.443s`、`application/usecase 0.957s`、`cli 2.874s`）；
  - 全仓静态行数复扫（`cmd/` + `internal/` 非测试、非 `gen/` 生产 `.go` 文件 `>500` 行）：`COUNT=0`。
- 风险与阻塞：无。
