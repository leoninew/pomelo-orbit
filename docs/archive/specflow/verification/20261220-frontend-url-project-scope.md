# Verification: 前端 URL 级项目作用域（`/p/:projectId/...`）与消灭 `router.go(0)`（20261220-frontend-url-project-scope）

最后修改时间: 2026-12-20 13:08:00

- **审查状态**: Accepted
- **验收人**: `@产品`（Lead，`0SJ0T41HW03P3`）
- **基线**: `develop` @ `3e372a96`
- **关联文档**:
  - Intent: [20261220-frontend-url-project-scope.md](../intent/20261220-frontend-url-project-scope.md)
  - Plan: [20261220-frontend-url-project-scope.md](../plan/20261220-frontend-url-project-scope.md)
  - Tasks: [T01-frontend-url-project-scope.md](../task/20261220-frontend-url-project-scope/T01-frontend-url-project-scope.md) (`0SK6SB6MW02PS`), [T02-lead-review-and-gates.md](../task/20261220-frontend-url-project-scope/T02-lead-review-and-gates.md) (`0SK6SGQV80094`)

## 一、逐文件 Diff 审查结论
1. **核心路由作用域、守卫与循环依赖消除（8 文件）**：
   - `web/src/router/projectScope.ts` 收拢 `projectPath`、`stripProjectPrefix` 与 `isProjectInitializationPath`，打破 `router/index.ts -> navigation.ts -> projectReadiness.ts -> api -> request -> handle-unauthorized -> router/index.ts` 循环依赖。
   - `web/src/router/index.ts` 严格划分 13 个全局路由 + `/`（`/home`→`/`）与 33 个 `/p/:projectId/...` 项目级路由（`meta: { projectScoped: true }`），保持 `route/traefik` 与 `pipeline/snapshot/:id` 路由优先序，`ArtifactRegistryDetail`/`CredentialDetail` `props` 仅透传 `{ id }`；`beforeEach` 顺序校验认证、权限、`ensureProjectsLoaded`、`/` 解析、`:projectId` 活跃成员校验与非法/0 项目安全回退（无循环重定向），`updateDocumentTitle` 移至 `afterEach`。
   - `web/src/stores/project.ts` 补 `loadedForUserId` / `inflightLoad` / `clearSeq` 并发去重 `ensureProjectsLoaded(userId)`；`handle-unauthorized.ts` 401 同步清空 `projectStore` 与 `projectInitializationStore`。
   - `web/src/navigation.ts`、`web/src/App.vue`、`web/src/components/layout/AppTopBar.vue` 完整落实 `projectScoped: true`（含 `settings` 组内 `environment`）、`resolveProjectSwitchTarget`、`workspaceViewKey`（`project:${id}` / `'global'`）与纯 SPA 切项目（彻底消除 `router.go(0)`）。
2. **50 个业务视图与共享子组件迁移**：
   - 全部 50 个目标文件切至 `projectPath(...)`，核验通过全部高风险跳转：`ServiceCopyDialog` 跨项目跳 `nextTargetProjectId`、`ProjectDetail.openEnvironment` 跳 `props.id`、`VersionsPage` 切 `route.name !== 'Versions'`、`AssistantPage` 清理查询串跳项目作用域、`TraefikRoutePage` 与 `EnvironmentPage` 统一 `returnTo: fullPath`、`Home.vue` 复用 `ensureProjectsLoaded` 防重拉，7 个子组件显式 `projectId` prop 保持单测轻量。
3. **零残留扫描**：
   - `rg -n 'router\.go\(0\)' web/src`：**0 条**；
   - 生产代码未加前缀项目路径（`to=`、`router.push/replace`、`path:`）扫描：**0 条残留**；
   - 未触碰后端、`proto/`、`sql/`、`web/src/gen/*`、`web/src/components/ui/*`。

## 二、Lead 独立复跑全量门禁结果

| 门禁 | 命令 | 结果 |
| --- | --- | --- |
| 静态检查与格式 | `task check`（`vue-tsc` + `eslint` + `prettier --check` + `golangci-lint`） | **PASS**（`0 issues.`，58s） |
| 全量 Go 单测 | `go test -p 4 -count=1 ./cmd/... ./internal/... ./sql` | **PASS**（全绿，48s） |
| 全量前端零警告单测 | `Set-Location web; corepack pnpm test --reporter=default --silent=false --no-color` | **PASS**（**172 files / 566 tests**，**0 warnings**，13.17s） |
| 空白/补丁规范 | `git diff --check` | **PASS**（exit 0） |

## 三、验收结论
- **Accepted**：所有核心机制、特例跳转、零残留核验与 4 项全量门禁 100% 通过，准予单模块提交至 `develop`。
