# Verification / 验证：20261218-orbit-ops-capability-gaps

最后修改时间: 2026-12-18 17:30:00

## Review status / 审查状态

Accepted

## Scope and integration / 范围与集成

- **意图与计划对齐**：完整覆盖 [20261218-orbit-ops-capability-gaps.md](../intent/20261218-orbit-ops-capability-gaps.md)（`Accepted`）与 [20261218-orbit-ops-capability-gaps.md](../plan/20261218-orbit-ops-capability-gaps.md)（`Accepted`、`r1`）确认的全部三项运维能力补强（T01 / T02 / T03），严格排除 Compose 宿主机网络/特权能力、EasyTier 管控、宿主机 `systemd` 编排与通用 Traefik 中间件 DSL；未修改任何已执行迁移（`000001`–`000069`），未引入兼容层，未启停开发服务器，未执行 `git commit` / `git push`。
- **实际差异位置**：仓库 `d:/sourcecodes/mywork/pomelo-orbit`（分支 `develop`，基线 `d7d2fd2ca55fcd584125df87579b1798829aeb08`，未提交工作区变更）。
- **各子任务有效交付与审查核对**（均由执行者 `全栈开发` / `0SJKX1JGC03MJ` 按同仓串行策略交付，主责 `架构` / `0SJJ6BZN4015B` 逐项审查实际 diff 并独立复跑单测验收）：
  - **T01（`T01-a1` / Conflua `T10` `done`）**：[T01-mcp-auth-db-error-diagnosis.md](../task/20261218-orbit-ops-capability-gaps/T01-mcp-auth-db-error-diagnosis.md) — `internal/application/auth/usecase/service.go` 统一将 `AuthenticateMCPAccessToken` 及其内部 `authenticateUser` 的非 `ErrNotFound`/非 `KindUnauthorized` 存储错误包装为 `apperror.KindUnavailable`；`internal/api/mcp/orbit/server.go` 显式区分 `unauthorized`、`service_unavailable`（经 `apperror.Classify` 脱敏输出，绝不泄露 DSN/口令）与 `internal_error`；补齐单元测试、SQLite 关库测试与 `docs/handbook/operations/troubleshooting.md`。
  - **T02（`T02-a1` / Conflua `T11` `done`）**：[T02-cli-dns-commands.md](../task/20261218-orbit-ops-capability-gaps/T02-cli-dns-commands.md) — `internal/api/cli/{command.go,dns.go}` 新增 `pomelo-orbit cli dns`（`zones`、`records list|create|update|delete`，支持精确 `--project`、多 `--type` 与 `--json`），`internal/bootstrap/cli.go` 直接复用 `dnssvc.New(stores.project, stores.gateway, cloudflare.New())` 与 `cliProjectResolver`，零重复实现 Cloudflare 客户端、不启动 WebAPI/Worker/迁移；补齐 `dns_test.go`、`bootstrap/cli_test.go` 及 `docs/handbook/reference/cli.md`、`docs/handbook/guides/dns.md`。
  - **T03（`T03-a1` / Conflua `T12` `done`）**：[T03-route-strip-prefix.md](../task/20261218-orbit-ops-capability-gaps/T03-route-strip-prefix.md) — 新增三库迁移 `000070_route_strip_prefix.{up,down}.sql`（SQLite `INTEGER`、MySQL `TINYINT(1)`、PostgreSQL `BOOLEAN`）并执行 `task sqlc`、`task proto`；在 `internal/model/route.go`、`internal/repository/impl/sqlc/route/`、`internal/application/route/` 实现仅 HTTP 且 `path_prefix != "/"` 允许 `strip_prefix` 的强校验、基线指纹与预览标记；在 `internal/infrastructure/external/traefik/{route.go,publication.go}` 与 `status_check.go` 实现条件生成 `stripPrefix` 中间件（未启用时 YAML 零变化）、`@file` 剥离归一化与按需 `/api/http/middlewares` 一致性/漂移比对；打通 HTTP、MCP（仅改 Route 工具）与前端 `RouteFormDialog.vue` / `RouteDetail.vue` / `RoutePage.vue` / 中英文文案及 `docs/handbook/guides/routes.md`。
  - **共享文档合入（主责 `架构`）**：已完成 `docs/handbook/reference/mcp.md` 合并更新（补充 PAT 鉴权 `unauthorized` / `service_unavailable` / `internal_error` 说明、`orbit_create_route` / `orbit_update_route` 的 `strip_prefix` 规则与 `orbit_check_route_status` 中间件校验说明）。

## Acceptance results / 验收结果

| 验收 ID | 结果 | 证据或未满足原因 |
| --- | --- | --- |
| A01 | 通过 | `internal/application/auth/usecase/service.go` + `internal/api/mcp/orbit/server.go` 区分 `KindUnavailable`（`service_unavailable`）与 `KindUnauthorized`（`unauthorized`）及其他 `internal_error`；`TestAuthenticateMCPAccessTokenErrorClassification`、`TestMCPAccessTokenLifecycle`（真实 SQLite 关库）与 `TestActorAuthenticationErrorClassificationAndRedaction` 验证连接拒绝/超时返回 `service_unavailable` 且不含 DSN 口令/主机/原始驱动报错。 |
| A02 | 通过 | 三库新迁移 `000070_route_strip_prefix.{up,down}.sql`、`TestRouteStripPrefixMigrationUpAndDown`、`route/usecase/validation_test.go`（校验仅 HTTP 非 `/` 允许，TCP 或 `/` 拒绝含更新切换场景）、`traefik/route_test.go`（启用生成 `http.middlewares.<name>-strip-prefix`，未启用零扰动）、`route/usecase/status_check_test.go`（一致与漂移识别、无中间件不额外查询）、`handler/route/route_test.go`、`mcp/orbit/route_tools_test.go`、`web/src/components/route/routeForm.test.ts` 与 `web/src/api/route/route.test.ts` 全部通过。 |
| A03 | 通过 | `internal/api/cli/dns.go` + `internal/bootstrap/cli.go` 实现 `pomelo-orbit cli dns zones` 与 `records list|create|update|delete`（`--project`、`--json`、多 `--type`、退出码映射），直接复用 `dnssvc.Service`；`TestDNSZonesAndRecordsCommands`、`TestDNSCommandValidationAndFailureMapping`、`TestCLIProjectResolver` 与 `TestOpenCLIWiresDNSAndProjectResolver` 全部通过。 |
| A04 | 通过 | 主责独立运行全量质量门禁：`task check`（0 issues）、`go test -count=1 ./cmd/... ./internal/... ./sql`（全绿）、`web/` `corepack pnpm test`（169 files / 546 tests 全绿）、`git diff --check`（无告警）；活文档 `troubleshooting.md`、`cli.md`、`dns.md`、`routes.md`、`mcp.md` 同步更新完毕。 |

## Check results / 检查结果

| 命令或检查 | 实际结果或未运行原因 |
| --- | --- |
| `task check`（仓库根） | 通过（`1m19s`）：`web` `vue-tsc --noEmit`、`eslint src --cache`、`prettier src --check`、`golangci-lint config verify`、`golangci-lint fmt --diff`、`golangci-lint run` 均 `0 issues`。 |
| `go test -count=1 ./cmd/... ./internal/... ./sql`（仓库根，独立无并发负载） | 通过（`2m49s`，退出码 `0`）：全部后端测试包通过（注：首次与 Vitest 并发争抢 CPU 时 `internal/api/http/handler/pipeline_run` 的 `TestHandlerStreamStageLogAuthValidationAndSSE` 出现 200ms SSE 时序抖动；单独复跑该包 `0.600s` 及全量无并发负载复跑均一次通过）。 |
| `cd web && corepack pnpm test` | 通过（`19.35s`，退出码 `0`）：`169 passed (169)` 测试文件、`546 passed (546)` 测试用例，无测试警告。 |
| `git diff --check` | 通过（退出码 `0`，无空白/冲突标记异常）。 |
| `git status --short` 范围核对 | 通过：无旧迁移修改，无无关模块污染，全部变更位于授权范围与 `task sqlc` / `task proto` 正常生成产物内。 |

## Risks and conclusion / 风险与结论

- **环境边界说明（如实披露）**：
  - 自动化迁移升级/回滚测试在内存 SQLite 上验证了 `000069 -> 000070 -> 000069`；MySQL（`TINYINT(1)`）与 PostgreSQL（`BOOLEAN`）的 `000070` SQL 语法及 `sqlc` Go `bool` 绑定已对照既有 `project.is_active` 契约逐行审查一致，未在本机拉起外部 MySQL/Postgres 实例做实库迁移执行（合入部署后随实例 `migrate` 生效）。
  - Cloudflare DNS 写操作（`cli dns records create|update|delete`）与 Traefik 动态配置热加载以单元测试与 stub 覆盖，未向生产 Cloudflare Zone 或远端 Traefik 发起破坏性实测。
- **验收结论**：`A01`–`A04` 全部满足，整体变更可进入用户审查与提交阶段。
- **待用户决策**：
  1. 是否确认提交（以及按 3 个主题批次 `T01` / `T02` / `T03` 拆分提交或合并提交，是否顺带归档本次 SpecFlow 文档至 `docs/archive/specflow/`）；
  2. 本次任务临时拉起的开发成员 `全栈开发`（`0SJKX1JGC03MJ`，会话 `692832d7-b452-410a-86ac-39207155247a`，`antigravity` / `gemini-4-hydrogen` / `high`）是否保留或由我执行清理。
