# Task T02: `settings` 前端熵减与缺陷修复

- **状态**: Accepted
- **负责人**: `@前端开发` (`0SJ0T6H5401DJ`)
- **Conflua 任务 ID**: `0SJ85XBNC02JS`
- **分配编号**: `T02-r1-20261217-1335`
- **计划参考**: [20261217-settings-entropy.md](../../plan/20261217-settings-entropy.md)

## 写文件范围（严格边界，禁止触碰后端文件）
- `web/src/api/settings/settings.ts`
- `web/src/api/settings/settings.test.ts`（新增）
- `web/src/views/settings/Settings.vue`
- `web/src/views/settings/Settings.test.ts`（新增）
- `web/src/views/settings/settingsForm.ts`（新增）
- `web/src/views/settings/settingsForm.test.ts`（新增）
- `web/src/views/settings/components/SettingResetDialog.vue`（新增）
- `web/src/i18n/locales/zh-CN.ts`（仅限 `settings.*` 区块）
- `web/src/i18n/locales/en-US.ts`（仅限 `settings.*` 区块）
- 本任务文档回填：`docs/task/20261217-settings-entropy/T02-frontend-settings-entropy.md`

## 明确禁止修改
- `web/src/gen/*`、`web/src/components/ui/*`、`internal/`、`proto/`、`sql/`、`docs/intent/`、`docs/plan/`、`docs/verification/`
- 不要新开 git 分支，不要 `git commit` 或 `git push`
- **必须保留** `web/src/components/layout/AppUserMenu.vue` 使用的 12 个 `settings.passwordDialog.*` 键（`title`, `oldPassword*`, `newPassword*`, `confirmPassword*`, `passwordMismatch`, `changeSuccess`, `changeFailed`）及 `nav.settings`
- 保持批量原子提交 `PUT /api/setting/config`（同请求内同一 key 不得同时出现在 `updates` 与 `reset_keys`，始终携带并更新 `revision`）及 `SETTING_READ` / `SETTING_WRITE` 权限边界
- 不得直接导入 `reka-ui` primitives；12px（`.app-code-content`）仅用于配置键/代码与秘密输入框，其余 UI 文本保持 >=14px；仅编写轻量零警告单测

## 实施清单（A03–A04）
1. **A03 — API 取消、异步/冲突恢复、秘密最小化编辑与全类型校验**：
   - `web/src/api/settings/settings.ts`：3 个方法全部补可选尾参 `signal?: AbortSignal`（未传时省略 Axios config 中 `signal` 键）。
   - `Settings.vue`：
     - 脱离 `useStatusAsync()`，改独立 `loading`/`loadError`/`operating` + 递增 `loadSeq`/`opSeq` + `AbortController` + `onUnmounted` 清理（忽略 `isAbortError`，卸载同步清空 `drafts` 与 `pendingResetKey`）。
     - 加载失败展示内联 `role="alert"` + 重试按钮（`common.retry`），移除初始加载冗余 `toast.error`；遇 409 `settings_revision_conflict`（及工具栏）提供刷新重载入口。
     - **秘密最小化 + 脏值追踪**：非秘密草稿记录 `initialText`，仅变更的草稿才纳入 `updates`；秘密编辑不回填明文（从 `''` 启动并配 `common.emptyKeepUnchanged` 占位），仅输入新值时提交；空秘密（`""`）在展示态不误掩码为 `********`；秘密编辑补 `autocomplete="new-password"`、`spellcheck="false"`、`.app-code-content`、`:clearable="false"` 且非 `string` 秘密不以明文呈现；取消编辑与卸载清草稿；无实际变更不发空 `PUT`。
     - **校验修复**：布尔 `SelectControl` 严格校验 `'true' | 'false'` 并补 `:invalid`/`:aria-invalid`/清错（杜绝清空变 `false`）；`integer` 改 `type="text" inputmode="numeric"` 用 `/^[+-]?\d+$/` + `Number.isSafeInteger` 校验（移除非数字的 `step="1"`）；`duration` 补 Go duration 语法校验；`string_list` 规范化 `\r\n`；若搜索过滤隐藏的草稿校验失败，清搜索或展示可见错误摘要不静默无响应。
     - 用 `<form novalidate @submit.prevent="handleSave">` 包裹编辑区支持 Enter 提交；所有非提交按钮补 `type="button"`；3 类控件统一 `app-input-error`/`:invalid`/`:aria-invalid`/`:aria-describedby` 与 `role="alert"`。
2. **A04 — 拆解、增强与清理**：
   - 抽离 `web/src/views/settings/settingsForm.ts` 与受控弹窗 `web/src/views/settings/components/SettingResetDialog.vue`（展示 `settingKey`、`variant="destructive"`、`:confirm-label="t('common.reset')"`、Busy 禁关与关窗清状态）。
   - 对 `item.pending_restart` 行展示重启后生效值副行；`<AppEmptyState>` 区分 `settings.noMatch` 与 `settings.noConfig`；`SearchControl` 在 `loading || operating` 禁用；工具栏存在待提交变更时提供批量保存/放弃与刷新；配置键/代码值使用 `.app-code-content`；行操作按钮补 key 级 `aria-label`。
   - 移除直接 `reka-ui` `ToolbarRoot` 与硬编码中文 `aria-label="系统设置工具栏"`，改为 `<div class="app-toolbar-simple" role="toolbar" :aria-label="t('settings.toolbar')">`。
   - 仅在 `zh-CN.ts`/`en-US.ts` `settings.*` 段清理 10 个死键（`title`/`userInfo`/`username`/`createdAt`/`lastLogin`/`changePassword`/`updatedAt`/`passwordDialog.description`/`resetFailed`/`resetSuccess`），补齐 `settings.toolbar` 等新增键并保持双语 1:1 对齐；确认非测试文件硬编码中文与 `reka-ui` 均为 0 命中。
   - 新增 3 组轻量零警告单测：`api/settings/settings.test.ts`、`views/settings/settingsForm.test.ts`、`views/settings/Settings.test.ts`。

## 必跑自验命令（在 `web/` 目录执行）
1. `corepack pnpm format`
2. `corepack pnpm lint:fix`
3. `corepack pnpm typecheck`
4. `corepack pnpm test --reporter=default --silent=false --no-color src/api/settings src/views/settings src/navigation.test.ts`（必须 0 warnings）
5. `git diff --check`

## 交付回填区

- **接收记录**：已核对 `T02-r1-20261217-1335`（频道任务 `0SJ85XBNC02JS`），基线 `develop` @ `df7c0d9c`，未新开分支，未提交/推送。
- **改动清单（A03–A04）**：
  - `web/src/api/settings/settings.ts`：`getConfig`/`updateConfig`/`resetConfig` 均补可选尾参 `signal?: AbortSignal`，未传 `signal` 时省略 Axios config 中 `signal` 键。
  - `web/src/views/settings/settingsForm.ts`（新增）：抽离 `createSettingDraft`（秘密默认空串不回填明文，非秘密记录 `initialText`）、`isDraftDirty`（秘密非空即脏、`string_list` 规范 `\r\n`）、`hasDisplayableSecret`（空秘密 `""` 不误掩码）、`displayConfigValue`、`isValidGoDuration`、`parseSettingDraftValue`（布尔严判 `'true' | 'false'`、整数 `/^[+-]?\d+$/` + `Number.isSafeInteger`、Go duration、`string_list` `\r\n` 规范化）、`buildSettingsUpdatePayload`（同 key 互斥，无变更不发空 `PUT`）、`isAbortError`、`isRevisionConflictError`。
  - `web/src/views/settings/components/SettingResetDialog.vue`（新增）：受控重置确认弹窗，展示目标 `settingKey`、`variant="destructive"`、`:confirm-label="t('common.reset')"`、Busy 禁关与关窗清状态。
  - `web/src/views/settings/Settings.vue`：脱离 `useStatusAsync()`，改独立 `loading`/`loadError`/`operating` + 递增 `loadSeq`/`opSeq` + `AbortController` + `onUnmounted` 清理（卸载清空 `drafts`/`resetKeys`/`pendingResetKey`）；移除 `reka-ui` `ToolbarRoot` 与硬编码中文 `aria-label` 改语义化 `<div class="app-toolbar-simple" role="toolbar" :aria-label="t('settings.toolbar')">`；加载失败展示内联 `role="alert"` + 重试按钮（去冗余 `toast.error`）；遇 409 `settings_revision_conflict` 展示冲突提示与刷新入口，工具栏提供刷新、批量保存与放弃变更；秘密输入补 `type="password"`、`autocomplete="new-password"`、`spellcheck="false"`、`.app-code-content`、`:clearable="false"` 与 `common.emptyKeepUnchanged` 占位；校验失败命中搜索隐藏草稿时自动清空搜索并显示错误摘要；`<form novalidate @submit.prevent="handleSave">` 支持 Enter 提交；所有非提交按钮补 `type="button"` 与 key 级 `aria-label`；`item.pending_restart` 展示重启后生效值副行；`<AppEmptyState>` 区分 `noMatch`/`noConfig`；配置键与代码值使用 `.app-code-content`。
  - `web/src/i18n/locales/{zh-CN,en-US}.ts`（仅 `settings.*`）：清理 10 个死键（`title`/`userInfo`/`username`/`createdAt`/`lastLogin`/`changePassword`/`updatedAt`/`passwordDialog.description`/`resetFailed`/`resetSuccess`），完整保留 `AppUserMenu.vue` 使用的 12 个 `settings.passwordDialog.*` 键与 `noConfig`/`noMatch`，补齐 `toolbar`/`discardAll`/`booleanRequired`/`durationInvalid`/`nextValuePrefix`/`conflictHint`/`validationErrorSummary` 及行按钮与重置弹窗双语键。
  - 单测：新增 `web/src/api/settings/settings.test.ts`、`web/src/views/settings/settingsForm.test.ts`、`web/src/views/settings/Settings.test.ts`。
- **验证命令与实跑摘要**：
  1. `cd web && corepack pnpm format`：PASS（`All matched files use Prettier code style!`）。
  2. `cd web && corepack pnpm lint:fix`：PASS（0 errors, 0 warnings）。
  3. `cd web && corepack pnpm typecheck`：PASS（`vue-tsc --noEmit` 0 errors）。
  4. `cd web && corepack pnpm test --reporter=default --silent=false --no-color src/api/settings src/views/settings src/navigation.test.ts`：PASS（4 passed / 4 files，32 passed / 32 tests，0 warnings）。
  5. `cd web && corepack pnpm test --reporter=default --silent=false --no-color`：PASS（149 passed / 149 files，497 passed / 497 tests，0 warnings）。
  6. `git diff --check`（根目录）：PASS（0 issues）；非测试文件硬编码中文与直接 `reka-ui` 引用均为 0 命中。
