# Verification: `settings` 领域架构与代码熵减（2026-12-17）

- **验收结论**: Accepted
- **验证日期**: 2026-12-17
- **工作区 / 基线**: `D:/SourceCodes/mywork/pomelo-orbit`（`develop` @ `df7c0d9c`）
- **关联文档**:
  - Intent: [20261217-settings-entropy.md](../intent/20261217-settings-entropy.md)
  - Plan: [20261217-settings-entropy.md](../plan/20261217-settings-entropy.md)
  - Tasks: [T01](../task/20261217-settings-entropy/T01-backend-settings-entropy.md) / [T02](../task/20261217-settings-entropy/T02-frontend-settings-entropy.md) / [T03](../task/20261217-settings-entropy/T03-lead-review-and-gates.md)

## 1. Diff 与边界审查结论
- **后端（`T01`）**：
  - `middleware/logging.go` 在 `shouldSkipBodyLogging` 加入 `"/api/setting/config"` 并补 `logging_test.go`（`GET`/`PUT`/`DELETE`），彻底阻断明文密钥进入 HTTP 请求/响应体日志。
  - `config/runtime.go` 新增导出哨兵 `ErrConfigFileRead`，读取基础/环境 YAML 失败仅返安全固定文案不泄露宿主机绝对路径；`settings/usecase/service.go` 补 `checkReady()` nil 依赖守卫，并在 `Update()` 区分 `ErrConfigFileRead`（500 `KindInternal`）与候选配置校验失败（400 `KindValidation`）。
  - `config/config.go` `Config.Validate()` 补齐 `server.port`（`1..65535`）、`server.host`（拒空白/控制字符）、`logging.file`（拒 `\r`/`\n`/`\x00`）、`logging.level`（非空时仅允许 `debug|info|warn|warning|error`）与 `turnstile.verify_url`（`Enabled` 时走 `validateHTTPUrl`）。
  - `envfile/store.go` 完整保留 `writeInPlace` 与 WAL 恢复协议，新增 `ErrEntryTooLarge` 包装超 64KiB 写入前 `Decode` 失败并在 `service.go` 映射为 400 `KindValidation`。
  - `handler/settings/{handler.go,mapper.go}` 改返 `*settingsv1.*Resp` 指针消除 `DoNotCopy`/`transport.Ptrs`，移除未用 `Handler.logger` 及 `New` 参数并更新 `routes/settings.go`；补齐 `handler_test.go`、无 `!unit` 标签的 `service_test.go`、`config/validation_test.go`、`envfile/{codec_test.go,store_test.go}`。
- **前端（`T02`）**：
  - `web/src/api/settings/settings.ts` 全部 3 个方法补可选 `signal?: AbortSignal`（未传省略键）。
  - `Settings.vue` 脱离 `useStatusAsync()` 改独立状态 + `loadSeq`/`opSeq` + `AbortController` + `onUnmounted` 清理；加载失败内联 `role="alert"` + 重试按钮（去冗余 toast）；409 `settings_revision_conflict` 及工具栏均提供刷新入口。
  - 实现秘密最小化编辑与脏值追踪：非秘密记录 `initialText` 仅脏值提交；秘密不回填明文（`''` 启动配 `common.emptyKeepUnchanged`、`autocomplete="new-password"`、`spellcheck="false"`、`.app-code-content`、`:clearable="false"`）；空秘密展示态不误掩码为 `********`；无实际变更不发空 `PUT`。
  - 修复布尔清空、整数安全解析、`duration` 校验、`string_list` CRLF 规范化与隐藏草稿校验提示；`<form novalidate @submit.prevent>` 支持 Enter 提交；抽离 `settingsForm.ts` 与 `SettingResetDialog.vue`；`pending_restart` 展示重启后生效值副行；移除直接 `reka-ui` `ToolbarRoot` 与硬编码中文；清理 10 个死键并保留 `AppUserMenu.vue` 使用的 12 个 `settings.passwordDialog.*` 键；补齐 3 组零警告轻量单测。
- **控制边界**：未改动 `sql/`、`proto/`、`web/src/gen/*`、`web/src/components/ui/*`、`internal/bootstrap/`、`internal/api/mcp/`；所有保护不变量均维持。

## 2. 独立全量门禁实跑记录
1. `task check`：**PASS**（`vue-tsc --noEmit`、`eslint`、`prettier --check`、`golangci-lint run`: `0 issues.`，耗时 1m51s）
2. `go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`：**PASS**（全量 Go 包通过，耗时 1m7s）
3. `Set-Location web; corepack pnpm test --reporter=default --silent=false --no-color`：**PASS**（**149 passed (149) / 497 passed (497)，0 warnings**，耗时 17s）
4. `git diff --check`：**PASS**（0 issues）
