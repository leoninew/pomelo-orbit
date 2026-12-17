# Task T02: `dns` 前端熵减与缺陷修复

- **状态**: Accepted
- **负责人**: `@前端开发` (`0SJ0T6H5401DJ`)
- **Conflua 任务 ID**: `0SJ81MGX8032D`
- **分配编号**: `T02-r1-20261217-1315`
- **计划参考**: [20261217-dns-entropy.md](../../plan/20261217-dns-entropy.md)

## 写文件范围（严格边界，禁止触碰后端文件）
- `web/src/api/dns/dns.ts`
- `web/src/api/dns/dns.test.ts`
- `web/src/views/dns/DNSPage.vue`
- `web/src/views/dns/DNSPage.test.ts`（新增）
- `web/src/views/dns/dnsRecordForm.ts` / `dnsRecordForm.test.ts`（按需增强）
- `web/src/views/dns/dnsZone.ts` / `dnsZone.test.ts`（按需）
- `web/src/views/dns/components/DNSRecordFormDialog.vue`（新增）
- `web/src/views/dns/components/DNSRecordFormDialog.test.ts`（新增）
- `web/src/views/dns/components/DNSRecordDeleteDialog.vue`（新增）
- `web/src/views/dns/components/DNSRecordDeleteDialog.test.ts`（新增）
- `web/src/i18n/locales/zh-CN.ts`（仅限 `dns.*` 区块）
- `web/src/i18n/locales/en-US.ts`（仅限 `dns.*` 区块）
- 本任务文档回填：`docs/task/20261217-dns-entropy/T02-frontend-dns-entropy.md`

## 明确禁止修改
- `web/src/gen/*`、`web/src/components/ui/*`、`internal/`、`proto/`、`sql/`、`docs/intent/`、`docs/plan/`、`docs/verification/`
- 不要新开 git 分支，不要 `git commit` 或 `git push`
- 保持 `pomelo_orbit_dns_zone_id:${projectId}` 存储键、显式布尔 `proxied` 载荷、`ttl = 1`（当 `proxied`）、`dns_not_configured` `/gateway` 链接、`dns_permission_denied` 提示与 `verifyAfterFailure` 语义不变
- 不得直接导入 `reka-ui` primitives；遵循 12px 仅限代码/命令/日志/终端，表格 ID 不截断，仅编写轻量零警告单测

## 实施清单（A03–A04）
1. **A03 — API 编码/取消与 `DNSPage.vue` 竞态/交互修复**：
   - `web/src/api/dns/dns.ts`：`listRecords`/`createRecord`/`updateRecord`/`deleteRecord` 对 `zoneId`/`recordId` 使用 `encodeURIComponent`；5 个方法均支持可选尾参 `signal?: AbortSignal`，未传 `signal` 时省略 Axios config 中 `signal` 键。
   - `DNSPage.vue`：
     - 为 `loadProject` 与 `loadRecords` 增加 `AbortController` 取消与递增序号 + `onUnmounted` 守卫（识别 `isAbortError` 静默忽略）。
     - 区分 Zone 加载失败与记录列表加载失败：记录加载失败点击重试仅重拉 `loadRecords()`，保留已选 Zone、搜索词、类型筛选与页码。
     - 修复 `selectZone`/`selectType` 对 `null`/`undefined` 的 `String($event)` 强转，绝不持久化 `'null'` 或发起 `/api/dns/zone/null/record`。
     - 增加 `busy`（`saving || creating || deleting`）与 `zonesLoading` 互斥守卫：操作中禁用行内编辑/删除、新增、选择器与搜索，事件处理器在 `busy`/无变化/越界时短路；`<ListPagination>` 仅在 `!loadError && records.length > 0` 显示。
     - 关闭弹窗或切换项目/Zone 时统一重置表单与错误，Busy 时禁关。
2. **A04 — 巨石页拆解、移除 Reka 原语、a11y/i18n 收口与轻量零警告单测**：
   - 抽离共享受控弹窗 `DNSRecordFormDialog.vue`（创建/编辑共用，`<form novalidate @submit.prevent>` 内带提交触发确保 Enter 提交生效；编辑态展示不可变 `name` 与 `type`；创建态 `type` 补必填 `*`；必填项补 `required`/`aria-required`；统一 TTL hint/error 顺序与动态错误 key；`:confirm-label` 绑定 `common.create`/`common.save`）与 `DNSRecordDeleteDialog.vue`（Busy 禁关、内联错显）。
   - 移除 `DNSPage.vue` 对 `reka-ui` `ToolbarRoot` 的直接引用，改为 `<div class="app-toolbar-scroll" role="toolbar" :aria-label="t('dns.toolbar')">`。
   - `zoneOptions` 改 `computed`、`ComboboxSelect` 绑定 `:aria-label="t('dns.zone')"`、`SelectControl` 绑定 `:aria-label="t('dns.type')"`；所有非提交按钮补 `type="button"`；错显兜底 `error.message || t('dns.loadFailed')`。
   - 仅在 `zh-CN.ts`/`en-US.ts` `dns.*` 段清理未使用键 `scopeHint`、`editHint` 与冗余 `retry`（页面改用 `common.retry`），确认非测试文件硬编码中文与直接 `reka-ui` 引用均为 0 命中。
   - 扩展 `dns.test.ts`，新增 `DNSRecordFormDialog.test.ts`、`DNSRecordDeleteDialog.test.ts`、`DNSPage.test.ts`（全部轻量零警告）。

## 必跑自验命令（在 `web/` 目录执行）
1. `corepack pnpm format`
2. `corepack pnpm lint:fix`
3. `corepack pnpm typecheck`
4. `corepack pnpm test --reporter=default --silent=false --no-color src/api/dns src/views/dns`（必须 0 warnings）
5. `git diff --check`

## 交付回填区

- **接收记录**：已核对 `T02-r1-20261217-1315`（频道任务 `0SJ81MGX8032D`），基线 `develop` @ `713bea58`，未新开分支，未提交/推送。
- **改动清单（A03–A04）**：
  - `web/src/api/dns/dns.ts`：`records`/`create`/`delete`/`update` 对 `zoneId`/`recordId` 使用 `encodeURIComponent`；5 个方法支持可选尾参 `signal?: AbortSignal`，未传 `signal` 时省略 Axios config 中 `signal` 键。
  - `web/src/views/dns/dnsRecordForm.ts`：补充纯函数 `isAbortError` 并扩展 `DNSRecordErrors` 类型覆盖 `name` 错误键。
  - `web/src/views/dns/components/DNSRecordFormDialog.vue`（新增）：创建/编辑共享受控弹窗，`<form novalidate @submit.prevent>` 内含提交按钮确保 Enter 提交；编辑态只读展示不可变 `type`/`name`；创建态 `type` 补必填 `*`；必填项补 `required`/`aria-required`/`aria-invalid`/`aria-describedby`/`role="alert"`；统一 TTL 错显与 hint 顺序及动态错误 key；`:confirm-label` 绑定 `common.create`/`common.save`；Busy 禁关与关窗重置。
  - `web/src/views/dns/components/DNSRecordDeleteDialog.vue`（新增）：受控删除确认弹窗，Busy 禁关、展示记录名与内联 `role="alert"` 错显。
  - `web/src/views/dns/DNSPage.vue`：移除直接导入的 `reka-ui` `ToolbarRoot`，改为 `<div class="app-toolbar-scroll" role="toolbar" :aria-label="t('dns.toolbar')">`；为 `loadProject`/`loadRecords` 与写操作接入 `AbortController` + 递增序号 + `onUnmounted` 守卫；区分 `errorStage: 'zones' | 'records'`，记录失败重试仅调用 `loadRecords()` 保留已选 Zone/搜索/筛选/页码；消除 `selectZone`/`selectType` 对 `null`/`undefined` 的 `String($event)` 强转；增加 `busy` + `zonesLoading` 互斥守卫与短路；`<ListPagination>` 仅在 `!loadError && records.length > 0` 显示；`zoneOptions` 改 `computed`、`ComboboxSelect` 绑 `:aria-label="t('dns.zone')"`；错误兜底 `error.message || t('dns.loadFailed')`；保持 `pomelo_orbit_dns_zone_id:${projectId}`、显式布尔 `proxied`、`ttl = 1`、`dns_not_configured` `/gateway` 链接、`dns_permission_denied` 与 `verifyAfterFailure` 不变量。
  - `web/src/i18n/locales/{zh-CN,en-US}.ts`（仅 `dns.*`）：清理未使用/冗余键 `scopeHint`/`editHint`/`retry`（页面改用 `common.retry`），同时修复 `dns.namePlaceholder` 中未转义 `@` 导致的 `vue-i18n` linked-format 编译报错（改为 `{'@'}`）。
  - 单测：扩展 `web/src/api/dns/dns.test.ts`，新增 `web/src/views/dns/components/DNSRecordFormDialog.test.ts`、`DNSRecordDeleteDialog.test.ts`、`web/src/views/dns/DNSPage.test.ts`。
- **验证命令与实跑摘要**：
  1. `cd web && corepack pnpm format`：PASS（`All matched files use Prettier code style!`）。
  2. `cd web && corepack pnpm lint:fix`：PASS（0 errors, 0 warnings）。
  3. `cd web && corepack pnpm typecheck`：PASS（`vue-tsc --noEmit` 0 errors）。
  4. `cd web && corepack pnpm test --reporter=default --silent=false --no-color src/api/dns src/views/dns`：PASS（6 passed / 6 files，19 passed / 19 tests，0 warnings / 0 stderr）。
  5. `cd web && corepack pnpm test --reporter=default --silent=false --no-color`：PASS（146 passed / 146 files，488 passed / 488 tests，0 warnings）。
  6. `git diff --check`（根目录）：PASS（0 issues）；非测试文件硬编码中文与直接 `reka-ui` 引用均为 0 命中。
