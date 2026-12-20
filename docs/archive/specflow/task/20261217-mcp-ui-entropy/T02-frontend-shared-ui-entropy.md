# Task T02: `shared-ui` 与 `composables` 前端熵减与安全加固

- **状态**: Accepted
- **负责人**: `@前端开发` (`0SJ0T6H5401DJ`)
- **Conflua 任务 ID**: `0SJ8RK06M03CR`
- **分配编号**: `T02-r1-20261217-1457`
- **计划参考**: [20261217-mcp-ui-entropy.md](../../plan/20261217-mcp-ui-entropy.md)

## 写文件范围（严格边界，禁止触碰后端文件与 `web/src/gen/*`）
- `web/src/utils/request.ts` & `web/src/utils/request.test.ts`
- `web/src/utils/time.ts` & `web/src/utils/time.test.ts`
- 删除死文件：`web/src/utils/dag.ts`
- `web/src/api/service/service.ts`（仅 `list` 补可选 `signal?: AbortSignal`，**未传时严格省略 `signal` 键**）
- `web/src/composables/{useTheme.ts,useTheme.test.ts,useToast.ts,useToast.test.ts,useStatusAsync.ts,useStatusAsync.test.ts,useRouteTargetServices.ts,useRouteTargetServices.test.ts}`
- `web/src/components/ui/{MarkdownContent.vue,MarkdownContent.test.ts,ComboboxSelect.vue,SelectControl.vue,SelectControl.test.ts,SensitiveValue.vue,SensitiveValue.test.ts,ListPagination.vue,ListPagination.test.ts,SearchControl.vue,MonacoEditor.vue,AppTruncatedText.vue,DetailInfoCard.vue,AppBreadcrumb.vue,AppClearButton.vue,AppDrawer.vue,AppToaster.vue,AppDialog.test.ts,fieldControls.test.ts}`
- `web/src/i18n/locales/{zh-CN,en-US}.ts`（仅新增共享 UI 缺失的通用 key，如 `common.pleaseSelect`/`common.loadMore`/`common.pagination`/`common.pageSize`/`common.toggleOptions` 等，不删除跨域业务键）
- 本任务文档回填：`docs/task/20261217-mcp-ui-entropy/T02-frontend-shared-ui-entropy.md`

## 明确禁止修改
- `web/src/gen/*`、`web/src/views/*`、`internal/`、`proto/`、`sql/`、`docs/intent/`、`docs/plan/`、`docs/verification/`
- 不要新开 git 分支，不要 `git commit` 或 `git push`
- **严禁破坏任何共享 UI 组件既有对外 props/emits/slots/expose 与 `.app-*` CSS 契约**（`ListPagination` 保留 `total` prop、`AppTooltip.vue` 保留独立 `<TooltipProvider>`、`request.ts` 保留既有 3 条中文报错文案与 401 `contract_mismatch` 契约、`ComboboxSelect` 加载 options 不触发 `search`、`AppInput` 保持原生 `input` 冒泡事件）

## 实施清单（A04–A05）
1. **A04 — 5 项 P0 修复**：
   - `web/src/utils/request.ts`：错误拦截器顶部加 `if (axios.isCancel(error) || error.code === 'ERR_CANCELED') { return Promise.reject(error); }`；导出共享 `isAbortError(error: unknown): boolean`。
   - `web/src/components/ui/MarkdownContent.vue`：收紧 DOMPurify 白名单（禁 `form`/`input`/`button`/`select`/`textarea`/`style`/`img`/`svg`/`math`/`iframe`/`object`/`embed` 及 `style`/`data-*`）；限制 `href` 为 `http:`/`https:`/`mailto:` 并为 `http(s):` 外链补 `target="_blank" rel="noopener noreferrer"`。
   - `web/src/composables/useTheme.ts`：将单例 `watch` 放入 `effectScope(true).run(...)`；守卫 `window.matchMedia` 存在性并对 `localStorage` 读写加 `try/catch`。
   - `web/src/components/ui/ComboboxSelect.vue`：`watch([selectedLabel, open], ...)` 确保未选中关闭复原 `searchTerm` 且关闭同步 `selectedLabel`；`defineOptions({ inheritAttrs: false })` 透传 `id`/`aria-label`/`aria-describedby` 与 `:aria-invalid="invalid ? 'true' : undefined"` 至 `<ComboboxInput>`（`class`/`style` 留给 `<ComboboxAnchor>`）；本地化硬编码中文并补触发按钮 `aria-label` 与图标 `aria-hidden="true"`。
   - `web/src/composables/useRouteTargetServices.ts` & `web/src/api/service/service.ts`：`serviceApi.list` 补可选 `signal?: AbortSignal`（未传省略键）；`useRouteTargetServices` 补 `requestSeq`/`AbortController`/`onScopeDispose` 中止与错态清空。
2. **A05 — 共享组件与工具 P1 修正、删死代码与轻量零警告单测**：
   - `SensitiveValue.vue`：去硬编码 `text-foreground` 继承父色；本地化默认显隐标签；补 `:aria-pressed="isVisible"` 与图标 `aria-hidden="true"`。
   - `SelectControl.vue`：`showClearButton` 排除 `disabled`/`null`/`modelValue === resetValue` 并同步控制 `gap-10`；补 `:aria-invalid="invalid ? 'true' : undefined"`、分离 `class`/`style` 与 `SelectTrigger` attrs；本地化默认占位符与补图标 `aria-hidden="true"`。
   - `ListPagination.vue`：全按钮补 `type="button"`、图标补 `aria-hidden="true"`、省略号改 `<span aria-hidden="true">...</span>`、外层改 `<nav :aria-label>`、`<SelectControl>` 补 `:aria-label`、`change-page-size` 校 `next > 0 && next !== props.pageSize`、精简重复模板（保留 `total` prop）。
   - `SearchControl.vue`（Enter 补 IME 组合态检查 + 图标 `aria-hidden`）、`MonacoEditor.vue`（`shallowRef` + `onBeforeUnmount` 清空 + 删死 prop `placeholder`）、`AppTruncatedText.vue`（`ResizeObserver` 存在检查）、`DetailInfoCard.vue`（编辑按钮 `type="button"` + 图标 `aria-hidden`）、`AppBreadcrumb.vue`（末项 `aria-current="page"` + 稳定 key）、`AppClearButton`/`AppDrawer`/`AppToaster`（图标 `aria-hidden="true"`）。
   - `useStatusAsync.ts`（单调 `seq` 竞态保护 + 去无条件 `console.error`）、`useToast.ts`（单调整数 `nextId++` + 上限 5 条 + 暴露 `clear()`）、`time.ts`（非法日期返回 `'-'`/`''`、引入 `dayjs/locale/zh-cn` 并随 `onLocaleChange` 同步、本地化 `formatDuration` 单位、删死导出 `toUTC`）、删除死文件 `web/src/utils/dag.ts`。
   - 新增 8 组单测（`SelectControl`/`ListPagination`/`SensitiveValue`/`AppDialog`/`useToast`/`useTheme`/`useRouteTargetServices`/`useStatusAsync`）并扩展 4 组单测（`MarkdownContent`/`fieldControls`/`request`/`time`），全部轻量零警告。

## 必跑自验命令（在 `web/` 目录执行）
1. `corepack pnpm format`
2. `corepack pnpm lint:fix`
3. `corepack pnpm typecheck`
4. `corepack pnpm test --reporter=default --silent=false --no-color`（必须全部 160+ 文件零警告通过！）
5. `git diff --check`

## 交付回填区

### 接收与工作区记录
- **分配编号**：`T02-r1-20261217-1457`
- **频道任务**：`0SJ8RK06M03CR`（已置为并保持 `in_progress` 待验收）
- **工作区与基线**：`D:/SourceCodes/mywork/pomelo-orbit`，分支 `develop` @ `81765735`（未新开分支，未执行 `git commit`/`push`）

### 改动清单（A04–A05）
1. **A04 — 5 项 P0 修复**：
   - `web/src/utils/request.ts`：错误拦截器顶部透传 `axios.isCancel(error) || error.code === 'ERR_CANCELED'`（不再改写为 `network_error`）；导出共享 `isAbortError(error: unknown): boolean`；完整保留既有 3 条中文错误文案与 401 `contract_mismatch` 边界。
   - `web/src/components/ui/MarkdownContent.vue`：收紧 DOMPurify 白名单（禁 `form`/`input`/`button`/`select`/`textarea`/`style`/`img`/`svg`/`math`/`iframe`/`object`/`embed` 与 `style`/`data-*`），并经 `RETURN_DOM_FRAGMENT` 快照后处理再次强制标签/属性白名单与协议限制（仅允许 `http:`/`https:`/`mailto:`，为 `http(s):` 外链附加 `target="_blank" rel="noopener noreferrer"`）。
   - `web/src/composables/useTheme.ts`：将单例 `watch` 放入独立 `effectScope(true).run(...)`；守卫 `window.matchMedia` 存在性并对 `localStorage` 读写补 `try/catch`。
   - `web/src/components/ui/ComboboxSelect.vue`：改为 `watch([selectedLabel, open], ...)` 确保未选中关闭复原 `searchTerm` 且关闭同步 `selectedLabel`；启用 `inheritAttrs: false` 将 `id`/`aria-label`/`aria-describedby` 与 `:aria-invalid` 透传至 `<ComboboxInput>`（`class`/`style` 留给 `<ComboboxAnchor>`）；本地化硬编码中文并补触发按钮 `aria-label` 与图标 `aria-hidden="true"`。
   - `web/src/composables/useRouteTargetServices.ts` & `web/src/api/service/service.ts`：`serviceApi.list` 补可选 `signal?: AbortSignal`（未传省略 `signal` 键）；`useRouteTargetServices` 补 `requestSeq`/`AbortController`/`onScopeDispose` 中止与真实错态清空 `services`。
2. **A05 — 共享组件与工具 P1、删死代码与轻量零警告单测**：
   - `SensitiveValue.vue`：去硬编码 `text-foreground` 继承父色；本地化默认显隐标签；补 `:aria-pressed="isVisible"` 与图标 `aria-hidden="true"`。
   - `SelectControl.vue`：`showClearButton` 排除 `disabled`/`null`/`modelValue === resetValue` 并同步控制 `gap-10`；补 `:aria-invalid`、分离 `class`/`style`（wrapper）与 `triggerAttrs`（`SelectTrigger`）；本地化默认占位符并补图标 `aria-hidden="true"`。
   - `ListPagination.vue`：全按钮补 `type="button"`、图标 `aria-hidden="true"`、省略号改 `<span aria-hidden="true">...</span>`、外层改 `<nav :aria-label>`、`<SelectControl>` 补 `:aria-label`、`change-page-size` 校验 `next > 0 && next !== props.pageSize`、精简重复模板（保留 `total` prop）。
   - `SearchControl.vue`（IME Enter 守卫 + 图标 `aria-hidden`）、`MonacoEditor.vue`（`shallowRef` + `onBeforeUnmount` 清空 + 删死 prop `placeholder`）、`AppTruncatedText.vue`（`ResizeObserver` 守卫）、`DetailInfoCard.vue`（编辑按钮 `type="button"` + 图标 `aria-hidden`）、`AppBreadcrumb.vue`（末项 `aria-current="page"` + 稳定 key）、`AppClearButton`/`AppDrawer`/`AppToaster`（图标 `aria-hidden="true"`）。
   - `useStatusAsync.ts`（单调 `seq` 竞态保护 + 去 `console.error`）、`useToast.ts`（单调整数 ID + 上限 5 + `clear()`）、`time.ts`（非法日期返回 `'-'`/`''`、引入 `dayjs/locale/zh-cn` 并随 `onLocaleChange` 同步、本地化 `formatDuration`、删死导出 `toUTC`）、删除死文件 `web/src/utils/dag.ts`。
   - `web/src/i18n/locales/{zh-CN,en-US}.ts`：仅新增共享 UI 与耗时通用 `common.*` 键（双语 1:1 对齐）。
   - 单测（全部轻量零警告）：新增 8 组（`SelectControl`/`ListPagination`/`SensitiveValue`/`AppDialog`/`useToast`/`useTheme`/`useRouteTargetServices`/`useStatusAsync`）+ 扩展 4 组（`MarkdownContent`/`fieldControls`/`request`/`time`）。

### 验证命令与实跑结果
1. `cd web && corepack pnpm format` → **PASS**（`All matched files use Prettier code style!`）
2. `cd web && corepack pnpm lint:fix` → **PASS**（0 errors, 0 warnings）
3. `cd web && corepack pnpm typecheck` → **PASS**（`vue-tsc --noEmit` 0 errors）
4. `cd web && corepack pnpm test --reporter=default --silent=false --no-color` → **PASS**（`166 passed (166)` / `538 passed (538)`，0 warnings, 0 stderr）
5. `git diff --check`（仓库根目录）→ **PASS**（0 issues）
6. **边界与合规核查**：
   - 未触碰 `web/src/gen/*`、`web/src/views/*`、后端文件及其他禁止目录；未新开分支、未 `git commit`/`push`；保留 `AppTooltip.vue` 独立 `<TooltipProvider>`、`ListPagination` `total` prop 与 `request.ts` 既有锁定错误文案。
