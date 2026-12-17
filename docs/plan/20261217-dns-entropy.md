# Plan: `dns` 领域架构与代码熵减（2026-12-17）

- **状态**: Accepted
- **关联意图**: [20261217-dns-entropy.md](../intent/20261217-dns-entropy.md)
- **协作分工（写范围严格隔离）**:
  - **T01（`@后端开发`，任务 `0SJ81MGDG02JQ`）**: `dns` 后端用例、Cloudflare 客户端、HTTP Handler、Bootstrap `MutatingUnitOfWork` `skipPaths`、MCP 编译期断言与全量单测。
  - **T02（`@前端开发`，任务 `0SJ81MGX8032D`）**: `dns` 前端 API 客户端、`DNSPage.vue` 拆解与竞态/交互/a11y/i18n 修复、移除直接 `reka-ui` 引用与轻量零警告单测。
  - **T03（`@产品`，验收与门禁收口）**: 审查真实 diff、独立复跑 4 项全量门禁、落盘验证报告并按单域提交回归 `develop`。

## 后端任务项（A01–A02）

### A01（P0 安全与可靠性加固）
1. **`cloudflare/client.go` URL 转义、分页上限、nil 防护与 `3xx` 分类修复**：
   - 新增路径构造辅助（`url.PathEscape(zoneId)` / `url.PathEscape(recordId)`），消除 authenticated HTTP 请求路径拼接注入风险。
   - `ListZones` 施加最大页数上限（`maxZonePages = 100`）：`page >= response.ResultInfo.TotalPages || len(response.Result) == 0` 正常结束，若仍有后续页且达上限则返回 `apperror.KindUnavailable`。
   - `Client.request` 增加 `c == nil || c.http == nil` fail-closed 防护（返回 `KindInternal`）；`body == nil` 时传 `nil` `io.Reader`；响应 `defer` 在 `Close()` 前做有界 `io.Copy(io.Discard, io.LimitReader(resp.Body, maxResponseBytes))` 利于 keep-alive 复用；提取 `const maxResponseBytes = 4 << 20` 与公共 `recordMutationBody` 结构体；将 `< 200 || (300..399)` 映射为 `apperror.KindUnavailable`（先于 `4xx` 校验分支）；`4xx` JSON `failure.Errors[0].Code > 0` 才格式化 `(error %d)`，避免输出 `(error 0)`。
2. **`dnssvc/service.go` nil 依赖防护与统一参数 trim**：
   - `tokenForUser` 先检查 `s.project == nil || s.gateway == nil || s.provider == nil`（返回 `KindInternal`），将 `projectId = strings.TrimSpace(projectId)` 写回后再查 `Project`/`IsProjectMember`/`GatewayConfigByProject`。
   - `ListRecords` / `CreateRecord` / `UpdateRecord` / `DeleteRecord` 统一 trim `zoneId`、`recordId`、`recordType` / `input.Type`。
3. **HTTP UoW 防御纵深（`bootstrap/http.go`）**：
   - 将 `"/api/dns/zone/:zone_id/record"` 与 `"/api/dns/zone/:zone_id/record/:record_id"` 加入 `MutatingUnitOfWork` `skipPaths`，并在 `internal/bootstrap/http_transaction_test.go` 补充验证，确保不依赖 `routes.go` 注册顺序即可避免跨 Cloudflare 外部 I/O 持有数据库事务。

### A02（P1 契约卫生、MCP 断言与三层单测补齐）
1. **`handler/dns/dns.go`**：对 `project_id`/`zone_id`/`record_id`/`type` 统一 trim；`ListRecords` 分页字段与 `recordResponse` 的 `Ttl` 使用安全 `clampInt32` 避免极端值溢出。
2. **`internal/api/mcp/orbit/types.go`**：补齐 `_ DNSService = dnssvc.Service{}` 编译期接口断言。
3. **补齐三层单测**：
   - `internal/infrastructure/external/cloudflare/client_test.go`：补 `3xx -> KindUnavailable`、`ListZones` 页数超限与空页提前终止、`url.PathEscape`、`404 -> KindNotFound`、非 81053 4xx code 与 `code == 0`、`ListRecords` 异常 type 防护、`nil` client 防护。
   - `internal/application/dns/usecase/service_test.go`：补 `UpdateRecord` 拒绝 `!Proxiable` 开启代理、空 `projectId`、带空白 `projectId`、`Project`/`GatewayConfigByProject` `ErrNotFound`、非法 `zoneId`/`recordId`、`page`/`perPage` 越界、不支持的 `CreateRecord` `Type` 与零值 `Service{}` fail-closed。
   - `internal/api/http/handler/dns/dns_test.go`：补齐全部 5 个认证端点单测（`ListZones`、`ListRecords` 转发与分页、`CreateRecord` 400/201、`UpdateRecord` 400/200 含 `proxied: false`、`DeleteRecord` 204）与关键错误码映射（`dns_not_configured`、`dns_permission_denied`、403/404/429/503）。

## 前端任务项（A03–A04）

### A03（P0 API 编码/取消、竞态/重试/null 强转修复与弹窗提交/互斥守卫）
1. **`web/src/api/dns/dns.ts`**：
   - `listRecords`/`createRecord`/`updateRecord`/`deleteRecord` 对 `zoneId`/`recordId` 使用 `encodeURIComponent`。
   - 全部 5 个方法支持可选尾参 `signal?: AbortSignal`，未传 `signal` 时省略 Axios config 中的 `signal` 键以保证调用方与单测兼容。
2. **`web/src/views/dns/DNSPage.vue` 异步与状态修复**：
   - 为 `loadProject` 与 `loadRecords` 接入 `AbortController`（切换项目、Zone、类型、搜索、分页、页大小或组件卸载时中止旧请求并识别 `isAbortError` 静默忽略）。
   - 分离 Zone 加载错态与记录列表错态（或区分 `errorStage: 'zones' | 'records'`），记录加载失败点击重试仅重拉 `loadRecords()`，不再清空已选 Zone、搜索词与页码；无活跃项目时清晰提示 `dns.selectProject` 不误触发错误。
   - 消除 `String($event)` 对 `null`/`undefined` 的字面量强转：仅接收有效非空字符串，空值安全忽略或归空，绝不持久化 `'null'` 或请求 `/api/dns/zone/null/record`。
   - 引入统一 `busy` 守卫（`saving || creating || deleting`）并结合 `zonesLoading`：操作中禁用行内编辑/删除、新增按钮、Zone/Type 选择器与搜索；`selectZone`/`selectType`/`searchRecords`/`changePage`/`changePageSize` 在 `busy` 或无变化/越界时直接短路；`<ListPagination>` 仅在 `!loadError && records.length > 0` 渲染。
   - 表单弹窗与删除弹窗关闭、切换 Zone/项目时统一清错并重置受控态；Busy 时阻止关闭。

### A04（P1 拆解巨石页、移除 Reka 原语、a11y/i18n 收口与轻量零警告单测）
1. **拆解 `DNSPage.vue`**：
   - 抽离 `web/src/views/dns/components/DNSRecordFormDialog.vue`（创建/编辑共享受控弹窗，`<form novalidate @submit.prevent>` 内包含提交触发使 Enter 键可稳定提交；编辑态只读展示记录 `name` 与 `type`；创建态 `type` 补必填 `*`；必填输入补 `required`/`aria-required`、统一 TTL 提示/错显顺序与动态错误 key；`:confirm-label` 对应 `common.create`/`common.save`）。
   - 抽离 `web/src/views/dns/components/DNSRecordDeleteDialog.vue`（受控删除确认弹窗，Busy 禁关、展示记录名与内联提交错显）。
2. **清理 Reka 原语、a11y 与 i18n**：
   - 移除 `DNSPage.vue` 中直接导入的 `reka-ui` `ToolbarRoot`，替换为语义化 `<div class="app-toolbar-scroll" role="toolbar" :aria-label="t('dns.toolbar')">`。
   - `zoneOptions` 改为 `computed`，`ComboboxSelect` 绑定 `:aria-label="t('dns.zone')"`，`SelectControl` 绑定 `:aria-label="t('dns.type')"`；所有非提交 `<button>` 补 `type="button"`；错误提示安全回退 `error.message || t('dns.loadFailed')`。
   - 仅在 `web/src/i18n/locales/{zh-CN,en-US}.ts` 的 `dns.*` 区块移除真正未使用的 `scopeHint`、`editHint` 与冗余 `retry`（页面改用 `common.retry`），保留 `dns.zone`（供 `aria-label` 使用）及所有业务错误/操作文案。
3. **补齐轻量零警告单测**：
   - 扩展 `web/src/api/dns/dns.test.ts`（覆盖 5 个方法、`encodeURIComponent` 与 `signal`）。
   - 新增 `web/src/views/dns/components/DNSRecordFormDialog.test.ts`、`DNSRecordDeleteDialog.test.ts`、`web/src/views/dns/DNSPage.test.ts`（覆盖项目/Zone 切换取消、记录重试不丢 Zone、null 忽略、busy 互斥、Enter 提交、`dns_not_configured` `/gateway` 链接与删末页回退）。

## 验证矩阵
1. `task check`
2. `go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`
3. `Set-Location web; corepack pnpm test --reporter=default --silent=false --no-color`（必须 0 warnings）
4. `git diff --check`
