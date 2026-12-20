# Intent: 前端 URL 级项目作用域（`/p/:projectId/...`）与消灭 `router.go(0)`（20261220-frontend-url-project-scope）

最后修改时间: 2026-12-20 12:55:00

- **审查状态**: Accepted
- **工作区 / 基线**: `D:/SourceCodes/mywork/pomelo-orbit`，分支 `develop` @ `3e372a96`（工作树干净）
- **背景与核心问题**:
  1. **切项目整页强刷**：全部 33 个项目级路由的 URL 不含 `:projectId`，完全依赖 `projectStore.activeProjectId` 与 `localStorage`。`AppTopBar.vue` 切换项目时不得不执行 `router.go(0)` 强制销毁重建整棵 SPA（丢失 JS 堆、Monaco 缓存与认证态缓存）。
  2. **深链失效与多标签冲突**：复制分享 `/service/:id`、`/deployment/:id` 等详情链接给他人或在另一标签页打开时，会套用本地 `localStorage` 中的旧项目 ID 导致 404 与误跳转；标签页 A 切项目直接污染标签页 B 的默认项目；浏览器前进/后退无法还原项目上下文。

## 目标与验收标准
1. **明确全局 vs 项目级路由分界（零后端改动）**：
   - 保留 **13 个全局路由**（`/login`、`/google/callback`、`/403`、`/projects`、`/project/:id`、`/project/:id/initialization`、`/users`、`/user/:id`、`/roles`、`/role/:id`、`/login-history`、`/mcp-access-token`、`/settings`）与根路径 `/`（含 `/home` → `/`）作为入口解析器；
   - 将全部 **33 个项目级路由**（含 `Home` `/p/:projectId`、`Assistant`、全部 CI/CD 路由以及位于 `settings` 导航分组下的 `Environment` `/p/:projectId/environment`）统一迁入 `/p/:projectId/...`（`meta: { projectScoped: true }`）。
2. **URL 成为实时项目权威来源，`localStorage` 降级为默认着陆偏好**：
   - `router.beforeEach` 保障项目列表加载完成（`ensureProjectsLoaded(userId)`），访问 `/` 时重定向至 `/p/${activeProjectId}`（0 个活跃项目时跳 `/projects`）；访问 `/p/:projectId/...` 时校验 `:projectId` 属于当前用户活跃项目并同步 `projectStore.setActiveProject(routeProjectId)`，非法/已弃用/无权项目按规则平滑回退至默认活跃项目的列表/首页（绝不保留无效项目的实体 `:id`）。
   - `App.vue` 为 `<RouterView :key="workspaceViewKey" />` 按 `project:${projectId}` / `'global'` 分键：跨项目切换干净卸载旧视图（自动中止在途请求、关弹窗/SSE/WS、重置页码与过滤），同项目内路由/参数切换与全局间切换不触发多余重挂载。
3. **彻底消灭 `router.go(0)` 与全仓未加前缀的项目链接**：
   - `AppTopBar.vue` 切换项目改用纯 SPA `router.push(...)`（零 `router.go(0)`）；
   - 全部 50 个相关视图与子组件的 `router.push`/`router.replace`/`<router-link>`/面包屑/`returnTo` 统一走 `projectPath(projectId, subPath)`（特别保证跨项目复制 `ServiceCopyDialog`、全局跳指定项目环境 `ProjectDetail` 与 `VersionsPage` 路径判定全部正确）。
4. **单测全绿零警告**：更新并补齐路由守卫、导航解析、顶栏切项目、401 清理与视图/组件单测。

## 控制边界与保护不变量
- 严格遵循 `AGENTS.md`：不添加旧路径（如 `/gateway` → `/p/:id/gateway`）兼容重定向别名；仅 `/`（与 `/home` → `/`）作根入口解析。
- 不修改任何 Go 后端代码、`proto/`、`sql/`、`web/src/gen/*`、`web/src/components/ui/*`。
- 保留各视图内部 `projectStore.activeProjectId` 读取契约（由路由守卫 + `<RouterView :key>` 保障同步），不在本模块顺带重构 70 个文件的 store 读取逻辑。
- 前端仅保持轻量零警告单测，12px 字号规范与表格 ID 不截断规范不变。
