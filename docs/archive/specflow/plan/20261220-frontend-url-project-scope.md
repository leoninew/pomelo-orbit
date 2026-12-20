# Plan: 前端 URL 级项目作用域（`/p/:projectId/...`）与消灭 `router.go(0)`（20261220-frontend-url-project-scope）

最后修改时间: 2026-12-20 12:55:00

- **审查状态**: Accepted
- **关联意图**: [20261220-frontend-url-project-scope.md](../intent/20261220-frontend-url-project-scope.md)
- **协作分工**:
  - **T01（`@前端开发` / `0SJ0T6H5401DJ`，Conflua 任务 `0SK6SB6MW02PS`，模型 `antigravity + gemini-helium (high)`）**: 完整实施 A01–A04 并跑通全部前端检查与零警告单测。
  - **T02（`@产品` / `0SJ0T41HW03P3`，依赖 T01）**: 逐文件审阅真实 diff、零残留扫描、独立复跑 4 项全量门禁、落盘验证文档并单域提交至 `develop`。

## 技术设计与实施清单（A01–A04）

### A01 — 核心路由作用域设施、守卫与项目切换（8 个核心文件）
1. **新建 `web/src/router/projectScope.ts`**：
   - `projectPath(projectId: string, subPath = ''): string`：对 `projectId` 做 `encodeURIComponent`，`''` 或 `'/'` 返回 `/p/${encoded}`，其余子路径规范前导 `/` 返回 `/p/${encoded}${normalized}`。
   - `stripProjectPrefix(path: string): { projectId: string; subPath: string } | null`：匹配 `/^\/p\/([^/]+)(\/.*)?$/`，安全 `decodeURIComponent`（非法编码返回 `null`），`subPath` 默认 `'/'`。
2. **`web/src/stores/project.ts` & `web/src/utils/handle-unauthorized.ts`**：
   - `projectStore` 新增 `loadedForUserId` 与并发去重 `inflightLoad` 及 `ensureProjectsLoaded(userId: string)`（同用户已加载直接返回；`clearProjects()` 重置 `loadedForUserId = null` 与 `inflightLoad = null`；显式 `fetchProjects()` 正常拉取并同步 `loadedForUserId`）。
   - `handle-unauthorized.ts` 触发 401 清理时同步调用 `useProjectStore().clearProjects()` 与 `useProjectInitializationStore().clear()`，杜绝换号重登命中上一用户的项目缓存。
3. **`web/src/router/index.ts`**：
   - 保留 13 个全局具名路由与 `/`（`/home` → `/`）根入口解析；
   - 将全部 33 个项目级路由收拢到无组件父路由 `{ path: '/p/:projectId', meta: { projectScoped: true }, children: [...] }`：
     - 保持 `route/traefik` 位于 `route/:id` 之前、`pipeline/snapshot/:id` 位于 `pipeline/:id` 之前；
     - `ArtifactRegistryDetail` 与 `CredentialDetail` 将 `props: true` 改为 `props: (route) => ({ id: String(route.params.id ?? '') })` 防止 `:projectId` 透传到组件根 DOM；
   - `router.beforeEach` 顺序：public → 认证与 `fetchUser()` → 权限检查 → `await projectStore.ensureProjectsLoaded(authStore.user.id)`（失败提示 toast；若 `from.matched.length > 0` 返回 `next(false)`，冷启动跳 `/projects` 防白屏）→
     - `to.path === '/'`：有活跃项目重定至 `projectPath(activeProjectId)`（`replace: true`），无活跃项目重定至 `{ name: 'Projects', replace: true }`；
     - `to.meta.projectScoped`：校验 `routeProjectId` 在 `projectStore.activeProjects` 中，合法则 `projectStore.setActiveProject(routeProjectId)` 后放行；非法/已弃用/无权时，若有活跃项目则 `replace` 到 `resolveProjectSwitchTarget(to, activeProjectId) ?? projectPath(activeProjectId)`（绝不保留原实体 `:id`），无活跃项目则 `replace` 到 `{ name: 'Projects' }`；
     - 全局路由：保持 `activeProjectId` 为有效默认活跃项目，放行。
   - `updateDocumentTitle` 移至 `router.afterEach`（避免重定向中间态闪烁标题）。
4. **`web/src/router/projectReadiness.ts`**：
   - 将 `DEFAULT_READY_REDIRECT = '/gateway'` 替换为 `defaultReadyRedirect(projectId: string): string`（返回 `projectPath(projectId, '/gateway')`）；
   - `resolveInitializationCompletionRedirect(projectId: string, returnTo?: unknown): string` 回退到 `defaultReadyRedirect(projectId)`。
5. **`web/src/navigation.ts`**：
   - 项目级叶子标记 `projectScoped: true`（包含 `home`、`assistant`、全部 `pipeline` 与 `deployment` 叶子，以及 `settings` 分组下的 `environment`）；
   - `ResolveNavigationOptions` 新增 `projectId: string | null`：当 `item.projectScoped` 时，有 `projectId` 解析为 `projectPath(projectId, item.path)`，为 `null` 时回退 `'/projects'`；
   - `getNavigationScope(path)` 通过 `stripProjectPrefix(path)` 识别 `/p/:projectId/...` 子路径并映射对应分组，无前缀时仅匹配全局 `settings` 路径；
   - 用 `resolveProjectSwitchTarget(route, targetProjectId)` 取代 `getProjectSwitchListPath(route)`：以 `hasEntityParams = Object.keys(route.params).some((k) => k !== 'projectId')` 判定详情页 vs 列表页：
     1. `/project/:id/initialization` → `{ name: 'ProjectInitialization', params: { id: targetProjectId } }`
     2. 项目级详情页（`hasEntityParams === true`）→ `projectPath(targetProjectId, sectionListPath)`
     3. 项目级列表/首页/单例页（`hasEntityParams === false`）→ `projectPath(targetProjectId, currentSubPath)`（丢弃旧项目的查询串）
     4. 全局页 → 返回 `null`（仅切换 `activeProjectId` 不跳转）
6. **`web/src/App.vue` & `web/src/components/layout/AppTopBar.vue`**：
   - `App.vue` 中 `<RouterView :key="workspaceViewKey" />`，`workspaceViewKey` 在项目级路由取 `` `project:${String(route.params.projectId ?? '')}` ``，全局路由取 `'global'`；
   - `AppTopBar.vue` 彻底删除 `router.go(0)`，切换项目按 `resolveProjectSwitchTarget` 走纯 SPA `router.push(...)`（全局页仅调用 `projectStore.setActiveProject(targetId)`）；品牌 Logo 链接使用 `activeProjectId ? projectPath(activeProjectId) : '/projects'`；向 `resolvePrimaryNavigation` / `resolveSecondaryNavigation` 传入 `projectId: projectStore.activeProjectId`。

### A02 — 全部 50 个业务视图与共享子组件迁移至 `projectPath`
- 统一按领域更新全部 50 个文件（完整文件与行号清单见 `T01` 文档），重点处理以下 7 处高风险点位：
  1. `ServiceCopyDialog.vue`：跨项目复制后跳 `projectPath(nextTargetProjectId, \`/service/${copied.id}\`)`（使用目标项目 ID，绝不用源项目 ID）；
  2. `ProjectDetail.vue`：`openEnvironment()` 跳 `projectPath(props.id, '/environment')`（使用当前详情页项目 `props.id`）；
  3. `VersionsPage.vue`：将 `route.path !== '/versions'` 改为 `route.name !== 'Versions'`，`router.replace` 改用 `projectPath(projectId, '/versions')`；
  4. `AssistantPage.vue`：`router.replace({ path: projectPath(projectId, '/assistant') })`；
  5. `CredentialPage.vue` & `ArtifactRegistryPage.vue`：具名路由跳转补充 `projectId` 参数或统一改 `projectPath`；
  6. `TraefikRoutePage.vue`（`:return-to="currentRoute.fullPath"`）、`EnvironmentPage.vue`（`query: { returnTo: route.fullPath }`）、`ProjectPage.vue` & `ProjectInitializationPage.vue`（接入 `defaultReadyRedirect(projectId)`）；
  7. 7 个复用子组件（`RouteTargetServiceLink.vue`、`ArtifactStorageDisplay.vue`、`ArtifactPipelineRunLink.vue`、`VersionComponentsCard.vue`、`ApplicationNodeDetails.vue`、`ServiceComponentsCard.vue`、`PipelineRunOutputsSection.vue`）由调用方显式传入 `projectId` prop（或带默认回退），保持子组件轻量单测无需挂 Pinia。
  8. `Home.vue` 复用 `projectStore.ensureProjectsLoaded` 避免与路由守卫重复请求 `/api/project`。

### A03 — 更新与补齐单测（零警告）
- 新建 `web/src/router/projectScope.test.ts`；
- 更新 `router/index.test.ts`（覆盖路由解析、`beforeEach` 同步 `activeProjectId`、`/` 解析、0 活跃项目跳 `/projects`、非法/弃用 `:projectId` 回退）、`router/projectReadiness.test.ts`、`navigation.test.ts`、`stores/project.test.ts`、`AppTopBar.test.ts`（显式断言零 `router.go(0)` + 4 类页面切项目行为）、`login-redirect.test.ts`、`handle-unauthorized.test.ts`（断言调用 `clearProjects()`）；
- 同步更新 18 个含硬编码路径断言的视图/组件单测。

### A04 — 零残留扫描与全量自验
- `rg 'router\.go\(0\)' web/src` → 0 条；
- `rg 'to="/(applications|services|deployments|gateway|dns|routes|route/|environment|assistant|repository|artifact|pipeline)' web/src` → 0 条；
- `corepack pnpm format`、`corepack pnpm lint:fix`、`corepack pnpm typecheck`、`corepack pnpm test --reporter=default --silent=false --no-color`（必须 0 warnings）。
