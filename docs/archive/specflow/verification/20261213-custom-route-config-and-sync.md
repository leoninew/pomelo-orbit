# Verification / 验证：自定义路由配置一体化、单条主路径与分层状态检查

最后修改时间: 2026-12-13 19:26:00

## Review status / 审查状态

Draft

## Scope and integration / 范围与集成

- **意图与计划对齐结论**：实际交付完整对齐已接受的 [Intent](../intent/20261213-custom-route-config-and-sync.md)（`A01`–`A06`，Q1–Q4 均采纳推荐项 A，及 2026-12-13 `messageSeq: 18`–`19` 彻底移除批量同步与同步成功自动关闭模态窗决策）与 [Plan](../plan/20261213-custom-route-config-and-sync.md)（`rev-2`），严格遵循不保留新旧兼容层、不修改已执行迁移（`000001`–`000064`）与 API 单数路由约定。
- **子任务集成与主责审查记录**：
  - **`T01`（`后端开发 0SH11DTPW035K`，分配 `A-T01-1`）**：交付三库迁移 `000065_route_sync_baseline`、SQLC/Proto 生成物、Route/Traefik/HTTP/MCP 后端全链路实现。主责审查后顺手在 `internal/application/route/usecase/status_check.go` 补齐跨协议残留检测（防止协议切换遗留旧协议 `@file` 资源漏判），并将 `RouteStatusCheckItem.Protocol` 统一为 `http`/`https`/`tcp`；验收状态：`accepted`。
  - **`T02`（`前端开发 0SH11F0JR017V`，分配 `A-T02-1`）**：基于 `T01` 生成物在 `web/src/` 完成 `RouteFormDialog`、`RouteStatusCheckDialog`、`RoutePage`/`RouteDetail`/`RouteSyncDialog`/`routeApi` 改造、双语文案与轻量单测，删除 `RouteCertificateDialog.vue`；验收状态：`accepted`。
  - **`T03`（`后端开发 0SH11DTPW035K`，分配 `A-T03-1`）**：完成首轮后端既有测试适配、新功能正向与边界测试补强以及活文档更新，并补充 `UpdateRouteIfUnchanged` 的 `expected_domain` 条件校验；验收状态：`accepted`。
  - **`T04`（`后端开发 0SH11DTPW035K`，分配 `A-T04-1`，`rev-2`）**：彻底移除 `scope=project` 与多路由批量同步（Proto、DTO、Port、Usecase、HTTP、MCP 全面收敛为纯单条契约），新增 `orphan_route_name` 单条孤儿清理（含活路由占用/未登记未知文件/多已删冲突拦截），优化 `FindPublicationOwners` 先查 `gateway/dynamic` 免盲扫 `.orbit/route-publication`，重新生成 Go/TS Proto，更新全部 Go 测试与 `docs/handbook/guides/routes.md`、`docs/handbook/reference/mcp.md`；验收状态：`accepted`。
  - **`T05`（`前端开发 0SH11F0JR017V`，分配 `A-T05-1`，`rev-2`）**：移除列表顶部「全部同步」与状态检查底部「同步异常项」，状态检查 `orphan` 行新增单条「清理」按钮；`RouteSyncDialog.vue` 收敛为纯单条且同步成功弹出 toast 后立即自动关闭模态窗（失败保留展示原因与重试）；修复 `RoutePage.vue` `path_prefix` / `domain` 文本溢出截断；补全双语文案与轻量单测（`RouteSyncDialog.test.ts` 等）。主责审查后顺手将 `RouteSyncDialog.vue` 确认阶段的行状态更新改为直接通过 `syncRow.value` 赋值以消除 Vue 3 绕过 Proxy 修改原对象的响应式隐患；验收状态：`accepted`。
  - **范围偏差**：无未授权范围扩展；`T04`/`T05` 严格串行隔离无文件冲突。

## Acceptance results / 验收结果

| 验收 ID | 结果 | 证据或未满足原因 |
| --- | --- | --- |
| A01 | 通过 | 创建/编辑路由在后端 `CreateRoute`/`UpdateRoute` 与前端 `RouteFormDialog.vue` 中统一承载规则、启用状态与 5 模式 HTTPS 证书；编辑已有 `manual`/`mkcert` 默认保留证书，改域名有明确提示并自动重签 `mkcert`；`POST /api/route` 与 `PUT /api/route/:route_id` 已排除 HTTP 写事务并由 `UpdateRouteIfUnchanged` 防并发覆盖；`ParseCertificateSummary` 纯本地解析 X.509 并在详情与表单展示，覆盖 `internal/model/route_test.go`、`unified_config_test.go` 与 `routeForm.test.ts`。 |
| A02 | 通过 | 前后端/Proto/MCP 已彻底移除 `scope=project` 与多路由批量同步（列表顶部仅保留「状态检查」与「创建路由」）；列表行内、详情页及创建/编辑表单均直通单条同步，单条同步成功后弹出 toast 并自动关闭模态窗（失败保留弹窗展示原因与重试）；状态检查弹窗 `orphan` 行新增单条「清理」（`orphan_route_name`），仍拒绝未登记/活路由占用文件；`FindPublicationOwners` 预检 `gateway/dynamic` 跳过无目标文件时的 `.orbit/route-publication` 盲扫；`PreviewRouteSync` 暴露 `external_file_changed`，`ConfirmRouteSync` 支持显式勾选 `force_overwrite` 并备份磁盘当前 `oldBody` 保留回滚链；覆盖 `publication_owners_test.go`、`sync_orphan_test.go`、`publication_overwrite_test.go`、`unified_config_test.go` 与 `RouteSyncDialog.test.ts`。 |
| A03 | 通过 | 三库新增迁移 `000065_route_sync_baseline.{up,down}.sql` 记录 `synced_config_hash` 与 `synced_at`；`RouteSyncStatus` 准确派生 `not_synced`/`pending`/`synced`；列表与详情启停直接落库期望状态并刷新，彻底清理前端 `pendingEnabled`、`pending_sync`/`pending_certificate` query 与后端 `RouteSyncChange` 草稿契约；覆盖 `route_sync_baseline_migration_test.go` 与 `repository_test.go`。 |
| A04 | 通过 | 新增 `GET /api/route/status-check`（注册在 `/api/route/:route_id` 之前）、MCP `orbit_check_route_status` 与前端 `RouteStatusCheckDialog.vue`；后端通过单次 `OpenSession` + 1 轮 Traefik API（`ListRouters` + `ListServices`）全项目比对，准确识别 `consistent`/`not_effective`/`drifted`（含跨协议残留）/`orphan`/`invalid_config`，失败清晰报错且不改写业务或远端文件；前端移除底部批量「同步异常项」，支持行内单条「同步」（异常已知路由）与单条「清理」（远端孤儿路由）；覆盖 `status_check_test.go` 与 `routeStatusCheck.test.ts`。 |
| A05 | 通过 | 列表加载零远端 I/O，状态检查不读 SFTP 文件、不执行 TLS 握手；同步与表单保存均不阻塞等待 ACME 签发；详情页保留网关容器日志抽屉辅助排查。 |
| A06 | 通过 | Proto/SQLC 生成物、HTTP Handler、MCP 工具、Web UI 与三份活文档全部对齐；全量静态检查、前端单测、后端单元与 SQLite 迁移测试全部通过。 |

## Check results / 检查结果

| 命令或检查 | 实际结果或未运行原因 |
| --- | --- |
| `task check`（`rev-2` 主责合流后独立运行） | 通过（exit 0）：Web `vue-tsc --noEmit`、`eslint src`、`prettier src --check` 通过；`golangci-lint config verify`、`golangci-lint fmt --diff`、`golangci-lint run ./cmd/... ./internal/... ./sql` 返回 `0 issues.` |
| `task test`（`rev-2` 主责合流后独立运行） | 通过（exit 0）：Web Vitest `55 passed (55)`、`244 passed (244)`，无告警；Go `-tags=unit` 全部通过 |
| `go test -count=1 ./cmd/... ./internal/... ./sql`（`rev-2` 主责合流后独立运行） | 通过（exit 0）：全仓 Go 测试包（含 SQLite `000065` 升降级迁移、Route/Traefik/HTTP/MCP/Repository 单测与孤儿清理集成测试）无缓存全部通过 |
| `git diff --check`（`rev-2` 主责合流后独立运行） | 通过（exit 0）：无空白或冲突标记问题 |
| 真实远程 SSH 实测验证 | 首轮实测 `tencent-cloud` 日志证实 `GET /api/route/status-check` 仅 1.50s、单条同步 2.0–2.7s、`scope=project` 14 条路由必撞 10s 超时，据此完成 `rev-2` 彻底移除批量同步与免盲扫优化；`rev-2` 改造后远端 SSH 实机复测与 MySQL/PostgreSQL 实库迁移留待用户按需核验 |

## Risks and conclusion / 风险与结论

- **结论**：本变更已按 Intent（`A01`–`A06`）与 Plan（`rev-2`）全部实施并通过全量静态检查与自动化测试验收，工作区整洁，未擅自提交或推送 Git。
- **已知边界与风险**：
  1. `000065_route_sync_baseline` 迁移自动化验证在 SQLite 内存库完成；MySQL 与 PostgreSQL DDL 已按既有方言审阅，但未连接真实 MySQL/PostgreSQL 实例实跑。
  2. `rev-2` 新增的远端单条孤儿清理与 `FindPublicationOwners` 免盲扫优化已由单元测试与 SQLite 集成测试覆盖，真实远程 SSH（Linux/Windows）主机上的实机复测留待用户在目标环境核验。
  3. 历史存量路由升级 `000065` 后初始 `synced_config_hash` 为空，列表将显示为「未同步」，在执行一次单条同步后自动建立持久基线。
- **建议提交信息**（待用户审查确认后提交）：
  - `feat(route): unify certificate form, single-route sync with orphan cleanup, and status check`
