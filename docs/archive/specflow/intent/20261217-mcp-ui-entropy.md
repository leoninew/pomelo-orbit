# Intent: `mcp` 后端与 `shared-ui` / `composables` 前端基础设施熵减（2026-12-17）

- **状态**: Accepted
- **工作区 / 分支基线**: `D:/SourceCodes/mywork/pomelo-orbit`，直接基于 `develop` @ `81765735` 推进（不新开分支）
- **背景与目标**:
  1. **后端 `mcp` 安全、崩溃与事务边界加固**：
     - 阻断 `deploymentOutput`（`options_json`）在 7 个 MCP 工具及 `orbit_verify_deployment`（`detail=true` `evidence`）中泄露明文 Cloudflare `DNSApiToken` / `CF_DNS_API_TOKEN`；
     - 在 `registerTool` 增加 `defer recover()` 防止任一 MCP 工具 panic 绕过 Gin Recovery 导致整进程（HTTP + Worker）崩溃；
     - 在 `orbit_copy_service` 拦截 `ScopeFixed: true` 会话的跨项目写越权；
     - 将 `orbit_create_repository` 与 `orbit_update_repository` 从 `addWriteTool` 切换至 `addExternalWriteTool`，消除跨外部 `git`/Docker 子进程持 SQL 写事务锁风险；
     - 修复 `orbit_wait_deployment` 64 位 `time.Duration` 溢出、同步 `actorUserId()` 并发读写、`orbit_list_applications` 静默截断、`infrastructure/mcp/orbit/client.go` 空指针/参数规范化/工具分页、`gatewayOutput` 回读字段、`orbit_update_route` 空更新校验及大面积 MCP 行为测试空白。
  2. **前端 `shared-ui` / `composables` / `utils` 根因缺陷修复与安全加固**：
     - 修复 `web/src/utils/request.ts` 将已中止 Axios `CanceledError` 误改为 `ApiError('network_error')` 导致全仓 10+ 视图 `isAbortError()` 失效的问题；
     - 收紧 `MarkdownContent.vue` DOMPurify 白名单，阻止未信任 LLM/工具输出中的 `<form>`/`<input>`/`<img>`/`<style>` 钓鱼、数据外泄与 CSS 注入，并限制链接协议与补齐 `target="_blank" rel="noopener noreferrer"`；
     - 修复 `useTheme.ts` 单例 `watch` 绑定首个调用者组件作用域致卸载后主题永久失效的问题及 `matchMedia`/`localStorage` 异常防护；
     - 修复 `ComboboxSelect.vue` 未选中关闭残留输入文本与无障碍属性转发、`useRouteTargetServices.ts` 多页轮询缺取消/序号/卸载防护；
     - 修正 `SensitiveValue`、`SelectControl`、`ListPagination`、`useStatusAsync`、`useToast`、`time.ts`、`SearchControl`、`MonacoEditor`、`AppTruncatedText`、`DetailInfoCard`、`AppBreadcrumb`、`AppSpinner` 的颜色继承、IME、失效日期、死代码（删 `dag.ts` 与 `toUTC`）与硬编码中文，并补齐共享 UI 零警告单测。

## 控制边界与保护不变量（严禁破坏）
1. **不动历史迁移与协议**：不修改 `sql/`、`proto/`、`web/src/gen/*`。
2. **后端 MCP 保护不变量**：
   - 保持 6 个工具集（`core`/`ci_config`/`ci_run`/`cd_config`/`cd_deploy`/`cd_ingress`）、`ReadOnly` 隔离、`orbit_select_project` 保留 `addReadTool`、`requireReadyEnvironment` 保持仅检环境存在（不阻塞新节点接入）、`ActorAuthenticator` 仅在 `tools/call` 校验且钉住会话身份。
   - 保持扁平 JSON Schema 与 `internal/infrastructure/mcp/orbit` 不反向依赖 `internal/api/mcp/orbit`；绝不泄露 `EncryptedData`/SSH 私钥/`cert_key`/`dns_api_token`/秘密变量/原始内部错误。
3. **前端共享 UI 保护不变量（全局高扇出，严禁破坏任何视图）**：
   - 严禁破坏 `web/src/style.css` 全部 `.app-*` CSS 类契约与所有 26 个 `components/ui/*` 组件既有 props / emits / slots / expose 签名（`ListPagination` 保留 `total` prop、`AppInput` 保留原生 `input` 冒泡事件、`ComboboxSelect` 保留加载 options 不触发 `search`、`AppBadge` 保留 `.app-status-badge` + `data-tone`、`MonacoEditor` 保留 raw `IStandaloneCodeEditor` `@mount`）。
   - `AppTooltip.vue` 保留独立可用的 `<TooltipProvider>` 以免破坏脱离 `App.vue` 挂载的 30+ 视图单测。
   - `request.ts` 保留 `request.test.ts` 锁定的精确错误文案（`服务响应格式异常`/`登录已过期，请重新登录`/`网络连接失败，请检查网络设置`）与 401 `contract_mismatch` 边界；`serviceApi.list` 新增可选 `signal` 未传时必须省略 `signal` 键。
   - 保持非代码 UI 文字 >=14px，全部单测零警告。
