# Task / 子任务 T03：stage2-verification-and-docs

最后修改时间: 2026-12-24 21:11:30

## Review status / 审查状态

Accepted

## Scope and plan / 范围与方案

- 总意图与总计划：`docs/intent/20261224-http-mcp-console-and-ops.md`、`docs/plan/20261224-http-mcp-console-and-ops.md`（`rev2`，基线 `develop` @ `e0f131c3`），对应 Conflua 频道 `0SKMSKE8R05BC` 任务 **`T9`**（父任务 `T2`）。
- 交付目标与验收：同步阶段 2 相关手册，基于跨端真实 `git diff` 逐项审查并运行全量前后端质量门禁，沉淀阶段 2 验证报告 `docs/verification/20261224-http-mcp-console-and-ops.md`，完成验收标准 **`A01`–`A05`** 闭环。
- 可写范围与前置依赖：
  - 前置依赖：**`T01`（频道 `T7`）**、**`T02`（频道 `T8`）**。
  - 可写文件边界：
    - `docs/handbook/reference/mcp.md`
    - `docs/handbook/guides/access-tokens.md`
    - `docs/handbook/operations/troubleshooting.md`（同步 L27 长等待 SSE 心跳说明，移除阶段 1 “当前未发送 SSE 心跳”旧措辞）
    - `docs/handbook/concepts/core-model.md`（顺手修正 L46 “本地 MCP / CLI”旧措辞）
    - `docs/handbook/operations/secrets.md`（顺手修正 L8 “本地 MCP / CLI”旧措辞）
    - `docs/verification/20261224-http-mcp-console-and-ops.md`（验收阶段通过 `create_document.py verification` 生成）
    - 仅限审查发现范围内偏差时的定点修复
  - **严禁改动**：历史归档文档（`docs/archive/**`）与未授权的 Git 提交/服务启停操作。
- 实施步骤与检查入口：
  1. 更新 `docs/handbook/reference/mcp.md` 与 `docs/handbook/guides/access-tokens.md`：补充 Web「访问令牌」页「HTTP MCP 接入」弹窗入口、脱敏审计日志字段说明以及长等待工具反代 SSE 保活行为说明。
  2. 逐条对照 `A01`–`A05` 审查 `T01` 与 `T02` 的真实 `git diff`，确认 Proto 生成物同步、前端遵循 `frontend-ui-contracts` 与 12px 代码块规范、无日志泄密与并发写竞态。
  3. 运行全量前后端质量门禁：
     - `go test -count=1 ./cmd/... ./internal/... ./sql`
     - `task check`
     - `cd web && corepack pnpm lint:fix && corepack pnpm typecheck && corepack pnpm test`
     - `git diff --check`
     - `git status -sb`
  4. 生成并填写 `docs/verification/20261224-http-mcp-console-and-ops.md`，向用户汇报验收结论与归档建议。

## Delivery and evidence / 交付与验证证据

- 工作区与基线：`d:/sourcecodes/mywork/pomelo-orbit`，分支 `develop` @ `e0f131c3`。未触碰 `docs/archive/**`、数据库迁移及原未提交前端改动 `web/src/views/application/components/ApplicationNodeDetails.vue`；未执行 `git commit` 或服务启停。
- 实际变更与偏差：
  - 独立审查 `T01`（`T7`）与 `T02`（`T8`）跨端真实 `git diff` 与关键源码（含 `go-sdk@v1.7.0` `mcp/streamable.go`、`mcp/event.go`）：
    - `A01`–`A03` 一次通过；
    - 初审在 `A04` 发现 `internal/api/mcp/orbit/http.go` `(*sseKeepaliveResponseWriter).armKeepalive` 在 `w.closed` 检查前读取 `w.rw.Header()` 的并发生命周期缺陷，上报 `@开发` 后已修复并补齐确定性单测 `TestHTTPKeepaliveArmAfterCloseDoesNotTouchResponseWriter`，复核 diff 与全量测试通过。
  - 同步活文档（覆盖 `A05`）：
    - [mcp.md](../../handbook/reference/mcp.md)：补充 Web「访问令牌」页「HTTP MCP 接入」弹窗入口、统一脱敏审计日志字段（`transport`/`user_id`/`project_id`/`tool`/`duration_ms`/`outcome`/`code`）以及 25s SSE `: keepalive` 保活与 `NotifyProgress` 进度通知行为。
    - [access-tokens.md](../../handbook/guides/access-tokens.md)：补充「HTTP MCP 接入」弹窗查看启用状态与复制 `<YOUR_PAT>` 占位符配置说明。
    - [troubleshooting.md](../../handbook/operations/troubleshooting.md)：经主责授权同步 L27，移除阶段 1 “当前未发送 SSE 心跳”旧表述，对齐 25s SSE 保活、反代响应缓冲与总超时排查说明。
    - [core-model.md](../../handbook/concepts/core-model.md)（L46）与 [secrets.md](../../handbook/operations/secrets.md)（L8）：修正“本地 MCP / CLI”零星旧措辞。
  - 产出阶段 2 验证报告：[20261224-http-mcp-console-and-ops.md](../../verification/20261224-http-mcp-console-and-ops.md)（由 `create_document.py verification` 生成并完整填写）。
  - 偏差说明：无契约或范围偏差（`troubleshooting.md` 已由主责正式纳入本任务可写边界）。
- 检查结果（缺陷修复及文档全部更新后复跑）：
  - `go test -count=1 ./cmd/... ./internal/... ./sql`：通过（退出码 `0`，耗时 `23s`）。
  - `task check`：通过（退出码 `0`，耗时 `58s`；`web` typecheck/lint/format 与 `golangci-lint` 全 `0 issues`）。
  - `cd web && corepack pnpm lint:fix && corepack pnpm typecheck && corepack pnpm test`：通过（退出码 `0`，耗时 `21s`；132 files / 444 tests，且 `--silent=false` 核验零警告）。
  - `cd docs && corepack pnpm build`：通过（退出码 `0`，`build complete in 11.57s.`）。
  - 独立无上下文文档冷读核对（5 份手册）：5/5 全对，零前后矛盾与旧措辞残留。
  - `git diff --check` & `git status -sb`：通过（无格式错误与越界改动，`ApplicationNodeDetails.vue` 未触碰）。
  - `go test -race -count=1 ./internal/api/mcp/orbit/...`：未运行（本机 `go1.25.12 windows/amd64` `CGO_ENABLED=0`）。
- 风险与阻塞：无阻塞。本机 `CGO_ENABLED=0` 未跑 `-race` 与浏览器实机点验已如实记录于验证报告。频道任务 `T9` 保持 `in_progress` 待主责复核后收口。
