# Task / 子任务 T03：route-strip-prefix

最后修改时间: 2026-12-18 17:07:00

## Review status / 审查状态

Accepted

## Parent and scope / 父任务与范围

- **总意图与权威总计划**：
  - 总意图：[20261218-orbit-ops-capability-gaps.md](../../intent/20261218-orbit-ops-capability-gaps.md)（`Accepted`）
  - 权威总计划：[20261218-orbit-ops-capability-gaps.md](../../plan/20261218-orbit-ops-capability-gaps.md)（任务 `T03`，方案修订 `r1`）
- **交付与验收**：
  - 交付物：HTTP Route 可选 `strip_prefix` 布尔开关的全链路实现（三库新迁移 `000070`、`sqlc` / `proto` 生成、路由校验、Traefik `stripPrefix` 中间件发布与 `status_check` 比对、HTTP / MCP / Web 界面与轻量单测、路由文档）；
  - 归属验收：`A02`、`A04`。
- **工作范围与直接依赖**：
  - 直接前置任务：无（基线 `develop` @ `d7d2fd2c`）。
  - 允许写入文件：
    - 迁移与 SQL：`sql/migration/{sqlite,mysql,postgres}/000070_route_strip_prefix.{up,down}.sql`、`sql/schema/{sqlite,mysql}.sql`、`sql/query/route/route.sql`、`internal/gen/sqlc/**`（仅 `task sqlc` 生成产物）
    - Proto：`proto/orbit/v1/route/route.proto`、`internal/gen/proto/orbit/v1/route/**`、`web/src/gen/proto/orbit/v1/route/**`（仅 `task proto` 生成产物）
    - 领域/仓储/用例：`internal/model/route.go`、`internal/repository/impl/sqlc/route/**`、`internal/application/route/**`
    - Traefik 基础设施：`internal/infrastructure/external/traefik/**`
    - 入站适配层：`internal/api/http/handler/route/**`、`internal/api/mcp/orbit/{cd_inputs.go,cd_mapper.go,cd_ingress_tools.go,route_tools_test.go}`
    - 数据库迁移测试（如 `internal/infrastructure/database/` 新增或补充迁移校验）
    - 前端：`web/src/api/route/**`、`web/src/components/route/{routeForm.ts,routeForm.test.ts,RouteFormDialog.vue}`、`web/src/views/route/{RouteDetail.vue,RoutePage.vue}`、`web/src/i18n/locales/{zh-CN,en-US}.ts`（以及对应轻量单测）
    - 文档：`docs/handbook/guides/routes.md`
  - 共享/禁止边界：
    - **严禁**修改任何已执行的旧迁移（`000001`–`000069`）；
    - **不要**修改 `internal/api/mcp/orbit/server.go`、`internal/application/auth/`、`internal/api/cli/` 或 `internal/application/dns/`；
    - `internal/api/mcp/orbit/cd_ingress_tools.go` 中仅修改 Route 工具（`orbit_create_route` / `orbit_update_route`），不动 DNS 工具；
    - 共享文档 `docs/handbook/reference/mcp.md` 由主责在集成阶段统一合入（交接时附待补充参数说明）。
- **技术方案与检查**：
  1. **三库迁移与生成**：新增 `000070_route_strip_prefix.{up,down}.sql`（默认 `0` / `FALSE`），更新 `sql/schema` 与 `sql/query/route/route.sql`，执行 `task sqlc`；更新 `proto/orbit/v1/route/route.proto`（为 `Route`、创建与更新请求补 `strip_prefix` 字段），执行 `task proto`。
  2. **业务校验与基线**：
     - 在 `internal/application/route/usecase/tcp.go` 与 `service.go` 统一校验：仅 `protocol == "http"` 且 `path_prefix != "/"` 允许 `strip_prefix == true`；TCP 路由或 `path_prefix == "/"` 启用返回 `KindValidation` 错误；
     - `sync_change.go` 的同步基线指纹自动覆盖 `StripPrefix`，并在预览规则中体现 `strip_prefix`（如开启时展示标记）。
  3. **Traefik 动态 YAML 发布与 `status_check`**：
     - 在 `internal/model/route.go` 提供中间件命名辅助（如 `GatewayRouteResourceName(name) + "-strip-prefix"`）；
     - 在 `internal/infrastructure/external/traefik/route.go`：仅当 HTTP 路由启用 `strip_prefix` 且 `path_prefix != "/"` 时，在 `http.middlewares` 生成 `<middlewareName>: { stripPrefix: { prefixes: [route.PathPrefix] } }` 并在 router 上挂载 `middlewares: [<middlewareName>]`；未启用时保持输出与当前完全一致；
     - 在 `traefik/route.go` 与 `route/usecase/status_check.go` 读取 Traefik REST API 的 router `middlewares`（剥离 `@file` 后缀）及必要时校验 `/api/http/middlewares` 的 `stripPrefix.prefixes`，准确识别 `strip_prefix` 一致与漂移。
  4. **HTTP / MCP / Web 全链路**：
     - HTTP mapper/handler 与 MCP `orbit_create_route` / `orbit_update_route` / `orbit_get_route` / `orbit_list_routes` 透传 `strip_prefix`；
     - 前端 `RouteFormDialog.vue` 与 `routeForm.ts` 仅对 HTTP 路由提供「剥离路径前缀」开关，当 `path_prefix` 为 `/` 或切换为 TCP 时禁用并重置为 `false`（复用既有共享表单控件，不引入底层 Reka primitives）；`RouteDetail.vue`（及列表按需）清晰展示当前状态。
  5. **测试与检查入口**：
     - 后端：`task check`、`go test -count=1 ./sql ./internal/model/... ./internal/repository/impl/sqlc/route/... ./internal/application/route/... ./internal/infrastructure/external/traefik/... ./internal/api/http/handler/route/... ./internal/api/mcp/orbit/...`；
     - 前端（`web/`）：`corepack pnpm lint:fix`、`corepack pnpm typecheck`、`corepack pnpm test`。
  6. **风险**：需确认 Traefik `/api/http/routers` 对未配 middleware 的路由返回 `null` 或空数组时的 `reflect.DeepEqual` 归一化处理，避免存量无中间件路由被误报为漂移。

## Handoff and reception / 交接与接收

- 分配与授权：分配编号 `T03-a1`，执行者 `全栈开发`（`0SJKX1JGC03MJ`，`antigravity` / `gemini-4-hydrogen` / `high`），关联 Conflua 任务 `T12`（`0SJKVHMSM0115`）；用户于频道 `0SJJ69S9803SQ` `messageSeq: 34` 授权实施。
- 工作区、基线和前置版本：`d:/sourcecodes/mywork/pomelo-orbit` / `develop` @ `d7d2fd2c`（含已验收未提交的 `T01`/`T02` 改动，请保留且勿修改 `T01`/`T02` 涉及文件） / 无代码前置依赖。
- 回报位置与渠道：执行者在本文件「进展与交付」写入接收、进展与交付证据，并在 Conflua 频道 `0SJJ69S9803SQ` 回报主责 `架构`（`0SJJ6BZN4015B`）。
- 接收记录：`2026-12-18 17:07` 由 `全栈开发`（`0SJKX1JGC03MJ`）在基线 `develop` @ `d7d2fd2c`（保留已验收 `T01`/`T02` 未提交改动）接收 `T03-a1`（Conflua `T12` / `0SJKVHMSM0115` 已置为 `in_progress`）。

## Progress and submission / 进展与交付

- 进展与阻塞：已完成三库迁移 `000070`、`sqlc`/`proto` 生成、模型/仓储/校验/Traefik 发布与 `status_check`、HTTP/MCP/Web 全链路改造及测试验证，无阻塞。
- 交付：
  - 迁移与生成：`sql/migration/{sqlite,mysql,postgres}/000070_route_strip_prefix.{up,down}.sql`（SQLite `INTEGER NOT NULL DEFAULT 0`、MySQL `TINYINT(1) NOT NULL DEFAULT 0`、PostgreSQL `BOOLEAN NOT NULL DEFAULT FALSE`）、`sql/schema/{sqlite,mysql}.sql`（MySQL schema 为 `BOOLEAN NOT NULL DEFAULT 0` 以与三库 `bool` 绑定一致）、`sql/query/route/route.sql`，执行 `task sqlc` 更新 `internal/gen/sqlc/**`；`proto/orbit/v1/route/route.proto` 补齐 `strip_prefix`（`RouteResp=26`、`RouteCreateReq=14`、`RouteUpdateReq optional bool=15`），执行 `task proto` 更新 Go 与 TS DTO。
  - 模型与仓储：`internal/model/route.go` 新增 `Route.StripPrefix`、`RouteStripPrefixMiddlewareName` 辅助函数，并将 `StripPrefix` 纳入 `RouteConfigHash`；`internal/repository/impl/sqlc/route/repository.go` 透传读写 `StripPrefix`。
  - 业务校验、基线与状态检查：`internal/application/route/usecase/{tcp.go,service.go}` 强制仅 `protocol == "http"` 且 `path_prefix != "/"` 允许 `strip_prefix == true`，否则返回 `KindValidation`（含更新为 `/` 或切换为 `tcp` 时未显式置 `false` 的拒绝校验）；`sync_change.go` 预览规则附加 `[stripPrefix]`；`status_check.go` 在有启用 `strip_prefix` 的路由或观测到 router 挂载中间件时单轮查询 `/api/http/middlewares`，统一剥离 `@file` 并归一化 `nil`/空切片，准确判定一致与漂移，同时保持无中间件路由零额外 API 查询。
  - Traefik 发布与验证：`internal/infrastructure/external/traefik/route.go` 仅在启用 `strip_prefix`（且 `path_prefix != "/"`）时生成 `http.middlewares.<GatewayRouteResourceName>-strip-prefix.stripPrefix.prefixes` 并挂载到 router `middlewares`，未启用时输出零变化；`publication.go` 的 `matchesConfigurationWithMiddlewares` 同步校验证实 router `middlewares` 与 middleware `stripPrefix.prefixes`。
  - 入站与前端：`internal/api/http/handler/route/mapper.go`、`internal/api/mcp/orbit/{cd_mapper.go,cd_ingress_tools.go}`（仅修改 `orbit_create_route`/`orbit_update_route`）透传 `strip_prefix`；前端 `web/src/components/route/{routeForm.ts,RouteFormDialog.vue}`、`web/src/views/route/{RouteDetail.vue,RoutePage.vue}` 与 `zh-CN`/`en-US` 文案实现开关、`/` 或 `tcp` 自动禁用清空及详情/列表展示。
  - 测试与文档：新增/补充 `route_strip_prefix_migration_test.go`、`model/route_test.go`、`sqlc/route/repository_test.go`、`route/usecase/{validation_test.go,status_check_test.go}`、`traefik/route_test.go`、`handler/route/route_test.go`、`mcp/orbit/route_tools_test.go`、`web/src/components/route/routeForm.test.ts`、`web/src/api/route/route.test.ts` 及 `docs/handbook/guides/routes.md`。
- 版本和证据：工作区 `d:/sourcecodes/mywork/pomelo-orbit`（基于 `develop` @ `d7d2fd2c` 未提交改动，未修改已执行旧迁移及 `T01`/`T02` 文件）。
- 检查和验收：
  - `go test -count=1 ./sql ./internal/model/... ./internal/repository/impl/sqlc/route/... ./internal/application/route/... ./internal/infrastructure/external/traefik/... ./internal/api/http/handler/route/... ./internal/api/mcp/orbit/...`：全部通过（`model` 1.133s、`sqlc/route` 0.668s、`route/usecase` 2.324s、`traefik` 1.896s、`handler/route` 0.392s、`mcp/orbit` 1.679s）。
  - `go test -count=1 ./internal/infrastructure/database/...`：通过（`database` 3.990s、`database/tx` 2.284s）。
  - `web/`：`corepack pnpm lint:fix`、`corepack pnpm typecheck`、`corepack pnpm test`（169 files / 546 tests）全部通过。
  - `task check`：通过（web `typecheck`/`lint`/`format` 与 `golangci-lint` 均 0 issues）。
- 风险与未完成项：共享文档 `docs/handbook/reference/mcp.md` 留待主责在集成收口时统一合入（建议补充文本已随交付消息附上）；待 `架构` 审查 diff 后将 `T12` 置为 `done`。
