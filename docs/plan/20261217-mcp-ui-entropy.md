# Plan: `mcp` 后端与 `shared-ui` / `composables` 前端基础设施熵减（2026-12-17）

- **状态**: Accepted
- **关联意图**: [20261217-mcp-ui-entropy.md](../intent/20261217-mcp-ui-entropy.md)
- **协作分工（写范围严格隔离）**:
  - **T01（`@后端开发`，任务 `0SJ8RJZMR0218`）**: `internal/api/mcp/orbit/**` 与 `internal/infrastructure/mcp/orbit/**` 安全/崩溃/事务/分页/客户端加固与行为单测补齐。
  - **T02（`@前端开发`，任务 `0SJ8RK06M03CR`）**: `web/src/utils/request.ts`、`web/src/utils/time.ts`、删除死文件 `web/src/utils/dag.ts`、`web/src/api/service/service.ts`（仅 `list` 可选 `signal`）、`web/src/composables/{useTheme,useToast,useStatusAsync,useRouteTargetServices}.ts`、`web/src/components/ui/**`、`web/src/i18n/locales/{zh-CN,en-US}.ts`（仅通用共享 UI 键）及轻量零警告单测。
  - **T03（`@产品`，验收与门禁收口）**: 审查真实 diff、独立复跑 4 项全量门禁、落盘验证报告并按单域提交回归 `develop`。

## 后端任务项（A01–A03）

### A01（P0 密钥防泄密、panic 恢复、固定域防越权与事务边界修复）
1. **阻断 `DNSApiToken` / `CF_DNS_API_TOKEN` 明文泄露（`cd_mapper.go`、`cd_runtime_tools.go`）**：
   - `cd_mapper.go` `deploymentOutput` 对 `value.OptionsJSON` 脱敏：解析 `deploymentdto.DeployOptionsJSON`，若含 `GatewayConfig` 则清空 `DNSApiToken` 后重新序列化（不破坏非网关部署及其他选项字段；JSON 解析失败时返回 `""` 或安全占位，绝不透出原文）。
   - `cd_runtime_tools.go` `orbit_verify_deployment`（`detail=true`）对 `result.Evidence` 脱敏：将 `evidence["deployment"]`（若为 `model.Deployment` 或 `*model.Deployment`）转为脱敏后的 `deploymentOutput`，并递归/字符串脱敏 `evidence` 中的 `CF_DNS_API_TOKEN` 环境变量值（不修改 `detail=false` 摘要结构）。
2. **`registerTool` panic 恢复（`registry.go`）**：
   - 在 `registerTool` 包裹工具执行的外层（位于 `addWriteTool` 的 `RunInTransaction` 之外，确保事务回滚先执行）添加 `defer recover()`，将 panic 转为 `toolError(apperror.New(apperror.KindInternal, "Internal server error."))`（不泄露 panic 内容至外部响应，可通过标准库 `slog.Default().Error(...)` 记录工具名与堆栈）。
3. **`orbit_copy_service` 固定域防越权（`cd_service_tools.go`、`scope.go`）**：
   - 在 `orbit_copy_service` 开头校验 `c.isScopeFixed()`，若为 `true` 则返回 `apperror.NewWithCode(apperror.KindForbidden, codeProjectScopeFixed, "Project scope cannot be changed for this MCP connection")`。
4. **移除跨外部进程持 DB 事务（`ci_config_tools.go`）**：
   - 将 `orbit_create_repository` 与 `orbit_update_repository` 从 `addWriteTool` 切换为 `addExternalWriteTool`（`orbit_delete_repository` 保留 `addWriteTool`）。

### A02（P1 溢出/同步/分页/客户端与契约卫生）
1. **`orbit_wait_deployment` 溢出修复（`cd_deployment_tools.go`）**：`TimeoutSeconds` 改 `*int32` 并在描述中注明 `1..1800`（默认 300），避免 64 位乘法回绕。
2. **同步读取 `actorUserId()`（`server.go`、`scope.go` 及各 tools 文件）**：`NewServer` 中 trim 固定 `deps.ActorUserId`，新增线程安全的 `c.actorUserId()` 方法替换直接读取 `c.deps.ActorUserId`。
3. **`orbit_list_applications` 分页对齐（`cd_application_tools.go`）**：新增可选 `page`、`per_page`、`search` 输入并返回 `page`、`per_page`、`total`（保持扁平 JSON Schema 与既有单测同步）。
4. **`internal/infrastructure/mcp/orbit/client.go` 防御加固**：`Connect` 校 `server == nil`；`CallTool` 将空/空白/`"null"` 参数规范化为 `map[string]any{}` 并校 `result == nil`；`Close()` 补 nil 守卫；`ListTools` 沿 `NextCursor` 分页读全全部工具。
5. **契约与卫生收口**：`gatewayOutput` 补充安全回读字段 `rest_ready_timeout_seconds`、`acme_profile`、`acme_email`、`has_dns_api_token`（严禁返回原始 `dns_api_token`）；`orbit_update_route` 补空更新校验；`cd_application_tools.go` 消除 `(*initial)["id"].(string)` 非安全断言；`types.go` 补 `ServiceCopyService`/`ServiceStatusCheck` 编译期断言；清理 `cd_mapper.go` 冗余 `int(...)` 强转。

### A03（单测补齐）
- 新增/扩展测试覆盖：`deploymentOutput` & `orbit_verify_deployment` 脱敏 `DNSApiToken`/`CF_DNS_API_TOKEN`、`registerTool` panic 恢复（含 `addWriteTool` 回滚）、`orbit_copy_service` `ScopeFixed` 拒绝、`orbit_create/update_repository` 不启 SQL 事务、`orbit_wait_deployment` 边界与 `cd_deployment_tools`、`cd_runtime_tools`（含 `orbit_verify_deployment`）、`orbit_list_applications` 分页、`orbit_update_route` 空更新、`gatewayOutput` 回读与 `infrastructure/mcp/orbit/client_test.go`（空/`null` 参数、`isError=true`、nil `Close`、`NextCursor` 分页）。

## 前端任务项（A04–A05）

### A04（P0 `request.ts` / `MarkdownContent` / `useTheme` / `ComboboxSelect` / `useRouteTargetServices` 修复）
1. **`web/src/utils/request.ts`**：在响应错误拦截器最顶部检查 `if (axios.isCancel(error) || error.code === 'ERR_CANCELED') { return Promise.reject(error); }`，防止将已取消请求误改为 `network_error`；导出共享 `isAbortError(error: unknown): boolean`；完整保留既有错误文案与 401 `contract_mismatch` 边界。
2. **`web/src/components/ui/MarkdownContent.vue`**：收紧 DOMPurify 白名单（禁止 `<form>`/`<input>`/`<button>`/`<select>`/`<textarea>`/`<style>`/`<img>`/`<svg>`/`<math>`/`<iframe>`/`<object>`/`<embed>` 及 `data-*`、`style`）；通过自定义 `marked` link renderer 或 DOMPurify hook 仅允许 `http:`/`https:`/`mailto:` 链接并为 `http(s):` 外链附加 `target="_blank" rel="noopener noreferrer"`。
3. **`web/src/composables/useTheme.ts`**：将单例 `watch` 放入 `effectScope(true).run(...)` 防组件卸载致主题失效；补 `typeof window !== 'undefined' && typeof window.matchMedia === 'function'` 守卫与 `localStorage` `try/catch`。
4. **`web/src/components/ui/ComboboxSelect.vue`**：改为 `watch([selectedLabel, open], ...)` 确保未选中关闭时复原 `searchTerm` 且关闭时同步 `selectedLabel`；启用 `defineOptions({ inheritAttrs: false })` 将 `id`/`aria-label`/`aria-describedby` 与 `:aria-invalid="invalid ? 'true' : undefined"` 透传至 `<ComboboxInput>`（`class`/`style` 留给 `<ComboboxAnchor>`）；本地化硬编码中文并补触发按钮 `aria-label` 与图标 `aria-hidden="true"`。
5. **`web/src/composables/useRouteTargetServices.ts` & `web/src/api/service/service.ts`**：`serviceApi.list` 补可选 `signal?: AbortSignal`（未传严格省略 `signal` 键）；`useRouteTargetServices` 补 `requestSeq`/`AbortController`/`onScopeDispose` 中止与错态清空。

### A05（P1 共享 UI 组件与工具修正、删死代码与轻量零警告单测）
1. **`SensitiveValue.vue`**：移除硬编码 `text-foreground` 以继承父级语义色；本地化默认显隐标签；补 `:aria-pressed="isVisible"` 与图标 `aria-hidden="true"`。
2. **`SelectControl.vue`**：`showClearButton` 排除 `disabled`、`null` 与 `modelValue === resetValue` 并同步控制 `gap-10`；补 `:aria-invalid="invalid ? 'true' : undefined"`、将 `class`/`style` 留给外层 wrapper、`id`/`aria-*` 透传给 `SelectTrigger`；本地化默认占位符并补图标 `aria-hidden="true"`。
3. **`ListPagination.vue`**：全部按钮补 `type="button"`、图标补 `aria-hidden="true"`、省略号改 `<span aria-hidden="true">...</span>`、外层改 `<nav :aria-label>`、`<SelectControl>` 补 `:aria-label`、`change-page-size` 校 `next > 0 && next !== props.pageSize`、精简重复模板（保留 `total` prop）。
4. **`SearchControl.vue` / `MonacoEditor.vue` / `AppTruncatedText.vue` / `DetailInfoCard.vue` / `AppBreadcrumb.vue` / `AppSpinner.vue` / `AppClearButton.vue` / `AppDrawer.vue` / `AppToaster.vue`**：
   - `SearchControl.vue` Enter 补 IME 组合态检查（`event.isComposing || event.keyCode === 229`）与图标 `aria-hidden="true"`。
   - `MonacoEditor.vue` `editorInstance` 改 `shallowRef`、`onBeforeUnmount` 清空、移除死 prop `placeholder`。
   - `AppTruncatedText.vue` 守卫 `typeof ResizeObserver !== 'undefined'`；`DetailInfoCard.vue` 编辑按钮补 `type="button"` 与图标 `aria-hidden="true"`；`AppBreadcrumb.vue` 末项补 `aria-current="page"` 与稳定 key；`AppClearButton`/`AppDrawer`/`AppToaster` 装饰图标补 `aria-hidden="true"`（保留 `AppTooltip.vue` 独立 `<TooltipProvider>`）。
5. **`useStatusAsync.ts` / `useToast.ts` / `time.ts` / 删死文件 `dag.ts`**：
   - `useStatusAsync.ts` 补单调 `seq` 竞态保护并移除无条件 `console.error`。
   - `useToast.ts` 改单调整数 `nextId++`、限最大队列 5 条、暴露 `clear()`。
   - `time.ts` 校验非法日期（`formatTime`/`formatRelativeTime` 返 `'-'`、`formatDuration` 返 `''`）、引入 `dayjs/locale/zh-cn` 并随 `onLocaleChange` 同步、本地化 `formatDuration` 单位、移除死导出 `toUTC`；删除死文件 `web/src/utils/dag.ts`。
6. **补齐轻量零警告单测**：
   - 新增：`SelectControl.test.ts`、`ListPagination.test.ts`、`SensitiveValue.test.ts`、`AppDialog.test.ts`、`useToast.test.ts`、`useTheme.test.ts`、`useRouteTargetServices.test.ts`、`useStatusAsync.test.ts`。
   - 扩展：`MarkdownContent.test.ts`、`fieldControls.test.ts`、`request.test.ts`、`time.test.ts`。

## 验证矩阵
1. `task check`
2. `go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`
3. `Set-Location web; corepack pnpm test --reporter=default --silent=false --no-color`（必须 0 warnings）
4. `git diff --check`
