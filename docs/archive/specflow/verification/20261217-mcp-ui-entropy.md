# Verification: `mcp` 后端与 `shared-ui` / `composables` 前端基础设施熵减（2026-12-17）

- **验收结论**: Accepted
- **验证日期**: 2026-12-17
- **工作区 / 基线**: `D:/SourceCodes/mywork/pomelo-orbit`（`develop` @ `81765735`）
- **关联文档**:
  - Intent: [20261217-mcp-ui-entropy.md](../intent/20261217-mcp-ui-entropy.md)
  - Plan: [20261217-mcp-ui-entropy.md](../plan/20261217-mcp-ui-entropy.md)
  - Tasks: [T01](../task/20261217-mcp-ui-entropy/T01-backend-mcp-entropy.md) / [T02](../task/20261217-mcp-ui-entropy/T02-frontend-shared-ui-entropy.md) / [T03](../task/20261217-mcp-ui-entropy/T03-lead-review-and-gates.md)

## 1. Diff 与边界审查结论
- **后端 `mcp`（`T01`）**：
  - `cd_mapper.go` `deploymentOutput` 解析 `deploymentdto.DeployOptionsJSON` 清空 `GatewayConfig.DNSApiToken` 后重序列化（解析失败不透原文）；`cd_runtime_tools.go` `orbit_verify_deployment`（`detail=true`）将 `evidence["deployment"]` 映射为脱敏 `deploymentOutput`，并在审查补充中将 `sanitizeEvidenceValue` 扩展至覆盖具名结构体与类型化切片（JSON 往返递归脱敏）及 `CF_DNS_API_TOKEN`/`dns_api_token`/`DNSApiToken`/`{key, value}` 环境变量对象。
  - `registry.go` `registerTool` 外层（`addWriteTool` 事务之外确保先回滚）加 `defer recover()` 记录工具名与堆栈并返回 `toolError(KindInternal)`。
  - `cd_service_tools.go` `orbit_copy_service` 拦截 `c.isScopeFixed()` 返回 `project_scope_fixed` 禁止固定域跨项目复制；`ci_config_tools.go` 将 `orbit_create_repository` 与 `orbit_update_repository` 从 `addWriteTool` 切换为 `addExternalWriteTool`。
  - `orbit_wait_deployment` `TimeoutSeconds` 改 `*int32` 防溢出；`NewServer` trim 固定 `ActorUserId` 并统一走线程安全 `c.actorUserId()`；`orbit_list_applications` 补分页与 `search`；`infrastructure/mcp/orbit/client.go` 补 `server`/`result`/`Close` nil 守卫、空/`null` 参数规范化与 `ListTools` `NextCursor` 分页；`gatewayOutput` 补安全回读字段、`orbit_update_route` 补空更新校验、`types.go` 补 `ServiceCopyService`/`ServiceStatusCheck` 编译期断言；新增 `cd_runtime_tools_test.go` 并扩展全套测试。
- **前端 `shared-ui` / `composables` / `utils`（`T02`）**：
  - `web/src/utils/request.ts` 在响应错误拦截器顶部透传 `axios.isCancel(error) || error.code === 'ERR_CANCELED'` 并导出共享 `isAbortError`，彻底消除全局取消请求被误改写为 `network_error` 的根因缺陷，保留既有锁定文案与 401 契约。
  - `MarkdownContent.vue` 收紧 DOMPurify 白名单（禁 `form`/`input`/`button`/`select`/`textarea`/`style`/`img`/`svg`/`math`/`iframe`/`object`/`embed` 及 `style`/`data-*`），并经 `RETURN_DOM_FRAGMENT` 后处理强制白名单与链接协议限制（仅允许 `http:`/`https:`/`mailto:`，`http(s):` 外链补 `target="_blank" rel="noopener noreferrer"`）。
  - `useTheme.ts` 将单例 `watch` 移入 `effectScope(true)` 并守卫 `matchMedia` 与 `localStorage`；`ComboboxSelect.vue` 修复未选中关闭复原 `searchTerm` 与属性透传至 `<ComboboxInput>`；`useRouteTargetServices.ts` & `serviceApi.list` 补 `AbortSignal`/`requestSeq`/`onScopeDispose`。
  - 修正 `SensitiveValue`（去 `text-foreground` 继承父色、本地化、`:aria-pressed`）、`SelectControl`（`modelValue === resetValue` 隐藏清除按钮与 `gap-10`、`:aria-invalid`、分离 wrapper/trigger attrs）、`ListPagination`（`type="button"`、`<nav>`、省略号改 `<span>`、`change-page-size` 守卫）、`SearchControl`（IME Enter 守卫）、`MonacoEditor`（`shallowRef` + 卸载清 + 删死 prop `placeholder`）、`AppTruncatedText`（`ResizeObserver` 守卫）、`useStatusAsync`（单调 `seq` + 去 `console.error`）、`useToast`（单调整数 ID + 上限 5 + `clear()`）、`time.ts`（非法日期处理、`dayjs/locale/zh-cn` 同步、本地化 `formatDuration`、删死导出 `toUTC`）并删除死文件 `web/src/utils/dag.ts`；新增 8 组 + 扩展 4 组零警告单测。
- **控制边界**：未改动 `sql/`、`proto/`、`web/src/gen/*`、`web/src/views/*`、`internal/bootstrap/`、`internal/application/`；`web/src/components/ui/` 非测试文件 0 处硬编码中文，全仓既有 538 个前端测试零破坏。

## 2. 独立全量门禁实跑记录
1. `task check`：**PASS**（`vue-tsc --noEmit`、`eslint`、`prettier --check`、`golangci-lint run`: `0 issues.`，耗时 1m32s）
2. `go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`：**PASS**（全量 Go 包通过，耗时 58s）
3. `Set-Location web; corepack pnpm test --reporter=default --silent=false --no-color`：**PASS**（**166 passed (166) / 538 passed (538)，0 warnings**，耗时 18s）
4. `git diff --check`：**PASS**（0 issues）
