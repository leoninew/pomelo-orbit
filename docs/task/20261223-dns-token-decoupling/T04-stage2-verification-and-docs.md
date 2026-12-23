# Task / 子任务 T04：stage2-verification-and-docs

最后修改时间: 2026-12-23 16:57:00

## Review status / 审查状态

Accepted

## Scope and plan / 范围与方案

- 总意图与总计划：`docs/intent/20261223-dns-token-decoupling.md`、`docs/plan/20261223-dns-token-decoupling.md`（`rev1`），对应 Conflua 频道 `0S9AKJ92KZZFR` 任务 **`T13`**（父任务 `T7`）。
- 交付目标与验收：由主责（`产品`）在 `T01`–`T03` 交付后审查真实 `git diff` 与三库迁移，同步更新活文档，独立执行全量质量门禁并沉淀 `docs/verification/20261223-dns-token-decoupling.md`，逐条核验 **`A01`–`A06`**。
- 可写范围与前置依赖：
  - 直接前置依赖：`T03`（频道 `T12`，且 `T10`、`T11` 已交付）。
  - 可写文件边界：`docs/handbook/guides/{dns,gateway,certificates}.md`、`docs/handbook/reference/{cli,mcp}.md`、`docs/README.md`、`docs/verification/20261223-dns-token-decoupling.md`（及审查中必要的小修补）。
- 实施步骤与检查入口：
  1. 逐项审查 `git diff`、三库 `000076` 迁移与回填、Fernet 加密与脱敏、Gateway/Deployment/Route/初始化/移交消费切换以及前端模态窗与列表页风格一致性。
  2. 更新活文档反映「DNS 拥有 Token、Gateway 消费 Token」的新归属语义。
  3. 独立运行 `task check`、`go test -count=1 ./cmd/... ./internal/... ./sql`、前端 `corepack pnpm test` 与 `git diff --check`。
  4. 创建并填写 `docs/verification/20261223-dns-token-decoupling.md`，更新频道任务状态并回报用户。

## Delivery and evidence / 交付与验证证据

- 工作区与基线：`d:/sourcecodes/mywork/pomelo-orbit`，分支 `develop` @ `5e5c55e5`。
- 实际变更与偏差：
  - 逐项审查 `T01`（`T10`）、`T02`（`T11`）、`T03`（`T12`）全部真实 `git diff` 与新增文件，确认 `000001`–`000075` 历史迁移零改动、无旧列双读兼容层、无明文 Token 泄露。
  - 主责顺手修补 3 处前端细节：`DNSTokenDialog.vue` 补充 `<AppDialog :busy="saving">`、`DNSDomainsPage.vue` 工具栏「API Token」按钮补充 `loading` 禁用态、新增 `dns.configureTokenNow` 文案键；并按用户在消息 `#31`–`#53` 的反馈精简网关卡片（更名「域名证书策略」、移除独立 Token 行、链接追加到「ACME 配置」值后，同步清理编辑弹窗内展示块）、优化 `DNSTokenDialog.vue`（移除顶部状态框与底部清空区域、`GET /api/dns/config` 补充向项目成员回传 `api_token` 且日志脱敏、弹窗回填已有值默认掩码可显隐并支持删空保存即清空），以及补充 Cloudflare `modified_on` 并在 `DNSDomainsPage.vue` 中移除 `Zone ID` 列、新增「更新时间」列（最终五列：`域名 / 状态 / 启用状态 / 更新时间 / 操作`）。
  - 同步更新活文档：`docs/handbook/guides/dns.md`、`docs/handbook/guides/gateway.md`、`docs/handbook/guides/certificates.md`、`docs/handbook/reference/cli.md`、`docs/handbook/reference/mcp.md`、`docs/README.md`。
  - 创建并完成验收报告：`docs/verification/20261223-dns-token-decoupling.md`。
- 检查结果（最终代码树独立实跑）：
  - `cd web && corepack pnpm lint:fix && corepack pnpm format:fix && corepack pnpm typecheck && corepack pnpm test`：通过（exit 0，`130 passed (130)` / `436 passed (436)`，零警告）
  - `task check`：通过（exit 0，`0 issues.`）
  - `go test -count=1 ./cmd/... ./internal/... ./sql`：通过（exit 0，全部 Go 包通过）
  - `git diff --check`：通过（exit 0）
- 风险与阻塞：无阻塞项；浏览器视觉与真实 Cloudflare/Traefik 联调及 MySQL/PostgreSQL 实库迁移未在本地启动运行，已在验证报告中如实记录。
