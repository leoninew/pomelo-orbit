# Intent: `dns` 领域架构与代码熵减（2026-12-17）

- **状态**: Accepted
- **工作区 / 分支基线**: `D:/SourceCodes/mywork/pomelo-orbit`，直接基于 `develop` @ `713bea58` 推进（不新开分支）
- **背景与目标**:
  1. 消除 `dns` 后端与 Cloudflare 外部适配器中的真实安全、可用性与健壮性隐患：URL 路径未转义、`ListZones` 无上限分页循环、零值/缺失依赖空指针 panic、`3xx` 重定向误归类为 `400 KindValidation`、`/api/dns/*` 写接口仅靠路由注册顺序绕过 `MutatingUnitOfWork` 缺乏防御性 `skipPaths` 与回归测试、`projectId`/`zoneId`/`recordId`/`type` trim 不一致，以及 handler/usecase/cloudflare 关键边界单测缺口。
  2. 消除 `dns` 前端页面的竞态、交互与维护性隐患：`dnsApi` 未做 `encodeURIComponent` 与 `AbortSignal` 取消、切换 Zone/筛选/分页/项目或卸载不中止在途请求、弹窗表单缺少 `<button type="submit">` 导致 Enter 提交失效、写操作与 Zone 加载缺少 busy 互斥守卫、列表加载失败点击重试误清空已选 Zone 与查询上下文、`String($event)` 将 `null`/`undefined` 强转为字面量 `'null'`、764 行 `DNSPage.vue` 巨石页残留直接 `reka-ui` `ToolbarRoot` 与死 i18n 键且 0 视图单测。

## 控制边界与保护不变量（严禁破坏）
1. **不动历史迁移与协议结构**：不修改 `sql/migration/`、`sql/schema/`、`proto/orbit/v1/dns/dns.proto`、`web/src/gen/*` 与 `web/src/components/ui/`。
2. **HTTP 契约与权限语义不变**：保持单数路由 `GET /api/dns/zone`、`GET/POST /api/dns/zone/:zone_id/record`、`PUT/DELETE /api/dns/zone/:zone_id/record/:record_id`；保持 `CurrentUser` + 项目成员鉴权（无独立 RBAC 权限码）；保持 `200`/`201`/`204` 状态码及 `POST`/`PUT` 显式 `proxied == nil` 返回 `400 "proxied is required"`。
3. **Cloudflare 托管语义与错误码不变**：
   - 仅允许变更 `A` / `CNAME` 记录；`ListRecords` 允许 `type == ""`（不附加 `order`/`direction`）或 `A`/`CNAME`。
   - 后端继续**不**强校验 IPv4/主机名/TTL 数值范围（由 Cloudflare 上游校验，遵循既有 `TestCNAMEManagementDoesNotValidateContent` 契约）；`proxied = true` 强制 `ttl = 1`；`UpdateRecord` 保留不可变 `name`/`type` 并拦截 `!record.Proxiable` 开启代理；`UpdateRecord` 使用 `PATCH` 仅提交 5 个可编辑字段以保留 Cloudflare `comment`/`tags`。
   - 保留自定义错误码 `dns_not_configured`（400）、`dns_permission_denied`（400）、`81053` 冲突提示（400）、`404 -> KindNotFound`、`429 -> KindRateLimited`、`5xx`/网络/解析/非 success -> `KindUnavailable`；禁止跟随重定向，禁止自动重试写请求。
4. **MCP 与前端交互不变量不变**：
   - 保持 5 个 MCP DNS 工具名、参数/输出与 `addExternalWriteTool` 非事务语义。
   - 保持本地存储键 `pomelo_orbit_dns_zone_id:${projectId}`、`dns_not_configured` 跳 `/gateway` 链接、`dns_permission_denied` 提示、`verifyAfterFailure` 提示、显式布尔 `proxied` 载荷、表格 ID 不截断与 12px 仅限代码/终端/日志规则。
5. **不做兼容层或新旧并存**，提交前必须通过 `task check`、`go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`、前端零警告全量 Vitest 与 `git diff --check`。
