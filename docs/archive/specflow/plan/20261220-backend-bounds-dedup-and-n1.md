# Plan: 20261220-backend-bounds-dedup-and-n1

最后修改时间: 2026-12-20 15:46:00

## 总体设计

### 1. HTTP / SSH / SFTP 资源上限与连接超时加固
- **`internal/api/http/transport/request.go` & `error.go`**：
  - 定义 `MaxJSONRequestBodyBytes = 4 << 20`（4 MiB）；`DecodeJSON` 使用 `http.MaxBytesReader(c.Writer, c.Request.Body, MaxJSONRequestBodyBytes)` 限制读取体量。
  - 若 `io.ReadAll` 返回 `*http.MaxBytesError`，`DecodeJSON` 直接以统一 `ErrorResp` 写 `413 Request Entity Too Large`（`code: "payload_too_large"`, `error: "Request body is too large"`）并返回该错误；在 `transport.WriteError` 顶部增加 `if c.Writer != nil && c.Writer.Written() { return }` 避免调用方处理器再次写 400 产生双写响应。
  - 补充 `transport/request_test.go` 验证超 4 MiB 返回 413 且即使 handler 随后调 `WriteStatusError(400)` 响应仍严格保持单个 413 JSON。
- **`internal/bootstrap/app.go`**：
  - `httpServer` 补充 `IdleTimeout: 120 * time.Second`（保留 `ReadHeaderTimeout: 10 * time.Second`，**绝不设 `WriteTimeout`** 以保护 SSE/WebSocket）。
- **`internal/infrastructure/runner/ssh/{runtime,environment_probe,files}.go`**：
  - 定义统一常量 `sshDialTimeout = 15 * time.Second`、`sshKeepAliveInterval = 30 * time.Second`、`maxRemoteReadFileBytes = 16 << 20`（16 MiB）。
  - `NewRuntime()` 与 `environment_probe.go` 的 `net.Dialer` 统一配置 `Timeout: sshDialTimeout, KeepAlive: sshKeepAliveInterval`；两处 `ssh.ClientConfig` 统一补 `Timeout: sshDialTimeout`（同时连接级握手继续受调用方 `ctx` 取消控制）。
  - `ssh/files.go:ReadFile` 改用 `io.LimitReader(file, maxRemoteReadFileBytes+1)` 读取，若长度超过 `maxRemoteReadFileBytes` 返回显式错误（防 OOM）；补充单测验证 `ReadFile` 超限报错与边界内正常读取。

### 2. 统一 `internal/application/projectaccess` 消除 13 处 `ensureProjectMembership`
- 新增 `internal/application/projectaccess/membership.go`（+ `membership_test.go`）：
  - 定义最小接口 `ProjectReader`（`Project(ctx, projectId)` + `IsProjectMember(ctx, projectId, userId)`）；
  - 导出 `LoadForMember(ctx, projects, projectId, userId) (model.Project, error)` 与 `EnsureMember(ctx, projects, projectId, userId) error`：统一校验 `projects != nil`（`KindInternal`）、`strings.TrimSpace(projectId) != ""`（`KindValidation`）、项目不存在（`KindNotFound`）、成员鉴权失败（`KindForbidden`）。
- 将全部 12+ 处域内重复实现迁移调用 `projectaccess.EnsureMember` / `projectaccess.LoadForMember`（覆盖 `application`、`artifact_registry`、`credential`、`deployment`、`dialogue`、`environment`、`gateway`、`pipeline`、`pipeline_run`（删除空壳 `membership.go`）、`repository`、`route`、`service`；同步检查 `dns` 如有相同模式一并收敛）。注意核对既有测试错误文案断言，保持与原契约兼容。

### 3. 清理 7 个零引用死 Proto 消息
- 删除以下 7 个零引用 Proto message 并运行 `task proto` 同步刷新 Go/TS 生成物（确认 `proto/orbit/v1/common/common.proto` 若不再使用 `google/protobuf/struct.proto` 一并移除冗余 import）：
  - `proto/orbit/v1/common/common.proto`：`StringListResp`、`RawJsonReq`
  - `proto/orbit/v1/deployment/deployment.proto`：`ApplicationDeployTaskReq`、`ApplicationRestartTaskReq`、`ApplicationStopTaskReq`
  - `proto/orbit/v1/pipeline_run/pipeline_run.proto`：`PipelineRunExecuteTaskReq`
  - `proto/orbit/v1/service/service.proto`：`ServiceStopReq`

### 4. 消除剩余 3 处次级 N+1 查询
1. **`ApplicationDefinitionForUser`**（`internal/application/application/usecase/service.go:109`）：复用意有批量接口 `s.application.VersionComponentsByVersions(ctx, projectId, versionIds)`（1 次批量查询替代按版本循环查询），保持版本顺序与空组件切片语义不变，补单测断言仅 1 次批量调用。
2. **`RemoveUserFromAllProjects`**（`sql/query/project/project.sql` + `task sqlc` + `internal/repository/project.go` + `projectrepo` + `project/usecase/service.go:198`）：
   - 新增跨方言 SQLC 查询 `CountSoleMemberProjectsByUser :one`：
     `SELECT COUNT(*) FROM project_member pm WHERE pm.user_id = sqlc.arg(user_id) AND (SELECT COUNT(*) FROM project_member pm2 WHERE pm2.project_id = pm.project_id) <= 1;`
   - 在 `ProjectStore` 新增 `CountSoleMemberProjectsByUser(ctx, userId) (int64, error)`，在 `RemoveUserFromAllProjects` 中以单次聚合查询替代 `ListProjectsByMember` + 循环 `ProjectMembers`；同步更新仓储与用例测试。
3. **`buildOrphanSyncPlan`**（`internal/application/route/usecase/sync_change.go:70-95`）：直接从已加载的 `routes` 构建 `liveRouteIds := make(map[string]struct{}, len(routes))`，循环内查内存 map 判断 `hasLiveOwner`，消除逐个调用 `s.route.Route(ctx, projectId, pub.Route.Id)` 的 N+1；补单测验证 0 次额外 `Route()` 回查。

## 任务拆分
- `T01`（`@后端开发`）：实施 `A01`–`A04`，执行 `task proto`、`task sqlc` 与全量检查并回填任务单。
- `T02`（`@产品`）：逐文件审查、独立复跑 4 项全量门禁、验收落盘并在 `develop` 原子提交。
