# Intent: 20261220-backend-bounds-dedup-and-n1

最后修改时间: 2026-12-20 15:46:00

## 目标
实现 **M14（后端 HTTP/SSH/SFTP 超时与体量上限、`projectaccess.EnsureMember` 13 处去重、7 个零引用 Proto 消息清理与剩余 3 处 N+1 消除）**，收口后端剩余资源耗尽边界、重复成员鉴权模板代码、死协议定义与次级 N+1 查询。

## 问题与动机
1. **资源与超时无界**：`transport.DecodeJSON` 使用无上限 `io.ReadAll(c.Request.Body)`；`http.Server` 未设置 `IdleTimeout`；`sshrunner` 的 `NewRuntime` 与 `environment_probe` 使用裸 `net.Dialer{}` 且 `ssh.ClientConfig` 无握手超时；`ssh/files.go:ReadFile` 使用无上限 `io.ReadAll(file)`。
2. **13 处重复 `ensureProjectMembership`**：跨 13 个应用域复制了几乎相同的项目加载与成员鉴权逻辑，部分域还遗漏了 `projectId` 空值/去空白校验或 nil 依赖守卫。
3. **7 个零引用死 Proto 消息**：`StringListResp`、`RawJsonReq`、`ApplicationDeployTaskReq`、`ApplicationRestartTaskReq`、`ApplicationStopTaskReq`、`PipelineRunExecuteTaskReq`、`ServiceStopReq` 在前后端代码库均零引用，持续增加生成代码噪音。
4. **剩余 3 处 N+1 查询**：`ApplicationDefinitionForUser` 按版本循环查组件（`VersionComponentsByVersions` 批量查询已存在）；`RemoveUserFromAllProjects` 按项目循环查全员列表判断是否唯一成员；`buildOrphanSyncPlan` 在已加载 `ListAllRoutes` 后仍逐个回查 `s.route.Route`。

## 非目标与边界
- 严禁修改历史迁移 `000001`–`000074`；不引入新数据库迁移。
- `http.Server` 仅增 `IdleTimeout: 120 * time.Second`，**绝不设置 `WriteTimeout`**（避免中断长连 SSE 日志流与终端 WebSocket）。
- 仅通过 `task proto` 自动刷新 `web/src/gen/proto/**`，严禁手动修改 `web/src/{views,components,i18n,api}/`。
