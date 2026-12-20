# Task T01: 20261220-backend-bounds-dedup-and-n1 — 后端资源超时上限、项目鉴权去重、死 Proto 清理与 N+1 消除

最后修改时间: 2026-12-20 15:51:00

## 元信息
- **状态**: `Accepted`
- **负责人**: `@后端开发`
- **关联 Plan**: [20261220-backend-bounds-dedup-and-n1.md](../../plan/20261220-backend-bounds-dedup-and-n1.md)
- **基线提交**: `cede012e`（分支 `develop`，不新开分支、不提交）

## 写范围（严格限制在后端、SQLC 与 Proto 及其自动生成物；严禁修改 `000001`–`000074` 历史迁移及手动编辑 `web/src/{views,components,i18n,api}/`）
- `internal/api/http/transport/{request,request_test,error}.go`、`internal/bootstrap/app.go`
- `internal/infrastructure/runner/ssh/{runtime,environment_probe,files}*.go`
- 新增：`internal/application/projectaccess/{membership,membership_test}.go`；迁移全部应用域 `ensureProjectMembership`
- `proto/orbit/v1/{common/common,deployment/deployment,pipeline_run/pipeline_run,service/service}.proto` + `task proto` 刷新的 `internal/gen/proto/**` 与 `web/src/gen/proto/**`
- `sql/query/project/project.sql` + `task sqlc`、`internal/repository/project.go`、`internal/repository/impl/sqlc/project/`
- `internal/application/{application,project,route}/usecase/` 及对应单测

## 验收条款（A01–A04）

### A01. HTTP / SSH / SFTP 资源上限与超时加固
1. `transport.DecodeJSON` 接入 `http.MaxBytesReader` 4 MiB 上限，超限以统一 `ErrorResp` 返回 `413`（`payload_too_large`），`transport.WriteError` 增加 `c.Writer.Written()` 守卫防双写；补单测。
2. `bootstrap/app.go` `httpServer` 增加 `IdleTimeout: 120 * time.Second`（不设 `WriteTimeout`）。
3. `runner/ssh/{runtime,environment_probe}.go` 统一设置 `Dialer` `Timeout: 15s` / `KeepAlive: 30s` 及 `ssh.ClientConfig.Timeout: 15s`；`ssh/files.go:ReadFile` 以 `16 MiB` 限制防 OOM 并补单测。

### A02. `internal/application/projectaccess` 消除 13 处重复 `ensureProjectMembership`
1. 新增 `internal/application/projectaccess/{membership,membership_test}.go` 导出 `ProjectReader`、`LoadForMember`、`EnsureMember`。
2. 全量替换各应用域私有 `ensureProjectMembership` 实现（删空壳文件如 `pipeline_run/usecase/membership.go`），保持全部既有鉴权测试通过。

### A03. 清理 7 个零引用死 Proto 消息 + `task proto`
- 移除 `StringListResp`、`RawJsonReq`（及无用 `struct.proto` import）、`ApplicationDeployTaskReq`、`ApplicationRestartTaskReq`、`ApplicationStopTaskReq`、`PipelineRunExecuteTaskReq`、`ServiceStopReq` 并执行 `task proto`。

### A04. 消除剩余 3 处 N+1 + 全量门禁
1. `ApplicationDefinitionForUser` 改为批量调用 `VersionComponentsByVersions`（1 次查询），补单测。
2. `RemoveUserFromAllProjects` 改为单次 SQLC 查询 `CountSoleMemberProjectsByUser`，补仓储与用例单测。
3. `buildOrphanSyncPlan` 复用已加载 `routes` 构建 `liveRouteIds` map，消除逐条 `s.route.Route` 回查，补单测。
4. 必跑检查：`task proto`、`task sqlc`、`task check`（`0 issues.`）、`go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`（全绿）、`git diff --check`。

## 交付与自验记录

- **分配编号 / 频道任务**: `M14-T01-r1-20261220-1546` / `0SK80116400V1`（保持 `in_progress` 待 `@产品` 验收）
- **基线与工作区**: `D:/SourceCodes/mywork/pomelo-orbit`，分支 `develop` @ `cede012e`（未新开分支、未提交/推送）
- **变更统计**: `48 files changed, 292 insertions(+), 664 deletions(-)`（另删除 `internal/application/pipeline_run/usecase/membership.go`，新增 `projectaccess/{membership,membership_test}.go`、`ssh/files_test.go`、`application/usecase/definition_batch_test.go`、`route/usecase/sync_orphan_n1_test.go`）
- **禁区核验**: `git diff --stat -- sql/migration/ sql/schema/ web/src/views/ web/src/components/ web/src/i18n/ web/src/api/` 输出为空。

### 交付摘要（A01–A04）
1. **A01（HTTP / SSH / SFTP 资源上限与连接超时加固）**：
   - `internal/api/http/transport/{request,error}.go`：`DecodeJSON` 新增 `MaxJSONRequestBodyBytes = 4 << 20` 与 `http.MaxBytesReader`，遇 `*http.MaxBytesError` 统一写 `413` `ErrorResp{Code: "payload_too_large", Error: "Request body is too large"}`；`WriteError` 顶部新增 `c.Writer != nil && c.Writer.Written()` 防双写守卫；同步移除 `handler/dialogue/dialogue.go` 中与 `DecodeJSON` 重复的 413 写入逻辑（保留 2 MiB 请求体上限）；扩展 `transport/request_test.go` 验证单次 413 JSON 响应。
   - `internal/bootstrap/app.go`：`httpServer` 补充 `IdleTimeout: 120 * time.Second`（保留 `ReadHeaderTimeout: 10 * time.Second`，未设 `WriteTimeout`）。
   - `internal/infrastructure/runner/ssh/{runtime,environment_probe,files}.go`：两处 `net.Dialer` 统一设 `Timeout: 15s, KeepAlive: 30s`，两处 `ssh.ClientConfig` 补 `Timeout: 15s`；`ssh/files.go:ReadFile` 以 `readLimitedFile(file, 16<<20)`（`io.LimitReader(reader, limit+1)`）限长防 OOM，新增 `files_test.go`。
2. **A02（`internal/application/projectaccess` 去重）**：
   - 新增 `internal/application/projectaccess/{membership,membership_test}.go` 导出 `ProjectReader`、`LoadForMember`、`EnsureMember`（统一校验 `projects != nil`、`TrimSpace(projectId) != ""`、`ErrNotFound`、`IsProjectMember`）。
   - 迁移全部 13 处重复 `ensureProjectMembership` 实现（`application`、`artifact_registry`、`credential`、`deployment`、`dialogue`、`environment`、`gateway`、`pipeline`、`pipeline_run`（删空壳 `membership.go`）、`repository`、`route`、`service`）及 `dns/usecase/service.go` 相同逻辑。
3. **A03（清理 7 个零引用死 Proto 消息）**：
   - 删除 `StringListResp`、`RawJsonReq`（`common.proto` 仍使用 `google.protobuf.Value`，故保留 `struct.proto` import）、`ApplicationDeployTaskReq`、`ApplicationRestartTaskReq`、`ApplicationStopTaskReq`、`PipelineRunExecuteTaskReq`、`ServiceStopReq` 并跑 `task proto` 自动刷新 Go/TS 生成物。
   - 零残留扫描：`rg -n "\b(StringListResp|RawJsonReq|ApplicationDeployTaskReq|ApplicationRestartTaskReq|ApplicationStopTaskReq|PipelineRunExecuteTaskReq|ServiceStopReq)\b" proto/ internal/ web/src/` → `ZERO_MATCHES`。
4. **A04（消除剩余 3 处 N+1）**：
   - `ApplicationDefinitionForUser` 改调 `s.application.VersionComponentsByVersions(ctx, projectId, versionIds)`（1 次批量查询），保持版本顺序与空组件切片语义；新增 `definition_batch_test.go` 并补齐 `copy_test.go:copyApplicationStore.VersionComponentsByVersions`。
   - `sql/query/project/project.sql` 新增跨方言 `CountSoleMemberProjectsByUser :one` + `task sqlc`，在 `ProjectStore`/`projectrepo`/`project/usecase/service.go:RemoveUserFromAllProjects` 用单次聚合查询替代按项目遍历；补齐仓储与用例单测。
   - `buildOrphanSyncPlan`（`route/usecase/sync_change.go`）直接从已加载 `routes` 构建 `liveRouteIds` map，消除逐个回查 `s.route.Route`；新增 `sync_orphan_n1_test.go`。

### 实跑验证证据
- `task proto` / `task sqlc`：**exit 0**（首次 `buf generate` 遇 Windows 瞬时文件锁，重试即过）
- `task check`：**exit 0**（前端 `vue-tsc`/`eslint`/`prettier` 全过，`golangci-lint config verify && fmt --diff && run ./cmd/... ./internal/... ./sql` → **`0 issues.`**）
- `go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`：其余全包通过（40s）；补齐 `copy_test.go:copyApplicationStore.VersionComponentsByVersions` 后复跑 `go test -count=1 ./internal/application/application/usecase/...` **exit 0**（0.402s）且 `golangci-lint fmt --diff && run ./internal/application/application/usecase/...` **`0 issues.`**
- `git diff --check`：**exit 0**（无输出）
- 死 Proto 扫描：**`ZERO_MATCHES`**
