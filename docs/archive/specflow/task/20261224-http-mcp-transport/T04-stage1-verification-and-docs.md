# Task / 子任务 T04：stage1-verification-and-docs

最后修改时间: 2026-12-24 20:48:30

## Review status / 审查状态

Accepted

## Scope and plan / 范围与方案

- 总意图与总计划：`docs/intent/20261224-http-mcp-transport.md`、`docs/plan/20261224-http-mcp-transport.md`（`rev2`），对应 Conflua 频道 `0SKMSKE8R05BC` 任务 **`T6`**（父任务 `T1`）。
- 交付目标与验收：同步阶段 1 相关用户与运维手册，基于真实 `git diff` 逐项审查并运行后端全量质量门禁，产出阶段 1 验证报告 `docs/verification/20261224-http-mcp-transport.md`，完成验收标准 **`A01`–`A05`** 闭环。
- 可写范围与前置依赖：
  - 前置依赖：**`T03`（频道 `T5`）**（即 `T01`–`T03` 全部完成）。
  - 可写文件边界：
    - `docs/handbook/reference/mcp.md`
    - `docs/handbook/operations/configuration.md`
    - `docs/handbook/guides/access-tokens.md`
    - `docs/handbook/operations/troubleshooting.md`
    - `docs/README.md`
    - `docs/verification/20261224-http-mcp-transport.md`（验收阶段通过 `create_document.py verification` 生成）
    - 仅限审查发现范围内偏差时的定点修复
  - **严禁改动**：无关历史文档（`docs/archive/**`）、阶段 2 范围功能及未授权的 Git 提交/服务启停操作。
- 实施步骤与检查入口：
  1. 更新 `docs/handbook/reference/mcp.md`：移除“不提供 HTTP MCP URL”的旧表述，区分 **HTTP MCP（`/api/mcp`，Streamable HTTP，`mcp.http.enabled` 默认开启）** 与 **本地 stdio MCP（`pomelo-orbit mcp`，`mcp.stdio.enabled` 默认开启）** 两种接入方式；写明 PAT `Authorization: Bearer` 认证格式、HTTPS 暴露前提、`mcp.http.session_timeout` 空闲过期与服务端重启后需重连/重新 `orbit_select_project`、以及经过反代调用长等待工具时的 `timeout_seconds` 建议。
  2. 同步更新 `docs/handbook/operations/configuration.md`（补充 `mcp.http.*` 与 `mcp.stdio.enabled` 说明）、`docs/handbook/guides/access-tokens.md`（补充 PAT 现同时用于 HTTP MCP 与本地 stdio/CLI，及开放网络后的撤销与轮换提醒）、`docs/handbook/operations/troubleshooting.md`（补充 `/api/mcp` 404/401/403/503 与 `mcp.stdio.enabled: false` 排障）与 `docs/README.md`（如摘要需同步）。
  3. 逐条对照 `A01`–`A05` 审查 `T01`–`T03` 的真实 `git diff`，确认未混入无关变更、无硬编码秘密、无兼容层或日志泄露风险。
  4. 运行全量质量门禁：
     - `go test -count=1 ./cmd/... ./internal/... ./sql`
     - `task check`
     - `git diff --check`
     - `git status -sb`
  5. 生成并填写 `docs/verification/20261224-http-mcp-transport.md`，如实记录命令输出、验证证据、未运行项与剩余风险，等待用户确认归档及是否进入阶段 2（`20261224-http-mcp-console-and-ops`）。

## Delivery and evidence / 交付与验证证据

- 工作区与基线：`d:/sourcecodes/mywork/pomelo-orbit`，分支 `develop` @ `50150413`。未触碰 `web/**`（保留原未提交 `web/src/views/application/components/ApplicationNodeDetails.vue`）、`docs/archive/**`、数据库迁移及阶段 2 范围功能；未执行 `git commit` 或服务启停。
- 实际变更与偏差：
  - 独立审查了 `T01`（`T3`）、`T02`（`T4`）、`T03`（`T5`）真实 `git diff`、新增源码/测试及 `go-sdk@v1.7.0` 底层实现（`mcp/streamable.go`、`auth/auth.go`），对照 `A01`–`A04` 核验全部满足要求，未发现代码实质缺陷或测试缺口。
  - 同步活文档（覆盖 `A05`）：
    - [mcp.md](../../handbook/reference/mcp.md)：移除“不提供 HTTP MCP URL”旧表述，区分 HTTP MCP（`/api/mcp`，`mcp.http.enabled` 默认开启）与本地 stdio MCP（`pomelo-orbit mcp`，`mcp.stdio.enabled` 默认开启），补齐 Streamable HTTP + Bearer PAT 配置、HTTPS 前提、同机反代 `server.public_url` / `server.cors_allowed_origins` 守卫、`mcp.http.session_timeout` 与重启重选项目、长等待工具 `timeout_seconds` 建议，并保留 `#配置客户端` 供 `cli.md` 锚点引用。
    - [configuration.md](../../handbook/operations/configuration.md)：新增“MCP 传输配置”章节，列明 `mcp.http.enabled`、`mcp.http.session_timeout`、`mcp.stdio.enabled`、`mcp.access_token` 及反代关联项 `server.public_url`、`server.cors_allowed_origins` 的配置键、默认值、校验规则与重启生效说明。
    - [access-tokens.md](../../handbook/guides/access-tokens.md)：更新 PAT 适用范围（HTTP MCP `/api/mcp`、本地 stdio MCP、环境 CLI）、JWT/PAT 隔离、每次请求实时校验与跨用户会话隔离，以及开放网络后的 HTTPS、有效期与撤销建议。
    - [troubleshooting.md](../../handbook/operations/troubleshooting.md)：补充 HTTP MCP `/api/mcp` 的 `404`/`401`/`403`/`405`/`503` 与反代 `504`/断流排障表，以及 `mcp.stdio.enabled: false` 启动失败排障说明。
    - [README.md](../../README.md)：更新访问令牌摘要，同步 HTTP MCP 与本地 stdio MCP 双入口默认开启及 JWT 隔离说明。
  - 产出阶段 1 验证报告：[20261224-http-mcp-transport.md](../../verification/20261224-http-mcp-transport.md)（通过 `create_document.py verification` 生成后填写完整证据与结论）。
  - 偏差说明：无契约或范围偏差。
- 检查结果：
  - `go test -count=1 ./cmd/... ./internal/... ./sql`：通过（退出码 `0`，耗时 `36s`）。
  - `task check`：通过（退出码 `0`，耗时 `1m25s`；`web` typecheck/lint/format、`golangci-lint config verify`/`fmt --diff`/`run` 0 issues）。
  - `cd docs && corepack pnpm build`：通过（退出码 `0`，`build complete in 10.91s.`，无死链错误）。
  - 独立无上下文文档冷读测试（`research` 子代理）：7/7 典型配置与排障题全对，并采纳反馈修正 `OPTIONS` 预检说明、示例占位符与系统设置键。
  - `git diff --check`：通过（退出码 `0`）。
  - `git status -sb`：核对无越界修改，原未提交前端文件 `ApplicationNodeDetails.vue` 保持未改动。
  - `go test -race -count=1 ./internal/api/mcp/orbit/...`：未运行（本机 `go1.25.12 windows/amd64` `CGO_ENABLED=0`）。
- 风险与阻塞：无阻塞。本机 `CGO_ENABLED=0` 未运行 `-race`、`core-model.md`/`secrets.md` 零星旧措辞（越界未改）及阶段 2 SSE 保活均已如实记入验证报告。频道任务 `T6` 保持 `in_progress` 待主责确认后收口。
