# Task T02: `log` 前端熵减与缺陷修复

- **状态**: Accepted
- **负责人**: `@前端开发` (`0SJ0T6H5401DJ`)
- **Conflua 任务 ID**: `0SJ8D8D8R03FN`
- **分配编号**: `T02-r1-20261217-1407`
- **计划参考**: [20261217-logstream-entropy.md](../../plan/20261217-logstream-entropy.md)

## 写文件范围（严格边界，禁止触碰后端文件）
- `web/src/api/log/log.ts`
- `web/src/api/log/log.test.ts`
- `web/src/utils/event-stream.ts`
- `web/src/utils/event-stream.test.ts`
- `web/src/utils/log-buffer.ts`
- `web/src/utils/log-buffer.test.ts`
- `web/src/composables/useLogStream.ts`
- `web/src/composables/useLogStream.test.ts`（新增）
- `web/src/components/log/LogView.vue`
- `web/src/components/log/LogView.test.ts`（新增）
- `web/src/components/log/LogActions.vue`
- `web/src/components/log/LogActions.test.ts`（新增）
- `web/src/components/log/LogDrawer.vue`
- `web/src/components/log/LogDrawer.test.ts`（新增）
- `web/src/i18n/locales/zh-CN.ts`（仅清理 `service.logs.*` 8 个死键）
- `web/src/i18n/locales/en-US.ts`（仅清理 `service.logs.*` 8 个死键）
- 本任务文档回填：`docs/task/20261217-logstream-entropy/T02-frontend-logstream-entropy.md`

## 明确禁止修改
- `web/src/gen/*`、`web/src/components/ui/*`、`web/src/api/assistant/*`、`internal/`、`proto/`、`sql/`、`docs/intent/`、`docs/plan/`、`docs/verification/`
- 不要新开 git 分支，不要 `git commit` 或 `git push`
- **严禁破坏 `EventStreamParser` / `EventStreamError` 与 `web/src/api/assistant/assistant.ts` 的兼容性**（类名、导出名、构造/方法签名及既有错误文本保持兼容）
- **严禁修改 `LogView`/`LogActions`/`LogDrawer`/`useLogStream`/`provideLogStreamCache` 既有对外 props/emits/expose/返回值契约**
- `LogView.vue` 保持 `monaco-editor` 为 `import type`；0 直接 `reka-ui` 引用；仅编写轻量零警告单测

## 实施清单（A04–A05）
1. **A04 — `LogView` / `readLogStream` 修复与 `EventStreamParser` 加固**：
   - `LogView.vue`：
     - `mountEditor` 与每次 `model.setValue(...)` 后调用 `model.setEOL(0)`（LF），消除 Windows CRLF 截断错位。
     - 引入异常安全单调令牌 `runApplying(fn)` 包裹 `mountEditor`、`watch(() => props.state)`、`watch(() => props.state?.version)` 与 `follow()`；仅在 `!instance` 时写 `initialText.value`，避免挂载后 prop-watcher 覆盖增量 `applyEdits`。
     - `onDidScrollChange((event) => ...)` 检查 `event.scrollTopChanged`：非垂直滚动（resize/抽屉动画/Find 栏）不取消 follow（若 `scrollHeightChanged && props.state.follow` 在 `runApplying` 内贴底），仅 `scrollTopChanged` 更新 `setFollow` 与 `save()`；`mountEditor` 前先 `scrollListener?.dispose()`。
     - 结合 `LogState` 累计 `removedLines` 精确修正合并 `version` 跳变的非跟随滚动偏移；空/等待覆盖层补 `role="status" aria-live="polite"`。
   - `web/src/api/log/log.ts`：在 `fetch` 前、`fetch` 后与每次 `await reader.read()` 后调用 `controller.signal.throwIfAborted()`；`Content-Type` 改大小写无关检查并在不匹配时取消 `response.body`；`logResourceKey` 纳入 `resource.kind` 并按 key 稳定排序。
   - `web/src/utils/event-stream.ts`：空 `data:` 行计入 `value.length + 1`；循环内校验超长非 `data:` 行不超 `MAX_EVENT_SIZE`；`finish()` 对孤立尾部 `\r` 先刷新空行再判不完整；回调 `onData(payload)` 前重置 `data`/`eventSize`；为 `EventStreamError` 增加可选 `readonly code?: 'incomplete' | 'size_limit'`（保留原错误文本），`log.ts` 用 `error.code !== 'incomplete'` 判定。
2. **A05 — `LogActions`/`useLogStream`/`LogBuffer`/死 i18n 清理与轻量零警告单测**：
   - `LogActions.vue`：修正 `:aria-pressed="Boolean(state?.follow)"`；历史提示改为 `<AppTooltip :content="historyMessage">` 包裹可键盘聚焦（`tabindex="0"`）元素；装饰图标补 `aria-hidden="true"`。
   - `useLogStream.ts`：`complete`/非重试错误路径补 `this.controller === controller` 校验并清空 `this.controller`、`stop()` 清 `this.retryTimer = undefined`；`invalidated` 同时覆盖 `409` 与 `400 && Boolean(this.cursor)`；`append('')` 为空时不调度无意义 100ms 定时器；暴露累计 `removedLines` 给 `LogView`。
   - `log-buffer.ts`：提升模块级 `TextEncoder`/`TextDecoder`，零分配 `\n` 计数并加 `Math.max(0, bytes.length - this.maxBytes)` 保护。
   - 仅在 `zh-CN.ts`/`en-US.ts` `service.logs.*` 区块移除 8 个死键（`description`/`loading`/`streaming`/`empty`/`loadFailed`/`retry`/`autoRefreshing`/`refreshPaused`），保留 `service.logs.title`、`service.logs.titleWithComponent` 与全部 `logs.*`。
   - 新增 `useLogStream.test.ts`、`LogActions.test.ts`、`LogView.test.ts`、`LogDrawer.test.ts`，扩展 `event-stream.test.ts`、`log.test.ts`、`log-buffer.test.ts`（全部轻量零警告，同步验证 `assistant.test.ts` 全绿）。

## 必跑自验命令（在 `web/` 目录执行）
1. `corepack pnpm format`
2. `corepack pnpm lint:fix`
3. `corepack pnpm typecheck`
4. `corepack pnpm test --reporter=default --silent=false --no-color src/api/log src/api/assistant src/utils/event-stream.test.ts src/utils/log-buffer.test.ts src/composables/useLogStream.test.ts src/components/log src/views/deployment/DeploymentDetail.test.ts src/views/pipeline_run/PipelineRunDetail.test.ts`（必须 0 warnings）
5. `git diff --check`

## 交付回填区

### 接收与工作区记录
- **分配编号**：`T02-r1-20261217-1407`
- **频道任务**：`0SJ8D8D8R03FN`（已置为并保持 `in_progress` 待验收）
- **工作区与基线**：`D:/SourceCodes/mywork/pomelo-orbit`，分支 `develop` @ `3979a10b`（未新开分支，未执行 `git commit`/`push`）

### 改动清单（A04–A05）
1. **A04 — `LogView` / `readLogStream` 修复与 `EventStreamParser` 加固**：
   - `web/src/components/log/LogView.vue`：
     - `mountEditor` 与每次 `model.setValue(...)` 后调用 `model.setEOL(0)`（LF，保持 `monaco-editor` 仅 `import type`），消除 Windows CRLF 截断偏移错位。
     - 新增异常安全单调令牌 `runApplying(fn)` 包裹挂载、切状态、增量更新与 `follow()`；挂载后不再改写 `initialText`，防止 prop-watcher 覆盖增量 `applyEdits`。
     - `onDidScrollChange((event) => ...)` 检查 `event.scrollTopChanged`：非垂直滚动（resize/抽屉动画/Find 栏）不取消 follow（若 `scrollHeightChanged && props.state.follow` 在 `runApplying` 内贴底）；`mountEditor` 重新绑定前先 `scrollListener?.dispose()`。
     - 结合 `LogState.removedLines` 与 `appliedRemovedLines` 精确修正合并 `version` 跳变的非跟随滚动偏移；空/等待覆盖层补 `role="status" aria-live="polite"`。
   - `web/src/api/log/log.ts`：
     - 在 `fetch` 前、`fetch` 后及每次 `await reader.read()` 后调用 `controller.signal.throwIfAborted()`。
     - `Content-Type` 改大小写无关检查，不匹配时主动 `await response.body?.cancel()`。
     - `logResourceKey` 纳入 `resource.kind` 并对参数按 key 稳定排序。
     - 依据 `error.code !== 'incomplete'` 判定非重试 `EventStreamError`。
   - `web/src/utils/event-stream.ts`：
     - 空 `data:` 行按 `value.length + 1` 计入事件体积；循环内拦截超长非 `data:` 行避免突破 `MAX_EVENT_SIZE`。
     - `finish()` 对孤立尾部 `\r` 先调用 `feed('\n')` 刷新空行后再判不完整；触发 `onData(payload)` 前重置 `data`/`eventSize`。
     - `EventStreamError` 增加可选 `readonly code?: 'incomplete' | 'size_limit'`（保留既有错误消息文本，与 `web/src/api/assistant/assistant.ts` 100% 兼容）。
2. **A05 — `LogActions`/`useLogStream`/`LogBuffer`/死 i18n 清理与轻量零警告单测**：
   - `web/src/components/log/LogActions.vue`：修正 `:aria-pressed="Boolean(state?.follow)"`；历史告警使用 `<AppTooltip :content="historyMessage">` 包裹 `tabindex="0"` `role="img"` 元素；装饰图标补 `aria-hidden="true"`。
   - `web/src/composables/useLogStream.ts`：`complete`/非重试错误路径补 `this.controller === controller` 校验并清空 `this.controller`；`stop()` 清 `this.retryTimer = undefined`；`invalidated` 覆盖 `409` 与 `400 && Boolean(this.cursor)`；空 `append('')`/孤立 `\r` 不调度 100ms 定时器；在 `LogState` 暴露累计 `removedLines`。
   - `web/src/utils/log-buffer.ts`：提升模块级 `UTF8_ENCODER`/`UTF8_DECODER`、零分配 `\n` 计数并加 `Math.max(0, bytes.length - this.maxBytes)` 保护。
   - `web/src/i18n/locales/{zh-CN,en-US}.ts`：仅移除 `service.logs.*` 8 个死键（`description`/`loading`/`streaming`/`empty`/`loadFailed`/`retry`/`autoRefreshing`/`refreshPaused`），完整保留 `service.logs.title`、`service.logs.titleWithComponent` 与全部 `logs.*`。
   - 单测（全部轻量零警告）：
     - 扩展：`web/src/utils/event-stream.test.ts`、`web/src/utils/log-buffer.test.ts`、`web/src/api/log/log.test.ts`
     - 新增：`web/src/composables/useLogStream.test.ts`、`web/src/components/log/LogActions.test.ts`、`web/src/components/log/LogView.test.ts`、`web/src/components/log/LogDrawer.test.ts`

### 验证命令与实跑结果
1. `cd web && corepack pnpm format` → **PASS**（`All matched files use Prettier code style!`）
2. `cd web && corepack pnpm lint:fix` → **PASS**（0 errors, 0 warnings）
3. `cd web && corepack pnpm typecheck` → **PASS**（`vue-tsc --noEmit` 0 errors）
4. `cd web && corepack pnpm test --reporter=default --silent=false --no-color src/api/log src/api/assistant src/utils/event-stream.test.ts src/utils/log-buffer.test.ts src/composables/useLogStream.test.ts src/components/log src/views/deployment/DeploymentDetail.test.ts src/views/pipeline_run/PipelineRunDetail.test.ts` → **PASS**（`10 passed (10)` / `37 passed (37)`，0 warnings, 0 stderr）
5. `cd web && corepack pnpm test --reporter=default --silent=false --no-color` → **PASS**（`153 passed (153)` / `511 passed (511)`，0 warnings, 0 stderr）
6. `git diff --check`（仓库根目录）→ **PASS**（0 issues）
7. **边界与合规核查**：
   - `LogView.vue` `monaco-editor` 严格为 `import type`；非测试 `log` 文件 0 处直接 `reka-ui` 引用、0 处硬编码中文。
   - 未触碰 `web/src/gen/*`、`web/src/components/ui/*`、`web/src/api/assistant/*`、后端文件及其他禁止目录。
