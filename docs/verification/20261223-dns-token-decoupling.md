# Verification / 验证：Cloudflare DNS API Token 归属解耦与统一接入（阶段 2）

最后修改时间: 2026-12-23 17:54:00

## Review status / 审查状态

Accepted

## Scope and integration / 范围与集成

- **基线与工作区**：`d:/sourcecodes/mywork/pomelo-orbit`，分支 `develop` @ `5e5c55e5`（阶段 1 已提交基线）。
- **意图与计划对齐**：完整落地 [Intent](../intent/20261223-dns-token-decoupling.md) 与 [Plan](../plan/20261223-dns-token-decoupling.md)（`rev1`）全部范围：
  - 未修改 `000001`–`000075` 任何历史数据库迁移；未引入新旧双轨读取或兼容层；未启动/重启开发服务器；未执行 `git commit` / `git push`。
- **子任务审查与集成核对**：
  - `T01`（频道 `T10`，`DNS开发`）：审查三库 `000076_project_dns_config.{up,down}.sql`、`sql/schema/mysql.sql`、`secrets_backfill.{go,test.go}`、`sql/query/{dns,gateway}`、`dnsrepo` Fernet 加密仓储与 `gatewayrepo` 清理、`proto/orbit/v1/dns/dns.proto`、`dnssvc.Service`（`GetConfig`/`UpdateToken`/`ClearToken`、`dns_token_in_use_by_gateway` 409 拦截、`tokenForUser` 切换至 `project_dns_config`）、`GET/PUT/DELETE /api/dns/config` 及 `logging.go` `api_token` 脱敏，全部通过。
  - `T02`（频道 `T11`，`DNS开发`）：审查 `GatewayUpdateReq` 移除 `dns_api_token`（`reserved 10;`）与只读 `HasDNSApiToken`、`gateway` 校验项目 DNS Token 且切换 `acme_profile` 不清空项目凭据、`deployment`（含 worker `deploymentExecutionStore`）`enrichGatewayPlan(plan, dnsApiToken)` 实时读取且不落入 `options_json`、`route` `DNS01Available` 切换、`project_initialization` 同事务写入 `project_dns_config` + 创建网关、`project_handover` 顶层 `dns` 节导出/校验/导入、`bootstrap/*` 装配及 MCP（`orbit_update_gateway` 移除 `dns_api_token`，DNS 工具描述更新），全部通过。
  - `T03`（频道 `T12`，`DNS开发`）：审查 `dnsApi.{getConfig,updateToken,clearToken}`、`dnsTokenForm.{ts,test.ts}`、`DNSTokenDialog.vue`、`DNSDomainsPage.vue`（保持阶段 1 对齐的单行 `<AppToolbar class="app-toolbar-simple">` 列表页布局与文字操作按钮）、`DNSPage.vue`、`GatewayDetail.vue`、`GatewayConfigEditDialogs.vue`、`gatewayConfigForm.ts`、`InitializationStepGateway.vue` 与中英文文案，确认无底层 `reka-ui` 散落、无非代码 `12px` 字号、Zone ID 完整展示无截断。
  - `T04`（频道 `T13`，主责 `产品`）：真实 diff 审查发现并顺手修补 3 处前端体验细节——① `DNSTokenDialog.vue` 的 `<AppDialog>` 补充 `:busy="saving"`；② `DNSDomainsPage.vue` 工具栏「API Token」按钮补充 `loading` 禁用态；③ `DNSDomainsPage.vue` 未配置 Token 空态按钮新增独立文案键 `dns.configureTokenNow`。随后按用户在 Conflua 消息 `#31`–`#53` 的反馈进一步优化交互与列表展示：`GatewayDetail.vue` 将卡片标题由「自定义 Route 证书」调整为「域名证书策略」、删除独立的 Cloudflare DNS API Token 行并将「前往域名管理配置」链接追加到「ACME 配置」字段值之后，`GatewayConfigEditDialogs.vue` 同步移除弹窗内该展示块；`DNSTokenDialog.vue` 移除顶部状态卡片框与底部清空说明行，同时 `GET /api/dns/config`（限项目成员访问，HTTP 日志脱敏）补充返回解密后的 `api_token`，打开弹窗自动回填已有 Token（默认密码掩码，可点击眼睛切换明文查看），并支持删空后点击保存即调用 `DELETE /api/dns/config` 清空（网关启用 DNS-01 时在输入框下方明确提示先切换网关域名证书策略）；Cloudflare `Zone` 补充解析 `modified_on`，`DNSDomainsPage.vue` 去掉不可读的 `Zone ID` 列并新增「更新时间」列（最终为 `域名 / 状态 / 启用状态 / 更新时间 / 操作` 五列，时间使用 `formatTime` 展示）。同步更新受影响活文档并独立复验全部质量门禁。

## Acceptance results / 验收结果

| 验收 ID | 结果 | 证据或未满足原因 |
| --- | --- | --- |
| A01 | 通过 | SQLite / MySQL / PostgreSQL `000076_project_dns_config.{up,down}.sql` 与 `sql/schema/mysql.sql` 落地；`TestMySQLForeignKeyParityWithSQLiteAndSchema`（SQLite 54 条外键三方一致）与 `TestMigrateProjectDNSConfigSQLite`（搬迁非空 Token、忽略空白 Token、删旧列与回滚写回）通过；`secrets_backfill_test.go` 验证 `project_dns_config.api_token` 静态加密回填；`dnsrepo` Fernet 加密/严格解密单测通过；`logging_test.go` 验证请求与响应日志对 `api_token` 脱敏，`gateway_token_live_read_test.go`、`cd_runtime_tools_test.go`、`project_scope_test.go` 验证 Gateway/MCP/部署快照均不泄露明文 Token。 |
| A02 | 通过 | `DNSTokenDialog.vue` 与 `GET/PUT/DELETE /api/dns/config` 支持当前项目成员查看已有 Token（默认掩码、眼睛切换明文）、配置、更换与删空保存清空（按用户 `#35`–`#39` 反馈收敛为单输入框极简弹窗）；`dnssvc/usecase/service_test.go` 与 `handler/dns/dns_test.go` 验证无网关或网关未启用 DNS-01 时可独立配置并操作 DNS，网关处于 `dns`/`http-dns` 时清空返回 409 `dns_token_in_use_by_gateway`；更换 Token 且 `gateway_uses_dns01 === true` 时前端弹出 `toast.warning` 提醒前往网关重新部署。 |
| A03 | 通过 | `GatewayDetail.vue`「域名证书策略」卡片与 `GatewayConfigEditDialogs.vue` 编辑模态窗均已移除独立的 Cloudflare DNS API Token 展示与录入项，仅在卡片「ACME 配置」字段值后提供「前往域名管理配置」链接；`gatewayConfigForm.test.ts` 与 `GatewayConfigEditDialogs.test.ts` 验证未配置项目 Token 时阻止切换 `dns`/`http-dns`、且提交载荷永不携带 `dns_api_token`；`gateway/usecase/service_test.go` 验证切回 `http`/空配置不清空项目 Token 且 `/dns` 持续可用。 |
| A04 | 通过 | `deployment/usecase/gateway_token_live_read_test.go` 与 `gateway_enrichment_test.go` 验证部署入队、预览与执行实时读取 `project_dns_config` 注入 `CF_DNS_API_TOKEN` 且 `effective_plan_hash` 一致；`route/usecase/*_test.go` 验证 `DNS01Available` 与路由校验改读项目 DNS Token；`project_initialization/usecase/service_test.go` 验证同事务写入 `project_dns_config` 并支持系统默认 Token；`project_handover/usecase/service_test.go` 验证顶层 `dns` 节导出（不含旧字段 `encrypted_dns_api_token`）、校验与导入恢复。 |
| A05 | 通过 | `DNSPage.vue` `dns_not_configured` 空态跳转至 `/p/:projectId/dns/domains`；`DNSDomainsPage.vue` 空态直接打开 `DNSTokenDialog`；`InitializationStepGateway.vue` 补充项目级凭据说明；`zh-CN.ts` 与 `en-US.ts` 中英文文案齐备，核对无旧引导或无用死键残留。 |
| A06 | 通过 | 活文档 `docs/handbook/guides/{dns,gateway,certificates}.md`、`docs/handbook/reference/{cli,mcp}.md` 与 `docs/README.md` 已同步更新；主责独立运行 `task check`、全量 `go test -count=1 ./cmd/... ./internal/... ./sql`、前端 `lint:fix` / `format:fix` / `typecheck` / `test` 与 `git diff --check` 全部通过。 |

## Check results / 检查结果

| 命令或检查 | 实际结果或未运行原因 |
| --- | --- |
| `cd web && corepack pnpm lint:fix && corepack pnpm format:fix && corepack pnpm typecheck && corepack pnpm test` | 通过（exit 0，`130 passed (130)` 测试文件 / `436 passed (436)` 用例，零警告） |
| `task check`（含 `vue-tsc`、`eslint`、`prettier --check`、`golangci-lint config verify / fmt --diff / run`） | 通过（exit 0，`0 issues.`） |
| `go test -count=1 ./cmd/... ./internal/... ./sql` | 通过（exit 0，全量 Go 包全部通过，含 `database`、`dnsrepo`、`gatewayrepo`、`dnssvc`、`gatewaysvc`、`deploymentsvc`、`routesvc`、`project_initialization`、`project_handover`、`handler/dns`、`handler/gateway`、`middleware`、`mcp/orbit`、`cli`、`bootstrap`） |
| `git diff --check` | 通过（exit 0，无空白或行尾错误） |
| 浏览器实机渲染与真实 Cloudflare / Traefik DNS-01 签发联调 | 未运行（按仓库约定未启动开发服务器且不操作外部 Cloudflare / 真实 Traefik 实例；外部协议与部署注入行为已由单元与集成夹具测试覆盖） |

## Risks and conclusion / 风险与结论

- **剩余风险与注意事项**：
  - 更换项目 Cloudflare DNS API Token 不会自动重启已运行的 Traefik 网关容器；界面已在 `gateway_uses_dns01 === true` 时给出 `toast.warning` 提醒，运维仍需手动重新部署网关使新 `CF_DNS_API_TOKEN` 生效。
  - 更换为不同账号或权限范围的 Token 后，原已启用的域名白名单可能出现 Cloudflare 不可访问项，可通过阶段 1 域名管理页的「移除」操作清理。
  - MySQL 与 PostgreSQL 真实引擎未在本地直接执行 `000076` 迁移（SQLite 与 `sql/schema/mysql.sql` 外键一致性已通过单测校验，MySQL/PostgreSQL SQL 语法与回滚顺序已通过静态审查），建议在目标数据库环境首次升级前常规备份。
  - 浏览器端视觉与交互尚未在运行态实测，建议后续部署或联调时抽检域名管理页 Token 模态窗、网关证书只读状态及初始化默认 Token 流程。
- **结论**：阶段 2（`A01`–`A06`）全部达到验收标准，已获用户（Conflua 消息 `#43`、`#53`）确认并授权提交。
