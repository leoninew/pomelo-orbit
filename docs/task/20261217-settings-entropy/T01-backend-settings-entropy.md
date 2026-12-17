# Task T01: `settings` 后端熵减与安全加固

- **状态**: Accepted
- **负责人**: `@后端开发` (`0SJ0T53Y8010Y`)
- **Conflua 任务 ID**: `0SJ85XB580062`
- **分配编号**: `T01-r1-20261217-1335`
- **计划参考**: [20261217-settings-entropy.md](../../plan/20261217-settings-entropy.md)

## 写文件范围（严格边界，禁止触碰前端文件与 `web/`）
- `internal/api/http/middleware/logging.go`（仅在 `shouldSkipBodyLogging` 加入 `"/api/setting/config"`）
- `internal/api/http/middleware/logging_test.go`
- `internal/config/runtime.go`
- `internal/config/config.go`
- `internal/config/validation_test.go`（及按需 `internal/config/config_test.go` / `overrides_test.go`）
- `internal/common/envfile/store.go`
- `internal/common/envfile/codec_test.go`
- `internal/common/envfile/store_test.go`
- `internal/application/settings/usecase/service.go`
- `internal/application/settings/usecase/service_test.go`（新增，无 `!unit` 标签）
- `internal/application/settings/usecase/service_integration_test.go`（按需补充）
- `internal/api/http/handler/settings/handler.go`
- `internal/api/http/handler/settings/mapper.go`
- `internal/api/http/handler/settings/mapper_test.go`
- `internal/api/http/handler/settings/handler_test.go`（新增）
- `internal/api/http/routes/settings.go`（仅适配移除 `logger` 后的 `settingshandler.New` 调用）
- 本任务文档回填：`docs/task/20261217-settings-entropy/T01-backend-settings-entropy.md`

## 明确禁止修改
- `proto/`、`sql/`、`web/`、`docs/intent/`、`docs/plan/`、`docs/verification/`、`internal/bootstrap/http.go`、`internal/api/mcp/`
- 不要新开 git 分支，不要 `git commit` 或 `git push`
- 严禁将 `envfile.Store.writeInPlace` 替换为 `os.Rename`（保持 Docker 单文件 bind-mount inode 与 WAL 恢复协议）
- 保持授权管理员读取 `/api/setting/config` 的现有业务契约（不对 API 响应剥离配置值，改由 RBAC + 日志体豁免防护）

## 实施清单（A01–A02）
1. **A01 — 日志防泄密、宿主机路径脱敏与配置防致死校验**：
   - `middleware/logging.go`：`shouldSkipBodyLogging` 新增 `"/api/setting/config"`；在 `logging_test.go` 补充 `GET`/`PUT`/`DELETE /api/setting/config` 回归测试。
   - `config/runtime.go`：新增哨兵 `ErrConfigFileRead`，`read base config` / `read env config` 失败时用固定安全文案包裹 `ErrConfigFileRead`（不泄露宿主机绝对路径）；`service.go` 补 `checkReady()` nil 依赖守卫，并在 `Update()` 中将 `errors.Is(err, config.ErrConfigFileRead)` 映射为 `KindInternal`（500），候选配置校验失败保留 `KindValidation`（400）。
   - `config/config.go`：`Config.Validate()` 新增：
     - `c.Server.Port < 1 || c.Server.Port > 65535` 拒绝；
     - `c.Turnstile.Enabled` 时校验 `validateHTTPUrl("turnstile.verify_url", c.Turnstile.VerifyUrl, false)`；
     - `c.Server.Host` 拒空白/控制字符；`c.Logging.File` 拒 `\r`/`\n`/`\x00`；`c.Logging.Level` 非空时仅允许 `debug|info|warn|warning|error`（trim + 大小写无关，确保不破坏既有测试夹具）。
2. **A02 — 超限 400、Handler 指针化与去无用 `logger`、三层单测补齐**：
   - `envfile/store.go`：定义 `ErrEntryTooLarge` 包装写入前 `Decode(content)` 失败；`service.go` `storeError` 将其映射为 `apperror.New(apperror.KindValidation, "Configuration value exceeds maximum allowed size")`。
   - `handler/settings/{handler.go,mapper.go}` & `routes/settings.go`：`systemConfigResponse`/`configItemResponse` 改返指针（去 `transport.Ptrs` 与 `DoNotCopy` 拷贝）；移除未用 `Handler.logger` 及 `New` 参数并更新 `routes/settings.go:10`。
   - 补齐全层单测：新建 `handler/settings/handler_test.go`、新建无 `!unit` 标签的 `settings/usecase/service_test.go`、扩展 `config/validation_test.go` 与 `envfile/{codec_test.go,store_test.go}`。

## 必跑自验命令
1. `go test -tags=unit -count=1 ./internal/application/settings/... ./internal/config/... ./internal/common/envfile/...`
2. `go test -count=1 ./internal/application/settings/... ./internal/api/http/handler/settings/... ./internal/api/http/middleware/... ./internal/api/http/routes/... ./internal/config/... ./internal/common/envfile/... ./internal/bootstrap/...`
3. `./bin/golangci-lint run ./internal/application/settings/... ./internal/api/http/handler/settings/... ./internal/api/http/middleware/... ./internal/api/http/routes/... ./internal/config/... ./internal/common/envfile/...`
4. `go build ./cmd/... ./internal/... ./sql`
5. `git diff --check`

## 交付回填区

### 接收记录
- **接收角色**：`@后端开发`（`0SJ0T53Y8010Y`）
- **分配编号**：`T01-r1-20261217-1335`（频道任务 `0SJ85XB580062`）
- **核对基线**：`develop` @ `df7c0d9c`（主目录 `D:/SourceCodes/mywork/pomelo-orbit`，未新开分支，状态已置为 `in_progress`）

### 交付与实跑证据
- **A01（日志防泄密、宿主机路径脱敏与配置防致死校验）**：
  - [logging.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/api/http/middleware/logging.go) & [logging_test.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/api/http/middleware/logging_test.go)：`shouldSkipBodyLogging` 加入 `"/api/setting/config"`，并补齐 `GET`/`PUT`/`DELETE /api/setting/config` 回归测试确认不抓取明文请求与响应体。
  - [runtime.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/config/runtime.go) & [service.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/application/settings/usecase/service.go)：新增导出哨兵 `config.ErrConfigFileRead`，读取基础/环境 YAML 失败时仅返回固定安全文案（不泄露宿主机绝对路径）；`service.go` 补 `checkReady()` nil 依赖守卫，并在 `Update()` 中将 `ErrConfigFileRead` 映射为 `KindInternal`（500），候选配置校验失败保持 `KindValidation`（400）。
  - [config.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/config/config.go)：`Config.Validate()` 补齐 `server.port`（`1..65535`）、`server.host`（拒空白/控制字符）、`logging.file`（拒 `\r`/`\n`/`\x00`）、`logging.level`（非空时仅允许 `debug|info|warn|warning|error`）及 `turnstile.verify_url`（`Enabled` 时走 `validateHTTPUrl`）。
- **A02（超限 400、Handler 指针化与去无用 `logger`、三层单测补齐）**：
  - [store.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/common/envfile/store.go) & [service.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/application/settings/usecase/service.go)：保留 `writeInPlace` 与 WAL 恢复协议不变，新增 `envfile.ErrEntryTooLarge` 包装写入前 `Decode(content)` 失败，`storeError` 映射为 `KindValidation`（400）。
  - [handler.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/api/http/handler/settings/handler.go)、[mapper.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/api/http/handler/settings/mapper.go) & [settings.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/api/http/routes/settings.go)：`systemConfigResponse`/`configItemResponse` 改返指针（去 `transport.Ptrs`/`DoNotCopy` 拷贝）；移除未用 `Handler.logger` 及 `New` 参数并同步更新 `routes/settings.go:10`。
  - 三层单测补齐：新建 [handler_test.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/api/http/handler/settings/handler_test.go)（覆盖 3 端点鉴权与 400/409/503/500 契约）、更新 [mapper_test.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/api/http/handler/settings/mapper_test.go)、新建无 `!unit` 标签的 [service_test.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/application/settings/usecase/service_test.go)（fake `EnvStore`）、扩展 [validation_test.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/config/validation_test.go) 与 [codec_test.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/common/envfile/codec_test.go)/[store_test.go](file:///d:/sourcecodes/mywork/pomelo-orbit/internal/common/envfile/store_test.go)。
- **必跑自验实跑结果（全部通过）**：
  1. `go test -tags=unit -count=1 ./internal/application/settings/... ./internal/config/... ./internal/common/envfile/...`：全部 PASS
  2. `go test -count=1 ./internal/application/settings/... ./internal/api/http/handler/settings/... ./internal/api/http/middleware/... ./internal/api/http/routes/... ./internal/config/... ./internal/common/envfile/... ./internal/bootstrap/...`：全部 PASS
  3. `./bin/golangci-lint run ./internal/application/settings/... ./internal/api/http/handler/settings/... ./internal/api/http/middleware/... ./internal/api/http/routes/... ./internal/config/... ./internal/common/envfile/...`：0 issues
  4. `go build ./cmd/... ./internal/... ./sql`：exit 0
  5. `git diff --check` & `gofmt -l`：均无问题（基线 `develop` @ `df7c0d9c`，未新开分支，未提交/推送，严守写范围）
