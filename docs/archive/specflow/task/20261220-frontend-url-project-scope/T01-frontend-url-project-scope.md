# Task T01: 前端 URL 级项目作用域（`/p/:projectId/...`）与消灭 `router.go(0)`

最后修改时间: 2026-12-20 12:55:00

- **状态**: Accepted
- **负责人**: `@前端开发` (`0SJ0T6H5401DJ`)
- **Conflua 任务 ID**: `0SK6SB6MW02PS`
- **分配编号**: `M3-T01-r1-20261220-1255`
- **计划参考**: [20261220-frontend-url-project-scope.md](../../plan/20261220-frontend-url-project-scope.md)

## 写文件范围（严格边界，仅限 `web/src/**`，禁止触碰后端、`proto/`、`sql/`、`web/src/gen/*`、`web/src/components/ui/*`）
1. **核心设施（8 文件）**：
   - `web/src/router/projectScope.ts`（新增）
   - `web/src/router/index.ts`
   - `web/src/router/projectReadiness.ts`
   - `web/src/stores/project.ts`
   - `web/src/navigation.ts`
   - `web/src/App.vue`
   - `web/src/components/layout/AppTopBar.vue`
   - `web/src/utils/handle-unauthorized.ts`
2. **业务视图与子组件（50 文件）**：
   - Home / Assistant：`views/home/Home.vue`、`views/assistant/AssistantPage.vue`
   - Application / Version：`views/application/{ApplicationPage,ApplicationDetail,VersionsPage,VersionDetail,VersionComponentDetail}.vue`、`views/application/components/{VersionComponentsCard,ApplicationNodeDetails}.vue`
   - Service：`views/service/{ServicePage,ServiceDetail,ServiceComponentDetail}.vue`、`views/service/components/{ServiceComponentsCard,ServiceCreateDialog,ServiceCopyDialog}.vue`、`components/service/{ServiceDeployDialog,ServiceStopDialog}.vue`
   - Deployment：`views/deployment/{DeploymentPage,DeploymentDetail}.vue`
   - Gateway / DNS / Route：`views/gateway/GatewayDetail.vue`、`components/gateway/GatewayOperationDialogs.vue`、`views/dns/DNSPage.vue`、`views/route/{RoutePage,TraefikRoutePage,RouteDetail}.vue`、`components/route/RouteTargetServiceLink.vue`
   - Environment / Project：`views/environment/EnvironmentPage.vue`、`views/project/{ProjectPage,ProjectDetail,ProjectInitializationPage}.vue`
   - Repository / Credential / ArtifactRegistry / Artifact：`views/repository/{RepositoryPage,RepositoryDetail}.vue`、`views/credential/{CredentialPage,CredentialDetail}.vue`、`views/artifact_registry/{ArtifactRegistryPage,ArtifactRegistryDetail,ArtifactRegistryEditorDialog}.vue`、`views/artifact/{ArtifactPage,ArtifactDetail}.vue`、`components/artifact/{ArtifactStorageDisplay,ArtifactPipelineRunLink}.vue`
   - Pipeline / Stage / Snapshot / Run：`views/pipeline/{PipelinePage,PipelineDetail,PipelineStagePage,PipelineStageDetail,PipelineSnapshotDetail}.vue`、`views/pipeline/components/PipelineImagePushCard.vue`、`views/pipeline_run/{PipelineRunPage,PipelineRunDetail}.vue`、`views/pipeline_run/components/PipelineRunOutputsSection.vue`
3. **对应轻量单测（新增 `router/projectScope.test.ts` + 同步更新受影响 `*.test.ts`）**
4. **本任务文档回填**：`docs/task/20261220-frontend-url-project-scope/T01-frontend-url-project-scope.md`

## 明确禁止修改
- Go 后端任意文件、`proto/`、`sql/`、`web/src/gen/*`、`web/src/components/ui/*`、`docs/intent/`、`docs/plan/`、`docs/verification/`
- 不要新开 git 分支，不要 `git commit` 或 `git push`
- 不添加旧未加前缀路径（`/gateway`、`/applications` 等）的兼容重定向别名（仅 `/` 与 `/home`→`/` 作根解析）
- 不顺带改写 70 个视图内部的 `projectStore.activeProjectId` 读取逻辑（由路由守卫 + `App.vue` `<RouterView :key>` 保障同步）

## 关键注意点（务必逐项核对）
1. **33 个项目级路由 vs 13 个全局路由**：`Environment` (`/p/:projectId/environment`) 属项目级但归在 `settings` 导航分组；`Repositories`/`Credentials`/`ArtifactRegistries`/`PipelineStages` 后端全量强依赖 `project_id` 均属项目级；`route/traefik` 在 `route/:id` 前，`pipeline/snapshot/:id` 在 `pipeline/:id` 前；`ArtifactRegistryDetail`/`CredentialDetail` 改 `props: (r) => ({ id: String(r.params.id ?? '') })` 防 `projectId` 透传成 DOM 属性。
2. **`resolveProjectSwitchTarget`**：以 `Object.keys(route.params).some((k) => k !== 'projectId')` 判断详情页 vs 列表页（因为 `:projectId` 始终在 `route.params` 中）。
3. **跨项目与特例路径**：`ServiceCopyDialog` 跳目标项目 `nextTargetProjectId`；`ProjectDetail.openEnvironment` 跳 `props.id`；`VersionsPage` 路径检查改 `route.name !== 'Versions'`；`TraefikRoutePage` `return-to` 改 `:return-to="currentRoute.fullPath"`；`EnvironmentPage` 改 `query: { returnTo: route.fullPath }`；`handle-unauthorized.ts` 同步清 `projectStore` 与 `projectInitializationStore`。
4. **子组件显式 `projectId` prop**：`RouteTargetServiceLink`、`ArtifactStorageDisplay`、`ArtifactPipelineRunLink`、`VersionComponentsCard`、`ApplicationNodeDetails`、`ServiceComponentsCard`、`PipelineRunOutputsSection` 支持传入 `projectId` prop，保持子组件轻量单测不强依赖 Pinia。

## 必跑自验命令（在 `web/` 目录执行，最后在仓根跑 `git diff --check`）
1. `corepack pnpm format`
2. `corepack pnpm lint:fix`
3. `corepack pnpm typecheck`
4. `corepack pnpm test --reporter=default --silent=false --no-color`（必须 0 warnings）
5. `rg 'router\.go\(0\)' web/src`（0 条）与硬编码未加前缀项目路径 `rg` 扫描（0 条）
6. `git diff --check`

## 交付记录（由执行者回填）
- **分配编号 / 基线**: `M3-T01-r1-20261220-1255` / `develop` @ `3e372a96`（未新开分支，未提交/推送）
- **核心设施（A01）**:
  - 新增 `web/src/router/projectScope.ts`（`projectPath`、`stripProjectPrefix`、`isProjectInitializationPath`）；同步将 `isProjectInitializationPath` 从 `projectReadiness.ts` 收拢至 `projectScope.ts`，消除 `router/index.ts -> navigation.ts -> projectReadiness.ts -> api -> request -> handle-unauthorized -> router/index.ts` 的循环运行时依赖。
  - `web/src/stores/project.ts` 新增 `loadedForUserId`、`inflightLoad`、`clearSeq` 与并发去重 `ensureProjectsLoaded(userId)`（`clearProjects()` 时重置）；`web/src/utils/handle-unauthorized.ts` 401 时同步调用 `projectStore.clearProjects()` 与 `projectInitializationStore.clear()`。
  - `web/src/router/index.ts` 保留 13 全局路由与 `/`（`/home`→`/`），将 33 个项目级路由（含 `Home` 与 `Environment`）迁入 `/p/:projectId` 无组件父路由（`meta: { projectScoped: true }`）；保留 `route/traefik`、`pipeline/snapshot/:id` 顺序；`ArtifactRegistryDetail`/`CredentialDetail` 的 `props` 收敛为仅传 `{ id }`；`beforeEach` 完成 `ensureProjectsLoaded`、`/` 解析、`:projectId` 活跃校验与同步及非法/弃用回退；`updateDocumentTitle` 移至 `afterEach`。
  - `web/src/router/projectReadiness.ts` 改为 `defaultReadyRedirect(projectId)` 与 `resolveInitializationCompletionRedirect(projectId, returnTo?)`。
  - `web/src/navigation.ts` 为项目级叶子标 `projectScoped: true`（含 `settings` 组 `environment`），`ResolveNavigationOptions` 传 `projectId: string | null`，`getNavigationScope` 调用 `stripProjectPrefix`，以 `resolveProjectSwitchTarget(route, targetProjectId)`（按 `Object.keys(route.params).some(k => k !== 'projectId')` 区分详情/列表）取代 `getProjectSwitchListPath`。
  - `web/src/App.vue` 启用 `<RouterView :key="workspaceViewKey" />`；`web/src/components/layout/AppTopBar.vue` 彻底移除 `router.go(0)`，改为纯 SPA `router.push` 平滑切换。
- **业务视图与共享子组件（A02）**:
  - 全部 50 个目标视图与共享子组件迁至 `projectPath(...)`；7 个可复用子组件（`RouteTargetServiceLink`、`ArtifactStorageDisplay`、`ArtifactPipelineRunLink`、`VersionComponentsCard`、`ApplicationNodeDetails`、`ServiceComponentsCard`、`PipelineRunOutputsSection`）补显式 `projectId: string` prop（`PipelineImagePushCard` 保持 `projectId: string | null` 守卫）。
  - 核对关键特例：`ServiceCopyDialog` 跳目标项目 `nextTargetProjectId`；`ProjectDetail.openEnvironment` 跳 `props.id`；`VersionsPage` 改 `route.name !== 'Versions'`；`TraefikRoutePage` 传 `:return-to="currentRoute.fullPath"`；`EnvironmentPage` 传 `query: { returnTo: route.fullPath }`；`DeploymentPage` 抽离 `openAssistant()` 解决 `vue-tsc` 闭包缩窄。
- **测试更新（A03）**:
  - 新增 `web/src/router/projectScope.test.ts`（5 tests）。
  - 更新 `router/index.test.ts`、`router/projectReadiness.test.ts`、`navigation.test.ts`、`stores/project.test.ts`、`utils/handle-unauthorized.test.ts`、`utils/login-redirect.test.ts`、`components/layout/AppTopBar.test.ts`、`components/route/RouteTargetServiceLink.test.ts`、`views/home/Home.test.ts` 及 14 个受 `/p/:projectId/...` 断言影响的视图/弹窗单测。
- **实跑验证证据（A04）**:
  - `web/` 下 `corepack pnpm format`: 通过（`All matched files use Prettier code style!`）
  - `web/` 下 `corepack pnpm lint:fix`: 通过（0 errors, 0 warnings）
  - `web/` 下 `corepack pnpm typecheck`: 通过（0 errors）
  - `web/` 下 `corepack pnpm test --reporter=default --silent=false --no-color`: **172 passed (172) / 566 passed (566)**，耗时 `6.90s`，**0 warnings / 0 stderr**
  - `rg -n 'router\.go\(0\)' web/src`: **0 条**
  - 生产代码硬编码未加前缀项目链接扫描（`to="/`、`:to="'/`、`router.push/replace`）: **0 条残留**
  - 仓根 `git diff --check`: exit `0`
- **边界核对**: 仅改动 `web/src/**` 与本任务文档，未触碰后端、`proto/`、`sql/`、`web/src/gen/*`、`web/src/components/ui/*`。
- **状态**: 已完成全部实施与自验，Conflua 任务 `0SK6SB6MW02PS` 保持 `in_progress` 待 `@产品` 验收。
