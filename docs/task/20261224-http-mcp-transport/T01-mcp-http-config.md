# Task / 子任务 T01：mcp-http-config

最后修改时间: 2026-12-24 20:35:00

## Review status / 审查状态

Accepted

## Scope and plan / 范围与方案

- 总意图与总计划：`docs/intent/20261224-http-mcp-transport.md`、`docs/plan/20261224-http-mcp-transport.md`（`rev2`），对应 Conflua 频道 `0SKMSKE8R05BC` 任务 **`T3`**（父任务 `T1`）。
- 交付目标与验收：在集中 typed config 中新增 `mcp.stdio.enabled`（默认 `true`）、`mcp.http.enabled`（默认 `true`）与 `mcp.http.session_timeout`（默认 `30m`）配置、启动校验、示例文件与 `App.RunMCP` 关闭门禁，覆盖意图验收标准 **`A01`（配置与 stdio 开关部分）**。
- 可写范围与前置依赖：
  - 前置依赖：无（基线 `develop` @ `50150413`）。
  - 可写文件边界：
    - `internal/config/config.go`
    - `internal/config/config_test.go`、`internal/config/validation_test.go`、`internal/config/overrides_test.go`
    - `configs/config.yaml`
    - `.env.example`
    - `internal/bootstrap/app.go`（仅限 `RunMCP` 入口处增加 `mcp.stdio.enabled` 门禁）及 `internal/bootstrap/app_test.go`（或既有测试文件新增 `RunMCP` 禁用单测）
  - **严禁改动**：`internal/api/**`、`internal/bootstrap/http.go`、`web/**`（特别是工作区未提交的 `ApplicationNodeDetails.vue`）、数据库迁移及无关配置段。
- 实施步骤与检查入口：
  1. 在 `internal/config/config.go` 中扩展 `MCPConfig`，新增 `Stdio MCPStdioConfig`（`Enabled bool` tag `enabled`）与 `HTTP MCPHTTPConfig`（`Enabled bool` tag `enabled`、`SessionTimeout time.Duration` tag `session_timeout`），并在 `Config.Validate()` 校验 `c.MCP.HTTP.SessionTimeout > 0`（不合法返回明确错误）。
  2. 在 `configs/config.yaml` 的 `mcp:` 段补充：
     ```yaml
     mcp:
       access_token: ""
       stdio:
         enabled: true
       http:
         enabled: true
         session_timeout: 30m
     ```
  3. 在 `.env.example` 的 MCP 配置段落补充注释化的 `POMELO_ORBIT_MCP__STDIO__ENABLED=true`、`POMELO_ORBIT_MCP__HTTP__ENABLED=true` 与 `POMELO_ORBIT_MCP__HTTP__SESSION_TIMEOUT=30m` 说明（保持默认开启与各自用途说明清晰）。
  4. 在 `internal/bootstrap/app.go` 的 `RunMCP(ctx)` 最开头校验 `if !a.cfg.MCP.Stdio.Enabled { return errors.New("stdio MCP is disabled by mcp.stdio.enabled") }`，确保禁用时在校验挂载或打开数据库前即快速失败并退出。
  5. 补充配置与启动单测：默认值加载（`stdio.enabled == true`、`http.enabled == true`、`http.session_timeout == 30m`）、环境变量覆盖（设为 `false` / `15m`）、`overwrite.env` 覆盖加载、`session_timeout <= 0` 或非法 duration 被 `Validate()` / `Resolve()` 拒绝，以及 `App.RunMCP` 在 `MCP.Stdio.Enabled == false` 时立即返回错误且不打开数据库。
  6. 确认 `settings` 集成测试不受破坏（新字段不在 `secret_keys` 中且通过 `config.Fields()` 正常暴露）。
  7. 必跑检查：`go test -count=1 ./internal/config/... ./internal/application/settings/... ./internal/bootstrap/...`、`task check`。

## Delivery and evidence / 交付与验证证据

- 工作区与基线：`d:/sourcecodes/mywork/pomelo-orbit`，分支 `develop` @ `50150413`（保留工作区已有未提交的 `web/src/views/application/components/ApplicationNodeDetails.vue` 及并行 `T4` 的 `internal/api/mcp/orbit/http*.go`，未执行 `git commit`）。
- 实际变更与偏差：
  - [config.go](../../../internal/config/config.go)：在 `MCPConfig` 新增 `Stdio MCPStdioConfig`（`enabled`）与 `HTTP MCPHTTPConfig`（`enabled`、`session_timeout`）；在 `Config.Validate()` 新增 `c.MCP.HTTP.SessionTimeout <= 0` 校验（返回 `mcp.http.session_timeout must be positive`）。未改动 `settings.secret_keys` 与 `internal/config/fields.go`（自动发现 `mcp__stdio__enabled`、`mcp__http__enabled`、`mcp__http__session_timeout`）。
  - [config.yaml](../../../configs/config.yaml)：在 `mcp:` 段补充 `stdio.enabled: true`、`http.enabled: true`、`http.session_timeout: 30m`，未将新键列入 `settings.secret_keys`。
  - [.env.example](../../../.env.example)：在 MCP 段落补充注释化示例 `POMELO_ORBIT_MCP__STDIO__ENABLED=true`、`POMELO_ORBIT_MCP__HTTP__ENABLED=true`、`POMELO_ORBIT_MCP__HTTP__SESSION_TIMEOUT=30m` 及用途说明。
  - [app.go](../../../internal/bootstrap/app.go)：仅在 `App.RunMCP` 入口（挂载校验与打开 DB 之前）新增 `if !a.cfg.MCP.Stdio.Enabled { return errors.New("stdio MCP is disabled by mcp.stdio.enabled") }` 快速失败门禁（同步引入标准库 `errors`）。
  - [config_test.go](../../../internal/config/config_test.go)：更新 `defaultConfigContent` 与 `TestLoadDefaultConfigFile` 断言；新增 `TestLoadConfigMCPDefaultsAndEnvironmentOverrides`（直接读取仓库 `configs/config.yaml` 校验默认值、非敏感字段归属、`Fields()` 自动发现类型、环境变量覆盖及非法/`0s`/`-5m` duration 拒绝）。
  - [validation_test.go](../../../internal/config/validation_test.go)：更新 `validTestConfig()`；新增 `TestValidateMCPHTTPConfig`（覆盖 `enabled` 真/假下的正值、`0`、负值校验）。
  - [overrides_test.go](../../../internal/config/overrides_test.go)：新增 `TestOverwriteMCPOptionsAndInvalidSessionTimeout`（验证 `overwrite.env` 覆盖来源为 `override` 及 `Runtime.Resolve` 拒绝 `bad`/`0s`/`-1m`）。
  - [app_test.go](../../../internal/bootstrap/app_test.go)：新增 `TestRunMCPDisabledFailsBeforeOpeningDatabase`（使用非法 DB URL 验证 `Stdio.Enabled=false` 时在打开 DB 前即返回含 `mcp.stdio.enabled` 的错误）。
  - 偏差说明：无契约或范围偏差；未触碰 `internal/api/**`、`internal/bootstrap/http.go`、`web/**` 与数据库迁移。
- 检查结果：
  - `go test -count=1 ./internal/config/... ./internal/application/settings/... ./internal/bootstrap/...`：通过（`internal/config` 1.413s、`internal/application/settings/usecase` 1.164s、`internal/bootstrap` 5.226s）。
  - `./bin/golangci-lint run ./internal/config/... ./internal/application/settings/... ./internal/bootstrap/...`：通过（`0 issues.`）。
  - `task check`：`web` 的 `typecheck`/`lint`/`format`、`golangci-lint config verify`、`golangci-lint fmt --diff ./cmd/... ./internal/... ./sql` 均通过；`golangci-lint run ./cmd/... ./internal/... ./sql` 报 `0 issues.`，但因并行 `T4` 在制文件 `internal/api/mcp/orbit/http.go:251:3: declared and not used: reqHostPort` 发生 typecheck 错误退出码 `7`（`exit status 1`）。
  - `git diff --check`：通过（退出码 `0`）。
  - `git diff --stat -- internal/config internal/bootstrap configs/config.yaml .env.example`：8 files changed, 219 insertions(+), 4 deletions(-)。
- 风险与阻塞：
  - T01 本身无阻塞；待并行 `T4` 收敛 `internal/api/mcp/orbit/http.go` 后复跑全仓 `task check` 即可消除该外部 typecheck 阻塞。
  - 需注意 `internal/bootstrap/app.go` 仅改动 `RunMCP` 门禁，`T5` 后续对接 `NewHTTPServer` 时可无缝合并。
