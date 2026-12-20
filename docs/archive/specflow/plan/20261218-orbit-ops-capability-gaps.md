# Plan / 计划：20261218-orbit-ops-capability-gaps

最后修改时间: 2026-12-18 17:30:00

## Review status / 审查状态

Accepted

## Intent basis / 意图依据

- 意图文档：[20261218-orbit-ops-capability-gaps.md](../intent/20261218-orbit-ops-capability-gaps.md)（`Accepted`，`channelId: 0SJJ69S9803SQ` `messageSeq: 32` 确认 Q1–Q3 全部采纳推荐项）
- 已确认范围：纳入 **T01（MCP 鉴权底层故障透出）+ T02（本地 CLI `dns` 子命令）+ T03（HTTP Route 可选 `strip_prefix`）**；排除 Compose 宿主机网络/特权能力（单独立项评估）、EasyTier 组网/IPAM 及通用 Traefik 中间件编排。
- 覆盖验收标准：`A01` ~ `A04`
- 统一代码基线：`develop` @ `d7d2fd2ca55fcd584125df87579b1798829aeb08`（干净工作区）

## Technical decisions / 技术设计与决策

### 1. T01 — MCP 鉴权底层故障透出（覆盖 `A01`、`A04`）
- **问题根因**：
  - [internal/application/auth/usecase/service.go](../../internal/application/auth/usecase/service.go) 的 `AuthenticateMCPAccessToken` 在 `MCPAccessTokenByHash` 与 `authenticateUser` 遇到非 `repository.ErrNotFound` 错误（如数据库断连、连接超时、连接池失效）时直接返回原始持久化错误。
  - [internal/api/mcp/orbit/server.go](../../internal/api/mcp/orbit/server.go) 的 `authenticationToolError` 仅判断 `apperror.KindUnauthorized`，其余错误一律折叠成 `"internal_error: MCP authentication is unavailable"`。
- **决策**：
  - 在 `auth/usecase` 将 `AuthenticateMCPAccessToken`（及内部 `authenticateUser` 查用户）路径中非 `ErrNotFound` 的数据库/连接/超时错误统一归类为 `apperror.Wrap(apperror.KindUnavailable, "Database is unavailable while authenticating MCP access token", err)`（保持 `KindUnauthorized` 仅用于令牌无效、过期、用户禁用等真实认证失败）；
  - 在 `internal/api/mcp/orbit/server.go` 的 `authenticationToolError` 显式处理 `apperror.KindUnavailable`，按 `apperror.Classify(err)` 输出 `service_unavailable: <安全文案>`（`apperror.Classification` 仅透出安全 `Message`，绝不拼接底层 `cause` 或 DSN 口令）；其余未知错误仍返回 `internal_error: MCP authentication is unavailable`；
  - 核对 HTTP 侧 PAT/JWT 鉴权中间件对 `KindUnavailable` 的映射（经 `transport.WriteError` 正确输出 HTTP `503 service_unavailable`，不泄露敏感信息）。

### 2. T02 — 本地 CLI `dns` 子命令（覆盖 `A03`、`A04`）
- **架构复用**：
  - 在 [internal/bootstrap/cli.go](../../internal/bootstrap/cli.go) 的 `openCLI` 中直接复用 `dnssvc.New(stores.project, stores.gateway, cloudflare.New())`（与 WebAPI 同源）以及 `stores.project` 按精确 `project code` 解析 `projectId`，不启动 WebAPI、Worker 或数据库迁移。
  - 在 [internal/api/cli/command.go](../../internal/api/cli/command.go) 的 `Services` 增加 `DNS` 与项目代码解析接口，并在新增文件 `internal/api/cli/dns.go` 中挂载 `pomelo-orbit cli dns` 命令组：
    - `cli dns zones --project <CODE> [--json]`
    - `cli dns records list --project <CODE> --zone <ZONE_ID> [--type A,CNAME] [--search <KEYWORD>] [--page 1] [--per-page 50] [--json]`
    - `cli dns records create --project <CODE> --zone <ZONE_ID> --name <NAME> --type <A|CNAME> --content <VALUE> [--ttl 1] [--proxied=false] [--json]`
    - `cli dns records update --project <CODE> --zone <ZONE_ID> --record <RECORD_ID> --content <VALUE> [--ttl 1] [--proxied=false] [--json]`
    - `cli dns records delete --project <CODE> --zone <ZONE_ID> --record <RECORD_ID> [--json]`
  - `records list --type` 直接复用 `3b435879` 已落盘的多类型过滤契约（`[]string`）；成员权限与 Cloudflare 校验全部委托 `dnssvc.Service`，CLI 层不做重复业务校验。
  - 输出格式与 `cli env` 保持一致：默认制表符简洁输出，传 `--json` 输出结构化 JSON，错误走既有 `failure()` 退出码映射。

### 3. T03 — HTTP Route 可选 `strip_prefix` 全链路（覆盖 `A02`、`A04`）
- **数据模型与三库迁移**：
  - 新增三库迁移 `000070_route_strip_prefix.{up,down}.sql`（`sqlite` / `mysql` / `postgres`），为 `route` 表新增 `strip_prefix` 布尔列（SQLite `INTEGER NOT NULL DEFAULT 0`、MySQL `TINYINT(1) NOT NULL DEFAULT 0`、PostgreSQL `BOOLEAN NOT NULL DEFAULT FALSE`），不修改任何已执行迁移；同步更新 `sql/schema/{sqlite,mysql}.sql`、`sql/query/route/route.sql` 并运行 `task sqlc`。
- **业务规则与校验**：
  - 仅当 `protocol == "http"` 且规范化后的 `path_prefix != "/"` 时允许 `strip_prefix == true`；
  - 对 TCP 路由或 `path_prefix == "/"` 显式传 `strip_prefix = true` 返回 `KindValidation` 错误；当编辑 HTTP 路由把 `path_prefix` 改为 `"/"` 或切换为 `tcp` 且未同时关闭 `strip_prefix` 时，按显式契约拒绝或要求关闭（具体在 `tcp.go` / `service.go` 统一校验，前端同步联动禁用与清空）。
- **Traefik 动态配置与运行态比对**：
  - 中间件命名：`model.GatewayRouteResourceName(route.Name) + "-strip-prefix"`；
  - 在 [internal/infrastructure/external/traefik/route.go](../../internal/infrastructure/external/traefik/route.go) 中，当 HTTP 路由启用 `strip_prefix` 时：
    - 生成 `http.middlewares.<middlewareName>.stripPrefix.prefixes = [route.PathPrefix]`；
    - 在 router 对象挂载 `middlewares: [middlewareName]`；
    - 未启用时不生成该 middleware，也不写入 `middlewares` 字段（保持既有路由 YAML 零无谓变化）。
  - 在 `sync_change.go` 的业务/同步基线指纹中自动包含 `route.StripPrefix`（编辑切换开关自动标记为待同步），同步预览规则可清晰呈现是否剥离前缀。
  - 在 `traefik/route.go` 与 `route/usecase/status_check.go` 中扩展 `TraefikRouter.Middlewares`（以及必要时读取 `/api/http/middlewares` 核验 `stripPrefix.prefixes`），对中间件名统一剥离 `@file` 后缀比对，准确识别 `strip_prefix` 一致与漂移。
- **契约与界面**：
  - 更新 `proto/orbit/v1/route/route.proto` 并运行 `task proto`；
  - 同步 HTTP handler、MCP 工具（`orbit_create_route` / `orbit_update_route` / `orbit_get_route` / `orbit_list_routes`）与前端路由 API、表单（`RouteFormDialog.vue` + `routeForm.ts`：仅 HTTP 且 `path_prefix != "/"` 时可选）与详情页展示（`RouteDetail.vue`）。

### 4. 恢复与回滚边界
- T01 / T02 均无数据库迁移，回滚仅需撤销对应提交。
- T03 提供三库 `000070_route_strip_prefix.down.sql`；`strip_prefix` 默认 `false`，对既有已同步的 Traefik 动态 YAML 无破坏性影响，仅对显式开启该开关并重新同步的路由生效。

## Implementation steps / 实施步骤

1. **并行批次 1（无代码依赖，可同批推进）**：
   - 实施 `T01`（MCP 鉴权底层故障诊断与单测）；
   - 实施 `T02`（本地 CLI `dns` 子命令与单测）；
   - 实施 `T03`（HTTP Route `strip_prefix` 迁移、生成代码、后端、MCP、前端与单测）。
2. **文档协调与收口**：
   - `T01` 更新 `docs/handbook/operations/troubleshooting.md`；`T02` 更新 `docs/handbook/reference/cli.md` 与 `docs/handbook/guides/dns.md`；`T03` 更新 `docs/handbook/guides/routes.md`；
   - 唯一共享文档 `docs/handbook/reference/mcp.md` 约定在 `T01` 与 `T03` 均完成代码交付后由主责（或在 `T03` 集成收口时）统一合并更新，避免并发写冲突。
3. **整体验证与门禁**：
   - 主责审查三个子任务实际 diff 与测试证据，在仓库根运行 `task check`、`go test -count=1 ./cmd/... ./internal/... ./sql`、前端 `corepack pnpm lint:fix` / `typecheck` / `test`，产出 `docs/verification/20261218-orbit-ops-capability-gaps.md`。

## Tasks and coordination / 子任务与协调

- 方案修订、权威协调根与主责：`r1` / `d:/sourcecodes/mywork/pomelo-orbit` / `架构`（`0SJJ6BZN4015B`）
- 阶段授权：Conflua 频道 `0SJJ69S9803SQ` `messageSeq: 32` 授权进入 Plan 与任务拆分；`messageSeq: 34` 接受本总计划并授权由 `架构`（`0SJJ6BZN4015B`）按 Lead 模式拉起 `agy+hydrogen` 成员（`全栈开发` / `0SJKX1JGC03MJ`）统筹协作验收。

| ID | 任务文档 | 直接前置任务与版本要求 | 预期交付与验收归属 |
| --- | --- | --- | --- |
| T01 | [T01-mcp-auth-db-error-diagnosis.md](../task/20261218-orbit-ops-capability-gaps/T01-mcp-auth-db-error-diagnosis.md) | 无（基线 `develop` @ `d7d2fd2c`） | MCP 鉴权区分 DB/存储不可用与令牌无效 + 安全诊断单测 + 排障文档；验收 `A01`、`A04` |
| T02 | [T02-cli-dns-commands.md](../task/20261218-orbit-ops-capability-gaps/T02-cli-dns-commands.md) | 无（基线 `develop` @ `d7d2fd2c`） | `pomelo-orbit cli dns`（`zones`、`records list/create/update/delete`）+ bootstrap 装配 + 单测 + CLI/DNS 文档；验收 `A03`、`A04` |
| T03 | [T03-route-strip-prefix.md](../task/20261218-orbit-ops-capability-gaps/T03-route-strip-prefix.md) | 无（基线 `develop` @ `d7d2fd2c`） | 三库迁移 `000070` + `sqlc`/`proto` 生成 + Traefik `stripPrefix` 发布与 `status_check` + HTTP/MCP/Web 全链路 + 单测 + 路由文档；验收 `A02`、`A04` |

### 依赖图与执行批次

```text
develop@d7d2fd2c ──┬──> T01 (MCP 鉴权 DB 故障诊断) ──┐
                   ├──> T02 (本地 CLI dns 子命令)   ├──> 主责整体验收 & 合并 docs/handbook/reference/mcp.md
                   └──> T03 (Route strip_prefix)   ──┘
```

- **校验结论**：任务 ID 唯一，无自依赖、无环；三项任务在 Go/TS/SQL/Proto 代码层 **零重叠写入**。唯一共享文档为 `docs/handbook/reference/mcp.md`（由主责在集成验收阶段统一合入，或按 `T01 -> T03` 串行写入）。

| ID | 执行状态 | 执行者 | 分配编号 | 工作基线或交付位置 | 审查结论或阻塞 |
| --- | --- | --- | --- | --- | --- |
| T01 | accepted | `全栈开发`（`0SJKX1JGC03MJ`） | `T01-a1` | 同仓已验收（未提交） | 主责审查实际 diff 并独立复跑 `auth`/`mcp` 单测通过（`A01`，Conflua `T10` 已 `done`） |
| T02 | accepted | `全栈开发`（`0SJKX1JGC03MJ`） | `T02-a1` | 同仓已验收（未提交） | 主责审查实际 diff 并独立复跑 `cli`/`bootstrap` 单测通过（`A03`，Conflua `T11` 已 `done`） |
| T03 | accepted | `全栈开发`（`0SJKX1JGC03MJ`） | `T03-a1` | 同仓已验收（未提交） | 主责审查实际 diff 并独立复跑路由/Traefik/MCP/迁移单测通过（`A02`，Conflua `T12` 已 `done`） |

- 集成顺序与责任：由主责（`架构`）负责逐项审查 `T01`、`T02`、`T03` 的实际 diff 与测试输出，在同仓串行集成（单执行者 `全栈开发` 按 `T01 -> T02 -> T03` 顺序推进，避免同工作目录编译/lint 冲突），最后由主责合并共享文档 `docs/handbook/reference/mcp.md`、跑通全量质量门禁并写入 `docs/verification/20261218-orbit-ops-capability-gaps.md`。
- 频道任务登记：Conflua 频道 `0SJJ69S9803SQ` 已建立父任务 `T9`（`0SJKVG9340335`，主责 `架构`，`in_progress`）及 3 条子任务：`T10`（`0SJKVHEX4035Q` → `T01`）、`T11`（`0SJKVHKHM02XX` → `T02`）、`T12`（`0SJKVHMSM0115` → `T03`），均指派给 `全栈开发`（`0SJKX1JGC03MJ`），动态状态以频道 Task 为准。
- 分配历史：
  - `2026-12-18 16:54`：`T01-a1` 派发给 `全栈开发`（`0SJKX1JGC03MJ`，`antigravity` / `gemini-4-hydrogen` / `high`），基线 `develop` @ `d7d2fd2c`；`16:59` 验收通过。
  - `2026-12-18 17:00`：`T02-a1` 派发给 `全栈开发`（`0SJKX1JGC03MJ`），基线 `develop` @ `d7d2fd2c` + 已验收 `T01` 未提交改动；`17:06` 验收通过。
  - `2026-12-18 17:07`：`T03-a1` 派发给 `全栈开发`（`0SJKX1JGC03MJ`），基线 `develop` @ `d7d2fd2c` + 已验收 `T01`/`T02` 未提交改动；`17:22` 验收通过。

## Checks and review / 检查与审查记录

- **后端必跑**：`task check`、`go test -count=1 ./cmd/... ./internal/... ./sql`（T03 另需校验 `task sqlc`、`task proto` 产物干净且三库迁移测试通过）。
- **前端必跑（T03）**：在 `web/` 运行 `corepack pnpm lint:fix`、`corepack pnpm typecheck`、`corepack pnpm test`。
- **当前状态**：`Accepted`（`messageSeq: 34`），`T01`/`T02`/`T03`、共享文档 `docs/handbook/reference/mcp.md` 合入及全量质量门禁全部验收通过，验证结论见 [20261218-orbit-ops-capability-gaps.md](../verification/20261218-orbit-ops-capability-gaps.md)。
