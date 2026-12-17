# Task T02: `terminal` 与 `storage` 前端熵减与缺陷修复

- **状态**: Accepted
- **负责人**: `@前端开发` (`0SJ0T6H5401DJ`)
- **Conflua 任务 ID**: `0SJ8XXFPR0017`
- **分配编号**: `T02-r1-20261217-1520`
- **计划参考**: [20261217-terminal-cli-entropy.md](../../plan/20261217-terminal-cli-entropy.md)

## 写文件范围（严格边界，禁止触碰后端文件与 `web/src/gen/*`、`web/src/components/ui/*`）
- `web/src/stores/storage.ts`
- `web/src/stores/storage.test.ts`（新增）
- `web/src/api/project/environment.ts`
- `web/src/api/project/environment.test.ts`
- `web/src/views/environment/components/EnvironmentTerminalDrawer.vue`
- `web/src/views/environment/components/EnvironmentTerminalDrawer.test.ts`（新增）
- `web/src/views/environment/EnvironmentPage.vue`
- 本任务文档回填：`docs/task/20261217-terminal-cli-entropy/T02-frontend-terminal-storage-entropy.md`

## 明确禁止修改
- `web/src/gen/*`、`web/src/components/ui/*`、`internal/`、`proto/`、`sql/`、`docs/intent/`、`docs/plan/`、`docs/verification/`
- 不要新开 git 分支，不要 `git commit` 或 `git push`
- **必须保持**：关闭抽屉仅隐藏（保留 `Terminal`、`terminalContainer`、scrollback 与活跃/连接中 WS，绝不在关闭隐藏时中止票据请求或断开 WS）；`terminalDrawerKey` 不含 `last_probe_*`；票据仅经 `Sec-WebSocket-Protocol: orbit-terminal-v1, ticket.<ticket>` 传输；二进制帧直传 `Uint8Array`；`storage.ts` 保持原键名与 JSON 序列化契约且不加前缀；`environment.ts` 未传 `signal` 时严格省略 `signal` 键

## 实施清单（A04–A05）
1. **A04 — `storage.ts`、`environment.ts`、`EnvironmentTerminalDrawer.vue`、`EnvironmentPage.vue` 修复**：
   - `web/src/stores/storage.ts`：新增安全 `getStorage(): Storage | null`（`try/catch`）；`getItem`/`setItem`/`removeItem` 全部 `try/catch`；非法 JSON 返回 `null`；`setItem(key, undefined)` 委托 `removeItem(key)` 不存 `"undefined"`。
   - `web/src/api/project/environment.ts`：`get(projectId, signal?)` 与 `terminalTicket(projectId, signal?)` 补可选 `signal?: AbortSignal`（未传省略 `signal` 键）。
   - `EnvironmentTerminalDrawer.vue`：
     - `fit()` 校验容器非折叠并安全调用 `fitAddon.fit()`，将 `cols`/`rows` 夹紧至 `[1..500]×[1..200]`，去重 `lastSentSize`（新连接/断开重置），并用 `requestAnimationFrame` 合批 `ResizeObserver`（隐藏/断开/销毁时 `cancelAnimationFrame`）；守卫 `typeof ResizeObserver !== 'undefined'`。
     - `terminalTicket` 接入 `ticketAbortController`（仅在 `disconnect()` / `dispose()` 中止，忽略 `isAbortError`），拒绝空 `ticket`。
     - 新增 `closeSocket(target)` 解绑全部 WS 回调后再关闭；在 `connection_failed` 与 `onmessage` JSON 异常路径清理 `connectionTimer` 并关闭 socket；`onclose` 若 `status === 'connecting'` 归为 `'failed'` 并填充 `connectionFailed`。
     - 提升 `textEncoder` 至 `<script setup>` 顶层；显式释放 `onData` disposable 与 `fitAddon.dispose()`；重开抽屉仅在 `status === 'connected'` 时 `terminal.focus()`；补 `:role="status === 'failed' ? 'alert' : 'status'"` 与终端容器 `role="region"`。
   - `EnvironmentPage.vue`：补 `active` 卸载守卫、`fetchAbort`（`fetchEnvironment` 切项目/卸载中止并重置 `environment.value`、弹窗与 `probingAccessId`）与 `sshCommandSeq`；7 个写/探测/SSH 命令处理器在 `await` 后核对 `active && projectStore.activeProjectId === projectId`（`openSshCommand` 同步核对 `seq === sshCommandSeq`）；错显补 `role="alert"`。
2. **A05 — 轻量零警告单测补齐**：
   - 新建 `web/src/stores/storage.test.ts` 与 `web/src/views/environment/components/EnvironmentTerminalDrawer.test.ts`。
   - 扩展 `web/src/api/project/environment.test.ts` 覆盖 `get` 与 `terminalTicket` 的 `signal` 透传。

## 必跑自验命令（在 `web/` 目录执行）
1. `corepack pnpm format`
2. `corepack pnpm lint:fix`
3. `corepack pnpm typecheck`
4. `corepack pnpm test --reporter=default --silent=false --no-color src/stores/storage.test.ts src/api/project/environment.test.ts src/views/environment src/stores/project.test.ts`（必须 0 warnings）
5. `git diff --check`

## 交付回填区

### 接收与工作区记录
- **分配编号**：`T02-r1-20261217-1520`
- **频道任务**：`0SJ8XXFPR0017`（已置为并保持 `in_progress` 待验收）
- **工作区与基线**：`D:/SourceCodes/mywork/pomelo-orbit`，分支 `develop` @ `4d578455`（未新开分支，未执行 `git commit`/`push`）

### 改动清单（A04–A05）
1. **A04 — `storage.ts`、`environment.ts`、`EnvironmentTerminalDrawer.vue`、`EnvironmentPage.vue` 修复**：
   - `web/src/stores/storage.ts`：新增安全 `getStorage(): Storage | null`（`try/catch`）；`getItem`/`setItem`/`removeItem` 全量包裹 `try/catch`；非法 JSON 返回 `null`；`setItem(key, undefined)` 委托 `removeItem(key)` 不存 `"undefined"`；完整保持原键名与 JSON 序列化契约。
   - `web/src/api/project/environment.ts`：`get(projectId, signal?)` 与 `terminalTicket(projectId, signal?)` 补可选 `signal?: AbortSignal`（未传严格省略 `signal` 键）。
   - `web/src/views/environment/components/EnvironmentTerminalDrawer.vue`：
     - `fit()` 校验容器可见并安全包裹 `fitAddon.fit()`，将 `cols`/`rows` 夹紧至 `[1..500]×[1..200]`，去重 `lastSentSize`（新连接/断开重置），经 `requestAnimationFrame` 合批 `ResizeObserver`（隐藏/断开/销毁时 `cancelAnimationFrame`）；守卫 `typeof ResizeObserver !== 'undefined'`。
     - `terminalTicket` 接入 `ticketAbortController`（仅在 `disconnect()`/`dispose()` 中止，关闭抽屉隐藏不中止/不断开，忽略 `isAbortError`），拒绝空 `ticket`。
     - 新增 `closeSocket(target)` 解绑全部 WS 回调后再关闭；在 `connection_failed` 与 `onmessage` JSON 异常路径清理 `connectionTimer` 并关闭 socket；`onclose` 若 `status === 'connecting'` 归为 `'failed'` 并填充 `connectionFailed`。
     - 提升 `textEncoder` 至 `<script setup>` 顶层；显式释放 `onData` disposable 与 `fitAddon.dispose()`；重开抽屉仅在 `status === 'connected'` 时 `terminal.focus()`；补 `:role="status === 'failed' ? 'alert' : 'status'"` 与终端容器 `role="region"`。
   - `web/src/views/environment/EnvironmentPage.vue`：新增 `active` 卸载守卫、`fetchAbort`（切项目/卸载中止并重置 `environment.value`/弹窗/`probingAccessId`）与 `sshCommandSeq`；全部 7 个写/探测/SSH 命令处理器在 `await` 后核对 `active && projectStore.activeProjectId === projectId`（`openSshCommand` 同步核对 `seq === sshCommandSeq`）；错显补 `role="alert"`；保持 `terminalDrawerKey` 不含 `last_probe_*`。
2. **A05 — 轻量零警告单测补齐**：
   - 新增 `web/src/stores/storage.test.ts` 与 `web/src/views/environment/components/EnvironmentTerminalDrawer.test.ts`。
   - 扩展 `web/src/api/project/environment.test.ts` 覆盖 `get` 与 `terminalTicket` 的可选 `signal` 透传。

### 验证命令与实跑结果
1. `cd web && corepack pnpm format` → **PASS**（`All matched files use Prettier code style!`）
2. `cd web && corepack pnpm lint:fix` → **PASS**（0 errors, 0 warnings）
3. `cd web && corepack pnpm typecheck` → **PASS**（`vue-tsc --noEmit` 0 errors）
4. `cd web && corepack pnpm test --reporter=default --silent=false --no-color src/stores/storage.test.ts src/api/project/environment.test.ts src/views/environment src/stores/project.test.ts` → **PASS**（`4 passed (4)` / `15 passed (15)`，0 warnings, 0 stderr）
5. `cd web && corepack pnpm test --reporter=default --silent=false --no-color` → **PASS**（`168 passed (168)` / `543 passed (543)`，0 warnings, 0 stderr）
6. `git diff --check`（仓库根目录）→ **PASS**（0 issues）
7. **边界与合规核查**：
   - 严格限于授权写范围，未触碰 `web/src/gen/*`、`web/src/components/ui/*`、后端及禁止目录；未新开分支、未 `git commit`/`push`；关闭抽屉保活、票据仅经 `Sec-WebSocket-Protocol`、二进制直传 `Uint8Array` 与 `terminalDrawerKey` 全部保持不变。
