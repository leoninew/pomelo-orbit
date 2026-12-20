# Plan: `settings` 领域架构与代码熵减（2026-12-17）

- **状态**: Accepted
- **关联意图**: [20261217-settings-entropy.md](../intent/20261217-settings-entropy.md)
- **协作分工（写范围严格隔离）**:
  - **T01（`@后端开发`，任务 `0SJ85XB580062`）**: HTTP 日志体豁免、配置读错误脱敏与校验补全、`envfile` 超限值 400 哨兵、`settingssvc` nil 防护与错误分类、`settingshandler` 指针返回与去无用 `logger`、三层单测补齐。
  - **T02（`@前端开发`，任务 `0SJ85XBNC02JS`）**: `settingApi` 可选 `AbortSignal`、`Settings.vue` 异步/重载/冲突恢复、秘密最小化编辑与脏值追踪、全 5 类型校验与隐藏草稿处理、`settingsForm.ts` + `SettingResetDialog.vue` 拆解、移除 `reka-ui` 与硬编码中文、清理 10 个死 i18n 键与零警告单测。
  - **T03（`@产品`，验收与门禁收口）**: 审查真实 diff、独立复跑 4 项全量门禁、落盘验证报告并本地单域提交回归 `develop`。

## 后端任务项（A01–A02）

### A01（P0 安全防泄密、路径脱敏与配置防致死校验）
1. **HTTP 日志体豁免（`internal/api/http/middleware/logging.go`）**：
   - 在 `shouldSkipBodyLogging` 中新增 `"/api/setting/config"`，阻止 `GET`/`PUT`/`DELETE /api/setting/config` 将主密钥明文写入 `request_body`/`response_body` 日志。
   - 在 `internal/api/http/middleware/logging_test.go` 补充回归测试。
2. **宿主机路径脱敏与内部/校验错误分离（`internal/config/runtime.go`、`internal/application/settings/usecase/service.go`）**：
   - 定义导出哨兵 `config.ErrConfigFileRead`（或同类清晰哨兵），`runtime.go` 读取 `base config` / `env config` 失败时使用固定安全消息（不暴露宿主机绝对路径，形如 `fmt.Errorf("read base config: %w", ErrConfigFileRead)` / `fmt.Errorf("read env config: %w", ErrConfigFileRead)`，不拼装含路径的 `err` 文案到对外消息）。
   - `service.go` `Update()` 中当 `errors.Is(err, config.ErrConfigFileRead)` 时返回 `apperror.Wrap(apperror.KindInternal, "Failed to read configuration files", err)`（500），其余候选配置校验失败仍返回 `apperror.New(apperror.KindValidation, err.Error())`（400）。
   - `service.go` `Config()` 补 nil 依赖守卫 `checkReady()`（`s.runtime == nil || s.envStore == nil` 返 `KindInternal`），并在 `Update()` 开头调用。
3. **`Config.Validate()` 防致死与卫生校验（`internal/config/config.go`）**：
   - `c.Server.Port < 1 || c.Server.Port > 65535` 返回校验错误。
   - `c.Turnstile.Enabled` 为 true 时对 `c.Turnstile.VerifyUrl` 调用 `validateHTTPUrl("turnstile.verify_url", c.Turnstile.VerifyUrl, false)`。
   - `c.Server.Host` 拒绝空白或控制字符；`c.Logging.File` 拒绝 `\r`/`\n`/`\x00`；`c.Logging.Level` 非空时校验属于 `debug|info|warn|warning|error`（大小写不敏感、trim，保持 `bootstrap/logger.go` 与既有测试兼容）。

### A02（P1 超限 400、Handler 指针化与去无用 `logger`、三层单测补齐）
1. **`envfile` 超限值分类（`internal/common/envfile/store.go`、`internal/application/settings/usecase/service.go`）**：
   - 在 `envfile/store.go` 定义 `ErrEntryTooLarge` 包装写入前 `Decode(content)` 失败（保持读盘 `Decode(original)` 为内部错误）；`service.go` `storeError` 将 `errors.Is(err, envfile.ErrEntryTooLarge)` 映射为 `apperror.New(apperror.KindValidation, "Configuration value exceeds maximum allowed size")`。
2. **`settingshandler` 去 `DoNotCopy` 与无用 `logger`（`handler/settings/{handler.go,mapper.go}`、`routes/settings.go`）**：
   - `systemConfigResponse` / `configItemResponse` 改返 `*settingsv1.SystemConfigResp` / `*settingsv1.ConfigItemResp`，移除 `transport.Ptrs` 与值拷贝。
   - 移除 `Handler.logger` 字段及 `New` 的 `logger` 参数，同步更新唯一调用点 `internal/api/http/routes/settings.go:10`。
3. **三层单测补齐**：
   - 新建 `internal/api/http/handler/settings/handler_test.go`（覆盖 `GET`/`PUT`/`DELETE` 鉴权 401/403、非法 JSON 400、成功 200 protojson 契约及 400/409/503/500 错误映射），同步更新 `mapper_test.go`。
   - 新建 `internal/application/settings/usecase/service_test.go`（无 `!unit` 构建标签，fake `EnvStore`，覆盖 `go test -tags=unit`：nil 依赖、`ErrBusy`→503、`ErrEntryTooLarge`→400、空 revision/空变更/未知键/重复键/同键既改又重置、坏 `overwrite.env` 的 `NextConfigError`/`PendingRestart`/`NextValueKnown`、`worker__id == ""` 推导语义、基线文件不可读不泄露路径）。
   - 扩展 `internal/config/validation_test.go`、`internal/common/envfile/codec_test.go` 与 `store_test.go`。

## 前端任务项（A03–A04）

### A03（P0 取消/守卫、错误与冲突恢复、秘密最小化与脏值追踪、表单校验修复）
1. **`web/src/api/settings/settings.ts`**：
   - `getConfig`/`updateConfig`/`resetConfig` 全部支持可选尾参 `signal?: AbortSignal`（未传时省略 Axios config 中 `signal` 键）。
2. **`Settings.vue` 异步与状态恢复**：
   - 脱离 `useStatusAsync()`，改用独立 `loading`/`loadError`/`operating` + 递增 `loadSeq`/`opSeq` + `AbortController` + `onUnmounted` 清理（识别 `isAbortError` 静默忽略，卸载同步清空 `drafts` 与 `pendingResetKey`）。
   - 加载失败展示内联 `role="alert"` + `<button type="button">` 重试按钮（`common.retry`），移除初始加载冗余 `toast.error`。
   - 识别 409 `settings_revision_conflict`（及任意提交错误区）提供显式刷新重载入口（或工具栏刷新按钮），免刷新浏览器标签即可拉取新 `revision`。
3. **秘密最小化编辑与脏值追踪**：
   - 非秘密字段草稿记录 `initialText`，仅真正变更（`isDirty`）的草稿才纳入 `updates`；秘密字段编辑时**不回填明文**（从 `''` 启动并配 `common.emptyKeepUnchanged` 占位），仅用户输入新值时纳入 `updates`；空秘密（`""`）在展示态不误掩码为 `********`。
   - 秘密编辑控件补 `autocomplete="new-password"`、`spellcheck="false"`、`.app-code-content` 与 `:clearable="false"`，对非 `string` 秘密类型亦避免明文暴露（取消编辑与卸载立即清草稿）。
   - 若没有任何脏改动或待重置项，保存动作不发空请求。
4. **全类型校验与隐藏草稿保护**：
   - 布尔 `SelectControl` 严格校验 `draft.text === 'true' || draft.text === 'false'`，补 `:invalid`/`:aria-invalid`/清错（或合适 `:reset-value`），杜绝清空变 `false`。
   - `integer` 改为 `type="text" inputmode="numeric"` 并用 `/^[+-]?\d+$/` + `Number.isSafeInteger` 校验（移除非数字的 `step="1"`）；`duration` 补 Go duration 语法校验；`string_list` 规范化 `\r\n` 后按行拆分。
   - 若校验失败命中当前被搜索过滤隐藏的草稿，清除搜索词或展示可见错误摘要使错误不被静默吞掉。
   - 用 `<form novalidate @submit.prevent="handleSave">` 包裹编辑区（支持 Enter 提交，全部非提交按钮补 `type="button"`），统一 3 类编辑控件的 `app-input-error`/`:invalid`/`:aria-invalid`/`:aria-describedby` 与 `role="alert"` 错误消息。

### A04（P1 拆解与 `pending_restart` 展示、移除 `reka-ui`、i18n 清理与轻量零警告单测）
1. **拆解与展示增强**：
   - 抽离 `web/src/views/settings/settingsForm.ts`（格式化、脏值判断、5 类型校验与编码、`isAbortError`）与 `web/src/views/settings/components/SettingResetDialog.vue`（受控弹窗、展示目标 `settingKey`、`variant="destructive"`、`:confirm-label="t('common.reset')"`、Busy 禁关与关窗清空）。
   - `Settings.vue` 对 `item.pending_restart` 行展示重启后生效值副行（`next_value_known ? displayConfigValue(item.next_value) : t('settings.unknown')`，秘密项经 `<SensitiveValue>` 掩码；空秘密不误掩码）；工具栏在存在待提交改动时提供批量保存/放弃与刷新控制；`SearchControl` 在 `loading || operating` 时禁用；`<AppEmptyState>` 区分 `settings.noMatch` 与 `settings.noConfig`；配置键与代码值使用 `.app-code-content`（12px），其余文本保持 >=14px；行按钮补 key 级 `aria-label`。
2. **移除 `reka-ui` 与清理死 i18n 键**：
   - 移除 `Settings.vue` 中 `import { ToolbarRoot } from 'reka-ui'` 与硬编码中文 `aria-label="系统设置工具栏"`，改用 `<div class="app-toolbar-simple" role="toolbar" :aria-label="t('settings.toolbar')">`。
   - 仅在 `zh-CN.ts`/`en-US.ts` `settings.*` 区块移除 10 个死键（`title`、`userInfo`、`username`、`createdAt`、`lastLogin`、`changePassword`、`updatedAt`、`passwordDialog.description`、`resetFailed`、`resetSuccess`），新增所需 `settings.toolbar` 等键，**完整保留 `AppUserMenu.vue` 使用的 12 个 `settings.passwordDialog.*` 键**与 `noConfig`/`noMatch`。
3. **补齐轻量零警告单测**：
   - 新增 `web/src/api/settings/settings.test.ts`、`web/src/views/settings/settingsForm.test.ts`、`web/src/views/settings/Settings.test.ts`（全部轻量零警告）。

## 验证矩阵
1. `task check`
2. `go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`
3. `Set-Location web; corepack pnpm test --reporter=default --silent=false --no-color`（必须 0 warnings）
4. `git diff --check`
