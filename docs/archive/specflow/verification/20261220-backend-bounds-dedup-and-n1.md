# Verification: 20261220-backend-bounds-dedup-and-n1

最后修改时间: 2026-12-20 15:51:00

## 结论
- **验收状态**: `Accepted`
- **基线提交**: `develop @ cede012e`
- **范围**: M14 — 后端 HTTP/SSH/SFTP 资源与超时上限、`projectaccess` 统一成员鉴权（消除 13+ 处重复）、7 个零引用死 Proto 清理及剩余 3 处 N+1 查询消除。

## 代码审查与关键不变量核验
1. **A01（HTTP / SSH / SFTP 超时与体量上限）**：
   - `internal/api/http/transport/{request,error}.go`：`DecodeJSON` 统一施加 `MaxJSONRequestBodyBytes = 4 << 20`（4 MiB）`http.MaxBytesReader`，超限以统一 `ErrorResp` 返回 `413` `payload_too_large`；`WriteError` 增加 `c.Writer != nil && c.Writer.Written()` 防双写（并同步精简 `handler/dialogue/dialogue.go` 重复 413 块，保留 2 MiB 上限）；补齐单测。
   - `internal/bootstrap/app.go`：`httpServer` 新增 `IdleTimeout: 120 * time.Second` 且未设置 `WriteTimeout`（保护 SSE/WebSocket）。
   - `internal/infrastructure/runner/ssh/{runtime,environment_probe,files}.go`：两处 `net.Dialer` 统一设 `Timeout: 15s, KeepAlive: 30s`，两处 `ssh.ClientConfig` 补 `Timeout: 15s`；`ReadFile` 经 `readLimitedFile` 限长 `16 MiB` 并补 `files_test.go`。
2. **A02（`projectaccess` 消除重复成员鉴权）**：
   - 新增 `internal/application/projectaccess/{membership,membership_test}.go`（`ProjectReader`、`LoadForMember`、`EnsureMember`），全部 13 处 `ensureProjectMembership` 及 `dns/usecase/service.go` 均已收敛委托，删除空壳 `pipeline_run/usecase/membership.go`。
3. **A03（7 个死 Proto 清理）**：
   - 删除 `StringListResp`、`RawJsonReq`、`ApplicationDeployTaskReq`、`ApplicationRestartTaskReq`、`ApplicationStopTaskReq`、`PipelineRunExecuteTaskReq`、`ServiceStopReq` 并跑 `task proto` 刷新 Go/TS 生成物；全仓扫描 0 引用残留，`web/src/{views,components,i18n,api}/` 与 `sql/migration/` 零改动。
4. **A04（剩余 3 处 N+1 消除）**：
   - `ApplicationDefinitionForUser` 复用 `VersionComponentsByVersions` 单次批量查询（+ `definition_batch_test.go`）；
   - `RemoveUserFromAllProjects` 切换至单次跨方言 SQLC 查询 `CountSoleMemberProjectsByUser`（+ 仓储与用例单测）；
   - `buildOrphanSyncPlan` 构建 `liveRouteIds` 内存 map 消除逐个 `s.route.Route` 回查（+ `sync_orphan_n1_test.go`）。

## 主责独立门禁实跑结果
- `task check`：**exit 0**（`vue-tsc` 0 errors、`eslint` 0 errors/warnings、`prettier --check` 全通过、`golangci-lint` `0 issues.`，57s）
- `go test -p 4 -count=1 ./cmd/... ./internal/... ./sql`：**exit 0**（全包通过，40s）
- `Set-Location web; corepack pnpm test --reporter=default --silent=false --no-color`：**exit 0**（`178 passed (178)`，`584 passed (584)`，**0 warnings**，8.78s）
- `git diff --check`：**exit 0**（无输出）
