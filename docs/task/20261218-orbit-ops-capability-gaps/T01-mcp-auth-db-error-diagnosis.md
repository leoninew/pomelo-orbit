# Task / 子任务 T01：mcp-auth-db-error-diagnosis

最后修改时间: 2026-12-18 16:54:00

## Review status / 审查状态

Accepted

## Parent and scope / 父任务与范围

- **总意图与权威总计划**：
  - 总意图：[20261218-orbit-ops-capability-gaps.md](../../intent/20261218-orbit-ops-capability-gaps.md)（`Accepted`）
  - 权威总计划：[20261218-orbit-ops-capability-gaps.md](../../plan/20261218-orbit-ops-capability-gaps.md)（任务 `T01`，方案修订 `r1`）
- **交付与验收**：
  - 交付物：MCP 鉴权路径数据库/存储不可用故障分类与安全提示透出、对应 Go 单测、排障手册补充；
  - 归属验收：`A01`、`A04`。
- **工作范围与直接依赖**：
  - 直接前置任务：无（基线 `develop` @ `d7d2fd2c`）。
  - 允许写入文件：
    - `internal/application/auth/usecase/service.go`
    - `internal/application/auth/usecase/mcp_access_token_test.go`、`internal/application/auth/usecase/service_integration_test.go`（按需补轻量单测）
    - `internal/api/mcp/orbit/server.go`
    - `internal/api/mcp/orbit/server_test.go`
    - `docs/handbook/operations/troubleshooting.md`
  - 共享/禁止边界：
    - **不要**修改 `internal/api/mcp/orbit/cd_ingress_tools.go`、`internal/api/cli/`、`internal/application/route/` 或 `sql/`；
    - 共享文档 `docs/handbook/reference/mcp.md` 暂不在本任务直接修改（由主责在集成阶段统一合入，或在交接交付里附需补充文案）。
- **技术方案与检查**：
  1. 核对 `internal/application/auth/usecase/service.go` 中 `AuthenticateMCPAccessToken` 及内部 `authenticateUser` 的持久化错误处理：
     - `repository.ErrNotFound`、空/过期令牌、禁用用户保持返回 `apperror.KindUnauthorized`；
     - 非 `ErrNotFound` 的数据库查询/连接/超时错误包装为 `apperror.Wrap(apperror.KindUnavailable, "Database is unavailable while authenticating MCP access token", err)`（确保经 `apperror.Classify` 归类为 `service_unavailable` 且绝不暴露底层 DSN/口令/原始驱动报错）。
  2. 更新 `internal/api/mcp/orbit/server.go` 的 `authenticationToolError(err)`：
     - `apperror.KindUnauthorized` 保持 `"unauthorized: MCP authentication is required before tools can be used"`；
     - `apperror.KindUnavailable` 使用 `apperror.Classify(err)` 返回 `"service_unavailable: " + classification.Message`；
     - 其他错误保持 `"internal_error: MCP authentication is unavailable"`。
  3. 核对 `AuthenticateMCPAccessToken` 的 HTTP / CLI 调用方行为，确保不破坏既有错误契约与测试。
  4. 补充轻量单测覆盖：① DB 连接失败/超时 -> `service_unavailable` 且断言输出不包含 DSN 口令或敏感子串；② 令牌错误/过期 -> `unauthorized`；③ 未知非 unavailable 内部错误 -> `internal_error`。
  5. 检查入口：`go test -count=1 ./internal/application/auth/... ./internal/api/mcp/...` 与 `task check`。
  6. 风险：不得把底层 `err.Error()` 直接拼进对外报错文案，防止数据库 DSN 密码或主机细节泄露给 MCP 客户端。

## Handoff and reception / 交接与接收

- 分配与授权：分配编号 `T01-a1`，执行者 `全栈开发`（`0SJKX1JGC03MJ`，`antigravity` / `gemini-4-hydrogen` / `high`），关联 Conflua 任务 `T10`（`0SJKVHEX4035Q`）；用户于频道 `0SJJ69S9803SQ` `messageSeq: 34` 授权实施。
- 工作区、基线和前置版本：`d:/sourcecodes/mywork/pomelo-orbit` / `develop` @ `d7d2fd2c` / 无前置任务。
- 回报位置与渠道：执行者在本文件「进展与交付」写入接收、进展与交付证据，并在 Conflua 频道 `0SJJ69S9803SQ` 回报主责 `架构`（`0SJJ6BZN4015B`）。
- 接收记录：`2026-12-18 16:54` 由 `全栈开发`（`0SJKX1JGC03MJ`）在基线 `develop` @ `d7d2fd2c` 接收 `T01-a1`（Conflua `T10` / `0SJKVHEX4035Q` 已置为 `in_progress`）。

## Progress and submission / 进展与交付

- 进展与阻塞：已完成全部编码、单测与排障手册补充，无阻塞。
- 交付：
  - `internal/application/auth/usecase/service.go`：`AuthenticateMCPAccessToken` 对非 `repository.ErrNotFound` 的令牌查询错误以及内部 `authenticateUser` 抛出的非 `KindUnauthorized` 错误（用户/角色/权限查询连接或超时失败）统一通过 `wrapMCPAuthUnavailableError` 包装为 `apperror.Wrap(apperror.KindUnavailable, "Database is unavailable while authenticating MCP access token", err)`；空白/缺失/过期令牌与禁用/不存在用户保持 `apperror.KindUnauthorized`。已核对 HTTP（`internal/api/http/security/authz.go` 对 `Authenticate` / `AuthenticateUser` 的 401/503 映射）与 CLI（`internal/bootstrap/cli.go` + `internal/api/cli/command.go` `failure()` 退出码映射）均无错误契约回归。
  - `internal/api/mcp/orbit/server.go`：`authenticationToolError` 显式区分 `apperror.KindUnauthorized`（`"unauthorized: MCP authentication is required before tools can be used"`）、`apperror.KindUnavailable`（经 `apperror.Classify(err)` 返回 `"service_unavailable: " + classification.Message`，不拼接底层 `err.Error()` 或 DSN/口令）与其余未知错误（`"internal_error: MCP authentication is unavailable"`）。
  - `internal/application/auth/usecase/mcp_access_token_test.go`、`internal/application/auth/usecase/service_integration_test.go`、`internal/api/mcp/orbit/server_test.go`：补充轻量单测与 SQLite 关库回归用例，覆盖令牌无效/过期（`unauthorized`）、DB 连接拒绝/超时失败（`service_unavailable`，断言不含 DSN 密码/主机/原始驱动错误）及未知内部错误（`internal_error`）。
  - `docs/handbook/operations/troubleshooting.md`：在「页面与身份」补充 `unauthorized`、`service_unavailable` 与 `internal_error` 的故障排查指引；共享文档 `docs/handbook/reference/mcp.md` 未修改，建议集成补充文案随本交付一并提交。
- 版本和证据：工作区 `d:/sourcecodes/mywork/pomelo-orbit`（基于 `develop` @ `d7d2fd2c` 未提交改动）；修改文件限于 `internal/application/auth/usecase/service.go`、`internal/application/auth/usecase/mcp_access_token_test.go`、`internal/application/auth/usecase/service_integration_test.go`、`internal/api/mcp/orbit/server.go`、`internal/api/mcp/orbit/server_test.go`、`docs/handbook/operations/troubleshooting.md` 及本任务文档。
- 检查和验收：
  - `go test -count=1 ./internal/application/auth/... ./internal/api/mcp/...`：通过（`auth/usecase` 1.236s，`api/mcp/orbit` 1.647s）。
  - `go test -tags=unit -count=1 ./internal/application/auth/... ./internal/api/mcp/...`：通过（`auth/usecase` 2.065s，`api/mcp/orbit` 1.889s）。
  - `go test -count=1 ./internal/application/auth/... ./internal/api/mcp/... ./internal/api/http/security/... ./internal/api/cli/...`：全部通过（`security` 0.287s，`cli` 1.553s）。
  - `task check`：通过（web `typecheck`/`lint`/`format` 与 `golangci-lint config verify` / `fmt --diff` / `run` 均 0 issues）。
- 风险与未完成项：共享文档 `docs/handbook/reference/mcp.md` 留待主责在集成收口时统一合入（可在「配置客户端」末段补充：`工具调用前校验 PAT 时，令牌无效或过期返回 unauthorized；本地进程访问实例数据库失败返回 service_unavailable（不暴露底层连接串，先排查数据库连通性与配置根目录，无需盲目轮换令牌）；其余异常返回 internal_error，详见[故障定位](../operations/troubleshooting.md)。`）。待 `架构` 审查 diff 后将 `T10` 置为 `done`。
